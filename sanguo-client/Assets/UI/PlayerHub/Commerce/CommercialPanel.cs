using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Commerce
{
    public enum CommercialSection
    {
        Products,
        Vip,
        FirstRecharge,
        MonthlyCards,
        GrowthFund,
        SeasonPass,
        Ranking
    }

    public sealed class CommercialViewState
    {
        public CommercialSection Section { get; set; }
        public string WalletText { get; set; }
        public string VipText { get; set; }
        public string SectionTitle { get; set; }
        public string SectionDetail { get; set; }
        public string Receipt { get; set; }
        public IReadOnlyList<CommercialRow> Rows { get; set; }
        public IReadOnlyList<CommercialRow> RankRows { get; set; }
        public string SelectedId { get; set; }
        public IReadOnlyList<PlayerHubReward> ReceiptRewards { get; set; }
    }

    public sealed class CommercialRow
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string PriceText { get; set; }
        public string Detail { get; set; }
        public string Status { get; set; }
        public string Eligibility { get; set; }
        public bool IsMine { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
        public IReadOnlyList<CommercialActionView> Actions { get; set; }
    }

    public sealed class CommercialActionView
    {
        public string Kind { get; set; }
        public string Key { get; set; }
        public string ClaimKind { get; set; }
        public string Label { get; set; }
        public string CostText { get; set; }
        public string LockReason { get; set; }
        public int Tier { get; set; }
        public int Day { get; set; }
        public long Count { get; set; }
        public bool CanExecute { get; set; }
        public bool RequiresConfirmation { get; set; }
    }

    /// <summary>
    /// 古风商城面板（飞檐红瓦匾额 + 左侧竖排木纹分类 + 右侧 4 列商品货架卡片 + 统一占位道具图 + 隐形滚动条）。
    /// 严格保留 commercialSection* / commercialRow* / commercialAction* / commercialConfirm / commercialRefresh 等全部元素契约。
    /// </summary>
    public sealed class CommercialPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoCommercialPanel";

        private static readonly (CommercialSection Section, string Label, string IconClass)[] SectionTabs =
        {
            (CommercialSection.Products, "商行", "shop-ic-products"),
            (CommercialSection.Vip, "贵族", "shop-ic-vip"),
            (CommercialSection.FirstRecharge, "首充", "shop-ic-first"),
            (CommercialSection.MonthlyCards, "月卡", "shop-ic-monthly"),
            (CommercialSection.GrowthFund, "成长基金", "shop-ic-fund"),
            (CommercialSection.SeasonPass, "赛季战令", "shop-ic-pass"),
            (CommercialSection.Ranking, "排行", "shop-ic-ranking")
        };

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly Dictionary<CommercialSection, Button> _tabButtons = new Dictionary<CommercialSection, Button>(7);
        private readonly Button _refreshButton;
        private readonly Label _walletLabel;
        private readonly Label _vipLabel;
        private readonly Label _sectionTitleLabel;
        private readonly Label _sectionDetailLabel;

        private readonly Label _listHeadingLabel;
        private readonly ScrollView _listScroll;
        private readonly VisualElement _shelfGrid;
        private readonly Label _listEmptyLabel;

        private readonly VisualElement _secondaryRowsSection;
        private readonly Label _secondaryRowsHeading;
        private readonly VisualElement _secondaryRowsHost;

        private readonly VisualElement _detailCard;
        private readonly Label _detailEmptyLabel;
        private readonly Label _detailNameLabel;
        private readonly Label _detailPriceLabel;
        private readonly Label _detailMineBadge;
        private readonly Label _detailStatusLabel;
        private readonly Label _detailEligibilityLabel;
        private readonly Label _detailBodyLabel;
        private readonly VisualElement _detailRewardsSection;
        private readonly VisualElement _detailRewardsHost;

        private readonly VisualElement _receiptSection;
        private readonly Label _receiptTextLabel;
        private readonly VisualElement _receiptRewardsHost;

        private readonly VisualElement _confirmBar;
        private readonly Label _confirmTextLabel;
        private readonly Button _confirmButton;
        private readonly Button _cancelConfirmButton;
        private readonly Label _actionHintLabel;
        private readonly VisualElement _actionButtonsHost;

        private readonly List<ShopCardView> _primaryRowPool = new List<ShopCardView>();
        private readonly List<ShopCardView> _secondaryRowPool = new List<ShopCardView>();
        private readonly List<Button> _actionButtonPool = new List<Button>();

        private CommercialViewState _currentState;
        private CommercialRow _selectedRow;
        private CommercialActionView _pendingConfirmAction;
        private bool _disposed;

        public event Action<CommercialSection> SectionSelected;
        public event Action<string> RowSelected;
        public event Action<CommercialActionView> ActionRequested;
        public event Action RefreshRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static CommercialPanel TryMount(VisualElement host)
        {
            var shell = PlayerHubShell.TryMount(host, "商城", PlayerHubPresentation.LargeModal);
            return shell == null ? null : new CommercialPanel(shell);
        }

        private CommercialPanel(PlayerHubShell shell)
        {
            _shell = shell ?? throw new ArgumentNullException(nameof(shell));
            _shell.CloseRequested += HandleShellCloseRequested;
            _shell.RetryRequested += HandleShellRetryRequested;

            _root = new VisualElement { name = "commercialRoot" };
            _root.AddToClassList("player-hub-panel");
            _root.AddToClassList("player-hub-commerce");
            _root.AddToClassList("shop-root");
            var styleSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (styleSheet != null) _root.styleSheets.Add(styleSheet);

            // 1. 顶部飞檐红瓦风格匾额栏
            var eaveHeader = new VisualElement();
            eaveHeader.AddToClassList("shop-eave-header");
            var plaque = new VisualElement();
            plaque.AddToClassList("shop-eave-plaque");
            plaque.Add(CreateLabel("shop-eave-title", "商城"));
            eaveHeader.Add(plaque);

            _refreshButton = new Button(HandleRefreshClicked) { name = "commercialRefresh", text = "刷新" };
            _refreshButton.AddToClassList("shop-refresh-btn");
            eaveHeader.Add(_refreshButton);
            _root.Add(eaveHeader);

            // 2. 主体左右结构：左侧竖排木纹分类 + 右侧货架卡片与底栏
            var body = new VisualElement();
            body.AddToClassList("shop-body");

            var navScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            navScroll.AddToClassList("shop-nav-scroll");

            for (var i = 0; i < SectionTabs.Length; i++)
            {
                var tab = SectionTabs[i];
                var section = tab.Section;
                var tabBtn = new Button(() => HandleTabClicked(section))
                {
                    name = $"commercialSection{section}",
                    text = string.Empty
                };
                tabBtn.AddToClassList("player-hub-tab");
                tabBtn.AddToClassList("shop-nav-tab");

                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("shop-nav-icon");
                ic.AddToClassList(tab.IconClass);
                tabBtn.Add(ic);

                var lbl = CreateLabel("shop-nav-label", tab.Label);
                lbl.pickingMode = PickingMode.Ignore;
                tabBtn.Add(lbl);

                _tabButtons[section] = tabBtn;
                navScroll.Add(tabBtn);
            }
            body.Add(navScroll);

            var mainCol = new VisualElement();
            mainCol.AddToClassList("shop-main");

            // 右上货币余额横条
            var walletBar = new VisualElement();
            walletBar.AddToClassList("shop-wallet-bar");
            var walletRow = new VisualElement();
            walletRow.AddToClassList("shop-wallet-row");
            var walletLeft = new VisualElement();
            walletLeft.AddToClassList("shop-wallet-left");
            _walletLabel = CreateLabel("shop-wallet-pill");
            _vipLabel = CreateLabel("shop-vip-pill");
            walletLeft.Add(_walletLabel);
            walletLeft.Add(_vipLabel);

            var headingWrap = new VisualElement { style = { flexDirection = FlexDirection.Row, alignItems = Align.Center } };
            _sectionTitleLabel = CreateLabel("shop-section-heading");
            _listHeadingLabel = CreateLabel("shop-section-heading");
            _listHeadingLabel.style.marginLeft = 8f;
            headingWrap.Add(_sectionTitleLabel);
            headingWrap.Add(_listHeadingLabel);

            walletRow.Add(walletLeft);
            walletRow.Add(headingWrap);
            walletBar.Add(walletRow);
            _sectionDetailLabel = CreateLabel("shop-section-sub");
            walletBar.Add(_sectionDetailLabel);
            mainCol.Add(walletBar);

            // 4 列古风商品货架卡片滚动区（滚动条隐形）
            _listScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            _listScroll.AddToClassList("shop-shelf-scroll");
            _shelfGrid = new VisualElement { name = "commercialShelfGrid" };
            _shelfGrid.AddToClassList("shop-shelf-grid");
            _listEmptyLabel = CreateLabel("player-hub-empty");
            _listEmptyLabel.style.whiteSpace = WhiteSpace.Normal;
            _listScroll.Add(_shelfGrid);
            _listScroll.Add(_listEmptyLabel);

            _secondaryRowsSection = new VisualElement { style = { marginTop = 8f } };
            _secondaryRowsHeading = CreateLabel("shop-section-heading");
            _secondaryRowsHost = new VisualElement();
            _secondaryRowsHost.AddToClassList("shop-shelf-grid");
            _secondaryRowsSection.Add(_secondaryRowsHeading);
            _secondaryRowsSection.Add(_secondaryRowsHost);
            _listScroll.Add(_secondaryRowsSection);
            mainCol.Add(_listScroll);

            // 底部详情、回执、操作与二次确认栏
            var footerBox = new VisualElement();
            footerBox.AddToClassList("shop-footer-box");

            _receiptSection = new VisualElement();
            _receiptSection.AddToClassList("shop-receipt-strip");
            _receiptTextLabel = CreateLabel("shop-detail-desc");
            _receiptRewardsHost = new VisualElement();
            _receiptRewardsHost.AddToClassList("shop-reward-row");
            _receiptSection.Add(_receiptTextLabel);
            _receiptSection.Add(_receiptRewardsHost);
            footerBox.Add(_receiptSection);

            _confirmBar = new VisualElement();
            _confirmBar.AddToClassList("shop-confirm-bar");
            _confirmBar.style.display = DisplayStyle.None;
            _confirmTextLabel = CreateLabel("shop-confirm-text");
            var confirmControls = new VisualElement();
            confirmControls.AddToClassList("shop-actions-row");
            _confirmButton = new Button(HandleConfirmClicked) { name = "commercialConfirm", text = "确认支付并提交" };
            _confirmButton.AddToClassList("shop-action-btn");
            _confirmButton.AddToClassList("shop-action-btn--primary");
            _cancelConfirmButton = new Button(ClearPendingConfirmation) { name = "commercialCancel", text = "取消" };
            _cancelConfirmButton.AddToClassList("shop-action-btn");
            _cancelConfirmButton.AddToClassList("shop-action-btn--secondary");
            confirmControls.Add(_confirmButton);
            confirmControls.Add(_cancelConfirmButton);
            _confirmBar.Add(_confirmTextLabel);
            _confirmBar.Add(confirmControls);
            footerBox.Add(_confirmBar);

            var detailStrip = new VisualElement();
            detailStrip.AddToClassList("shop-detail-strip");

            _detailEmptyLabel = CreateLabel("shop-detail-desc", "请选择上方商品卡片查看明细与购买。");
            detailStrip.Add(_detailEmptyLabel);

            _detailCard = new VisualElement();
            _detailCard.AddToClassList("shop-detail-text-col");
            var detailHead = new VisualElement { style = { flexDirection = FlexDirection.Row, alignItems = Align.Center, flexWrap = Wrap.Wrap } };
            _detailNameLabel = CreateLabel("shop-detail-title");
            _detailPriceLabel = CreateLabel("shop-card-price");
            _detailPriceLabel.style.marginLeft = 10f;
            _detailMineBadge = CreateLabel("shop-vip-pill", "当前账号");
            _detailMineBadge.style.marginLeft = 8f;
            detailHead.Add(_detailNameLabel);
            detailHead.Add(_detailPriceLabel);
            detailHead.Add(_detailMineBadge);

            _detailStatusLabel = CreateLabel("shop-detail-desc");
            _detailEligibilityLabel = CreateLabel("shop-detail-desc");
            _detailBodyLabel = CreateLabel("shop-detail-desc");
            _detailRewardsSection = new VisualElement();
            _detailRewardsHost = new VisualElement();
            _detailRewardsHost.AddToClassList("shop-reward-row");
            _detailRewardsSection.Add(_detailRewardsHost);

            _detailCard.Add(detailHead);
            _detailCard.Add(_detailStatusLabel);
            _detailCard.Add(_detailEligibilityLabel);
            _detailCard.Add(_detailBodyLabel);
            _detailCard.Add(_detailRewardsSection);
            detailStrip.Add(_detailCard);

            var rightActionCol = new VisualElement { style = { flexDirection = FlexDirection.Column, alignItems = Align.FlexEnd, flexShrink = 0f } };
            _actionHintLabel = CreateLabel("shop-detail-desc");
            _actionButtonsHost = new VisualElement();
            _actionButtonsHost.AddToClassList("shop-actions-row");
            rightActionCol.Add(_actionHintLabel);
            rightActionCol.Add(_actionButtonsHost);
            detailStrip.Add(rightActionCol);

            footerBox.Add(detailStrip);
            mainCol.Add(footerBox);

            body.Add(mainCol);
            _root.Add(body);
            _shell.Body.Add(_root);
        }

        public void Show(CommercialViewState state)
        {
            if (_disposed) return;

            ClearPendingConfirmation();
            _currentState = state ?? new CommercialViewState();

            RenderHeader(_currentState);
            RenderColumns(_currentState);
            RenderReceipt(_currentState);
            RenderActions(_selectedRow);
            UpdateInteractiveState();

            _shell.Show();
        }

        public void ShowLoading(string message = "正在加载商城与福利...")
        {
            if (_disposed) return;
            ClearPendingConfirmation();
            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            ClearPendingConfirmation();
            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            ClearPendingConfirmation();
            _shell.SetPending(pending, message);
            UpdateInteractiveState();
        }

        public void Hide()
        {
            if (_disposed) return;
            ClearPendingConfirmation();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            ClearPendingConfirmation();
            _shell.CloseRequested -= HandleShellCloseRequested;
            _shell.RetryRequested -= HandleShellRetryRequested;
            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private void RenderHeader(CommercialViewState state)
        {
            SetLabelText(_sectionTitleLabel, string.IsNullOrWhiteSpace(state.SectionTitle) ? GetSectionLabel(state.Section) : state.SectionTitle);
            SetLabelText(_walletLabel, state.WalletText);
            SetLabelText(_vipLabel, state.VipText);
            SetLabelText(_sectionDetailLabel, state.SectionDetail);

            foreach (var pair in _tabButtons)
                pair.Value.EnableInClassList("player-hub-tab--active", pair.Key == state.Section);
        }

        private void RenderColumns(CommercialViewState state)
        {
            var isRanking = state.Section == CommercialSection.Ranking;
            var primaryRows = isRanking ? state.RankRows : state.Rows;
            var secondaryRows = isRanking ? state.Rows : state.RankRows;

            _listHeadingLabel.text = isRanking ? "· 榜单记录" : $"· {GetSectionListHeading(state.Section)}";
            _selectedRow = FindRowById(primaryRows, state.SelectedId) ?? FindRowById(secondaryRows, state.SelectedId);

            SyncRowList(_shelfGrid, _primaryRowPool, primaryRows, state.SelectedId);
            if (!HasAnyRow(primaryRows))
            {
                _listEmptyLabel.text = isRanking ? "暂无真实排行数据。" : "当前货架暂无可展示商品。";
                _listEmptyLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _listEmptyLabel.style.display = DisplayStyle.None;
            }

            RenderDetailCard(_selectedRow);

            if (HasAnyRow(secondaryRows))
            {
                _secondaryRowsHeading.text = isRanking ? "关联条目" : "榜单与资格";
                SyncRowList(_secondaryRowsHost, _secondaryRowPool, secondaryRows, state.SelectedId);
                _secondaryRowsSection.style.display = DisplayStyle.Flex;
            }
            else
            {
                SyncRowList(_secondaryRowsHost, _secondaryRowPool, null, null);
                _secondaryRowsSection.style.display = DisplayStyle.None;
            }
        }

        private void RenderDetailCard(CommercialRow row)
        {
            if (row == null)
            {
                _detailEmptyLabel.style.display = DisplayStyle.Flex;
                _detailCard.style.display = DisplayStyle.None;
                return;
            }

            _detailEmptyLabel.style.display = DisplayStyle.None;
            _detailCard.style.display = DisplayStyle.Flex;

            _detailNameLabel.text = row.Name ?? string.Empty;
            SetLabelText(_detailPriceLabel, row.PriceText);
            _detailMineBadge.style.display = row.IsMine ? DisplayStyle.Flex : DisplayStyle.None;
            SetLabelText(_detailStatusLabel, string.IsNullOrWhiteSpace(row.Status) ? null : $"状态：{row.Status}");
            SetLabelText(_detailEligibilityLabel, string.IsNullOrWhiteSpace(row.Eligibility) ? null : $"资格：{row.Eligibility}");
            SetLabelText(_detailBodyLabel, row.Detail);

            var hasRewards = RenderRewards(_detailRewardsHost, row.Rewards);
            _detailRewardsSection.style.display = hasRewards ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private void RenderReceipt(CommercialViewState state)
        {
            var hasReceiptText = !string.IsNullOrWhiteSpace(state.Receipt);
            var hasReceiptRewards = RenderRewards(_receiptRewardsHost, state.ReceiptRewards);
            if (!hasReceiptText && !hasReceiptRewards)
            {
                _receiptSection.style.display = DisplayStyle.None;
                return;
            }

            SetLabelText(_receiptTextLabel, state.Receipt);
            _receiptRewardsHost.style.display = hasReceiptRewards ? DisplayStyle.Flex : DisplayStyle.None;
            _receiptSection.style.display = DisplayStyle.Flex;
        }

        private void RenderActions(CommercialRow row)
        {
            var actions = row?.Actions;
            var used = 0;
            string firstLockHint = null;

            if (actions != null)
            {
                for (var i = 0; i < actions.Count; i++)
                {
                    var action = actions[i];
                    if (action == null) continue;

                    var btn = GetOrCreateActionButton(used++);
                    btn.name = $"commercialAction{action.Kind ?? string.Empty}";
                    btn.userData = action;
                    btn.text = FormatActionButtonText(action);
                    btn.tooltip = action.LockReason ?? string.Empty;
                    btn.EnableInClassList("shop-action-btn--primary", IsPaidAction(action));
                    btn.EnableInClassList("shop-action-btn--secondary", !IsPaidAction(action) && !action.CanExecute);
                    btn.SetEnabled(action.CanExecute && !_shell.IsPending);

                    if (!action.CanExecute && string.IsNullOrWhiteSpace(firstLockHint) && !string.IsNullOrWhiteSpace(action.LockReason))
                        firstLockHint = action.LockReason;
                }
            }

            TrimActionButtons(used);

            if (row == null) SetLabelText(_actionHintLabel, "未选中商品。");
            else if (used == 0) SetLabelText(_actionHintLabel, "当前条目无可执行的实时操作。");
            else SetLabelText(_actionHintLabel, firstLockHint);
        }

        private void SyncRowList(VisualElement host, List<ShopCardView> pool, IReadOnlyList<CommercialRow> rows, string selectedId)
        {
            var used = 0;
            if (rows != null)
            {
                for (var i = 0; i < rows.Count; i++)
                {
                    var row = rows[i];
                    if (row == null) continue;

                    var item = GetOrCreateRowItem(host, pool, used++);
                    var isSelected = !string.IsNullOrEmpty(selectedId) && string.Equals(row.Id, selectedId, StringComparison.Ordinal);
                    item.Bind(row, isSelected);
                }
            }

            for (var i = pool.Count - 1; i >= used; i--)
            {
                pool[i].Button.RemoveFromHierarchy();
                pool.RemoveAt(i);
            }
        }

        private ShopCardView GetOrCreateRowItem(VisualElement host, List<ShopCardView> pool, int index)
        {
            if (index < pool.Count) return pool[index];
            var item = new ShopCardView(HandleRowClicked);
            pool.Add(item);
            host.Add(item.Button);
            return item;
        }

        private Button GetOrCreateActionButton(int index)
        {
            if (index < _actionButtonPool.Count) return _actionButtonPool[index];
            Button button = null;
            button = new Button(() => HandleActionClicked(button));
            button.AddToClassList("shop-action-btn");
            _actionButtonPool.Add(button);
            _actionButtonsHost.Add(button);
            return button;
        }

        private void TrimActionButtons(int keepCount)
        {
            for (var i = _actionButtonPool.Count - 1; i >= keepCount; i--)
            {
                _actionButtonPool[i].RemoveFromHierarchy();
                _actionButtonPool.RemoveAt(i);
            }
        }

        private static bool RenderRewards(VisualElement host, IReadOnlyList<PlayerHubReward> rewards)
        {
            host.Clear();
            if (rewards == null || rewards.Count == 0) return false;
            for (var i = 0; i < rewards.Count; i++)
            {
                var reward = rewards[i];
                var rewardName = string.IsNullOrWhiteSpace(reward.Name) ? "奖励" : reward.Name;
                host.Add(CreateLabel("shop-reward-chip", $"{rewardName} x{reward.Quantity:N0}"));
            }
            return true;
        }

        private void HandleTabClicked(CommercialSection section)
        {
            if (_disposed || _shell.IsPending) return;
            ClearPendingConfirmation();
            SectionSelected?.Invoke(section);
        }

        private void HandleRowClicked(string rowId)
        {
            if (_disposed || _shell.IsPending) return;
            ClearPendingConfirmation();
            RowSelected?.Invoke(rowId);
        }

        private void HandleRefreshClicked()
        {
            if (_disposed || _shell.IsPending) return;
            ClearPendingConfirmation();
            RefreshRequested?.Invoke();
        }

        private void HandleActionClicked(Button button)
        {
            if (_disposed || _shell.IsPending) return;
            var action = button?.userData as CommercialActionView;
            if (action == null || !action.CanExecute) return;

            if (action.RequiresConfirmation || IsPaidAction(action))
            {
                BeginConfirmation(action);
                return;
            }

            ClearPendingConfirmation();
            ActionRequested?.Invoke(action);
        }

        private void BeginConfirmation(CommercialActionView action)
        {
            _pendingConfirmAction = action;
            var targetName = _selectedRow != null && !string.IsNullOrWhiteSpace(_selectedRow.Name) ? _selectedRow.Name : "已选条目";
            var exactPrice = ResolveExactPriceText(action, _selectedRow);
            var actionTitle = string.IsNullOrWhiteSpace(action.Label) ? GetDefaultActionLabel(action) : action.Label;

            _confirmTextLabel.text = $"请确认操作：{actionTitle}「{targetName}」，标示价格：{exactPrice}。提交后将由服务端结算校验。";
            _confirmBar.style.display = DisplayStyle.Flex;
            UpdateInteractiveState();
        }

        private void HandleConfirmClicked()
        {
            if (_disposed || _shell.IsPending || _pendingConfirmAction == null) return;
            var action = _pendingConfirmAction;
            ClearPendingConfirmation();
            ActionRequested?.Invoke(action);
        }

        private void ClearPendingConfirmation()
        {
            _pendingConfirmAction = null;
            _confirmTextLabel.text = string.Empty;
            _confirmBar.style.display = DisplayStyle.None;
        }

        private void UpdateInteractiveState()
        {
            var enabled = !_disposed && !_shell.IsPending;
            _refreshButton.SetEnabled(enabled);
            _confirmButton.SetEnabled(enabled && _pendingConfirmAction != null && _pendingConfirmAction.CanExecute);
            _cancelConfirmButton.SetEnabled(enabled);

            foreach (var pair in _tabButtons) pair.Value.SetEnabled(enabled);
            for (var i = 0; i < _primaryRowPool.Count; i++) _primaryRowPool[i].Button.SetEnabled(enabled);
            for (var i = 0; i < _secondaryRowPool.Count; i++) _secondaryRowPool[i].Button.SetEnabled(enabled);
            for (var i = 0; i < _actionButtonPool.Count; i++)
            {
                var btn = _actionButtonPool[i];
                var action = btn.userData as CommercialActionView;
                btn.SetEnabled(enabled && action != null && action.CanExecute);
            }
        }

        private void HandleShellCloseRequested() => CloseRequested?.Invoke();
        private void HandleShellRetryRequested() => RetryRequested?.Invoke();

        private static bool IsPaidAction(CommercialActionView action)
        {
            if (action == null || string.IsNullOrWhiteSpace(action.Kind)) return false;
            return string.Equals(action.Kind, "purchase_product", StringComparison.OrdinalIgnoreCase)
                || string.Equals(action.Kind, "shop_buy", StringComparison.OrdinalIgnoreCase);
        }

        private static string ResolveExactPriceText(CommercialActionView action, CommercialRow row)
        {
            if (action != null && !string.IsNullOrWhiteSpace(action.CostText)) return action.CostText;
            if (row != null && !string.IsNullOrWhiteSpace(row.PriceText)) return row.PriceText;
            return "未提供价格";
        }

        private static string FormatActionButtonText(CommercialActionView action)
        {
            var label = string.IsNullOrWhiteSpace(action.Label) ? GetDefaultActionLabel(action) : action.Label;
            if (!string.IsNullOrWhiteSpace(action.CostText)) label = $"{label}（{action.CostText}）";
            return !action.CanExecute && !string.IsNullOrWhiteSpace(action.LockReason)
                ? $"{label} · {action.LockReason}"
                : label;
        }

        private static string GetDefaultActionLabel(CommercialActionView action)
        {
            if (action == null) return "购买";
            switch (action.Kind)
            {
                case "purchase_product": return "购买";
                case "shop_buy": return "购买";
                case "claim": return "领取";
                case "exchange": return "兑换";
                case "ranking": return "查看榜单";
                default: return "执行";
            }
        }

        private static string GetSectionLabel(CommercialSection section)
        {
            for (var i = 0; i < SectionTabs.Length; i++)
                if (SectionTabs[i].Section == section) return SectionTabs[i].Label;
            return "商城";
        }

        private static string GetSectionListHeading(CommercialSection section) => section switch
        {
            CommercialSection.Products => "在售货架",
            CommercialSection.Vip => "贵族专享",
            CommercialSection.FirstRecharge => "首充豪礼",
            CommercialSection.MonthlyCards => "月卡权益",
            CommercialSection.GrowthFund => "成长基金",
            CommercialSection.SeasonPass => "赛季战令",
            CommercialSection.Ranking => "排行记录",
            _ => "货架列表"
        };

        private static CommercialRow FindRowById(IReadOnlyList<CommercialRow> rows, string id)
        {
            if (rows == null || string.IsNullOrEmpty(id)) return null;
            for (var i = 0; i < rows.Count; i++)
                if (rows[i] != null && string.Equals(rows[i].Id, id, StringComparison.Ordinal)) return rows[i];
            return null;
        }

        private static bool HasAnyRow(IReadOnlyList<CommercialRow> rows)
        {
            if (rows == null) return false;
            for (var i = 0; i < rows.Count; i++)
                if (rows[i] != null) return true;
            return false;
        }

        private static Label CreateLabel(string className, string text = null)
        {
            var label = new Label(text ?? string.Empty);
            label.AddToClassList(className);
            return label;
        }

        private static void SetLabelText(Label label, string text)
        {
            var visible = !string.IsNullOrWhiteSpace(text);
            label.text = visible ? text : string.Empty;
            label.style.display = visible ? DisplayStyle.Flex : DisplayStyle.None;
        }

        private static string ResolveItemPlaceholderClass(string name)
        {
            if (string.IsNullOrWhiteSpace(name)) return "shop-item-ic-default";
            if (name.IndexOf("元宝", StringComparison.Ordinal) >= 0 || name.IndexOf("龙璧", StringComparison.Ordinal) >= 0 || name.IndexOf("VIP", StringComparison.OrdinalIgnoreCase) >= 0 || name.IndexOf("贵族", StringComparison.Ordinal) >= 0)
                return "shop-item-ic-ingot";
            if (name.IndexOf("铜钱", StringComparison.Ordinal) >= 0 || name.IndexOf("基金", StringComparison.Ordinal) >= 0)
                return "shop-item-ic-coin";
            if (name.IndexOf("书", StringComparison.Ordinal) >= 0 || name.IndexOf("籍", StringComparison.Ordinal) >= 0 || name.IndexOf("卡", StringComparison.Ordinal) >= 0)
                return "shop-item-ic-book";
            if (name.IndexOf("甲", StringComparison.Ordinal) >= 0 || name.IndexOf("装", StringComparison.Ordinal) >= 0 || name.IndexOf("械", StringComparison.Ordinal) >= 0)
                return "shop-item-ic-gear";
            return "shop-item-ic-default";
        }

        private sealed class ShopCardView
        {
            public readonly Button Button;
            private readonly Label _nameLabel;
            private readonly VisualElement _iconElem;
            private readonly Label _qtyLabel;
            private readonly VisualElement _currencyIcon;
            private readonly Label _priceLabel;
            private readonly Label _statusLabel;
            private readonly Label _ctaLabel;
            private string _rowId;
            private string _lastIconClass;

            public ShopCardView(Action<string> onSelected)
            {
                Button = new Button(() => onSelected?.Invoke(_rowId)) { text = string.Empty };
                Button.AddToClassList("player-hub-row");
                Button.AddToClassList("shop-card");

                _nameLabel = new Label { pickingMode = PickingMode.Ignore };
                _nameLabel.AddToClassList("shop-card-name");
                Button.Add(_nameLabel);

                var iconFrame = new VisualElement { pickingMode = PickingMode.Ignore };
                iconFrame.AddToClassList("shop-card-icon-frame");
                _iconElem = new VisualElement { pickingMode = PickingMode.Ignore };
                _iconElem.AddToClassList("shop-card-icon");
                _qtyLabel = new Label("1") { pickingMode = PickingMode.Ignore };
                _qtyLabel.AddToClassList("shop-card-qty");
                iconFrame.Add(_iconElem);
                iconFrame.Add(_qtyLabel);
                Button.Add(iconFrame);

                var priceRow = new VisualElement { pickingMode = PickingMode.Ignore };
                priceRow.AddToClassList("shop-card-price-row");
                _currencyIcon = new VisualElement { pickingMode = PickingMode.Ignore };
                _currencyIcon.AddToClassList("shop-card-currency-ic");
                _currencyIcon.AddToClassList("shop-cur-ic-ingot");
                _priceLabel = new Label { pickingMode = PickingMode.Ignore };
                _priceLabel.AddToClassList("shop-card-price");
                priceRow.Add(_currencyIcon);
                priceRow.Add(_priceLabel);
                Button.Add(priceRow);

                _statusLabel = new Label { pickingMode = PickingMode.Ignore };
                _statusLabel.AddToClassList("shop-card-status");
                Button.Add(_statusLabel);

                _ctaLabel = new Label("购买") { pickingMode = PickingMode.Ignore };
                _ctaLabel.AddToClassList("shop-card-cta");
                Button.Add(_ctaLabel);
            }

            public void Bind(CommercialRow row, bool isSelected)
            {
                _rowId = row.Id;
                Button.name = $"commercialRow{row.Id ?? string.Empty}";
                Button.EnableInClassList("player-hub-row--selected", isSelected);
                Button.EnableInClassList("player-hub-row--mine", row.IsMine);

                _nameLabel.text = row.Name ?? string.Empty;

                var iconClass = ResolveItemPlaceholderClass(row.Name);
                if (!string.Equals(_lastIconClass, iconClass, StringComparison.Ordinal))
                {
                    if (!string.IsNullOrEmpty(_lastIconClass)) _iconElem.RemoveFromClassList(_lastIconClass);
                    _iconElem.AddToClassList(iconClass);
                    _lastIconClass = iconClass;
                }

                long qty = (row.Rewards != null && row.Rewards.Count > 0) ? row.Rewards[0].Quantity : 1;
                _qtyLabel.text = qty > 1 ? qty.ToString() : "1";

                bool isCoin = !string.IsNullOrWhiteSpace(row.PriceText) && row.PriceText.IndexOf("铜", StringComparison.Ordinal) >= 0;
                _currencyIcon.EnableInClassList("shop-cur-ic-coin", isCoin);
                _currencyIcon.EnableInClassList("shop-cur-ic-ingot", !isCoin);
                _priceLabel.text = string.IsNullOrWhiteSpace(row.PriceText) ? "免费 / 特权" : row.PriceText;

                string status = !string.IsNullOrWhiteSpace(row.Status)
                    ? row.Status
                    : (!string.IsNullOrWhiteSpace(row.Eligibility) ? row.Eligibility : "点击查看详情");
                _statusLabel.text = status;

                string cta = "购买";
                if (row.Actions != null && row.Actions.Count > 0 && !string.IsNullOrWhiteSpace(row.Actions[0]?.Label))
                    cta = row.Actions[0].Label;
                _ctaLabel.text = cta;
            }
        }
    }
}
