using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Mail
{
    public enum MailTabCategory
    {
        Battle,
        System,
        Personal,
        Legion
    }

    public class MailViewState
    {
        public IReadOnlyList<MailLetterView> Letters { get; set; }
        public string SelectedMailId { get; set; }
        public bool HasMore { get; set; }
    }

    public class MailLetterView
    {
        public string MailId { get; set; }
        public string Subject { get; set; }
        public string CategoryLabel { get; set; }
        public string CreatedAt { get; set; }
        public string ExpiresAt { get; set; }
        public string ClaimedAt { get; set; }
        public bool Ranked { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
    }

    /// <summary>
    /// 邮箱三层弹窗 UI：
    /// 1) 邮箱主弹窗（4 分类页签 + 角标 + 列表勾选与礼盒标识 + 全选/删除/一键领取）；
    /// 2) 邮件详情二级弹窗（叠在邮箱主弹窗正上方，发件人/主题/正文 + 6 格附件槽 + 删除/全部领取）；
    /// 3) 恭喜获得领取道具奖励弹窗（单封领取与一键领取均弹窗展示所获道具）。
    /// </summary>
    public sealed class MailPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoMailPanel";
        private const int AttachmentSlotCount = 6;
        private const string HiddenClass = "player-hub-hidden";
        private const float RowHeight = 66f;

        private readonly VisualElement _root;
        private readonly VisualElement _statusBar;
        private readonly Label _statusLabel;
        private readonly Button _retryButton;

        private readonly Dictionary<MailTabCategory, Button> _tabButtons = new Dictionary<MailTabCategory, Button>();
        private readonly Dictionary<MailTabCategory, Label> _tabBadges = new Dictionary<MailTabCategory, Label>();

        private readonly ListView _listView;
        private readonly VisualElement _emptyBox;
        private readonly Label _emptyLabel;
        private readonly VisualElement _loadMoreBar;
        private readonly Button _loadMoreButton;
        private readonly Button _selectAllRadio;
        private readonly Button _deleteSelectedBtn;
        private readonly Button _claimAllBtn;

        // 层 2：邮件详情二级弹窗
        private readonly VisualElement _detailMask;
        private readonly Label _detailWinTitle;
        private readonly Label _detailSenderLabel;
        private readonly Label _detailCategoryLabel;
        private readonly Label _detailSubjectLabel;
        private readonly Label _detailBodyLabel;
        private readonly Label _detailCreatedAtLabel;
        private readonly Label _detailExpiresAtLabel;
        private readonly Label _detailClaimedAtLabel;
        private readonly VisualElement _detailSlotsRow;
        private readonly Button _detailDeleteBtn;
        private readonly Button _detailClaimBtn;

        // 层 3：恭喜获得领取道具奖励弹窗
        private readonly VisualElement _rewardMask;
        private readonly Label _rewardSubLabel;
        private readonly VisualElement _rewardGrid;

        private readonly List<MailLetterView> _allLetters = new List<MailLetterView>();
        private readonly List<MailLetterView> _visibleLetters = new List<MailLetterView>();
        private readonly HashSet<string> _checkedIds = new HashSet<string>(StringComparer.Ordinal);
        private readonly HashSet<string> _deletedIds = new HashSet<string>(StringComparer.Ordinal);
        private readonly int[] _selectionBuffer = new int[1];

        private MailTabCategory _activeTab = MailTabCategory.System;
        private string _selectedMailId;
        private MailLetterView _selectedLetter;
        private bool _hasMore;
        private bool _isPending;
        private bool _suppressSelectionCallback;
        private bool _disposed;

        public bool IsDetailModalOpen => !_disposed && !_detailMask.ClassListContains(HiddenClass);
        public bool IsRewardModalOpen => !_disposed && !_rewardMask.ClassListContains(HiddenClass);

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<string> MailSelected;
        public event Action<string> ClaimRequested;
        public event Action<IReadOnlyList<string>> ClaimAllRequested;
        public event Action LoadMoreRequested;

        private sealed class RowView
        {
            public Button CheckBtn;
            public Label SenderLabel;
            public Label GiftBadge;
            public Label SubjectLabel;
            public Label TimeLabel;
        }

        public static MailPanel TryMount(VisualElement host)
        {
            return host == null ? null : new MailPanel(host);
        }

        private MailPanel(VisualElement host)
        {
            _root = new VisualElement { name = "mailPanelRoot", pickingMode = PickingMode.Position };
            _root.AddToClassList("mail-host-overlay");
            _root.AddToClassList(HiddenClass);

            var shared = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet("SanguoPlayerHubShared");
            if (shared != null) _root.styleSheets.Add(shared);
            var sheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (sheet != null) _root.styleSheets.Add(sheet);

            _root.RegisterCallback<ClickEvent>(evt =>
            {
                if (evt.target == _root) OnCloseClicked();
            });

            // ======================== 层 1：邮箱主弹窗 ========================
            var mailWin = new VisualElement { name = "mailMainWindow", pickingMode = PickingMode.Position };
            mailWin.AddToClassList("mail-win");

            var header = new VisualElement { pickingMode = PickingMode.Ignore };
            header.AddToClassList("mail-win-header");
            var titleTab = new VisualElement { pickingMode = PickingMode.Ignore };
            titleTab.AddToClassList("mail-win-title-tab");
            titleTab.Add(MakeLabel("邮箱", "mail-win-title"));
            var closeBtn = new Button(OnCloseClicked) { name = "mailCloseBtn", text = "X" };
            closeBtn.AddToClassList("mail-win-close");
            header.Add(titleTab);
            header.Add(closeBtn);
            mailWin.Add(header);

            var body = new VisualElement { pickingMode = PickingMode.Ignore };
            body.AddToClassList("mail-win-body");

            // 状态栏（加载 / 报错 / 重试）
            _statusBar = new VisualElement { name = "mailStatusBar", pickingMode = PickingMode.Position };
            _statusBar.AddToClassList("mail-status-bar");
            _statusBar.AddToClassList(HiddenClass);
            _statusLabel = MakeLabel(string.Empty, "mail-status-text");
            _retryButton = new Button(OnRetryClicked) { name = "mailRetryBtn", text = "重试" };
            _retryButton.AddToClassList("player-hub-button");
            _retryButton.AddToClassList(HiddenClass);
            _statusBar.Add(_statusLabel);
            _statusBar.Add(_retryButton);
            body.Add(_statusBar);

            // 页签栏
            var tabBar = new VisualElement { pickingMode = PickingMode.Ignore };
            tabBar.AddToClassList("mail-tabbar");
            var tabsRow = new VisualElement { pickingMode = PickingMode.Ignore };
            tabsRow.AddToClassList("mail-tabs");
            AddTab(tabsRow, MailTabCategory.Battle, "战报邮件");
            AddTab(tabsRow, MailTabCategory.System, "系统邮件");
            AddTab(tabsRow, MailTabCategory.Personal, "个人邮件");
            AddTab(tabsRow, MailTabCategory.Legion, "军团邮件");
            tabBar.Add(tabsRow);
            body.Add(tabBar);

            // 邮件表格列表区
            var tablePanel = new VisualElement { pickingMode = PickingMode.Position };
            tablePanel.AddToClassList("mail-table-panel");

            var tableHead = new VisualElement { pickingMode = PickingMode.Ignore };
            tableHead.AddToClassList("mail-table-head");
            tableHead.Add(MakeLabel("发件人", "mail-head-sender"));
            tableHead.Add(MakeLabel("邮件主题", "mail-head-subject"));
            tableHead.Add(MakeLabel("收件时间", "mail-head-time"));
            tablePanel.Add(tableHead);

            _listView = new ListView(_visibleLetters, RowHeight, MakeMailRow, BindMailRow)
            {
                name = "mailListView",
                selectionType = SelectionType.Single,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                unbindItem = UnbindMailRow
            };
            _listView.AddToClassList("mail-list");
            _listView.selectionChanged += OnListSelectionChanged;
            var sv = _listView.Q<ScrollView>();
            if (sv != null)
            {
                sv.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                sv.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            tablePanel.Add(_listView);

            _emptyBox = new VisualElement { pickingMode = PickingMode.Ignore };
            _emptyBox.AddToClassList("mail-empty-box");
            _emptyBox.AddToClassList(HiddenClass);
            _emptyLabel = MakeLabel("当前暂无邮件", "mail-empty-text");
            _emptyBox.Add(_emptyLabel);
            tablePanel.Add(_emptyBox);

            _loadMoreBar = new VisualElement { pickingMode = PickingMode.Ignore };
            _loadMoreBar.AddToClassList("mail-load-more-bar");
            _loadMoreBar.AddToClassList(HiddenClass);
            _loadMoreButton = new Button(OnLoadMoreClicked) { name = "mailLoadMoreBtn", text = "加载更多" };
            _loadMoreButton.AddToClassList("player-hub-button");
            _loadMoreBar.Add(_loadMoreButton);
            tablePanel.Add(_loadMoreBar);

            body.Add(tablePanel);

            // 邮箱底部栏：全选 / 删除 / 一键领取
            var footer = new VisualElement { pickingMode = PickingMode.Ignore };
            footer.AddToClassList("mail-footer");
            var footerLeft = new VisualElement { pickingMode = PickingMode.Ignore };
            footerLeft.AddToClassList("mail-footer-left");

            var checkAllWrap = new VisualElement { pickingMode = PickingMode.Position };
            checkAllWrap.AddToClassList("mail-checkall-wrap");
            _selectAllRadio = new Button(OnToggleSelectAll) { name = "mailSelectAllBtn", text = string.Empty };
            _selectAllRadio.AddToClassList("mail-radio-btn");
            var checkAllLabel = MakeLabel("全选", "mail-checkall-text");
            checkAllWrap.RegisterCallback<ClickEvent>(evt =>
            {
                if (evt.target != _selectAllRadio) OnToggleSelectAll();
            });
            checkAllWrap.Add(_selectAllRadio);
            checkAllWrap.Add(checkAllLabel);

            _deleteSelectedBtn = new Button(OnDeleteSelectedClicked) { name = "mailDeleteSelectedBtn", text = "删除" };
            _deleteSelectedBtn.AddToClassList("mail-btn-gold");
            footerLeft.Add(checkAllWrap);
            footerLeft.Add(_deleteSelectedBtn);

            _claimAllBtn = new Button(OnClaimAllClicked) { name = "mailClaimAllBtn", text = "一键领取" };
            _claimAllBtn.AddToClassList("mail-btn-crimson");

            footer.Add(footerLeft);
            footer.Add(_claimAllBtn);
            body.Add(footer);

            mailWin.Add(body);
            _root.Add(mailWin);

            // ======================== 层 2：邮件详情二级弹窗 ========================
            _detailMask = BuildDetailModal(
                out _detailWinTitle,
                out _detailSenderLabel,
                out _detailCategoryLabel,
                out _detailSubjectLabel,
                out _detailBodyLabel,
                out _detailCreatedAtLabel,
                out _detailExpiresAtLabel,
                out _detailClaimedAtLabel,
                out _detailSlotsRow,
                out _detailDeleteBtn,
                out _detailClaimBtn);
            _root.Add(_detailMask);

            // ======================== 层 3：恭喜获得奖励弹窗 ========================
            _rewardMask = BuildRewardModal(out _rewardSubLabel, out _rewardGrid);
            _root.Add(_rewardMask);

            host.Add(_root);
            UpdateTabVisuals();
        }

        // =====================================================================
        // 公开生命周期接口（100% 兼容现有调用方与单元测试）
        // =====================================================================

        public void Show(MailViewState state)
        {
            if (_disposed) return;
            if (state == null)
            {
                ShowError("未能读取书信");
                return;
            }

            HideStatusBar();
            _root.RemoveFromClassList(HiddenClass);

            _allLetters.Clear();
            if (state.Letters != null)
            {
                for (int i = 0; i < state.Letters.Count; i++)
                {
                    var l = state.Letters[i];
                    if (l != null && !_deletedIds.Contains(l.MailId ?? string.Empty))
                        _allLetters.Add(l);
                }
            }

            _hasMore = state.HasMore;
            _selectedMailId = state.SelectedMailId;

            if (!string.IsNullOrEmpty(_selectedMailId))
            {
                var target = FindLetterById(_allLetters, _selectedMailId);
                if (target != null)
                {
                    _activeTab = ResolveTab(target);
                }
            }
            else if (CountInTab(_activeTab) == 0 && _allLetters.Count > 0)
            {
                _activeTab = ResolveTab(_allLetters[0]);
            }

            RebuildVisibleList();
            UpdateTabVisuals();
            UpdateTabBadges();

            _selectedLetter = !string.IsNullOrEmpty(_selectedMailId)
                ? FindLetterById(_allLetters, _selectedMailId)
                : (_visibleLetters.Count > 0 ? _visibleLetters[0] : null);

            BindDetailFields(_selectedLetter);
        }

        public void ShowClaimedRewards(IReadOnlyList<PlayerHubReward> rewards, string subtitle = null)
        {
            if (_disposed || rewards == null || rewards.Count == 0) return;

            // 合并同类道具数量
            var merged = new List<PlayerHubReward>();
            var indexMap = new Dictionary<string, int>(StringComparer.Ordinal);
            for (int i = 0; i < rewards.Count; i++)
            {
                var r = rewards[i];
                if (r.Quantity <= 0) continue;
                string key = string.IsNullOrEmpty(r.Name) ? "道具" : r.Name;
                if (indexMap.TryGetValue(key, out int idx))
                {
                    merged[idx] = new PlayerHubReward(key, merged[idx].Quantity + r.Quantity);
                }
                else
                {
                    indexMap[key] = merged.Count;
                    merged.Add(new PlayerHubReward(key, r.Quantity));
                }
            }

            if (merged.Count == 0) return;

            _rewardSubLabel.text = string.IsNullOrEmpty(subtitle) ? "已成功领取邮件附件道具" : subtitle;
            _rewardGrid.Clear();
            for (int i = 0; i < merged.Count; i++)
            {
                var r = merged[i];
                var card = new VisualElement { pickingMode = PickingMode.Ignore };
                card.AddToClassList("mail-reward-card");

                var box = CreateItemSlotInner(r.Name, r.Quantity, claimed: false);
                box.AddToClassList("mail-reward-card-box");
                card.Add(box);
                card.Add(MakeLabel(r.Name, "mail-reward-card-name"));
                _rewardGrid.Add(card);
            }

            _root.RemoveFromClassList(HiddenClass);
            _rewardMask.RemoveFromClassList(HiddenClass);
        }

        public void OpenDetailForMail(string mailId)
        {
            if (_disposed || string.IsNullOrEmpty(mailId)) return;
            var letter = FindLetterById(_allLetters, mailId);
            if (letter == null) return;
            _selectedMailId = mailId;
            _selectedLetter = letter;
            BindDetailFields(letter);
            _detailMask.RemoveFromClassList(HiddenClass);
        }

        public void CloseDetailModal()
        {
            if (_disposed) return;
            _detailMask.AddToClassList(HiddenClass);
        }

        public void CloseRewardModal()
        {
            if (_disposed) return;
            _rewardMask.AddToClassList(HiddenClass);
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed) return;
            _root.RemoveFromClassList(HiddenClass);
            _statusLabel.text = string.IsNullOrWhiteSpace(message) ? "正在读取书信…" : message;
            SetClass(_statusBar, "mail-status-bar--error", false);
            SetClass(_statusBar, HiddenClass, false);
            SetClass(_retryButton, HiddenClass, true);
        }

        public void ShowError(string message = null)
        {
            if (_disposed) return;
            _root.RemoveFromClassList(HiddenClass);
            _statusLabel.text = string.IsNullOrWhiteSpace(message) ? "未能读取书信，请重试。" : message;
            SetClass(_statusBar, "mail-status-bar--error", true);
            SetClass(_statusBar, HiddenClass, false);
            SetClass(_retryButton, HiddenClass, _isPending);
            _retryButton.SetEnabled(!_isPending);
        }

        public void SetPending(bool pending, string status = null)
        {
            if (_disposed) return;
            _isPending = pending;
            _listView.SetEnabled(!pending);
            _claimAllBtn.SetEnabled(!pending && HasClaimableInVisible());
            _detailClaimBtn.SetEnabled(!pending && CanClaimLetter(_selectedLetter));
            _loadMoreButton.SetEnabled(!pending);
            if (pending && !string.IsNullOrWhiteSpace(status))
            {
                _statusLabel.text = status;
                SetClass(_statusBar, "mail-status-bar--error", false);
                SetClass(_statusBar, HiddenClass, false);
                SetClass(_retryButton, HiddenClass, true);
            }
            else if (!pending && !_statusBar.ClassListContains("mail-status-bar--error"))
            {
                HideStatusBar();
            }
        }

        public void Hide()
        {
            if (_disposed) return;
            CloseRewardModal();
            CloseDetailModal();
            _root.AddToClassList(HiddenClass);
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _listView.selectionChanged -= OnListSelectionChanged;
            _allLetters.Clear();
            _visibleLetters.Clear();
            _checkedIds.Clear();
            _deletedIds.Clear();
            CloseRequested = null;
            RetryRequested = null;
            MailSelected = null;
            ClaimRequested = null;
            ClaimAllRequested = null;
            LoadMoreRequested = null;
            _root.RemoveFromHierarchy();
        }

        // =====================================================================
        // 内部 UI 构建
        // =====================================================================

        private void AddTab(VisualElement parent, MailTabCategory tab, string title)
        {
            var btn = new Button(() => SelectTab(tab)) { name = "mailTab_" + tab, text = title };
            btn.AddToClassList("mail-tab");
            var badge = MakeLabel("0", "mail-tab-badge");
            badge.AddToClassList(HiddenClass);
            btn.Add(badge);
            parent.Add(btn);
            _tabButtons[tab] = btn;
            _tabBadges[tab] = badge;
        }

        private VisualElement BuildDetailModal(
            out Label winTitle,
            out Label senderLabel,
            out Label categoryLabel,
            out Label subjectLabel,
            out Label bodyLabel,
            out Label createdAtLabel,
            out Label expiresAtLabel,
            out Label claimedAtLabel,
            out VisualElement slotsRow,
            out Button deleteBtn,
            out Button claimBtn)
        {
            var mask = new VisualElement { name = "mailDetailModal", pickingMode = PickingMode.Position };
            mask.AddToClassList("mail-detail-mask");
            mask.AddToClassList(HiddenClass);
            mask.RegisterCallback<ClickEvent>(evt => { if (evt.target == mask) CloseDetailModal(); });

            var win = new VisualElement { pickingMode = PickingMode.Position };
            win.AddToClassList("mail-win");
            win.AddToClassList("mail-win--detail");

            var header = new VisualElement { pickingMode = PickingMode.Ignore };
            header.AddToClassList("mail-win-header");
            var titleTab = new VisualElement { pickingMode = PickingMode.Ignore };
            titleTab.AddToClassList("mail-win-title-tab");
            winTitle = MakeLabel("系统邮件", "mail-win-title");
            titleTab.Add(winTitle);
            var closeBtn = new Button(CloseDetailModal) { name = "mailDetailCloseBtn", text = "X" };
            closeBtn.AddToClassList("mail-win-close");
            header.Add(titleTab);
            header.Add(closeBtn);
            win.Add(header);

            var body = new VisualElement { pickingMode = PickingMode.Ignore };
            body.AddToClassList("mail-win-body");

            var detailBox = new VisualElement { pickingMode = PickingMode.Ignore };
            detailBox.AddToClassList("mail-detail-box");

            // 发件人行 + 兼容单测命名 mailCategoryLabel
            var senderRow = new VisualElement { pickingMode = PickingMode.Ignore };
            senderRow.AddToClassList("mail-meta-row");
            senderRow.Add(MakeLabel("发件人", "mail-meta-label"));
            var senderBox = new VisualElement { pickingMode = PickingMode.Ignore };
            senderBox.AddToClassList("mail-meta-value-box");
            senderLabel = MakeLabel("军驿官署", "mail-meta-value");
            categoryLabel = MakeLabel(string.Empty, "mail-category-pill");
            categoryLabel.name = "mailCategoryLabel";
            categoryLabel.style.display = DisplayStyle.None;
            senderBox.Add(senderLabel);
            senderBox.Add(categoryLabel);
            senderRow.Add(senderBox);
            detailBox.Add(senderRow);

            // 邮件主题行
            var subjectRow = new VisualElement { pickingMode = PickingMode.Ignore };
            subjectRow.AddToClassList("mail-meta-row");
            subjectRow.Add(MakeLabel("邮件主题", "mail-meta-label"));
            var subjectBox = new VisualElement { pickingMode = PickingMode.Ignore };
            subjectBox.AddToClassList("mail-meta-value-box");
            subjectLabel = MakeLabel(string.Empty, "mail-meta-value");
            subjectBox.Add(subjectLabel);
            subjectRow.Add(subjectBox);
            detailBox.Add(subjectRow);

            // 正文大凹槽 + 兼容单测命名 mailExpiresAt
            var contentBox = new VisualElement { pickingMode = PickingMode.Ignore };
            contentBox.AddToClassList("mail-content-box");
            bodyLabel = MakeLabel(string.Empty, "mail-content-text");
            createdAtLabel = MakeLabel(string.Empty, "mail-content-meta");
            expiresAtLabel = MakeLabel(string.Empty, "mail-content-meta");
            expiresAtLabel.name = "mailExpiresAt";
            expiresAtLabel.style.display = DisplayStyle.None;
            claimedAtLabel = MakeLabel(string.Empty, "mail-content-meta");
            contentBox.Add(bodyLabel);
            contentBox.Add(createdAtLabel);
            contentBox.Add(expiresAtLabel);
            contentBox.Add(claimedAtLabel);
            detailBox.Add(contentBox);

            // 6 格附件道具槽
            var attachRow = new VisualElement { pickingMode = PickingMode.Ignore };
            attachRow.AddToClassList("mail-attach-row");
            attachRow.Add(MakeLabel("附件", "mail-attach-label"));
            slotsRow = new VisualElement { name = "mailAttachmentSlots", pickingMode = PickingMode.Ignore };
            slotsRow.AddToClassList("mail-slots-row");
            attachRow.Add(slotsRow);
            detailBox.Add(attachRow);

            body.Add(detailBox);

            var footer = new VisualElement { pickingMode = PickingMode.Ignore };
            footer.AddToClassList("mail-detail-footer");
            deleteBtn = new Button(OnDetailDeleteClicked) { name = "mailDetailDeleteBtn", text = "删除邮件" };
            deleteBtn.AddToClassList("mail-btn-gold");
            deleteBtn.AddToClassList("mail-detail-btn-gap");
            claimBtn = new Button(OnDetailClaimClicked) { name = "mailDetailClaimBtn", text = "全部领取" };
            claimBtn.AddToClassList("mail-btn-gold");
            claimBtn.AddToClassList("mail-detail-btn-gap");
            footer.Add(deleteBtn);
            footer.Add(claimBtn);
            body.Add(footer);

            win.Add(body);
            mask.Add(win);
            return mask;
        }

        private VisualElement BuildRewardModal(out Label subLabel, out VisualElement grid)
        {
            var mask = new VisualElement { name = "mailRewardModal", pickingMode = PickingMode.Position };
            mask.AddToClassList("mail-reward-mask");
            mask.AddToClassList(HiddenClass);
            mask.RegisterCallback<ClickEvent>(evt => { if (evt.target == mask) CloseRewardModal(); });

            var win = new VisualElement { pickingMode = PickingMode.Position };
            win.AddToClassList("mail-reward-win");

            var head = new VisualElement { pickingMode = PickingMode.Ignore };
            head.AddToClassList("mail-reward-header");
            var lineL = new VisualElement { pickingMode = PickingMode.Ignore };
            lineL.AddToClassList("mail-reward-line");
            var title = MakeLabel("恭喜获得", "mail-reward-title");
            title.AddToClassList("mail-xingkai");
            var lineR = new VisualElement { pickingMode = PickingMode.Ignore };
            lineR.AddToClassList("mail-reward-line");
            head.Add(lineL);
            head.Add(title);
            head.Add(lineR);
            win.Add(head);

            subLabel = MakeLabel("已成功领取邮件附件道具", "mail-reward-sub");
            win.Add(subLabel);

            grid = new VisualElement { name = "mailRewardGrid", pickingMode = PickingMode.Ignore };
            grid.AddToClassList("mail-reward-grid");
            win.Add(grid);

            var okBtn = new Button(CloseRewardModal) { name = "mailRewardOkBtn", text = "确定" };
            okBtn.AddToClassList("mail-btn-crimson");
            win.Add(okBtn);

            mask.Add(win);
            return mask;
        }

        // =====================================================================
        // 列表与详情数据绑定
        // =====================================================================

        private VisualElement MakeMailRow()
        {
            var row = new VisualElement { pickingMode = PickingMode.Position };
            row.AddToClassList("mail-row");

            var senderCol = new VisualElement { pickingMode = PickingMode.Ignore };
            senderCol.AddToClassList("mail-row-sender-col");

            var checkBtn = new Button { text = string.Empty };
            checkBtn.AddToClassList("mail-radio-btn");
            checkBtn.RegisterCallback<ClickEvent>(evt =>
            {
                evt.StopPropagation();
                if (row.userData is MailLetterView letter && CanDeleteLetter(letter))
                {
                    if (_checkedIds.Contains(letter.MailId)) _checkedIds.Remove(letter.MailId);
                    else _checkedIds.Add(letter.MailId);
                    RebuildVisibleList();
                }
            });

            var envelope = new VisualElement { pickingMode = PickingMode.Ignore };
            envelope.AddToClassList("mail-envelope-ico");
            var senderLabel = MakeLabel(string.Empty, "mail-sender-text");
            var giftBadge = MakeLabel("礼", "mail-gift-badge");

            senderCol.Add(checkBtn);
            senderCol.Add(envelope);
            senderCol.Add(senderLabel);
            senderCol.Add(giftBadge);

            var subjectLabel = MakeLabel(string.Empty, "mail-subject-text");
            var timeLabel = MakeLabel(string.Empty, "mail-time-text");

            row.Add(senderCol);
            row.Add(subjectLabel);
            row.Add(timeLabel);

            row.RegisterCallback<ClickEvent>(_ =>
            {
                if (row.userData is MailLetterView letter)
                {
                    OnRowClicked(letter);
                }
            });

            row.RegisterCallback<PointerDownEvent>(_ => { });
            senderCol.userData = new RowView
            {
                CheckBtn = checkBtn,
                SenderLabel = senderLabel,
                GiftBadge = giftBadge,
                SubjectLabel = subjectLabel,
                TimeLabel = timeLabel
            };
            return row;
        }

        private void BindMailRow(VisualElement el, int index)
        {
            if (index < 0 || index >= _visibleLetters.Count) return;
            var letter = _visibleLetters[index];
            el.userData = letter;

            var rv = el.ElementAt(0).userData as RowView;
            if (rv == null) return;

            bool deletable = CanDeleteLetter(letter);
            bool checkedState = deletable && _checkedIds.Contains(letter.MailId ?? string.Empty);
            rv.CheckBtn.style.visibility = deletable ? Visibility.Visible : Visibility.Hidden;
            SetClass(rv.CheckBtn, "mail-radio-btn--checked", checkedState);

            rv.SenderLabel.text = ResolveSender(letter);
            bool hasGift = HasUnclaimedRewards(letter);
            SetClass(rv.GiftBadge, HiddenClass, !hasGift);
            rv.SubjectLabel.text = string.IsNullOrEmpty(letter.Subject) ? "无题书信" : letter.Subject;
            rv.TimeLabel.text = letter.CreatedAt ?? string.Empty;
        }

        private static void UnbindMailRow(VisualElement el, int index) => el.userData = null;

        private void RebuildVisibleList()
        {
            _visibleLetters.Clear();
            for (int i = 0; i < _allLetters.Count; i++)
            {
                var l = _allLetters[i];
                if (ResolveTab(l) == _activeTab)
                    _visibleLetters.Add(l);
            }

            bool empty = _visibleLetters.Count == 0;
            SetClass(_listView, HiddenClass, empty);
            SetClass(_emptyBox, HiddenClass, !empty);
            _emptyLabel.text = "当前暂无" + TabTitle(_activeTab);
            SetClass(_loadMoreBar, HiddenClass, !_hasMore);

            _suppressSelectionCallback = true;
            _listView.Rebuild();
            int selIdx = FindIndexById(_visibleLetters, _selectedMailId);
            if (selIdx >= 0)
            {
                _selectionBuffer[0] = selIdx;
                _listView.SetSelectionWithoutNotify(_selectionBuffer);
            }
            else
            {
                _listView.ClearSelection();
            }
            _suppressSelectionCallback = false;

            // 更新全选圆圈和一键领取按钮状态
            int deletableCount = 0;
            int checkedCount = 0;
            for (int i = 0; i < _visibleLetters.Count; i++)
            {
                var l = _visibleLetters[i];
                if (!CanDeleteLetter(l)) continue;
                deletableCount++;
                if (_checkedIds.Contains(l.MailId ?? string.Empty)) checkedCount++;
            }
            SetClass(_selectAllRadio, "mail-radio-btn--checked", deletableCount > 0 && checkedCount == deletableCount);
            _claimAllBtn.SetEnabled(!_isPending && HasClaimableInVisible());
        }

        private void BindDetailFields(MailLetterView letter)
        {
            if (letter == null)
            {
                _detailWinTitle.text = TabTitle(_activeTab);
                _detailSenderLabel.text = string.Empty;
                _detailCategoryLabel.text = string.Empty;
                _detailCategoryLabel.style.display = DisplayStyle.None;
                _detailSubjectLabel.text = string.Empty;
                _detailBodyLabel.text = string.Empty;
                _detailCreatedAtLabel.text = string.Empty;
                _detailExpiresAtLabel.text = string.Empty;
                _detailExpiresAtLabel.style.display = DisplayStyle.None;
                _detailClaimedAtLabel.text = string.Empty;
                RenderAttachmentSlots(null, claimed: false);
                _detailClaimBtn.SetEnabled(false);
                _detailDeleteBtn.SetEnabled(false);
                return;
            }

            _detailWinTitle.text = TabTitle(ResolveTab(letter));
            _detailSenderLabel.text = ResolveSender(letter);
            _detailSubjectLabel.text = string.IsNullOrEmpty(letter.Subject) ? "无题书信" : letter.Subject;

            bool hasCategory = !string.IsNullOrEmpty(letter.CategoryLabel);
            _detailCategoryLabel.text = hasCategory ? letter.CategoryLabel : string.Empty;
            _detailCategoryLabel.style.display = hasCategory ? DisplayStyle.Flex : DisplayStyle.None;

            string subject = string.IsNullOrEmpty(letter.Subject) ? "书信内容" : letter.Subject;
            _detailBodyLabel.text = letter.Ranked
                ? "主公战绩斐然，特奉上「" + subject + "」结算赏赐，请查收下方附件。"
                : "主公亲启：关于「" + subject + "」的通知与附礼已送达，请及时查收。";

            _detailCreatedAtLabel.text = string.IsNullOrEmpty(letter.CreatedAt) ? string.Empty : "收件时间：" + letter.CreatedAt;

            bool hasExpiry = !string.IsNullOrEmpty(letter.ExpiresAt);
            _detailExpiresAtLabel.text = hasExpiry ? "有效期至：" + letter.ExpiresAt : string.Empty;
            _detailExpiresAtLabel.style.display = hasExpiry ? DisplayStyle.Flex : DisplayStyle.None;

            bool isClaimed = !string.IsNullOrEmpty(letter.ClaimedAt);
            _detailClaimedAtLabel.text = isClaimed ? "领取时间：" + letter.ClaimedAt : string.Empty;

            RenderAttachmentSlots(letter.Rewards, isClaimed);

            bool hasRewards = letter.Rewards != null && letter.Rewards.Count > 0;
            bool canClaim = !isClaimed;
            _detailClaimBtn.text = !hasRewards ? (isClaimed ? "已确认" : "确认阅读") : (isClaimed ? "已领取" : "全部领取");
            _detailClaimBtn.SetEnabled(!_isPending && canClaim);
            _detailDeleteBtn.SetEnabled(!_isPending && CanDeleteLetter(letter));
        }

        private void RenderAttachmentSlots(IReadOnlyList<PlayerHubReward> rewards, bool claimed)
        {
            _detailSlotsRow.Clear();
            for (int i = 0; i < AttachmentSlotCount; i++)
            {
                var slot = new VisualElement { pickingMode = PickingMode.Ignore };
                slot.AddToClassList("mail-slot");

                if (rewards != null && i < rewards.Count)
                {
                    var r = rewards[i];
                    slot.Add(CreateItemSlotInner(r.Name, r.Quantity, claimed));
                }
                else
                {
                    var empty = new VisualElement { pickingMode = PickingMode.Ignore };
                    empty.AddToClassList("mail-slot-empty-inner");
                    slot.Add(empty);
                }
                _detailSlotsRow.Add(slot);
            }
        }

        private static VisualElement CreateItemSlotInner(string itemName, long qty, bool claimed)
        {
            string displayName = string.IsNullOrEmpty(itemName) ? "未知物品" : itemName;
            var inner = new VisualElement { pickingMode = PickingMode.Ignore };
            inner.AddToClassList("mail-slot-inner");
            string qualityCls = ResolveRewardQualityClass(displayName);
            if (!string.IsNullOrEmpty(qualityCls)) inner.AddToClassList(qualityCls);
            if (claimed) inner.AddToClassList("mail-slot-inner--claimed");

            var icon = new VisualElement { pickingMode = PickingMode.Ignore };
            icon.AddToClassList("mail-slot-icon");
            icon.AddToClassList(ResolveRewardIconClass(displayName));
            inner.Add(icon);

            inner.Add(MakeLabel(displayName, "mail-slot-name"));
            inner.Add(MakeLabel(FormatQuantity(qty), "mail-slot-qty"));

            if (claimed)
            {
                inner.Add(MakeLabel("已领取", "mail-slot-claimed-stamp"));
            }

            return inner;
        }

        // =====================================================================
        // 交互回调
        // =====================================================================

        private void SelectTab(MailTabCategory tab)
        {
            if (_disposed || _activeTab == tab) return;
            _activeTab = tab;
            _checkedIds.Clear();
            UpdateTabVisuals();
            RebuildVisibleList();
        }

        private void OnListSelectionChanged(IEnumerable<object> items)
        {
            if (_disposed || _suppressSelectionCallback) return;
            foreach (var item in items)
            {
                if (item is MailLetterView letter)
                {
                    OnRowClicked(letter);
                    return;
                }
            }
        }

        private void OnRowClicked(MailLetterView letter)
        {
            if (_disposed || letter == null) return;
            _selectedMailId = letter.MailId;
            _selectedLetter = letter;
            BindDetailFields(letter);
            _detailMask.RemoveFromClassList(HiddenClass);
            if (!string.IsNullOrEmpty(letter.MailId))
            {
                MailSelected?.Invoke(letter.MailId);
            }
        }

        private void OnDetailClaimClicked()
        {
            if (_disposed || _isPending || _selectedLetter == null || !CanClaimLetter(_selectedLetter)) return;
            if (!string.IsNullOrEmpty(_selectedLetter.MailId))
            {
                ClaimRequested?.Invoke(_selectedLetter.MailId);
            }
        }

        private void OnDetailDeleteClicked()
        {
            if (_disposed || _isPending || _selectedLetter == null || !CanDeleteLetter(_selectedLetter)) return;
            _deletedIds.Add(_selectedLetter.MailId ?? string.Empty);
            _allLetters.Remove(_selectedLetter);
            _checkedIds.Remove(_selectedLetter.MailId ?? string.Empty);
            CloseDetailModal();
            RebuildVisibleList();
            UpdateTabBadges();
        }

        private void OnToggleSelectAll()
        {
            if (_disposed || _isPending) return;
            bool allChecked = true;
            for (int i = 0; i < _visibleLetters.Count; i++)
            {
                var l = _visibleLetters[i];
                if (CanDeleteLetter(l) && !_checkedIds.Contains(l.MailId ?? string.Empty))
                {
                    allChecked = false;
                    break;
                }
            }

            for (int i = 0; i < _visibleLetters.Count; i++)
            {
                var l = _visibleLetters[i];
                if (!CanDeleteLetter(l)) continue;
                string id = l.MailId ?? string.Empty;
                if (allChecked) _checkedIds.Remove(id);
                else _checkedIds.Add(id);
            }
            RebuildVisibleList();
        }

        private void OnDeleteSelectedClicked()
        {
            if (_disposed || _isPending) return;
            bool removedAny = false;
            for (int i = _allLetters.Count - 1; i >= 0; i--)
            {
                var l = _allLetters[i];
                string id = l.MailId ?? string.Empty;
                if (ResolveTab(l) == _activeTab && _checkedIds.Contains(id) && CanDeleteLetter(l))
                {
                    _deletedIds.Add(id);
                    _allLetters.RemoveAt(i);
                    _checkedIds.Remove(id);
                    removedAny = true;
                }
            }

            if (removedAny)
            {
                RebuildVisibleList();
                UpdateTabBadges();
            }
        }

        private void OnClaimAllClicked()
        {
            if (_disposed || _isPending) return;
            var ids = new List<string>();
            for (int i = 0; i < _visibleLetters.Count; i++)
            {
                var l = _visibleLetters[i];
                if (HasUnclaimedRewards(l) && !string.IsNullOrEmpty(l.MailId))
                    ids.Add(l.MailId);
            }
            if (ids.Count == 0) return;

            if (ClaimAllRequested != null)
            {
                ClaimAllRequested.Invoke(ids);
            }
            else
            {
                ClaimRequested?.Invoke(ids[0]);
            }
        }

        private void OnCloseClicked()
        {
            if (!_disposed) CloseRequested?.Invoke();
        }

        private void OnRetryClicked()
        {
            if (!_disposed && !_isPending) RetryRequested?.Invoke();
        }

        private void OnLoadMoreClicked()
        {
            if (!_disposed && !_isPending) LoadMoreRequested?.Invoke();
        }

        // =====================================================================
        // 工具函数
        // =====================================================================

        private void UpdateTabVisuals()
        {
            foreach (var kv in _tabButtons)
                SetClass(kv.Value, "mail-tab--active", kv.Key == _activeTab);
        }

        private void UpdateTabBadges()
        {
            foreach (var kv in _tabBadges)
            {
                int count = 0;
                for (int i = 0; i < _allLetters.Count; i++)
                {
                    var l = _allLetters[i];
                    if (ResolveTab(l) == kv.Key && CanClaimLetter(l)) count++;
                }
                kv.Value.text = count.ToString(CultureInfo.InvariantCulture);
                SetClass(kv.Value, HiddenClass, count <= 0);
            }
        }

        private int CountInTab(MailTabCategory tab)
        {
            int c = 0;
            for (int i = 0; i < _allLetters.Count; i++)
                if (ResolveTab(_allLetters[i]) == tab) c++;
            return c;
        }

        private bool HasClaimableInVisible()
        {
            for (int i = 0; i < _visibleLetters.Count; i++)
                if (HasUnclaimedRewards(_visibleLetters[i])) return true;
            return false;
        }

        private void HideStatusBar()
        {
            SetClass(_statusBar, HiddenClass, true);
            SetClass(_statusBar, "mail-status-bar--error", false);
            SetClass(_retryButton, HiddenClass, true);
        }

        private static MailTabCategory ResolveTab(MailLetterView letter)
        {
            if (letter == null) return MailTabCategory.System;
            string cat = letter.CategoryLabel ?? string.Empty;
            string subj = letter.Subject ?? string.Empty;
            if (cat.Contains("战报") || subj.Contains("战报")) return MailTabCategory.Battle;
            if (cat.Contains("社交") || cat.Contains("个人") || cat.Contains("好友")) return MailTabCategory.Personal;
            if (cat.Contains("军团") || subj.Contains("军团")) return MailTabCategory.Legion;
            return MailTabCategory.System;
        }

        private static string ResolveSender(MailLetterView letter)
        {
            if (letter == null) return "军驿官署";
            if (!string.IsNullOrEmpty(letter.CategoryLabel)) return letter.CategoryLabel;
            if (letter.Ranked) return "无双榜单";
            return "系统邮件";
        }

        private static string TabTitle(MailTabCategory tab)
        {
            switch (tab)
            {
                case MailTabCategory.Battle: return "战报邮件";
                case MailTabCategory.Personal: return "个人邮件";
                case MailTabCategory.Legion: return "军团邮件";
                default: return "系统邮件";
            }
        }

        private static bool HasUnclaimedRewards(MailLetterView l)
            => l != null && string.IsNullOrEmpty(l.ClaimedAt) && l.Rewards != null && l.Rewards.Count > 0;

        private static bool CanClaimLetter(MailLetterView l)
            => l != null && string.IsNullOrEmpty(l.ClaimedAt);

        private static bool CanDeleteLetter(MailLetterView l)
            => l != null && !HasUnclaimedRewards(l);

        private static string ResolveRewardIconClass(string name)
        {
            if (name.Contains("元宝") || name.Contains("玉")) return "mail-item-ingot";
            if (name.Contains("铜")) return "mail-item-coin";
            if (name.Contains("体力") || name.Contains("酒")) return "mail-item-stamina";
            if (name.Contains("招募令") || name.Contains("令")) return "mail-item-token";
            if (name.Contains("经验") || name.Contains("书") || name.Contains("残卷")) return "mail-item-expbook";
            if (name.Contains("锦囊")) return "mail-item-stratagem";
            if (name.Contains("锻造") || name.Contains("神兵") || name.Contains("石")) return "mail-item-weapon";
            return "mail-item-ingot";
        }

        private static string ResolveRewardQualityClass(string name)
        {
            if (name.Contains("招募令") || name.Contains("神兵") || name.Contains("无双")) return "mail-slot-inner--gold";
            if (name.Contains("铜") || name.Contains("经验") || name.Contains("残卷")) return "mail-slot-inner--blue";
            if (name.Contains("体力") || name.Contains("酒")) return "mail-slot-inner--green";
            return string.Empty; // 默认紫框（如元宝/锦囊）
        }

        private static string FormatQuantity(long qty)
        {
            if (qty >= 10000L)
            {
                double w = qty / 10000.0;
                return Math.Abs(w - Math.Round(w)) < 0.01
                    ? ((long)Math.Round(w)).ToString(CultureInfo.InvariantCulture) + "万"
                    : w.ToString("0.0", CultureInfo.InvariantCulture) + "万";
            }
            return qty.ToString(CultureInfo.InvariantCulture);
        }

        private static MailLetterView FindLetterById(List<MailLetterView> list, string id)
        {
            for (int i = 0; i < list.Count; i++)
                if (string.Equals(list[i].MailId, id, StringComparison.Ordinal)) return list[i];
            return null;
        }

        private static int FindIndexById(List<MailLetterView> list, string id)
        {
            for (int i = 0; i < list.Count; i++)
                if (string.Equals(list[i].MailId, id, StringComparison.Ordinal)) return i;
            return -1;
        }

        private static Label MakeLabel(string text, string cls)
        {
            var l = new Label(text) { pickingMode = PickingMode.Ignore };
            l.AddToClassList(cls);
            return l;
        }

        private static void SetClass(VisualElement el, string cls, bool on)
        {
            if (on) el.AddToClassList(cls);
            else el.RemoveFromClassList(cls);
        }
    }
}
