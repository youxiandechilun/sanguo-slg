using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Recruit;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Generals.Synthesis
{
    /// <summary>
    /// 碎片合成成功回执视图模型。
    /// 调用方须将服务端负向增量映射为正数 <see cref="ShardsSpent"/>，
    /// 并从库存单独读取 <see cref="ShardsRemaining"/>，界面绝不自行推算剩余量。
    /// </summary>
    public sealed class RosterSynthesisReceiptView
    {
        public int GeneralId { get; set; }
        public string Name { get; set; } = string.Empty;
        public int Star { get; set; }
        public long ShardsSpent { get; set; }
        public long? ShardsRemaining { get; set; }
    }

    public sealed class RosterSynthesisViewState
    {
        public IReadOnlyList<RecruitShardView> Shards { get; set; }
        public int SelectedGeneralId { get; set; }
        public string StatusText { get; set; }
        public RosterSynthesisReceiptView Receipt { get; set; }
    }

    /// <summary>
    /// 挂载于现有武将名录容器内的轻量青铜入口条，安全插入至 generalsRosterScroll 之前。
    /// </summary>
    public sealed class RosterSynthesisEntry : IDisposable
    {
        private const string RosterScrollName = "generalsRosterScroll";
        private const string OpenButtonName = "rosterSynthesisOpen";

        private static readonly Color BgRow = new(0.14f, 0.11f, 0.08f, 0.94f);
        private static readonly Color BorderBronze = new(0.58f, 0.43f, 0.24f, 0.92f);
        private static readonly Color BtnBronze = new(0.45f, 0.31f, 0.16f, 1f);
        private static readonly Color BtnBronzeDisabled = new(0.24f, 0.19f, 0.14f, 0.72f);
        private static readonly Color TextPrimary = new(0.95f, 0.89f, 0.76f, 1f);
        private static readonly Color TextMuted = new(0.75f, 0.67f, 0.54f, 1f);

        private readonly VisualElement _row;
        private readonly Label _hintLabel;
        private readonly Button _openButton;
        private bool _available = true;
        private bool _disposed;

        public event Action OpenRequested;

        private RosterSynthesisEntry(VisualElement row, Label hintLabel, Button openButton)
        {
            _row = row;
            _hintLabel = hintLabel;
            _openButton = openButton;
            _openButton.clicked += HandleOpenClicked;
        }

        public static RosterSynthesisEntry Attach(VisualElement roster)
        {
            if (roster == null)
            {
                return null;
            }

            var scroll = roster.Q<VisualElement>(RosterScrollName);
            var container = scroll?.parent;
            if (container == null)
            {
                return null;
            }

            int insertIndex = container.IndexOf(scroll);
            if (insertIndex < 0)
            {
                return null;
            }

            var row = new VisualElement
            {
                name = "rosterSynthesisEntryRow"
            };
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;
            row.style.justifyContent = Justify.SpaceBetween;
            row.style.flexShrink = 0;
            row.style.minHeight = 38;
            row.style.marginBottom = 8;
            row.style.paddingLeft = 10;
            row.style.paddingRight = 10;
            row.style.paddingTop = 6;
            row.style.paddingBottom = 6;
            row.style.backgroundColor = BgRow;
            ApplyBronzeBorder(row, BorderBronze, 1f, 4f);

            var hintLabel = new Label("武将碎片合成：查看碎片进度与整将合成");
            hintLabel.style.color = TextMuted;
            hintLabel.style.fontSize = 12;
            hintLabel.style.flexShrink = 1;
            hintLabel.style.whiteSpace = WhiteSpace.Normal;
            hintLabel.style.marginRight = 8;
            row.Add(hintLabel);

            var openButton = new Button { name = OpenButtonName, text = "碎片合成" };
            openButton.style.flexShrink = 0;
            openButton.style.height = 28;
            openButton.style.paddingLeft = 12;
            openButton.style.paddingRight = 12;
            openButton.style.fontSize = 12;
            openButton.style.unityFontStyleAndWeight = FontStyle.Bold;
            openButton.style.color = TextPrimary;
            openButton.style.backgroundColor = BtnBronze;
            ApplyBronzeBorder(openButton, BorderBronze, 1f, 3f);
            row.Add(openButton);

            container.Insert(insertIndex, row);
            return new RosterSynthesisEntry(row, hintLabel, openButton);
        }

        public void SetAvailable(bool available) => SetAvailable(available, null);

        public void SetAvailable(bool available, int? readyCount)
        {
            if (_disposed)
            {
                return;
            }

            _available = available;
            _openButton.SetEnabled(available);
            _openButton.style.backgroundColor = available ? BtnBronze : BtnBronzeDisabled;
            _openButton.style.color = available ? TextPrimary : TextMuted;

            if (!available)
            {
                _openButton.text = "碎片合成";
                _hintLabel.text = "碎片合成暂不可用";
                return;
            }

            if (readyCount.HasValue && readyCount.Value > 0)
            {
                _openButton.text = $"碎片合成 ({readyCount.Value})";
                _hintLabel.text = $"当前有 {readyCount.Value} 名武将碎片已齐，可立即合成";
            }
            else if (readyCount.HasValue)
            {
                _openButton.text = "碎片合成 (0)";
                _hintLabel.text = "暂无可合成武将，可点击查看各武将碎片进度";
            }
            else
            {
                _openButton.text = "碎片合成";
                _hintLabel.text = "武将碎片合成：查看碎片进度与整将合成";
            }
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _openButton.clicked -= HandleOpenClicked;
            _row.RemoveFromHierarchy();
        }

        private void HandleOpenClicked()
        {
            if (_disposed || !_available)
            {
                return;
            }

            OpenRequested?.Invoke();
        }

        private static void ApplyBronzeBorder(VisualElement element, Color color, float width, float radius)
        {
            element.style.borderTopWidth = width;
            element.style.borderBottomWidth = width;
            element.style.borderLeftWidth = width;
            element.style.borderRightWidth = width;
            element.style.borderTopColor = color;
            element.style.borderBottomColor = color;
            element.style.borderLeftColor = color;
            element.style.borderRightColor = color;
            element.style.borderTopLeftRadius = radius;
            element.style.borderTopRightRadius = radius;
            element.style.borderBottomLeftRadius = radius;
            element.style.borderBottomRightRadius = radius;
        }
    }

    /// <summary>
    /// 独立挂载于 PlayerHubShell 的武将碎片合成面板，使原有武将名录保留在后方。
    /// </summary>
    public sealed class RosterSynthesisPanel : IDisposable
    {
        private const string ShellTitle = "碎片合成";
        private const string ChoicePrefix = "rosterSynthesisChoice";
        private const string StartButtonName = "rosterSynthesisStart";
        private const string ConfirmButtonName = "rosterSynthesisConfirm";
        private const string CancelButtonName = "rosterSynthesisCancel";
        private const string ReceiptName = "rosterSynthesisReceipt";

        private static readonly Color BgCard = new(0.13f, 0.10f, 0.08f, 0.96f);
        private static readonly Color BgItem = new(0.17f, 0.13f, 0.10f, 0.95f);
        private static readonly Color BgItemSelected = new(0.28f, 0.20f, 0.12f, 1f);
        private static readonly Color BgConfirm = new(0.20f, 0.14f, 0.09f, 0.98f);
        private static readonly Color BgReceipt = new(0.12f, 0.17f, 0.13f, 0.95f);
        private static readonly Color BorderBronze = new(0.58f, 0.43f, 0.24f, 0.92f);
        private static readonly Color BorderHighlight = new(0.84f, 0.67f, 0.36f, 1f);
        private static readonly Color BorderReceipt = new(0.42f, 0.64f, 0.46f, 0.95f);
        private static readonly Color BtnBronze = new(0.47f, 0.32f, 0.16f, 1f);
        private static readonly Color BtnConfirm = new(0.56f, 0.36f, 0.15f, 1f);
        private static readonly Color BtnCancel = new(0.24f, 0.19f, 0.15f, 1f);
        private static readonly Color BtnDisabled = new(0.21f, 0.18f, 0.15f, 0.72f);
        private static readonly Color TextPrimary = new(0.95f, 0.89f, 0.76f, 1f);
        private static readonly Color TextSecondary = new(0.76f, 0.68f, 0.55f, 1f);
        private static readonly Color TextReady = new(0.56f, 0.86f, 0.58f, 1f);
        private static readonly Color TextLocked = new(0.86f, 0.48f, 0.40f, 1f);

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Label _statusLabel;
        private readonly ScrollView _choiceScroll;
        private readonly Label _emptyListLabel;

        private readonly Label _detailNameLabel;
        private readonly Label _detailCountLabel;
        private readonly Label _detailBadgeLabel;
        private readonly Label _detailReasonLabel;
        private readonly Button _startButton;

        private readonly VisualElement _confirmBox;
        private readonly Label _confirmPromptLabel;
        private readonly Button _confirmButton;
        private readonly Button _cancelButton;

        private readonly VisualElement _receiptCard;
        private readonly Label _receiptHeroLabel;
        private readonly Label _receiptSpentLabel;
        private readonly Label _receiptRemainingLabel;

        private readonly List<RecruitShardView> _shards = new();
        private readonly Dictionary<int, Button> _choiceButtons = new();
        private int _selectedGeneralId;
        private int? _confirmingGeneralId;
        private bool _disposed;

        public event Action<int> GeneralSelected;
        public event Action<int> SynthesizeRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public bool IsPending => !_disposed && _shell.IsPending;

        private RosterSynthesisPanel(PlayerHubShell shell)
        {
            _shell = shell;
            _shell.CloseRequested += HandleShellCloseRequested;
            _shell.RetryRequested += HandleShellRetryRequested;

            _root = new VisualElement { name = "rosterSynthesisRoot" };
            _root.style.flexGrow = 1;
            _root.style.minHeight = 0;
            _root.style.minWidth = 0;
            _root.style.flexDirection = FlexDirection.Column;
            _root.style.paddingTop = 4;
            _root.style.paddingBottom = 4;

            _statusLabel = CreateLabel(12, TextSecondary);
            _statusLabel.style.marginBottom = 8;
            _statusLabel.style.paddingLeft = 8;
            _statusLabel.style.paddingRight = 8;
            _statusLabel.style.paddingTop = 5;
            _statusLabel.style.paddingBottom = 5;
            _statusLabel.style.backgroundColor = BgCard;
            ApplyBorder(_statusLabel, BorderBronze, 1f, 3f);
            _statusLabel.style.display = DisplayStyle.None;
            _root.Add(_statusLabel);

            var columns = new VisualElement();
            columns.style.flexDirection = FlexDirection.Row;
            columns.style.flexGrow = 1;
            columns.style.minHeight = 0;
            columns.style.minWidth = 0;
            columns.style.overflow = Overflow.Hidden;
            _root.Add(columns);

            // 左栏：有界武将碎片列表
            var leftCard = CreateCard();
            leftCard.style.width = Length.Percent(44);
            leftCard.style.minWidth = 210;
            leftCard.style.maxWidth = 340;
            leftCard.style.flexShrink = 0;
            leftCard.style.minHeight = 0;
            leftCard.style.marginRight = 10;
            columns.Add(leftCard);

            var listHeader = CreateLabel(13, TextPrimary, FontStyle.Bold);
            listHeader.text = "武将碎片名录";
            listHeader.style.marginBottom = 6;
            leftCard.Add(listHeader);

            _emptyListLabel = CreateLabel(12, TextSecondary);
            _emptyListLabel.text = "暂无武将碎片记录";
            _emptyListLabel.style.marginTop = 8;
            _emptyListLabel.style.display = DisplayStyle.None;
            leftCard.Add(_emptyListLabel);

            _choiceScroll = new ScrollView(ScrollViewMode.Vertical);
            _choiceScroll.style.flexGrow = 1;
            _choiceScroll.style.minHeight = 0;
            leftCard.Add(_choiceScroll);

            // 右栏：有界选中详情、确认区与回执区
            var rightCard = CreateCard();
            rightCard.style.flexGrow = 1;
            rightCard.style.flexShrink = 1;
            rightCard.style.minWidth = 0;
            rightCard.style.minHeight = 0;
            columns.Add(rightCard);

            var detailScroll = new ScrollView(ScrollViewMode.Vertical);
            detailScroll.style.flexGrow = 1;
            detailScroll.style.minHeight = 0;
            rightCard.Add(detailScroll);

            var detailHeaderRow = new VisualElement();
            detailHeaderRow.style.flexDirection = FlexDirection.Row;
            detailHeaderRow.style.justifyContent = Justify.SpaceBetween;
            detailHeaderRow.style.alignItems = Align.Center;
            detailHeaderRow.style.marginBottom = 8;
            detailScroll.Add(detailHeaderRow);

            _detailNameLabel = CreateLabel(16, TextPrimary, FontStyle.Bold);
            _detailNameLabel.text = "请选择武将";
            detailHeaderRow.Add(_detailNameLabel);

            _detailBadgeLabel = CreateLabel(12, TextSecondary, FontStyle.Bold);
            detailHeaderRow.Add(_detailBadgeLabel);

            _detailCountLabel = CreateLabel(13, TextPrimary);
            _detailCountLabel.style.marginBottom = 6;
            detailScroll.Add(_detailCountLabel);

            _detailReasonLabel = CreateLabel(12, TextLocked);
            _detailReasonLabel.style.marginBottom = 10;
            _detailReasonLabel.style.display = DisplayStyle.None;
            detailScroll.Add(_detailReasonLabel);

            _startButton = CreateButton(StartButtonName, "合成", BtnBronze);
            _startButton.style.height = 34;
            _startButton.style.marginBottom = 8;
            _startButton.clicked += HandleStartClicked;
            detailScroll.Add(_startButton);

            // 显式二次确认区
            _confirmBox = new VisualElement();
            _confirmBox.style.paddingLeft = 10;
            _confirmBox.style.paddingRight = 10;
            _confirmBox.style.paddingTop = 8;
            _confirmBox.style.paddingBottom = 8;
            _confirmBox.style.marginBottom = 10;
            _confirmBox.style.backgroundColor = BgConfirm;
            ApplyBorder(_confirmBox, BorderHighlight, 1f, 4f);
            _confirmBox.style.display = DisplayStyle.None;
            detailScroll.Add(_confirmBox);

            _confirmPromptLabel = CreateLabel(12, TextPrimary);
            _confirmPromptLabel.style.marginBottom = 8;
            _confirmBox.Add(_confirmPromptLabel);

            var confirmActions = new VisualElement();
            confirmActions.style.flexDirection = FlexDirection.Row;
            _confirmBox.Add(confirmActions);

            _confirmButton = CreateButton(ConfirmButtonName, "确认合成", BtnConfirm);
            _confirmButton.style.flexGrow = 1;
            _confirmButton.style.height = 30;
            _confirmButton.style.marginRight = 8;
            _confirmButton.clicked += HandleConfirmClicked;
            confirmActions.Add(_confirmButton);

            _cancelButton = CreateButton(CancelButtonName, "取消", BtnCancel);
            _cancelButton.style.flexGrow = 1;
            _cancelButton.style.height = 30;
            _cancelButton.clicked += HandleCancelClicked;
            confirmActions.Add(_cancelButton);

            // 服务端回执展示卡（仅显示外部提供的回执数据）
            _receiptCard = new VisualElement { name = ReceiptName };
            _receiptCard.style.paddingLeft = 10;
            _receiptCard.style.paddingRight = 10;
            _receiptCard.style.paddingTop = 8;
            _receiptCard.style.paddingBottom = 8;
            _receiptCard.style.backgroundColor = BgReceipt;
            ApplyBorder(_receiptCard, BorderReceipt, 1f, 4f);
            _receiptCard.style.display = DisplayStyle.None;
            detailScroll.Add(_receiptCard);

            var receiptTitle = CreateLabel(13, TextReady, FontStyle.Bold);
            receiptTitle.text = "合成回执";
            receiptTitle.style.marginBottom = 4;
            _receiptCard.Add(receiptTitle);

            _receiptHeroLabel = CreateLabel(13, TextPrimary, FontStyle.Bold);
            _receiptHeroLabel.style.marginBottom = 3;
            _receiptCard.Add(_receiptHeroLabel);

            _receiptSpentLabel = CreateLabel(12, TextPrimary);
            _receiptSpentLabel.style.marginBottom = 2;
            _receiptCard.Add(_receiptSpentLabel);

            _receiptRemainingLabel = CreateLabel(12, TextSecondary);
            _receiptRemainingLabel.style.display = DisplayStyle.None;
            _receiptCard.Add(_receiptRemainingLabel);

            _shell.Body.Add(_root);
        }

        public static RosterSynthesisPanel TryMount(VisualElement rootHost)
        {
            if (rootHost == null)
            {
                return null;
            }

            var shell = PlayerHubShell.TryMount(rootHost, ShellTitle);
            if (shell == null || shell.Body == null)
            {
                shell?.Dispose();
                return null;
            }

            return new RosterSynthesisPanel(shell);
        }

        public void Show(RosterSynthesisViewState state)
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            _shards.Clear();

            if (state?.Shards != null)
            {
                for (int i = 0; i < state.Shards.Count; i++)
                {
                    var item = state.Shards[i];
                    if (item != null)
                    {
                        _shards.Add(item);
                    }
                }
            }

            _selectedGeneralId = ResolveSelectedGeneralId(state?.SelectedGeneralId ?? 0);
            UpdateStatusText(state?.StatusText);
            RebuildChoiceList();
            RenderReceipt(state?.Receipt);

            _shell.Show();
            RefreshSelectionVisuals();
            RefreshDetailAndActions(_shell.IsPending);
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            _shell.ShowLoading(message);
        }

        public void ShowError(string message = null)
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            _shell.SetPending(pending, message);
            bool effectivePending = pending || _shell.IsPending;
            SetChoicesEnabled(!effectivePending);
            RefreshDetailAndActions(effectivePending);
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            ResetConfirmation();

            _startButton.clicked -= HandleStartClicked;
            _confirmButton.clicked -= HandleConfirmClicked;
            _cancelButton.clicked -= HandleCancelClicked;
            _shell.CloseRequested -= HandleShellCloseRequested;
            _shell.RetryRequested -= HandleShellRetryRequested;

            _choiceScroll.Clear();
            _choiceButtons.Clear();
            _shards.Clear();
            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private void RebuildChoiceList()
        {
            _choiceScroll.Clear();
            _choiceButtons.Clear();

            bool hasItems = _shards.Count > 0;
            _emptyListLabel.style.display = hasItems ? DisplayStyle.None : DisplayStyle.Flex;

            for (int i = 0; i < _shards.Count; i++)
            {
                var shard = _shards[i];
                int generalId = shard.GeneralId;

                var btn = new Button
                {
                    name = $"{ChoicePrefix}{generalId}",
                    text = string.Empty
                };
                btn.style.flexDirection = FlexDirection.Column;
                btn.style.alignItems = Align.Stretch;
                btn.style.justifyContent = Justify.Center;
                btn.style.marginBottom = 6;
                btn.style.paddingLeft = 10;
                btn.style.paddingRight = 10;
                btn.style.paddingTop = 7;
                btn.style.paddingBottom = 7;
                btn.style.backgroundColor = BgItem;
                ApplyBorder(btn, BorderBronze, 1f, 4f);

                var topRow = new VisualElement();
                topRow.style.flexDirection = FlexDirection.Row;
                topRow.style.justifyContent = Justify.SpaceBetween;
                topRow.style.alignItems = Align.Center;
                topRow.pickingMode = PickingMode.Ignore;
                btn.Add(topRow);

                var nameLabel = CreateLabel(13, TextPrimary, FontStyle.Bold);
                nameLabel.text = FormatGeneralName(shard.GeneralId, shard.Name);
                nameLabel.pickingMode = PickingMode.Ignore;
                topRow.Add(nameLabel);

                var stateLabel = CreateLabel(11, shard.CanSynthesize ? TextReady : TextLocked, FontStyle.Bold);
                stateLabel.text = shard.CanSynthesize ? "可合成" : "未满足";
                stateLabel.pickingMode = PickingMode.Ignore;
                topRow.Add(stateLabel);

                var countLabel = CreateLabel(11, TextSecondary);
                countLabel.text = $"碎片 {shard.Quantity} / {shard.Required}";
                countLabel.style.marginTop = 3;
                countLabel.pickingMode = PickingMode.Ignore;
                btn.Add(countLabel);

                btn.clicked += () => HandleChoiceClicked(generalId);
                _choiceScroll.Add(btn);
                _choiceButtons[generalId] = btn;
            }
        }

        private void HandleChoiceClicked(int generalId)
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            var shard = FindShard(generalId);
            if (shard == null)
            {
                return;
            }

            _selectedGeneralId = generalId;
            ResetConfirmation();
            RefreshSelectionVisuals();
            RefreshDetailAndActions(false);
            GeneralSelected?.Invoke(generalId);
        }

        private void HandleStartClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            var selected = FindShard(_selectedGeneralId);
            if (selected == null || !selected.CanSynthesize)
            {
                ResetConfirmation();
                RefreshDetailAndActions(false);
                return;
            }

            _confirmingGeneralId = selected.GeneralId;
            RefreshDetailAndActions(false);
        }

        private void HandleConfirmClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            var selected = FindShard(_selectedGeneralId);
            if (selected == null || !selected.CanSynthesize || _confirmingGeneralId != selected.GeneralId)
            {
                ResetConfirmation();
                RefreshDetailAndActions(false);
                return;
            }

            int generalId = selected.GeneralId;
            ResetConfirmation();
            RefreshDetailAndActions(false);
            SynthesizeRequested?.Invoke(generalId);
        }

        private void HandleCancelClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            ResetConfirmation();
            RefreshDetailAndActions(false);
        }

        private void HandleShellCloseRequested()
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            CloseRequested?.Invoke();
        }

        private void HandleShellRetryRequested()
        {
            if (_disposed)
            {
                return;
            }

            ResetConfirmation();
            RetryRequested?.Invoke();
        }

        private void RefreshSelectionVisuals()
        {
            foreach (var pair in _choiceButtons)
            {
                bool isSelected = pair.Key == _selectedGeneralId;
                var btn = pair.Value;
                btn.style.backgroundColor = isSelected ? BgItemSelected : BgItem;
                ApplyBorder(btn, isSelected ? BorderHighlight : BorderBronze, isSelected ? 1.5f : 1f, 4f);
            }
        }

        private void RefreshDetailAndActions(bool pending)
        {
            SetChoicesEnabled(!pending);

            var selected = FindShard(_selectedGeneralId);
            if (selected == null)
            {
                _detailNameLabel.text = "暂无可选武将";
                _detailBadgeLabel.text = string.Empty;
                _detailCountLabel.text = "当前没有可查看的武将碎片。";
                _detailReasonLabel.style.display = DisplayStyle.None;
                _startButton.SetEnabled(false);
                _startButton.style.backgroundColor = BtnDisabled;
                _confirmBox.style.display = DisplayStyle.None;
                return;
            }

            string displayName = FormatGeneralName(selected.GeneralId, selected.Name);
            _detailNameLabel.text = displayName;
            _detailCountLabel.text = $"当前拥有：{selected.Quantity}    合成需求：{selected.Required}";

            if (selected.CanSynthesize)
            {
                _detailBadgeLabel.text = "可合成";
                _detailBadgeLabel.style.color = TextReady;
                _detailReasonLabel.style.display = DisplayStyle.None;
            }
            else
            {
                _detailBadgeLabel.text = "不可合成";
                _detailBadgeLabel.style.color = TextLocked;
                _detailReasonLabel.text = ResolveUnavailableReason(selected);
                _detailReasonLabel.style.display = DisplayStyle.Flex;
            }

            bool isConfirming = !pending
                                && selected.CanSynthesize
                                && _confirmingGeneralId.HasValue
                                && _confirmingGeneralId.Value == selected.GeneralId;

            bool canStart = !pending && selected.CanSynthesize && !isConfirming;
            _startButton.SetEnabled(canStart);
            _startButton.style.backgroundColor = canStart ? BtnBronze : BtnDisabled;
            _startButton.style.color = canStart ? TextPrimary : TextSecondary;

            if (isConfirming)
            {
                _confirmPromptLabel.text =
                    $"确认消耗 {selected.Required} 枚碎片合成【{displayName}】？（当前持有 {selected.Quantity} 枚）";
                _confirmBox.style.display = DisplayStyle.Flex;
                _confirmButton.SetEnabled(true);
                _cancelButton.SetEnabled(true);
            }
            else
            {
                _confirmBox.style.display = DisplayStyle.None;
                _confirmButton.SetEnabled(false);
                _cancelButton.SetEnabled(false);
            }
        }

        private void RenderReceipt(RosterSynthesisReceiptView receipt)
        {
            if (receipt == null)
            {
                _receiptCard.style.display = DisplayStyle.None;
                _receiptHeroLabel.text = string.Empty;
                _receiptSpentLabel.text = string.Empty;
                _receiptRemainingLabel.text = string.Empty;
                _receiptRemainingLabel.style.display = DisplayStyle.None;
                return;
            }

            string heroName = FormatGeneralName(receipt.GeneralId, receipt.Name);
            _receiptHeroLabel.text = $"{heroName} · {receipt.Star}星";
            _receiptSpentLabel.text = $"本次消耗碎片：{receipt.ShardsSpent}";

            if (receipt.ShardsRemaining.HasValue)
            {
                _receiptRemainingLabel.text = $"剩余碎片：{receipt.ShardsRemaining.Value}";
                _receiptRemainingLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _receiptRemainingLabel.text = string.Empty;
                _receiptRemainingLabel.style.display = DisplayStyle.None;
            }

            _receiptCard.style.display = DisplayStyle.Flex;
        }

        private void UpdateStatusText(string statusText)
        {
            if (string.IsNullOrWhiteSpace(statusText))
            {
                _statusLabel.text = string.Empty;
                _statusLabel.style.display = DisplayStyle.None;
                return;
            }

            _statusLabel.text = statusText.Trim();
            _statusLabel.style.display = DisplayStyle.Flex;
        }

        private void ResetConfirmation()
        {
            _confirmingGeneralId = null;
            _confirmBox.style.display = DisplayStyle.None;
            _confirmButton.SetEnabled(false);
            _cancelButton.SetEnabled(false);
        }

        private void SetChoicesEnabled(bool enabled)
        {
            foreach (var btn in _choiceButtons.Values)
            {
                btn.SetEnabled(enabled);
            }
        }

        private int ResolveSelectedGeneralId(int requestedId)
        {
            if (_shards.Count == 0)
            {
                return 0;
            }

            if (requestedId > 0 && FindShard(requestedId) != null)
            {
                return requestedId;
            }

            return _shards[0].GeneralId;
        }

        private RecruitShardView FindShard(int generalId)
        {
            if (generalId <= 0)
            {
                return null;
            }

            for (int i = 0; i < _shards.Count; i++)
            {
                if (_shards[i].GeneralId == generalId)
                {
                    return _shards[i];
                }
            }

            return null;
        }

        private static string FormatGeneralName(int generalId, string name) =>
            string.IsNullOrWhiteSpace(name) ? $"武将 #{generalId}" : name.Trim();

        private static string ResolveUnavailableReason(RecruitShardView shard)
        {
            if (!string.IsNullOrWhiteSpace(shard.UnavailableReason))
            {
                return shard.UnavailableReason.Trim();
            }

            return shard.Quantity < shard.Required
                ? $"碎片不足，仍需 {shard.Required - shard.Quantity} 枚。"
                : "当前暂未满足合成条件。";
        }

        private static VisualElement CreateCard()
        {
            var card = new VisualElement();
            card.style.paddingLeft = 10;
            card.style.paddingRight = 10;
            card.style.paddingTop = 10;
            card.style.paddingBottom = 10;
            card.style.backgroundColor = BgCard;
            ApplyBorder(card, BorderBronze, 1f, 5f);
            return card;
        }

        private static Label CreateLabel(int fontSize, Color color, FontStyle fontStyle = FontStyle.Normal)
        {
            var label = new Label();
            label.style.fontSize = fontSize;
            label.style.color = color;
            label.style.unityFontStyleAndWeight = fontStyle;
            label.style.whiteSpace = WhiteSpace.Normal;
            return label;
        }

        private static Button CreateButton(string name, string text, Color background)
        {
            var button = new Button { name = name, text = text };
            button.style.fontSize = 13;
            button.style.unityFontStyleAndWeight = FontStyle.Bold;
            button.style.color = TextPrimary;
            button.style.backgroundColor = background;
            ApplyBorder(button, BorderBronze, 1f, 4f);
            return button;
        }

        private static void ApplyBorder(VisualElement element, Color color, float width, float radius)
        {
            element.style.borderTopWidth = width;
            element.style.borderBottomWidth = width;
            element.style.borderLeftWidth = width;
            element.style.borderRightWidth = width;
            element.style.borderTopColor = color;
            element.style.borderBottomColor = color;
            element.style.borderLeftColor = color;
            element.style.borderRightColor = color;
            element.style.borderTopLeftRadius = radius;
            element.style.borderTopRightRadius = radius;
            element.style.borderBottomLeftRadius = radius;
            element.style.borderBottomRightRadius = radius;
        }
    }
}
