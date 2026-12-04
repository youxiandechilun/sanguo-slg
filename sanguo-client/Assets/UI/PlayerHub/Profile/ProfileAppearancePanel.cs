using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Profile
{
    public sealed class ProfileAppearanceChoice
    {
        public string Id { get; set; }
        public string Label { get; set; }
        public string Description { get; set; }
        public string LockReason { get; set; }
        public Texture2D Texture { get; set; }
        public bool IsEquipped { get; set; }
        public bool CanEquip { get; set; }
    }

    public sealed class ProfileAppearanceViewState
    {
        public string Nickname { get; set; }
        public string AvatarLabel { get; set; }
        public string FrameStatusText { get; set; }
        public string TitleStatusText { get; set; }
        public Texture2D AvatarTexture { get; set; }
        public IReadOnlyList<ProfileAppearanceChoice> Frames { get; set; }
        public IReadOnlyList<ProfileAppearanceChoice> Titles { get; set; }
    }

    public sealed class ProfileAppearancePanel : IDisposable
    {
        private enum TabCategory { Frames, Titles }
        private enum ViewMode { Hidden, Loading, Error, Ready }

        private static readonly Color WoodSurface = new Color(0.18f, 0.13f, 0.09f, 0.96f);
        private static readonly Color WoodCard = new Color(0.24f, 0.17f, 0.12f, 0.96f);
        private static readonly Color WoodSelected = new Color(0.34f, 0.24f, 0.15f, 1f);
        private static readonly Color BronzeBorder = new Color(0.68f, 0.51f, 0.28f, 0.92f);
        private static readonly Color BronzeBright = new Color(0.88f, 0.71f, 0.42f, 1f);
        private static readonly Color BronzeMuted = new Color(0.45f, 0.35f, 0.24f, 0.85f);
        private static readonly Color InkPrimary = new Color(0.95f, 0.90f, 0.80f, 1f);
        private static readonly Color InkSecondary = new Color(0.79f, 0.71f, 0.58f, 1f);
        private static readonly Color LockTint = new Color(0.90f, 0.56f, 0.44f, 1f);
        private static readonly Color EquippedTint = new Color(0.56f, 0.82f, 0.58f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly VisualElement _contentArea;
        private readonly Button _framesTab;
        private readonly Button _titlesTab;
        private readonly Label _categoryStatusLabel;
        private readonly ScrollView _listScroll;
        private readonly Label _emptyListLabel;

        private readonly VisualElement _avatarBase;
        private readonly Label _avatarFallbackLabel;
        private readonly VisualElement _avatarFrameOverlay;
        private readonly Label _frameFallbackTag;
        private readonly Label _nicknameLabel;
        private readonly VisualElement _titlePreviewBox;
        private readonly VisualElement _titlePreviewIcon;
        private readonly Label _titlePreviewLabel;
        private readonly Label _titleNoticeLabel;
        private readonly Label _equippedSummaryLabel;
        private readonly Label _selectedSummaryLabel;
        private readonly Label _descriptionLabel;
        private readonly Label _lockReasonLabel;
        private readonly Button _applyButton;

        private readonly List<(Button Button, Action Handler)> _optionBindings = new();
        private readonly List<ProfileAppearanceChoice> _frames = new();
        private readonly List<ProfileAppearanceChoice> _titles = new();

        private ProfileAppearanceViewState _state;
        private TabCategory _activeCategory = TabCategory.Frames;
        private ViewMode _mode = ViewMode.Hidden;
        private string _selectedFrameId;
        private string _selectedTitleId;
        private bool _isPending;
        private bool _isDisposed;

        public event Action<string> AvatarFrameRequested;
        public event Action<string> TitleRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        private bool IsInteractive => !_isDisposed && _mode == ViewMode.Ready && !_isPending;

        private ProfileAppearancePanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnRetryClicked;

            _root = new VisualElement { name = "profileAppearanceRoot" };
            _root.AddToClassList("player-hub-profile-appearance");
            var profileStyleSheet = Resources.Load<StyleSheet>("UI/SanguoProfileSettings")
                ?? Resources.Load<StyleSheet>("SanguoProfileSettings")
                ?? Resources.Load<StyleSheet>("UI/Styles/SanguoProfileSettings")
                ?? Resources.Load<StyleSheet>("Styles/SanguoProfileSettings");
            if (profileStyleSheet != null)
            {
                _root.styleSheets.Add(profileStyleSheet);
            }
            var frameArtStyleSheet = Resources.Load<StyleSheet>("SanguoProfileFrameArt");
            if (frameArtStyleSheet != null)
            {
                _root.styleSheets.Add(frameArtStyleSheet);
            }
            _root.style.flexGrow = 1;
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.minWidth = 0;
            _root.style.minHeight = 0;
            _root.style.paddingLeft = 12;
            _root.style.paddingRight = 12;
            _root.style.paddingTop = 10;
            _root.style.paddingBottom = 10;
            _root.style.backgroundColor = WoodSurface;

            _contentArea = new VisualElement();
            _contentArea.style.flexGrow = 1;
            _contentArea.style.flexDirection = FlexDirection.Column;
            _contentArea.style.minWidth = 0;
            _contentArea.style.minHeight = 0;
            _root.Add(_contentArea);

            var tabRow = new VisualElement();
            tabRow.style.flexDirection = FlexDirection.Row;
            tabRow.style.alignItems = Align.Center;
            tabRow.style.marginBottom = 8;
            _contentArea.Add(tabRow);

            _framesTab = CreateTabButton("profileAppearanceFrames", "头像框", () => SelectCategory(TabCategory.Frames));
            _titlesTab = CreateTabButton("profileAppearanceTitles", "展示称号", () => SelectCategory(TabCategory.Titles));
            _titlesTab.style.marginLeft = 8;
            tabRow.Add(_framesTab);
            tabRow.Add(_titlesTab);

            _categoryStatusLabel = CreateWrappedLabel(string.Empty, InkSecondary, 12);
            _categoryStatusLabel.style.flexGrow = 1;
            _categoryStatusLabel.style.marginLeft = 12;
            _categoryStatusLabel.style.unityTextAlign = TextAnchor.MiddleRight;
            tabRow.Add(_categoryStatusLabel);

            var bodyRow = new VisualElement();
            bodyRow.style.flexGrow = 1;
            bodyRow.style.flexDirection = FlexDirection.Row;
            bodyRow.style.minWidth = 0;
            bodyRow.style.minHeight = 0;
            _contentArea.Add(bodyRow);

            var listPane = new VisualElement();
            listPane.AddToClassList("player-hub-profile-list");
            listPane.style.flexBasis = Length.Percent(46);
            listPane.style.flexGrow = 0;
            listPane.style.flexShrink = 1;
            listPane.style.minWidth = 0;
            listPane.style.minHeight = 0;
            listPane.style.marginRight = 10;
            listPane.style.paddingLeft = 8;
            listPane.style.paddingRight = 8;
            listPane.style.paddingTop = 8;
            listPane.style.paddingBottom = 8;
            listPane.style.backgroundColor = WoodCard;
            SetBorder(listPane, BronzeMuted, 1, 6);
            bodyRow.Add(listPane);

            _listScroll = new ScrollView(ScrollViewMode.Vertical);
            _listScroll.style.flexGrow = 1;
            _listScroll.style.minWidth = 0;
            _listScroll.style.minHeight = 0;
            listPane.Add(_listScroll);

            _emptyListLabel = CreateWrappedLabel(string.Empty, InkSecondary, 13);
            _emptyListLabel.style.unityTextAlign = TextAnchor.MiddleCenter;
            _emptyListLabel.style.marginTop = 24;
            _emptyListLabel.style.display = DisplayStyle.None;
            listPane.Add(_emptyListLabel);

            var previewPane = new VisualElement();
            previewPane.AddToClassList("player-hub-profile-preview");
            previewPane.style.flexBasis = Length.Percent(54);
            previewPane.style.flexGrow = 1;
            previewPane.style.flexShrink = 1;
            previewPane.style.minWidth = 0;
            previewPane.style.minHeight = 0;
            previewPane.style.flexDirection = FlexDirection.Column;
            previewPane.style.paddingLeft = 12;
            previewPane.style.paddingRight = 12;
            previewPane.style.paddingTop = 12;
            previewPane.style.paddingBottom = 12;
            previewPane.style.backgroundColor = WoodCard;
            SetBorder(previewPane, BronzeBorder, 1, 6);
            bodyRow.Add(previewPane);

            var previewScroll = new ScrollView(ScrollViewMode.Vertical);
            previewScroll.style.flexGrow = 1;
            previewScroll.style.minWidth = 0;
            previewScroll.style.minHeight = 0;
            previewPane.Add(previewScroll);

            var stage = new VisualElement();
            stage.style.width = 104;
            stage.style.height = 104;
            stage.style.alignSelf = Align.Center;
            stage.style.alignItems = Align.Center;
            stage.style.justifyContent = Justify.Center;
            stage.style.position = Position.Relative;
            stage.style.marginBottom = 8;
            previewScroll.Add(stage);

            _avatarBase = new VisualElement();
            _avatarBase.style.width = 76;
            _avatarBase.style.height = 76;
            _avatarBase.style.alignItems = Align.Center;
            _avatarBase.style.justifyContent = Justify.Center;
            _avatarBase.style.backgroundColor = WoodSurface;
            SetBorder(_avatarBase, BronzeMuted, 1, 6);
            stage.Add(_avatarBase);

            _avatarFallbackLabel = CreateWrappedLabel(string.Empty, InkPrimary, 16);
            _avatarFallbackLabel.style.unityTextAlign = TextAnchor.MiddleCenter;
            _avatarFallbackLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            _avatarBase.Add(_avatarFallbackLabel);

            _avatarFrameOverlay = new VisualElement
            {
                name = "profileAppearanceFrameOverlay",
                pickingMode = PickingMode.Ignore
            };
            _avatarFrameOverlay.style.position = Position.Absolute;
            _avatarFrameOverlay.style.left = 0;
            _avatarFrameOverlay.style.right = 0;
            _avatarFrameOverlay.style.top = 0;
            _avatarFrameOverlay.style.bottom = 0;
            _avatarFrameOverlay.style.justifyContent = Justify.FlexEnd;
            _avatarFrameOverlay.style.alignItems = Align.Center;
            stage.Add(_avatarFrameOverlay);

            _frameFallbackTag = CreateWrappedLabel(string.Empty, BronzeBright, 10);
            _frameFallbackTag.pickingMode = PickingMode.Ignore;
            _frameFallbackTag.style.backgroundColor = WoodSurface;
            _frameFallbackTag.style.paddingLeft = 5;
            _frameFallbackTag.style.paddingRight = 5;
            _frameFallbackTag.style.paddingTop = 1;
            _frameFallbackTag.style.paddingBottom = 1;
            _frameFallbackTag.style.unityTextAlign = TextAnchor.MiddleCenter;
            SetBorder(_frameFallbackTag, BronzeBorder, 1, 3);
            _avatarFrameOverlay.Add(_frameFallbackTag);

            _nicknameLabel = CreateWrappedLabel(string.Empty, InkPrimary, 16);
            _nicknameLabel.style.unityFontStyleAndWeight = FontStyle.Bold;
            _nicknameLabel.style.unityTextAlign = TextAnchor.MiddleCenter;
            _nicknameLabel.style.marginBottom = 6;
            previewScroll.Add(_nicknameLabel);

            _titlePreviewBox = new VisualElement();
            _titlePreviewBox.style.flexDirection = FlexDirection.Row;
            _titlePreviewBox.style.alignSelf = Align.Center;
            _titlePreviewBox.style.alignItems = Align.Center;
            _titlePreviewBox.style.justifyContent = Justify.Center;
            _titlePreviewBox.style.maxWidth = Length.Percent(100);
            _titlePreviewBox.style.paddingLeft = 10;
            _titlePreviewBox.style.paddingRight = 10;
            _titlePreviewBox.style.paddingTop = 4;
            _titlePreviewBox.style.paddingBottom = 4;
            _titlePreviewBox.style.marginBottom = 8;
            _titlePreviewBox.style.backgroundColor = WoodSurface;
            SetBorder(_titlePreviewBox, BronzeBorder, 1, 4);
            previewScroll.Add(_titlePreviewBox);

            _titlePreviewIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            _titlePreviewIcon.style.width = 20;
            _titlePreviewIcon.style.height = 20;
            _titlePreviewIcon.style.flexShrink = 0;
            _titlePreviewIcon.style.marginRight = 6;
            _titlePreviewBox.Add(_titlePreviewIcon);

            _titlePreviewLabel = CreateWrappedLabel(string.Empty, BronzeBright, 13);
            _titlePreviewLabel.style.unityTextAlign = TextAnchor.MiddleCenter;
            _titlePreviewBox.Add(_titlePreviewLabel);

            _titleNoticeLabel = CreateWrappedLabel("展示设置与称号属性独立，属性按获得规则生效。", InkSecondary, 11);
            _titleNoticeLabel.style.marginBottom = 8;
            _titleNoticeLabel.style.unityTextAlign = TextAnchor.MiddleCenter;
            previewScroll.Add(_titleNoticeLabel);

            _equippedSummaryLabel = CreateWrappedLabel(string.Empty, EquippedTint, 12);
            _equippedSummaryLabel.style.marginBottom = 4;
            previewScroll.Add(_equippedSummaryLabel);

            _selectedSummaryLabel = CreateWrappedLabel(string.Empty, BronzeBright, 12);
            _selectedSummaryLabel.style.marginBottom = 6;
            previewScroll.Add(_selectedSummaryLabel);

            _descriptionLabel = CreateWrappedLabel(string.Empty, InkPrimary, 12);
            _descriptionLabel.style.marginBottom = 6;
            previewScroll.Add(_descriptionLabel);

            _lockReasonLabel = CreateWrappedLabel(string.Empty, LockTint, 12);
            _lockReasonLabel.style.marginBottom = 8;
            previewScroll.Add(_lockReasonLabel);

            _applyButton = new Button(OnApplyClicked) { name = "profileAppearanceApply", text = "应用外观" };
            _applyButton.AddToClassList("player-hub-button");
            _applyButton.AddToClassList("player-hub-button--primary");
            _applyButton.style.marginTop = 8;
            _applyButton.style.minHeight = 36;
            _applyButton.style.whiteSpace = WhiteSpace.Normal;
            _applyButton.style.unityFontStyleAndWeight = FontStyle.Bold;
            SetBorder(_applyButton, BronzeBright, 1, 5);
            previewPane.Add(_applyButton);

            _shell.Body.Add(_root);
            Hide();
        }

        public static ProfileAppearancePanel TryMount(VisualElement host)
        {
            if (host == null)
                return null;

            var shell = PlayerHubShell.TryMount(host, "个人外观");
            return shell == null ? null : new ProfileAppearancePanel(shell);
        }

        public void Show(ProfileAppearanceViewState state)
        {
            if (_isDisposed)
                return;

            _state = state ?? new ProfileAppearanceViewState();
            CopyValidChoices(_state.Frames, _frames);
            CopyValidChoices(_state.Titles, _titles);

            _selectedFrameId = ResolveSelectedId(_frames, _selectedFrameId);
            _selectedTitleId = ResolveSelectedId(_titles, _selectedTitleId);

            _mode = ViewMode.Ready;
            _shell.Show();
            _root.style.display = DisplayStyle.Flex;
            _contentArea.style.display = DisplayStyle.Flex;

            RenderAll();
        }

        public void ShowLoading(string message = null)
        {
            if (_isDisposed)
                return;

            _mode = ViewMode.Loading;
            _root.style.display = DisplayStyle.Flex;
            _contentArea.style.display = DisplayStyle.None;
            _shell.ShowLoading(string.IsNullOrWhiteSpace(message) ? "正在加载外观配置..." : message);
            UpdateInteractivity();
        }

        public void ShowError(string message = null)
        {
            if (_isDisposed)
                return;

            _mode = ViewMode.Error;
            _root.style.display = DisplayStyle.Flex;
            _contentArea.style.display = DisplayStyle.None;
            _shell.ShowError(string.IsNullOrWhiteSpace(message) ? "外观配置加载失败，请稍后重试。" : message);
            UpdateInteractivity();
        }

        public void SetPending(bool isPending, string message = null)
        {
            if (_isDisposed)
                return;

            _isPending = isPending;
            var pendingMessage = isPending ? (string.IsNullOrWhiteSpace(message) ? "正在提交外观变更..." : message) : null;
            _shell.SetPending(isPending, pendingMessage);
            UpdateInteractivity();
        }

        public void Hide()
        {
            if (_isDisposed)
                return;

            _mode = ViewMode.Hidden;
            _isPending = false;
            _root.style.display = DisplayStyle.None;
            _shell.Hide();
            UpdateInteractivity();
        }

        public void Dispose()
        {
            if (_isDisposed)
                return;

            _isDisposed = true;
            _mode = ViewMode.Hidden;
            _isPending = false;

            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnRetryClicked;
            _applyButton.clicked -= OnApplyClicked;
            ClearOptionButtons();

            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private void RenderAll()
        {
            RenderTabs();
            RenderChoiceList();
            RenderPreview();
            UpdateInteractivity();
        }

        private void RenderTabs()
        {
            StyleTab(_framesTab, _activeCategory == TabCategory.Frames);
            StyleTab(_titlesTab, _activeCategory == TabCategory.Titles);

            var status = _activeCategory == TabCategory.Frames ? _state?.FrameStatusText : _state?.TitleStatusText;
            _categoryStatusLabel.text = status ?? string.Empty;
            _categoryStatusLabel.style.display = string.IsNullOrWhiteSpace(status) ? DisplayStyle.None : DisplayStyle.Flex;
        }

        private void RenderChoiceList()
        {
            ClearOptionButtons();
            var choices = GetActiveChoices();
            var selectedId = GetSelectedId(_activeCategory);

            if (choices.Count == 0)
            {
                _listScroll.style.display = DisplayStyle.None;
                _emptyListLabel.style.display = DisplayStyle.Flex;
                _emptyListLabel.text = _activeCategory == TabCategory.Frames
                    ? "当前暂无已配置的头像框选项。"
                    : "当前暂无已配置的展示称号选项。";
                return;
            }

            _listScroll.style.display = DisplayStyle.Flex;
            _emptyListLabel.style.display = DisplayStyle.None;

            for (var i = 0; i < choices.Count; i++)
            {
                var choice = choices[i];
                var isSelected = string.Equals(choice.Id, selectedId, StringComparison.Ordinal);
                var choiceId = choice.Id;
                Action handler = () => SelectChoice(choiceId);

                var button = new Button(handler) { name = $"profileAppearanceOption{choice.Id}", text = string.Empty };
                button.AddToClassList("player-hub-profile-option");
                button.style.flexDirection = FlexDirection.Column;
                button.style.alignItems = Align.Stretch;
                button.style.height = StyleKeyword.Auto;
                button.style.paddingLeft = 10;
                button.style.paddingRight = 10;
                button.style.paddingTop = 8;
                button.style.paddingBottom = 8;
                button.style.marginBottom = 6;
                button.style.marginLeft = 0;
                button.style.marginRight = 0;
                button.style.backgroundColor = isSelected ? WoodSelected : WoodSurface;
                SetBorder(button, isSelected ? BronzeBright : (choice.IsEquipped ? EquippedTint : BronzeMuted), isSelected ? 2 : 1, 5);

                var headerRow = new VisualElement { pickingMode = PickingMode.Ignore };
                headerRow.style.flexDirection = FlexDirection.Row;
                headerRow.style.alignItems = Align.Center;
                headerRow.style.justifyContent = Justify.SpaceBetween;
                headerRow.style.minWidth = 0;
                button.Add(headerRow);

                if (_activeCategory == TabCategory.Frames && TryGetBuiltInFrameArt(choice, out var frameArtClass, out var frameThumbName))
                {
                    var frameThumb = new VisualElement
                    {
                        name = frameThumbName,
                        pickingMode = PickingMode.Ignore
                    };
                    frameThumb.AddToClassList(frameArtClass);
                    frameThumb.style.width = 24;
                    frameThumb.style.height = 24;
                    frameThumb.style.flexShrink = 0;
                    frameThumb.style.marginRight = 8;
                    headerRow.Add(frameThumb);
                }

                var nameLabel = CreateWrappedLabel(GetDisplayLabel(choice), InkPrimary, 13);
                nameLabel.pickingMode = PickingMode.Ignore;
                nameLabel.style.flexGrow = 1;
                nameLabel.style.unityFontStyleAndWeight = isSelected ? FontStyle.Bold : FontStyle.Normal;
                headerRow.Add(nameLabel);

                var badgeText = BuildChoiceBadgeText(choice, isSelected);
                if (!string.IsNullOrEmpty(badgeText))
                {
                    var badgeColor = choice.IsEquipped ? EquippedTint : (choice.CanEquip ? BronzeBright : LockTint);
                    var badge = CreateWrappedLabel(badgeText, badgeColor, 11);
                    badge.pickingMode = PickingMode.Ignore;
                    badge.style.flexShrink = 0;
                    badge.style.marginLeft = 8;
                    headerRow.Add(badge);
                }

                var lockText = GetVisibleLockText(choice);
                if (!string.IsNullOrEmpty(lockText))
                {
                    var lockLabel = CreateWrappedLabel(lockText, LockTint, 11);
                    lockLabel.pickingMode = PickingMode.Ignore;
                    lockLabel.style.marginTop = 4;
                    button.Add(lockLabel);
                }

                _optionBindings.Add((button, handler));
                _listScroll.Add(button);
            }
        }

        private void RenderPreview()
        {
            var nickname = string.IsNullOrWhiteSpace(_state?.Nickname) ? "未命名主公" : _state.Nickname;
            _nicknameLabel.text = nickname;

            var hasAvatarArt = _state?.AvatarTexture != null;
            ApplyTexture(_avatarBase, _state?.AvatarTexture);
            _avatarFallbackLabel.style.display = hasAvatarArt ? DisplayStyle.None : DisplayStyle.Flex;
            if (!hasAvatarArt)
            {
                _avatarFallbackLabel.text = !string.IsNullOrWhiteSpace(_state?.AvatarLabel)
                    ? _state.AvatarLabel
                    : nickname.Substring(0, 1);
            }

            var previewFrame = _activeCategory == TabCategory.Frames
                ? FindById(_frames, _selectedFrameId)
                : FindEquipped(_frames);
            RenderFrameOverlay(previewFrame);

            var previewTitle = _activeCategory == TabCategory.Titles
                ? FindById(_titles, _selectedTitleId)
                : FindEquipped(_titles);
            RenderTitlePreview(previewTitle);

            _titleNoticeLabel.style.display = _activeCategory == TabCategory.Titles ? DisplayStyle.Flex : DisplayStyle.None;

            var activeChoices = GetActiveChoices();
            var equipped = FindEquipped(activeChoices);
            var selected = FindById(activeChoices, GetSelectedId(_activeCategory));

            _equippedSummaryLabel.text = equipped != null
                ? $"当前已装备：{GetDisplayLabel(equipped)}"
                : "当前已装备：无";

            if (selected == null)
            {
                _selectedSummaryLabel.text = "当前选中预览：暂无可选项";
                _descriptionLabel.text = _activeCategory == TabCategory.Frames
                    ? "服务端未配置可用头像框。"
                    : "服务端未配置可用展示称号。";
                _lockReasonLabel.text = string.Empty;
                _lockReasonLabel.style.display = DisplayStyle.None;
                _applyButton.text = "暂无可应用外观";
                return;
            }

            var stateTag = selected.IsEquipped ? "（已装备）" : (selected.CanEquip ? "（可装备）" : "（仅预览，未解锁）");
            _selectedSummaryLabel.text = $"当前选中预览：{GetDisplayLabel(selected)}{stateTag}";
            _descriptionLabel.text = string.IsNullOrWhiteSpace(selected.Description) ? "暂无外观说明。" : selected.Description;

            var lockText = GetVisibleLockText(selected);
            _lockReasonLabel.text = string.IsNullOrEmpty(lockText) ? string.Empty : $"解锁条件：{lockText}";
            _lockReasonLabel.style.display = string.IsNullOrEmpty(lockText) ? DisplayStyle.None : DisplayStyle.Flex;

            if (selected.IsEquipped)
                _applyButton.text = "当前已装备";
            else if (!selected.CanEquip)
                _applyButton.text = "未解锁，暂不可装备";
            else
                _applyButton.text = _activeCategory == TabCategory.Frames ? "应用头像框" : "应用展示称号";
        }

        private const string BronzeFrameArtClass = "profile-frame--bronze";
        private const string CampaignFrameArtClass = "profile-frame--campaign";
        private const string ImperialFrameArtClass = "profile-frame--imperial";

        private static bool TryGetBuiltInFrameArt(ProfileAppearanceChoice frame, out string artClass, out string thumbnailName)
        {
            artClass = null;
            thumbnailName = null;
            if (frame == null || frame.Texture != null)
            {
                return false;
            }

            if (string.Equals(frame.Id, "bronze", System.StringComparison.Ordinal))
            {
                artClass = BronzeFrameArtClass;
                thumbnailName = "profileAppearanceBronzeThumbnail";
                return true;
            }

            if (string.Equals(frame.Id, "campaign", System.StringComparison.Ordinal))
            {
                artClass = CampaignFrameArtClass;
                thumbnailName = "profileAppearanceCampaignThumbnail";
                return true;
            }

            if (string.Equals(frame.Id, "imperial", System.StringComparison.Ordinal))
            {
                artClass = ImperialFrameArtClass;
                thumbnailName = "profileAppearanceImperialThumbnail";
                return true;
            }

            return false;
        }

        private void RenderFrameOverlay(ProfileAppearanceChoice frame)
        {
            _avatarFrameOverlay.RemoveFromClassList(BronzeFrameArtClass);
            _avatarFrameOverlay.RemoveFromClassList(CampaignFrameArtClass);
            _avatarFrameOverlay.RemoveFromClassList(ImperialFrameArtClass);

            if (TryGetBuiltInFrameArt(frame, out var frameArtClass, out _))
            {
                _avatarFrameOverlay.style.backgroundImage = StyleKeyword.Null;
                _avatarFrameOverlay.AddToClassList(frameArtClass);
                SetBorder(_avatarFrameOverlay, Color.clear, 0, 8);
                _frameFallbackTag.style.display = DisplayStyle.None;
                return;
            }

            if (frame == null)
            {
                ApplyTexture(_avatarFrameOverlay, null);
                SetBorder(_avatarFrameOverlay, Color.clear, 0, 8);
                _frameFallbackTag.style.display = DisplayStyle.None;
                return;
            }

            if (frame.Texture != null)
            {
                ApplyTexture(_avatarFrameOverlay, frame.Texture);
                SetBorder(_avatarFrameOverlay, Color.clear, 0, 8);
                _frameFallbackTag.style.display = DisplayStyle.None;
                return;
            }

            ApplyTexture(_avatarFrameOverlay, null);
            SetBorder(_avatarFrameOverlay, frame.IsEquipped ? EquippedTint : BronzeBright, 3, 8);
            _frameFallbackTag.text = GetDisplayLabel(frame);
            _frameFallbackTag.style.display = DisplayStyle.Flex;
        }

        private void RenderTitlePreview(ProfileAppearanceChoice title)
        {
            if (title == null)
            {
                ApplyTexture(_titlePreviewIcon, null);
                _titlePreviewIcon.style.display = DisplayStyle.None;
                _titlePreviewLabel.text = "未佩戴展示称号";
                _titlePreviewLabel.style.color = InkSecondary;
                return;
            }

            var hasArt = title.Texture != null;
            ApplyTexture(_titlePreviewIcon, title.Texture);
            _titlePreviewIcon.style.display = hasArt ? DisplayStyle.Flex : DisplayStyle.None;
            _titlePreviewLabel.text = GetDisplayLabel(title);
            _titlePreviewLabel.style.color = BronzeBright;
        }

        private void UpdateInteractivity()
        {
            var canInteract = IsInteractive;
            _framesTab.SetEnabled(canInteract);
            _titlesTab.SetEnabled(canInteract);

            for (var i = 0; i < _optionBindings.Count; i++)
                _optionBindings[i].Button.SetEnabled(canInteract);

            var selected = FindById(GetActiveChoices(), GetSelectedId(_activeCategory));
            _applyButton.SetEnabled(canInteract && CanSubmit(selected));
        }

        private void SelectCategory(TabCategory category)
        {
            if (!IsInteractive || _activeCategory == category)
                return;

            _activeCategory = category;
            RenderAll();
        }

        private void SelectChoice(string id)
        {
            if (!IsInteractive || string.IsNullOrEmpty(id))
                return;

            if (_activeCategory == TabCategory.Frames)
                _selectedFrameId = id;
            else
                _selectedTitleId = id;

            RenderChoiceList();
            RenderPreview();
            UpdateInteractivity();
        }

        private void OnApplyClicked()
        {
            if (!IsInteractive)
                return;

            var selected = FindById(GetActiveChoices(), GetSelectedId(_activeCategory));
            if (!CanSubmit(selected))
                return;

            if (_activeCategory == TabCategory.Frames)
                AvatarFrameRequested?.Invoke(selected.Id);
            else
                TitleRequested?.Invoke(selected.Id);
        }

        private void OnRetryClicked()
        {
            if (_isDisposed || _mode != ViewMode.Error || _isPending)
                return;

            RetryRequested?.Invoke();
        }

        private void OnShellCloseRequested()
        {
            if (!_isDisposed)
                CloseRequested?.Invoke();
        }

        private void ClearOptionButtons()
        {
            for (var i = 0; i < _optionBindings.Count; i++)
                _optionBindings[i].Button.clicked -= _optionBindings[i].Handler;

            _optionBindings.Clear();
            _listScroll.Clear();
        }

        private List<ProfileAppearanceChoice> GetActiveChoices() =>
            _activeCategory == TabCategory.Frames ? _frames : _titles;

        private string GetSelectedId(TabCategory category) =>
            category == TabCategory.Frames ? _selectedFrameId : _selectedTitleId;

        private static bool CanSubmit(ProfileAppearanceChoice choice) =>
            choice != null && !string.IsNullOrEmpty(choice.Id) && !choice.IsEquipped && choice.CanEquip;

        private static void CopyValidChoices(IReadOnlyList<ProfileAppearanceChoice> source, List<ProfileAppearanceChoice> target)
        {
            target.Clear();
            if (source == null)
                return;

            for (var i = 0; i < source.Count; i++)
            {
                var item = source[i];
                if (item != null && !string.IsNullOrEmpty(item.Id))
                    target.Add(item);
            }
        }

        private static string ResolveSelectedId(List<ProfileAppearanceChoice> items, string previousId)
        {
            if (items.Count == 0)
                return null;

            if (!string.IsNullOrEmpty(previousId) && FindById(items, previousId) != null)
                return previousId;

            var equipped = FindEquipped(items);
            return equipped != null ? equipped.Id : items[0].Id;
        }

        private static ProfileAppearanceChoice FindById(List<ProfileAppearanceChoice> items, string id)
        {
            if (string.IsNullOrEmpty(id))
                return null;

            for (var i = 0; i < items.Count; i++)
            {
                if (string.Equals(items[i].Id, id, StringComparison.Ordinal))
                    return items[i];
            }

            return null;
        }

        private static ProfileAppearanceChoice FindEquipped(List<ProfileAppearanceChoice> items)
        {
            for (var i = 0; i < items.Count; i++)
            {
                if (items[i].IsEquipped)
                    return items[i];
            }

            return null;
        }

        private static string GetDisplayLabel(ProfileAppearanceChoice choice) =>
            string.IsNullOrWhiteSpace(choice.Label) ? choice.Id : choice.Label;

        private static string GetVisibleLockText(ProfileAppearanceChoice choice)
        {
            if (!string.IsNullOrWhiteSpace(choice.LockReason))
                return choice.LockReason;

            return !choice.IsEquipped && !choice.CanEquip ? "未拥有或暂不可装备" : string.Empty;
        }

        private static string BuildChoiceBadgeText(ProfileAppearanceChoice choice, bool isSelected)
        {
            if (choice.IsEquipped && isSelected)
                return "已装备 · 预览中";
            if (choice.IsEquipped)
                return "已装备";
            if (isSelected)
                return choice.CanEquip ? "预览中" : "预览中 · 未解锁";
            return choice.CanEquip ? "可装备" : "未解锁";
        }

        private static Button CreateTabButton(string name, string text, Action onClick)
        {
            var button = new Button(onClick) { name = name, text = text };
            button.AddToClassList("player-hub-tab");
            button.style.minHeight = 32;
            button.style.paddingLeft = 14;
            button.style.paddingRight = 14;
            button.style.whiteSpace = WhiteSpace.Normal;
            return button;
        }

        private static void StyleTab(Button tab, bool active)
        {
            tab.EnableInClassList("player-hub-tab--active", active);
            tab.style.backgroundColor = active ? WoodSelected : WoodCard;
            tab.style.color = active ? BronzeBright : InkSecondary;
            tab.style.unityFontStyleAndWeight = active ? FontStyle.Bold : FontStyle.Normal;
            SetBorder(tab, active ? BronzeBright : BronzeMuted, active ? 2 : 1, 5);
        }

        private static Label CreateWrappedLabel(string text, Color color, int fontSize)
        {
            var label = new Label(text);
            label.style.whiteSpace = WhiteSpace.Normal;
            label.style.flexShrink = 1;
            label.style.minWidth = 0;
            label.style.color = color;
            label.style.fontSize = fontSize;
            return label;
        }

        private static void ApplyTexture(VisualElement target, Texture2D texture)
        {
            if (texture != null)
            {
                target.style.backgroundImage = new StyleBackground(texture);
                target.style.backgroundSize = new BackgroundSize(BackgroundSizeType.Contain);
                target.style.backgroundPositionX = new BackgroundPosition(BackgroundPositionKeyword.Center);
                target.style.backgroundPositionY = new BackgroundPosition(BackgroundPositionKeyword.Center);
                target.style.backgroundRepeat = new BackgroundRepeat(Repeat.NoRepeat, Repeat.NoRepeat);
            }
            else
            {
                target.style.backgroundImage = StyleKeyword.None;
            }
        }

        private static void SetBorder(VisualElement element, Color color, float width, float radius)
        {
            element.style.borderLeftColor = color;
            element.style.borderRightColor = color;
            element.style.borderTopColor = color;
            element.style.borderBottomColor = color;
            element.style.borderLeftWidth = width;
            element.style.borderRightWidth = width;
            element.style.borderTopWidth = width;
            element.style.borderBottomWidth = width;
            element.style.borderTopLeftRadius = radius;
            element.style.borderTopRightRadius = radius;
            element.style.borderBottomLeftRadius = radius;
            element.style.borderBottomRightRadius = radius;
        }
    }
}
