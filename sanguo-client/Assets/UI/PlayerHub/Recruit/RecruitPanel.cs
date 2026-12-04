using System;
using System.Collections.Generic;
using Sanguo.UI;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Recruit
{
    public enum RecruitHall { Normal, Advanced }
    public enum RecruitPayment { Token, Copper, Gold, Free }
    public enum RecruitTutorial { FreeFirstSingle, FirstGuidedTen }

    public readonly struct RecruitDrawIntent
    {
        public RecruitHall Hall { get; }
        public int Count { get; }
        public RecruitPayment Payment { get; }
        public RecruitTutorial? Tutorial { get; }

        public RecruitDrawIntent(RecruitHall hall, int count, RecruitPayment payment, RecruitTutorial? tutorial)
        {
            Hall = hall;
            Count = count;
            Payment = payment;
            Tutorial = tutorial;
        }
    }

    public sealed class RecruitViewState
    {
        public RecruitHall Hall { get; set; }
        public bool AdvancedUnlocked { get; set; } = true;
        public string AdvancedLockReason { get; set; }
        public IReadOnlyList<RecruitOfferView> Offers { get; set; }
        public IReadOnlyList<RecruitOfferView> NormalOffers { get; set; }
        public IReadOnlyList<RecruitOfferView> AdvancedOffers { get; set; }
        public RecruitPityView Pity { get; set; }
        public RecruitPityView NormalPity { get; set; }
        public RecruitPityView AdvancedPity { get; set; }
        public long? NormalTokenCount { get; set; }
        public long? AdvancedTokenCount { get; set; }
        public int VipLevel { get; set; } = 15;
        public int VipHalfPriceRemaining { get; set; } = 3;
        public bool PlaySummonReveal { get; set; }
        public IReadOnlyList<RecruitCardView> LastDraw { get; set; }
        public IReadOnlyList<RecruitShardView> Shards { get; set; }
    }

    public sealed class RecruitOfferView
    {
        public int Count { get; set; }
        public RecruitPayment Payment { get; set; }
        public RecruitTutorial? Tutorial { get; set; }
        public string CostText { get; set; }
        public bool CanDraw { get; set; }
        public string UnavailableReason { get; set; }
    }

    public sealed class RecruitPityView
    {
        public int Blue { get; set; }
        public int Purple { get; set; }
        public int Red { get; set; }
    }

    public sealed class RecruitCardView
    {
        public int GeneralId { get; set; }
        public string Name { get; set; }
        public string Quality { get; set; }
        public bool IsNew { get; set; }
        public int? Star { get; set; }
        public long Shards { get; set; }
    }

    public sealed class RecruitShardView
    {
        public int GeneralId { get; set; }
        public string Name { get; set; }
        public long Quantity { get; set; }
        public long Required { get; set; }
        public bool CanSynthesize { get; set; }
        public string UnavailableReason { get; set; }
    }

    /// <summary>
    /// 招贤馆全屏二级页：
    /// - 自动紧贴主城永久常驻顶部横栏（topBar + subBar）正下方展开；
    /// - 双池并列（行楷竖排「低级邀贤」「高级邀贤」+ 武将立绘 + 对白气泡 + 精工卷轴 + 中间贵族特权牌）；
    /// - 左上角问号弹出概率与保底规则说明弹窗；
    /// - 抽卡触发全屏 Painter2D 三国水墨鎏金召唤特效，演出结束或跳过后切入 5x2 招募结果覆盖层；
    /// - 右上角保留将魂碎片弹窗与合成功能。
    /// </summary>
    public sealed class RecruitPanel : IDisposable
    {
        private sealed class PoolWidgets
        {
            public VisualElement RootElement;
            public Label MainLabel;
            public Label SubLabel;
            public Label FreePill;
            public Label LockLabel;
            public Button SingleBtn;
            public Label SingleLabel;
            public Label SingleCost;
            public VisualElement SingleCostIcon;
            public Button TenBtn;
            public Label TenLabel;
            public Label TenCost;
            public VisualElement TenCostIcon;
            public Label TenDiscountBadge;
            public RecruitOfferView SingleOffer;
            public RecruitOfferView TenOffer;
        }

        private readonly VisualElement _host;
        private readonly VisualElement _root;
        private readonly VisualElement _stage;
        private readonly VisualElement _statusBanner;
        private readonly Label _statusLabel;
        private readonly Button _retryBtn;
        private readonly Button _oddsBtn;
        private readonly Button _shardsBtn;
        private readonly Button _closeBtn;

        private readonly PoolWidgets _normalPool;
        private readonly PoolWidgets _advancedPool;
        private readonly Label _vipTitleLabel;
        private readonly Label _vipCountLabel;

        // 概率说明弹窗
        private readonly VisualElement _oddsBackdrop;
        private readonly Label _oddsNormalPityLabel;
        private readonly Label _oddsAdvancedPityLabel;
        private readonly Label _oddsVipRuleLabel;

        // 付费抽卡确认弹窗
        private readonly VisualElement _confirmBackdrop;
        private readonly Label _confirmText;
        private readonly Button _confirmOkBtn;
        private readonly Button _confirmCancelBtn;

        // 将魂碎片合成弹窗
        private readonly VisualElement _shardsBackdrop;
        private readonly ListView _shardList;
        private readonly Label _shardEmpty;
        private readonly List<RecruitShardView> _shards = new List<RecruitShardView>();

        // 招募结果 5x2 覆盖层
        private readonly VisualElement _resultsOverlay;
        private readonly Label _resultsSubLabel;
        private readonly VisualElement _resultsGrid;
        private readonly Button _resultsRepeatBtn;
        private readonly Button _resultsDismissBtn;

        // 全局全屏水墨鎏金抽卡演出层
        private readonly RecruitSummonVfxOverlay _vfxOverlay;

        private RecruitViewState _state;
        private RecruitHall _confirmHall;
        private RecruitOfferView _confirmOffer;
        private RecruitHall _lastDrawHall = RecruitHall.Normal;
        private int _lastDrawCount = 1;
        private int? _selectedShardId;
        private bool _isPending;
        private bool _disposed;

        public bool IsVisible => !_disposed && !_root.ClassListContains("player-hub-hidden");
        public bool IsSummonVfxPlaying => !_disposed && _vfxOverlay.IsPlaying;
        public bool IsOddsModalOpen => !_disposed && !_oddsBackdrop.ClassListContains("player-hub-hidden");
        public bool IsResultOverlayOpen => !_disposed && !_resultsOverlay.ClassListContains("player-hub-hidden");

        public event Action CloseRequested;
        public event Action RetryRequested;
        public event Action<RecruitHall> HallSelected;
        public event Action<RecruitDrawIntent> DrawRequested;
        public event Action<int> SynthesizeRequested;
        public event Action<string> BlockedActionClicked;

        public static RecruitPanel TryMount(VisualElement host)
        {
            return host == null ? null : new RecruitPanel(host);
        }

        private RecruitPanel(VisualElement host)
        {
            _host = host;

            _root = new VisualElement { name = "recruitPanelRoot", pickingMode = PickingMode.Position };
            _root.AddToClassList("recruit-screen");
            _root.AddToClassList("player-hub-hidden");

            var sharedSheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet("SanguoPlayerHubShared");
            if (sharedSheet != null) _root.styleSheets.Add(sharedSheet);
            var sheet = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet("SanguoRecruitPanel");
            if (sheet != null) _root.styleSheets.Add(sheet);

            bool hasMainCityTopBar = host.Q<VisualElement>("topBar") != null;
            if (!hasMainCityTopBar)
            {
                _root.AddToClassList("recruit-screen--standalone");
            }

            // 客栈暖暗氛围遮罩
            var veil = new VisualElement { pickingMode = PickingMode.Ignore };
            veil.AddToClassList("recruit-screen-veil");
            _root.Add(veil);

            // 左上角问号按钮：点击弹出概率说明弹窗
            _oddsBtn = new Button(OpenOddsModal) { name = "recruitOddsBtn", text = "?" };
            _oddsBtn.AddToClassList("recruit-odds-btn");
            _root.Add(_oddsBtn);

            // 右上角辅助工具（将魂碎片入口 + 非主城顶栏时的返回关闭按钮）
            var cornerTools = new VisualElement { pickingMode = PickingMode.Ignore };
            cornerTools.AddToClassList("recruit-corner-tools");
            _shardsBtn = new Button(OpenShardsModal) { name = "recruitShardsBtn", text = "将魂碎片" };
            _shardsBtn.AddToClassList("recruit-tool-btn");
            cornerTools.Add(_shardsBtn);
            _closeBtn = new Button(OnCloseClicked) { name = "recruitCloseBtn", text = "关闭" };
            _closeBtn.AddToClassList("recruit-tool-btn");
            if (hasMainCityTopBar) _closeBtn.AddToClassList("player-hub-hidden");
            cornerTools.Add(_closeBtn);
            _root.Add(cornerTools);

            // 主舞台：左池（低级邀贤） | 中间贵族竖牌 | 右池（高级邀贤）
            _stage = new VisualElement { name = "recruitPoolsStage", pickingMode = PickingMode.Ignore };
            _stage.AddToClassList("recruit-stage");

            _normalPool = BuildPoolColumn(
                RecruitHall.Normal,
                "低\n级\n邀\n贤",
                "除了武将之外，我这还有很多军用物资哦！",
                "必得将魂",
                isAdvanced: false);

            var vipCol = BuildVipPerkColumn(out _vipTitleLabel, out _vipCountLabel);

            _advancedPool = BuildPoolColumn(
                RecruitHall.Advanced,
                "高\n级\n邀\n贤",
                "十次宴请必定可以获得一名武将哦，大人千万别错过。",
                "十连必得三星武将",
                isAdvanced: true);

            _stage.Add(_normalPool.RootElement);
            _stage.Add(vipCol);
            _stage.Add(_advancedPool.RootElement);
            _root.Add(_stage);

            // 状态栏（Loading / Error / Retry）
            _statusBanner = new VisualElement { name = "recruitStatusBanner", pickingMode = PickingMode.Position };
            _statusBanner.AddToClassList("recruit-status-banner");
            _statusBanner.AddToClassList("player-hub-hidden");
            _statusLabel = MakeLabel(string.Empty, "recruit-status-text");
            _retryBtn = new Button(OnRetryClicked) { name = "recruitRetryBtn", text = "重试" };
            _retryBtn.AddToClassList("recruit-retry-btn");
            _retryBtn.AddToClassList("player-hub-hidden");
            _statusBanner.Add(_statusLabel);
            _statusBanner.Add(_retryBtn);
            _root.Add(_statusBanner);

            // 招募结果 5x2 覆盖层
            _resultsOverlay = BuildResultsOverlay(
                out _resultsSubLabel,
                out _resultsGrid,
                out _resultsRepeatBtn,
                out _resultsDismissBtn);
            _root.Add(_resultsOverlay);

            // 概率说明弹窗
            _oddsBackdrop = BuildOddsModal(
                out _oddsNormalPityLabel,
                out _oddsAdvancedPityLabel,
                out _oddsVipRuleLabel);
            _root.Add(_oddsBackdrop);

            // 付费确认弹窗
            _confirmBackdrop = BuildConfirmModal(
                out _confirmText,
                out _confirmOkBtn,
                out _confirmCancelBtn);
            _root.Add(_confirmBackdrop);

            // 将魂碎片合成弹窗
            _shardsBackdrop = BuildShardsModal(out _shardList, out _shardEmpty);
            _root.Add(_shardsBackdrop);

            // 全局全屏水墨鎏金召唤演出层（挂在 host 最顶层，演出时覆盖全画布）
            _vfxOverlay = new RecruitSummonVfxOverlay();
            if (sharedSheet != null) _vfxOverlay.styleSheets.Add(sharedSheet);
            if (sheet != null) _vfxOverlay.styleSheets.Add(sheet);
            _vfxOverlay.Completed += OnSummonVfxCompleted;

            // 将招贤馆插入到主城顶部常驻通栏（topBar）之前，让主城顶栏永久盖在最上方
            var topBar = host.Q<VisualElement>("topBar");
            if (topBar != null)
            {
                int topBarIndex = host.IndexOf(topBar);
                if (topBarIndex >= 0) host.Insert(topBarIndex, _root);
                else host.Add(_root);
            }
            else
            {
                host.Add(_root);
            }

            host.Add(_vfxOverlay);
        }

        public bool HandleBackNavigation()
        {
            if (_disposed || !IsVisible) return false;

            if (_vfxOverlay.IsPlaying)
            {
                _vfxOverlay.Skip();
                return true;
            }
            if (!_confirmBackdrop.ClassListContains("player-hub-hidden"))
            {
                ClearConfirm();
                return true;
            }
            if (!_oddsBackdrop.ClassListContains("player-hub-hidden"))
            {
                CloseOddsModal();
                return true;
            }
            if (!_shardsBackdrop.ClassListContains("player-hub-hidden"))
            {
                CloseShardsModal();
                return true;
            }
            if (!_resultsOverlay.ClassListContains("player-hub-hidden"))
            {
                DismissResults();
                return true;
            }

            OnCloseClicked();
            return true;
        }

        public void Show(RecruitViewState state)
        {
            if (_disposed) return;
            if (state == null)
            {
                ClearConfirm();
                ShowError("招募数据无效");
                return;
            }

            _state = state;
            ClearConfirm();
            HideStatusBanner();
            _root.RemoveFromClassList("player-hub-hidden");

            var normalOffers = state.NormalOffers ?? (state.Hall == RecruitHall.Normal ? state.Offers : null);
            var advancedOffers = state.AdvancedOffers ?? (state.Hall == RecruitHall.Advanced ? state.Offers : null);
            var normalPity = state.NormalPity ?? (state.Hall == RecruitHall.Normal ? state.Pity : null);
            var advancedPity = state.AdvancedPity ?? (state.Hall == RecruitHall.Advanced ? state.Pity : null);

            RenderPool(_normalPool, RecruitHall.Normal, normalOffers, normalPity, state.NormalTokenCount, unlocked: true, lockReason: null, vipHalfLeft: 0);
            RenderPool(_advancedPool, RecruitHall.Advanced, advancedOffers, advancedPity, state.AdvancedTokenCount, state.AdvancedUnlocked, state.AdvancedLockReason, state.VipHalfPriceRemaining);

            int vipLv = state.VipLevel > 0 ? state.VipLevel : 15;
            int halfLeft = Math.Max(0, state.VipHalfPriceRemaining);
            _vipTitleLabel.text = "贵族 " + vipLv;
            _vipCountLabel.text = halfLeft + "次";

            UpdateOddsModalPity(normalPity, advancedPity, vipLv, halfLeft);
            RenderShards(state.Shards);
            RenderResultsGrid(state.LastDraw, state.Hall);

            bool hasDrawCards = state.LastDraw != null && state.LastDraw.Count > 0;
            if (state.PlaySummonReveal && hasDrawCards)
            {
                _lastDrawHall = state.Hall;
                _lastDrawCount = state.LastDraw.Count;
                SetClass(_resultsOverlay, "player-hub-hidden", true);
                var topQuality = ResolveHighestQuality(state.LastDraw);
                _vfxOverlay.Play(topQuality, state.LastDraw.Count, FormatHall(state.Hall));
            }
            else if (hasDrawCards)
            {
                _lastDrawHall = state.Hall;
                _lastDrawCount = state.LastDraw.Count;
                if (!_vfxOverlay.IsPlaying)
                {
                    SetClass(_resultsOverlay, "player-hub-hidden", false);
                }
            }
            else
            {
                SetClass(_resultsOverlay, "player-hub-hidden", true);
            }
        }

        public void ShowLoading(string message)
        {
            if (_disposed) return;
            ClearConfirm();
            _root.RemoveFromClassList("player-hub-hidden");
            _statusLabel.text = string.IsNullOrWhiteSpace(message) ? "正在读取招募数据…" : message;
            SetClass(_statusBanner, "recruit-status-banner--error", false);
            SetClass(_statusBanner, "player-hub-hidden", false);
            SetClass(_retryBtn, "player-hub-hidden", true);
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            ClearConfirm();
            _root.RemoveFromClassList("player-hub-hidden");
            _statusLabel.text = string.IsNullOrWhiteSpace(message) ? "招募请求失败，请重试。" : message;
            SetClass(_statusBanner, "recruit-status-banner--error", true);
            SetClass(_statusBanner, "player-hub-hidden", false);
            SetClass(_retryBtn, "player-hub-hidden", _isPending);
            _retryBtn.SetEnabled(!_isPending);
        }

        public void SetPending(bool pending, string status = null)
        {
            if (_disposed) return;
            _isPending = pending;
            if (pending) ClearConfirm();
            _stage.SetEnabled(!pending);
            _oddsBtn.SetEnabled(!pending);
            _shardsBtn.SetEnabled(!pending);
            if (pending && !string.IsNullOrWhiteSpace(status))
            {
                _statusLabel.text = status;
                SetClass(_statusBanner, "recruit-status-banner--error", false);
                SetClass(_statusBanner, "player-hub-hidden", false);
                SetClass(_retryBtn, "player-hub-hidden", true);
            }
            else if (!pending && !_statusBanner.ClassListContains("recruit-status-banner--error"))
            {
                HideStatusBanner();
            }
        }

        public void Hide()
        {
            if (_disposed) return;
            ClearConfirm();
            CloseOddsModal();
            CloseShardsModal();
            _vfxOverlay.Cancel();
            SetClass(_resultsOverlay, "player-hub-hidden", true);
            _root.AddToClassList("player-hub-hidden");
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _vfxOverlay.Completed -= OnSummonVfxCompleted;
            _vfxOverlay.Dispose();
            _shardList.selectionChanged -= OnShardSelectionChanged;
            _shards.Clear();
            ClearConfirm();
            CloseRequested = null;
            RetryRequested = null;
            HallSelected = null;
            DrawRequested = null;
            SynthesizeRequested = null;
            BlockedActionClicked = null;
            _root.RemoveFromHierarchy();
            _vfxOverlay.RemoveFromHierarchy();
        }

        // =====================================================================
        // 内部 UI 构建
        // =====================================================================

        private PoolWidgets BuildPoolColumn(RecruitHall hall, string verticalPlaque, string bubbleText, string headline, bool isAdvanced)
        {
            var col = new VisualElement
            {
                name = isAdvanced ? "recruitPoolAdvanced" : "recruitPoolNormal",
                pickingMode = PickingMode.Ignore
            };
            col.AddToClassList("recruit-pool-col");

            var portrait = new VisualElement { pickingMode = PickingMode.Ignore };
            portrait.AddToClassList("recruit-portrait");
            portrait.AddToClassList(isAdvanced ? "recruit-portrait--famed" : "recruit-portrait--ordinary");
            col.Add(portrait);

            // 竖排行楷牌匾：低级邀贤 / 高级邀贤
            var plaque = new VisualElement { pickingMode = PickingMode.Ignore };
            plaque.AddToClassList("recruit-plaque");
            var plaqueInner = new VisualElement { pickingMode = PickingMode.Ignore };
            plaqueInner.AddToClassList("recruit-plaque-inner");
            var plaqueLabel = new Label(verticalPlaque)
            {
                name = isAdvanced ? "advancedPlaqueTitle" : "normalPlaqueTitle",
                pickingMode = PickingMode.Ignore
            };
            plaqueLabel.AddToClassList("recruit-xingkai");
            plaqueLabel.AddToClassList("recruit-plaque-text");
            plaqueLabel.AddToClassList(isAdvanced ? "recruit-plaque-text--famed" : "recruit-plaque-text--ordinary");
            plaqueInner.Add(plaqueLabel);
            plaque.Add(plaqueInner);
            col.Add(plaque);

            // 武将对白气泡
            var bubble = new VisualElement { pickingMode = PickingMode.Ignore };
            bubble.AddToClassList("recruit-bubble");
            bubble.Add(MakeLabel(bubbleText, "recruit-bubble-text"));
            col.Add(bubble);

            // 卷轴上沿暖金行楷标题
            var head = MakeLabel(headline, "recruit-headline");
            head.AddToClassList("recruit-xingkai");
            col.Add(head);

            // 古风卷轴面板
            var scrollBox = new VisualElement { pickingMode = PickingMode.Position };
            scrollBox.AddToClassList("recruit-scroll-box");

            var innerPanel = new VisualElement { pickingMode = PickingMode.Ignore };
            innerPanel.AddToClassList("recruit-scroll-panel");

            var mainLabel = MakeLabel(isAdvanced ? "十连必得紫将保底" : "十抽必得蓝将保底", "recruit-panel-main");
            innerPanel.Add(mainLabel);

            var subRow = new VisualElement { pickingMode = PickingMode.Ignore };
            subRow.AddToClassList("recruit-panel-sub-row");
            var tokenIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            tokenIcon.AddToClassList("recruit-token-icon");
            var subLabel = MakeLabel(isAdvanced ? "高级招募令" : "普通招募令", "recruit-panel-sub");
            var freePill = MakeLabel("本次免费", "recruit-free-pill");
            freePill.AddToClassList("player-hub-hidden");
            subRow.Add(tokenIcon);
            subRow.Add(subLabel);
            subRow.Add(freePill);
            innerPanel.Add(subRow);

            var lockLabel = MakeLabel(string.Empty, "recruit-lock-banner");
            lockLabel.AddToClassList("player-hub-hidden");
            innerPanel.Add(lockLabel);

            scrollBox.Add(innerPanel);

            var actionsRow = new VisualElement { pickingMode = PickingMode.Ignore };
            actionsRow.AddToClassList("recruit-actions-row");

            var widgets = new PoolWidgets
            {
                RootElement = col,
                MainLabel = mainLabel,
                SubLabel = subLabel,
                FreePill = freePill,
                LockLabel = lockLabel
            };

            widgets.SingleBtn = BuildDrawButton(
                isAdvanced ? "btnAdvancedSingle" : "btnNormalSingle",
                "单抽",
                isGold: false,
                isLeft: true,
                () => OnPoolDrawClicked(hall, widgets.SingleOffer),
                out widgets.SingleLabel,
                out widgets.SingleCostIcon,
                out widgets.SingleCost,
                out _);

            widgets.TenBtn = BuildDrawButton(
                isAdvanced ? "btnAdvancedTen" : "btnNormalTen",
                "十连抽",
                isGold: true,
                isLeft: false,
                () => OnPoolDrawClicked(hall, widgets.TenOffer),
                out widgets.TenLabel,
                out widgets.TenCostIcon,
                out widgets.TenCost,
                out widgets.TenDiscountBadge);

            actionsRow.Add(widgets.SingleBtn);
            actionsRow.Add(widgets.TenBtn);
            scrollBox.Add(actionsRow);
            col.Add(scrollBox);

            return widgets;
        }

        private static Button BuildDrawButton(
            string btnName,
            string title,
            bool isGold,
            bool isLeft,
            Action onClick,
            out Label label,
            out VisualElement costIcon,
            out Label costLabel,
            out Label discountBadge)
        {
            var btn = new Button(onClick) { name = btnName };
            btn.AddToClassList("recruit-draw-btn");
            if (isLeft) btn.AddToClassList("recruit-draw-btn--left");
            if (isGold) btn.AddToClassList("recruit-draw-btn--gold");

            label = new Label(title) { pickingMode = PickingMode.Ignore };
            label.AddToClassList("recruit-xingkai");
            label.AddToClassList("recruit-draw-label");
            btn.Add(label);

            var costWrap = new VisualElement { pickingMode = PickingMode.Ignore };
            costWrap.AddToClassList("recruit-draw-cost-wrap");
            costIcon = new VisualElement { pickingMode = PickingMode.Ignore };
            costIcon.AddToClassList("recruit-token-icon");
            costLabel = MakeLabel(isGold ? "10" : "1", "recruit-draw-cost");
            costWrap.Add(costIcon);
            costWrap.Add(costLabel);
            btn.Add(costWrap);

            discountBadge = MakeLabel("半价", "recruit-discount-badge");
            discountBadge.AddToClassList("player-hub-hidden");
            btn.Add(discountBadge);

            return btn;
        }

        private static VisualElement BuildVipPerkColumn(out Label titleLabel, out Label countLabel)
        {
            var col = new VisualElement { name = "recruitVipPerkCol", pickingMode = PickingMode.Ignore };
            col.AddToClassList("recruit-vip-col");

            var card = new VisualElement { pickingMode = PickingMode.Ignore };
            card.AddToClassList("recruit-vip-card");
            var inner = new VisualElement { pickingMode = PickingMode.Ignore };
            inner.AddToClassList("recruit-vip-card-inner");

            var crest = new VisualElement { pickingMode = PickingMode.Ignore };
            crest.AddToClassList("recruit-vip-crest");
            titleLabel = MakeLabel("贵族 15", "recruit-vip-title");
            var divider = new VisualElement { pickingMode = PickingMode.Ignore };
            divider.AddToClassList("recruit-vip-divider");
            var desc = MakeLabel("每日可以半\n价购买十连", "recruit-vip-desc");
            countLabel = MakeLabel("3次", "recruit-vip-count");

            inner.Add(crest);
            inner.Add(titleLabel);
            inner.Add(divider);
            inner.Add(desc);
            inner.Add(countLabel);
            card.Add(inner);
            col.Add(card);
            return col;
        }

        private VisualElement BuildOddsModal(out Label normalPityLabel, out Label advancedPityLabel, out Label vipRuleLabel)
        {
            var backdrop = new VisualElement { name = "recruitOddsModal", pickingMode = PickingMode.Position };
            backdrop.AddToClassList("recruit-modal-backdrop");
            backdrop.AddToClassList("player-hub-hidden");
            backdrop.RegisterCallback<ClickEvent>(evt => { if (evt.target == backdrop) CloseOddsModal(); });

            var win = new VisualElement { pickingMode = PickingMode.Position };
            win.AddToClassList("recruit-modal-window");

            var header = new VisualElement { pickingMode = PickingMode.Ignore };
            header.AddToClassList("recruit-modal-header");
            var title = MakeLabel("邀贤概率与规则说明", "recruit-modal-title");
            title.AddToClassList("recruit-xingkai");
            var closeBtn = new Button(CloseOddsModal) { name = "btnCloseOddsModal", text = "×" };
            closeBtn.AddToClassList("recruit-modal-close");
            header.Add(title);
            header.Add(closeBtn);
            win.Add(header);

            var body = new VisualElement { pickingMode = PickingMode.Ignore };
            body.AddToClassList("recruit-modal-body");

            var grid = new VisualElement { pickingMode = PickingMode.Ignore };
            grid.AddToClassList("recruit-odds-grid");

            // 左列：低级邀贤（严格对齐 gacha_pools.json）
            var leftCol = new VisualElement { pickingMode = PickingMode.Ignore };
            leftCol.AddToClassList("recruit-odds-col");
            leftCol.AddToClassList("recruit-odds-col--left");
            var leftHead = new VisualElement { pickingMode = PickingMode.Ignore };
            leftHead.AddToClassList("recruit-odds-col-head");
            var leftTitle = MakeLabel("低级邀贤", "recruit-odds-col-title");
            leftTitle.AddToClassList("recruit-xingkai");
            leftTitle.AddToClassList("recruit-odds-col-title--ordinary");
            normalPityLabel = MakeLabel(string.Empty, "recruit-odds-pity");
            leftHead.Add(leftTitle);
            leftHead.Add(normalPityLabel);
            leftCol.Add(leftHead);
            leftCol.Add(MakeOddsBarRow("蓝将（三星）", 12f, "12.00%", new Color(0.43f, 0.77f, 1f)));
            leftCol.Add(MakeOddsBarRow("绿将（二星）", 38f, "38.00%", new Color(0.48f, 0.90f, 0.50f)));
            leftCol.Add(MakeOddsBarRow("白将（一星）", 50f, "50.00%", new Color(0.84f, 0.86f, 0.89f)));
            leftCol.Add(MakeLabel("每 10 抽必得蓝将保底；支持免费首抽、普通招募令或铜钱（5万/次）招募。", "recruit-odds-desc"));
            grid.Add(leftCol);

            // 右列：高级邀贤（严格对齐 gacha_pools.json）
            var rightCol = new VisualElement { pickingMode = PickingMode.Ignore };
            rightCol.AddToClassList("recruit-odds-col");
            var rightHead = new VisualElement { pickingMode = PickingMode.Ignore };
            rightHead.AddToClassList("recruit-odds-col-head");
            var rightTitle = MakeLabel("高级邀贤", "recruit-odds-col-title");
            rightTitle.AddToClassList("recruit-xingkai");
            rightTitle.AddToClassList("recruit-odds-col-title--famed");
            advancedPityLabel = MakeLabel(string.Empty, "recruit-odds-pity");
            rightHead.Add(rightTitle);
            rightHead.Add(advancedPityLabel);
            rightCol.Add(rightHead);
            rightCol.Add(MakeOddsBarRow("红将（五星名将）", 4f, "0.30%", new Color(1f, 0.45f, 0.32f)));
            rightCol.Add(MakeOddsBarRow("紫将（四星良将）", 16f, "16.00%", new Color(0.83f, 0.61f, 1f)));
            rightCol.Add(MakeOddsBarRow("蓝将（三星武将）", 48.7f, "48.70%", new Color(0.43f, 0.77f, 1f)));
            rightCol.Add(MakeOddsBarRow("绿将（二星校尉）", 35f, "35.00%", new Color(0.48f, 0.90f, 0.50f)));
            rightCol.Add(MakeLabel("十连必出三星/紫将及以上保底，累计 200 抽硬保底必出红将；彩金武将由限定榜单产出（卡池概率 0%）。", "recruit-odds-desc"));
            grid.Add(rightCol);

            body.Add(grid);

            var rules = new VisualElement { pickingMode = PickingMode.Ignore };
            rules.AddToClassList("recruit-odds-rules");
            rules.Add(MakeLabel("通用规则与保底说明", "recruit-odds-rules-title"));
            rules.Add(MakeLabel("• 逐抽保底继承：两个招募池保底计数相互独立且永久累计，抽到对应或更高品阶武将后立即清零该档保底计数。", "recruit-odds-rule-line"));
            rules.Add(MakeLabel("• 重复武将转化：首次获得独立武将自动登记 1 星；重复获得同名武将时，自动返还 100 枚本将碎片用于升星。", "recruit-odds-rule-line"));
            vipRuleLabel = MakeLabel("• 贵族特权：每日可享半价购买高级邀贤十连特权。", "recruit-odds-rule-line");
            rules.Add(vipRuleLabel);
            body.Add(rules);

            win.Add(body);

            var footer = new VisualElement { pickingMode = PickingMode.Ignore };
            footer.AddToClassList("recruit-modal-footer");
            var okBtn = new Button(CloseOddsModal) { name = "btnOddsModalOk", text = "我知道了" };
            okBtn.AddToClassList("recruit-xingkai");
            okBtn.AddToClassList("recruit-modal-ok-btn");
            footer.Add(okBtn);
            win.Add(footer);

            backdrop.Add(win);
            return backdrop;
        }

        private static VisualElement MakeOddsBarRow(string nameText, float percentWidth, string pctText, Color color)
        {
            var row = new VisualElement { pickingMode = PickingMode.Ignore };
            row.AddToClassList("recruit-odds-row");

            var nameLabel = MakeLabel(nameText, "recruit-odds-name");
            nameLabel.style.color = color;
            row.Add(nameLabel);

            var track = new VisualElement { pickingMode = PickingMode.Ignore };
            track.AddToClassList("recruit-odds-track");
            var fill = new VisualElement { pickingMode = PickingMode.Ignore };
            fill.AddToClassList("recruit-odds-fill");
            fill.style.width = Length.Percent(Mathf.Clamp(percentWidth, 4f, 100f));
            fill.style.backgroundColor = color;
            track.Add(fill);
            row.Add(track);

            row.Add(MakeLabel(pctText, "recruit-odds-pct"));
            return row;
        }

        private VisualElement BuildConfirmModal(out Label confirmText, out Button okBtn, out Button cancelBtn)
        {
            var backdrop = new VisualElement { name = "recruitConfirmModal", pickingMode = PickingMode.Position };
            backdrop.AddToClassList("recruit-modal-backdrop");
            backdrop.AddToClassList("player-hub-hidden");
            backdrop.RegisterCallback<ClickEvent>(evt => { if (evt.target == backdrop) ClearConfirm(); });

            var win = new VisualElement { pickingMode = PickingMode.Position };
            win.AddToClassList("recruit-modal-window");
            win.AddToClassList("recruit-modal-window--compact");

            var header = new VisualElement { pickingMode = PickingMode.Ignore };
            header.AddToClassList("recruit-modal-header");
            var title = MakeLabel("确认招募", "recruit-modal-title");
            title.AddToClassList("recruit-xingkai");
            header.Add(title);
            win.Add(header);

            var body = new VisualElement { pickingMode = PickingMode.Ignore };
            body.AddToClassList("recruit-modal-body");
            confirmText = MakeLabel(string.Empty, "recruit-confirm-text");
            body.Add(confirmText);
            win.Add(body);

            var footer = new VisualElement { pickingMode = PickingMode.Ignore };
            footer.AddToClassList("recruit-modal-footer");
            cancelBtn = new Button(ClearConfirm) { name = "btnConfirmDrawCancel", text = "取消" };
            cancelBtn.AddToClassList("recruit-xingkai");
            cancelBtn.AddToClassList("recruit-modal-cancel-btn");
            okBtn = new Button(OnConfirmDraw) { name = "btnConfirmDrawOk", text = "确认招募" };
            okBtn.AddToClassList("recruit-xingkai");
            okBtn.AddToClassList("recruit-modal-ok-btn");
            footer.Add(cancelBtn);
            footer.Add(okBtn);
            win.Add(footer);

            backdrop.Add(win);
            return backdrop;
        }

        private VisualElement BuildShardsModal(out ListView shardList, out Label shardEmpty)
        {
            var backdrop = new VisualElement { name = "recruitShardsModal", pickingMode = PickingMode.Position };
            backdrop.AddToClassList("recruit-modal-backdrop");
            backdrop.AddToClassList("player-hub-hidden");
            backdrop.RegisterCallback<ClickEvent>(evt => { if (evt.target == backdrop) CloseShardsModal(); });

            var win = new VisualElement { pickingMode = PickingMode.Position };
            win.AddToClassList("recruit-modal-window");

            var header = new VisualElement { pickingMode = PickingMode.Ignore };
            header.AddToClassList("recruit-modal-header");
            var title = MakeLabel("将魂碎片合成", "recruit-modal-title");
            title.AddToClassList("recruit-xingkai");
            var closeBtn = new Button(CloseShardsModal) { name = "btnCloseShardsModal", text = "×" };
            closeBtn.AddToClassList("recruit-modal-close");
            header.Add(title);
            header.Add(closeBtn);
            win.Add(header);

            var body = new VisualElement { pickingMode = PickingMode.Ignore };
            body.AddToClassList("recruit-modal-body");
            shardList = new ListView(_shards, 60f, MakeShardRow, BindShardRow)
            {
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                selectionType = SelectionType.Single,
                unbindItem = UnbindShardRow
            };
            shardList.AddToClassList("recruit-shard-list");
            shardList.selectionChanged += OnShardSelectionChanged;
            var sv = shardList.Q<ScrollView>();
            if (sv != null)
            {
                sv.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                sv.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            shardEmpty = MakeLabel("暂无将魂碎片", "player-hub-empty");
            body.Add(shardList);
            body.Add(shardEmpty);
            win.Add(body);

            var footer = new VisualElement { pickingMode = PickingMode.Ignore };
            footer.AddToClassList("recruit-modal-footer");
            var okBtn = new Button(CloseShardsModal) { text = "关闭" };
            okBtn.AddToClassList("recruit-xingkai");
            okBtn.AddToClassList("recruit-modal-cancel-btn");
            footer.Add(okBtn);
            win.Add(footer);

            backdrop.Add(win);
            return backdrop;
        }

        private VisualElement BuildResultsOverlay(
            out Label subLabel,
            out VisualElement grid,
            out Button repeatBtn,
            out Button dismissBtn)
        {
            var overlay = new VisualElement { name = "recruitResultOverlay", pickingMode = PickingMode.Position };
            overlay.AddToClassList("recruit-results-overlay");
            overlay.AddToClassList("player-hub-hidden");

            var head = new VisualElement { pickingMode = PickingMode.Ignore };
            head.AddToClassList("recruit-results-head");
            var title = MakeLabel("招募结果", "recruit-results-title");
            title.AddToClassList("recruit-xingkai");
            subLabel = MakeLabel(string.Empty, "recruit-results-sub");
            head.Add(title);
            head.Add(subLabel);
            overlay.Add(head);

            grid = new VisualElement { name = "recruitResultsGrid", pickingMode = PickingMode.Ignore };
            grid.AddToClassList("recruit-results-grid");
            overlay.Add(grid);

            var actions = new VisualElement { pickingMode = PickingMode.Ignore };
            actions.AddToClassList("recruit-results-actions");
            repeatBtn = new Button(OnRepeatDrawClicked) { name = "btnRecruitRepeat", text = "再来一次" };
            repeatBtn.AddToClassList("recruit-xingkai");
            repeatBtn.AddToClassList("recruit-modal-cancel-btn");
            dismissBtn = new Button(DismissResults) { name = "btnRecruitDismiss", text = "确定" };
            dismissBtn.AddToClassList("recruit-xingkai");
            dismissBtn.AddToClassList("recruit-modal-ok-btn");
            actions.Add(repeatBtn);
            actions.Add(dismissBtn);
            overlay.Add(actions);

            return overlay;
        }

        // =====================================================================
        // 数据渲染
        // =====================================================================

        private void RenderPool(
            PoolWidgets w,
            RecruitHall hall,
            IReadOnlyList<RecruitOfferView> offers,
            RecruitPityView pity,
            long? tokenCount,
            bool unlocked,
            string lockReason,
            int vipHalfLeft)
        {
            w.SingleOffer = SelectPreferredOffer(offers, 1);
            w.TenOffer = SelectPreferredOffer(offers, 10);

            bool freeSingle = w.SingleOffer != null && w.SingleOffer.Payment == RecruitPayment.Free && w.SingleOffer.CanDraw;
            string tokenLabel = hall == RecruitHall.Advanced ? "高级招募令" : "普通招募令";
            string tokenPart = tokenCount.HasValue ? tokenLabel + " " + tokenCount.Value : tokenLabel;

            if (hall == RecruitHall.Normal)
            {
                if (freeSingle)
                {
                    w.MainLabel.text = "本次免费";
                    SetClass(w.MainLabel, "recruit-panel-main--free", true);
                    SetClass(w.MainLabel, "recruit-xingkai", true);
                }
                else
                {
                    SetClass(w.MainLabel, "recruit-panel-main--free", false);
                    SetClass(w.MainLabel, "recruit-xingkai", false);
                    if (pity != null)
                    {
                        int remain = Math.Max(1, 10 - pity.Blue);
                        w.MainLabel.text = "再抽 " + remain + " 次 必得蓝将";
                    }
                    else
                    {
                        w.MainLabel.text = "十抽必得蓝将";
                    }
                }

                w.SubLabel.text = pity != null ? tokenPart + " · 蓝将 " + pity.Blue + "/10" : tokenPart;
                SetClass(w.FreePill, "player-hub-hidden", true);
            }
            else
            {
                SetClass(w.MainLabel, "recruit-panel-main--free", false);
                SetClass(w.MainLabel, "recruit-xingkai", false);
                if (pity != null)
                {
                    int remain = Math.Max(1, 10 - pity.Purple);
                    w.MainLabel.text = "再抽 " + remain + " 次 必得武将";
                }
                else
                {
                    w.MainLabel.text = "十连必得紫将保底";
                }

                w.SubLabel.text = pity != null ? tokenPart + " · 红将 " + pity.Red + "/200" : tokenPart;
                SetClass(w.FreePill, "player-hub-hidden", !freeSingle);
            }

            SetClass(w.LockLabel, "player-hub-hidden", unlocked);
            w.LockLabel.text = unlocked ? string.Empty : (string.IsNullOrEmpty(lockReason) ? "高级邀贤暂未解锁" : lockReason);

            BindOfferButton(w.SingleBtn, w.SingleCostIcon, w.SingleCost, null, w.SingleOffer, unlocked, defaultCost: "1", showHalfBadge: false);
            BindOfferButton(w.TenBtn, w.TenCostIcon, w.TenCost, w.TenDiscountBadge, w.TenOffer, unlocked, defaultCost: "10", showHalfBadge: hall == RecruitHall.Advanced && vipHalfLeft > 0);
        }

        private static void BindOfferButton(
            Button btn,
            VisualElement costIcon,
            Label costLabel,
            Label discountBadge,
            RecruitOfferView offer,
            bool unlocked,
            string defaultCost,
            bool showHalfBadge)
        {
            if (discountBadge != null)
            {
                SetClass(discountBadge, "player-hub-hidden", !showHalfBadge || !unlocked);
            }

            if (offer == null)
            {
                btn.SetEnabled(false);
                SetClass(btn, "recruit-draw-btn--lack", false);
                SetClass(costIcon, "player-hub-hidden", false);
                SetClass(costLabel, "recruit-draw-cost--free", false);
                costLabel.text = defaultCost;
                return;
            }

            bool isFree = offer.Payment == RecruitPayment.Free;
            SetClass(costIcon, "player-hub-hidden", isFree);
            SetClass(costLabel, "recruit-draw-cost--free", isFree);
            costLabel.text = isFree ? "免费" : CompactCostText(offer);

            bool shortage = !offer.CanDraw && !string.IsNullOrEmpty(offer.UnavailableReason) && offer.UnavailableReason.Contains("不足");
            bool canClick = unlocked && (offer.CanDraw || shortage);
            btn.SetEnabled(canClick);
            SetClass(btn, "recruit-draw-btn--lack", unlocked && !offer.CanDraw);
        }

        private void UpdateOddsModalPity(RecruitPityView normalPity, RecruitPityView advancedPity, int vipLv, int halfLeft)
        {
            _oddsNormalPityLabel.text = normalPity != null ? "蓝将保底：" + normalPity.Blue + " / 10" : string.Empty;
            _oddsAdvancedPityLabel.text = advancedPity != null
                ? "紫将：" + advancedPity.Purple + "/10 · 红将：" + advancedPity.Red + "/200"
                : string.Empty;
            _oddsVipRuleLabel.text = "• 贵族 " + vipLv + " 特权：每日可享半价购买高级邀贤十连（当前剩余 " + halfLeft + " 次）。";
        }

        private void RenderResultsGrid(IReadOnlyList<RecruitCardView> cards, RecruitHall hall)
        {
            _resultsGrid.Clear();
            if (cards == null || cards.Count == 0)
            {
                _resultsSubLabel.text = string.Empty;
                return;
            }

            _resultsSubLabel.text = FormatHall(hall) + " · " + (cards.Count >= 10 ? "十连抽" : "单抽");
            for (int i = 0; i < cards.Count; i++)
            {
                var c = cards[i];
                if (c == null) continue;

                var cardEl = new VisualElement { pickingMode = PickingMode.Ignore };
                cardEl.AddToClassList("recruit-card");
                cardEl.AddToClassList(QualityClass(c.Quality));

                var frame = new VisualElement { pickingMode = PickingMode.Ignore };
                frame.AddToClassList("recruit-card-frame");

                var avatar = new VisualElement { pickingMode = PickingMode.Ignore };
                avatar.AddToClassList("recruit-card-avatar");
                if (c.GeneralId > 0) GeneralPortraitView.ApplyRosterAvatar(avatar, c.GeneralId);
                frame.Add(avatar);

                if (!string.IsNullOrEmpty(c.Quality))
                {
                    frame.Add(MakeLabel(c.Quality, "recruit-card-quality"));
                }

                if (c.IsNew)
                {
                    var tag = MakeLabel("新将", "recruit-card-tag");
                    tag.AddToClassList("recruit-card-tag--new");
                    frame.Add(tag);
                }
                else if (c.Shards > 0)
                {
                    var tag = MakeLabel("碎片×" + c.Shards, "recruit-card-tag");
                    tag.AddToClassList("recruit-card-tag--shard");
                    frame.Add(tag);
                }

                cardEl.Add(frame);
                cardEl.Add(MakeLabel(string.IsNullOrEmpty(c.Name) ? "武将#" + c.GeneralId : c.Name, "recruit-card-name"));
                _resultsGrid.Add(cardEl);
            }
        }

        private void RenderShards(IReadOnlyList<RecruitShardView> source)
        {
            var sv = _shardList.Q<ScrollView>();
            var scroll = sv != null ? sv.scrollOffset : default;
            _shards.Clear();
            int synthCount = 0;
            if (source != null)
            {
                for (int i = 0; i < source.Count; i++)
                {
                    if (source[i] == null) continue;
                    _shards.Add(source[i]);
                    if (source[i].CanSynthesize) synthCount++;
                }
            }
            _shards.Sort(CompareShards);

            _shardsBtn.text = synthCount > 0 ? "将魂碎片 (" + synthCount + "可合)" : "将魂碎片";
            SetClass(_shardsBtn, "recruit-tool-btn--highlight", synthCount > 0);

            bool hasAny = _shards.Count > 0;
            SetClass(_shardList, "player-hub-hidden", !hasAny);
            SetClass(_shardEmpty, "player-hub-hidden", hasAny);
            _shardList.Rebuild();

            int selectedIndex = -1;
            if (_selectedShardId.HasValue)
            {
                for (int i = 0; i < _shards.Count; i++)
                    if (_shards[i].GeneralId == _selectedShardId.Value) { selectedIndex = i; break; }
            }
            if (selectedIndex >= 0) _shardList.SetSelectionWithoutNotify(new[] { selectedIndex });
            else { _shardList.ClearSelection(); _selectedShardId = null; }
            if (sv != null) sv.scrollOffset = scroll;
        }

        private VisualElement MakeShardRow()
        {
            var row = new VisualElement();
            row.AddToClassList("player-hub-row");
            var info = new VisualElement();
            var name = new Label { name = "n" };
            var detail = MakeLabel(string.Empty, "player-hub-caption");
            detail.name = "d";
            info.Add(name);
            info.Add(detail);
            var btn = new Button(() => OnSynthesizeClicked(row)) { text = "合成" };
            btn.AddToClassList("player-hub-button");
            row.Add(info);
            row.Add(btn);
            return row;
        }

        private void BindShardRow(VisualElement el, int index)
        {
            if (index < 0 || index >= _shards.Count) return;
            var s = _shards[index];
            el.userData = s;
            el.Q<Label>("n").text = string.IsNullOrEmpty(s.Name) ? "武将#" + s.GeneralId : s.Name;
            string prog = s.Required > 0 ? s.Quantity + "/" + s.Required : s.Quantity.ToString();
            el.Q<Label>("d").text = !s.CanSynthesize && !string.IsNullOrEmpty(s.UnavailableReason) ? prog + " · " + s.UnavailableReason : prog;
            var btn = el.Q<Button>();
            btn.SetEnabled(s.CanSynthesize);
            SetClass(btn, "player-hub-button--primary", s.CanSynthesize);
        }

        private static void UnbindShardRow(VisualElement el, int index) => el.userData = null;

        // =====================================================================
        // 交互响应
        // =====================================================================

        private void OnPoolDrawClicked(RecruitHall hall, RecruitOfferView offer)
        {
            if (_disposed || _isPending || offer == null) return;

            if (_state != null && _state.Hall != hall)
            {
                HallSelected?.Invoke(hall);
            }

            if (!offer.CanDraw)
            {
                if (!string.IsNullOrEmpty(offer.UnavailableReason))
                    BlockedActionClicked?.Invoke(offer.UnavailableReason);
                return;
            }

            if (offer.Payment == RecruitPayment.Free || offer.Payment == RecruitPayment.Token)
            {
                ClearConfirm();
                _lastDrawHall = hall;
                _lastDrawCount = offer.Count;
                DrawRequested?.Invoke(new RecruitDrawIntent(hall, offer.Count, offer.Payment, offer.Tutorial));
                return;
            }

            _confirmHall = hall;
            _confirmOffer = offer;
            _confirmText.text = "确认进行 " + FormatHall(hall) + " " + FormatCount(offer.Count) + "？\n消耗：" + FormatCost(offer);
            SetClass(_confirmBackdrop, "player-hub-hidden", false);
        }

        private void OnConfirmDraw()
        {
            if (_disposed || _isPending || _confirmOffer == null || !_confirmOffer.CanDraw) return;
            var intent = new RecruitDrawIntent(_confirmHall, _confirmOffer.Count, _confirmOffer.Payment, _confirmOffer.Tutorial);
            _lastDrawHall = _confirmHall;
            _lastDrawCount = _confirmOffer.Count;
            ClearConfirm();
            DrawRequested?.Invoke(intent);
        }

        private void OnRepeatDrawClicked()
        {
            if (_disposed || _isPending) return;
            var pool = _lastDrawHall == RecruitHall.Advanced ? _advancedPool : _normalPool;
            var offer = _lastDrawCount >= 10 ? pool.TenOffer : pool.SingleOffer;
            if (offer == null) return;
            SetClass(_resultsOverlay, "player-hub-hidden", true);
            OnPoolDrawClicked(_lastDrawHall, offer);
        }

        private void OnSummonVfxCompleted()
        {
            if (_disposed) return;
            SetClass(_resultsOverlay, "player-hub-hidden", false);
        }

        private void DismissResults()
        {
            if (_disposed) return;
            SetClass(_resultsOverlay, "player-hub-hidden", true);
        }

        public void OpenOddsModal()
        {
            if (_disposed || _isPending) return;
            SetClass(_oddsBackdrop, "player-hub-hidden", false);
        }

        private void CloseOddsModal() => SetClass(_oddsBackdrop, "player-hub-hidden", true);

        private void OpenShardsModal()
        {
            if (_disposed || _isPending) return;
            SetClass(_shardsBackdrop, "player-hub-hidden", false);
        }

        private void CloseShardsModal() => SetClass(_shardsBackdrop, "player-hub-hidden", true);

        private void ClearConfirm()
        {
            _confirmOffer = null;
            _confirmText.text = string.Empty;
            SetClass(_confirmBackdrop, "player-hub-hidden", true);
        }

        private void HideStatusBanner()
        {
            SetClass(_statusBanner, "player-hub-hidden", true);
            SetClass(_statusBanner, "recruit-status-banner--error", false);
            SetClass(_retryBtn, "player-hub-hidden", true);
        }

        private void OnCloseClicked()
        {
            if (!_disposed) CloseRequested?.Invoke();
        }

        private void OnRetryClicked()
        {
            if (!_disposed && !_isPending) RetryRequested?.Invoke();
        }

        private void OnShardSelectionChanged(IEnumerable<object> items)
        {
            if (_disposed) return;
            foreach (var item in items)
            {
                if (item is RecruitShardView s) { _selectedShardId = s.GeneralId; return; }
            }
        }

        private void OnSynthesizeClicked(VisualElement row)
        {
            var s = row.userData as RecruitShardView;
            if (_disposed || _isPending || s == null || !s.CanSynthesize) return;
            SynthesizeRequested?.Invoke(s.GeneralId);
        }

        // =====================================================================
        // 工具函数
        // =====================================================================

        private static RecruitOfferView SelectPreferredOffer(IReadOnlyList<RecruitOfferView> offers, int count)
        {
            if (offers == null || offers.Count == 0) return null;

            RecruitOfferView fallback = null;
            int bestScore = int.MinValue;
            for (int i = 0; i < offers.Count; i++)
            {
                var o = offers[i];
                if (o == null || o.Count != count) continue;

                int score = 0;
                if (o.CanDraw) score += 100;
                if (o.Payment == RecruitPayment.Free) score += 50;
                else if (o.Tutorial.HasValue) score += 40;
                else if (o.Payment == RecruitPayment.Token) score += 30;
                else score += 10;

                if (score > bestScore)
                {
                    bestScore = score;
                    fallback = o;
                }
            }
            return fallback;
        }

        private static RecruitVfxQuality ResolveHighestQuality(IReadOnlyList<RecruitCardView> cards)
        {
            var best = RecruitVfxQuality.White;
            if (cards == null) return best;

            for (int i = 0; i < cards.Count; i++)
            {
                var c = cards[i];
                if (c == null) continue;
                var q = ParseQuality(c.Quality);
                if (q > best) best = q;
            }
            return best;
        }

        private static RecruitVfxQuality ParseQuality(string quality)
        {
            if (string.IsNullOrEmpty(quality)) return RecruitVfxQuality.Blue;
            if (quality.Contains("红") || quality.Contains("金") || quality.IndexOf("red", StringComparison.OrdinalIgnoreCase) >= 0 || quality.IndexOf("gold", StringComparison.OrdinalIgnoreCase) >= 0)
                return RecruitVfxQuality.Red;
            if (quality.Contains("紫") || quality.IndexOf("purple", StringComparison.OrdinalIgnoreCase) >= 0)
                return RecruitVfxQuality.Purple;
            if (quality.Contains("蓝") || quality.IndexOf("blue", StringComparison.OrdinalIgnoreCase) >= 0)
                return RecruitVfxQuality.Blue;
            if (quality.Contains("绿") || quality.IndexOf("green", StringComparison.OrdinalIgnoreCase) >= 0)
                return RecruitVfxQuality.Green;
            return RecruitVfxQuality.White;
        }

        private static string QualityClass(string quality)
        {
            if (string.IsNullOrEmpty(quality)) return "recruit-card--blue";
            if (quality.Contains("金") || quality.IndexOf("gold", StringComparison.OrdinalIgnoreCase) >= 0) return "recruit-card--gold";
            if (quality.Contains("红") || quality.IndexOf("red", StringComparison.OrdinalIgnoreCase) >= 0) return "recruit-card--red";
            if (quality.Contains("紫") || quality.IndexOf("purple", StringComparison.OrdinalIgnoreCase) >= 0) return "recruit-card--purple";
            if (quality.Contains("蓝") || quality.IndexOf("blue", StringComparison.OrdinalIgnoreCase) >= 0) return "recruit-card--blue";
            if (quality.Contains("绿") || quality.IndexOf("green", StringComparison.OrdinalIgnoreCase) >= 0) return "recruit-card--green";
            return "recruit-card--white";
        }

        private static string CompactCostText(RecruitOfferView o)
        {
            if (o.Payment == RecruitPayment.Token) return o.Count.ToString();
            if (!string.IsNullOrEmpty(o.CostText))
            {
                int dot = o.CostText.IndexOf('·');
                return dot > 0 ? o.CostText.Substring(0, dot).Trim() : o.CostText;
            }
            return FormatPayment(o.Payment);
        }

        private static int CompareShards(RecruitShardView a, RecruitShardView b)
        {
            int c = b.CanSynthesize.CompareTo(a.CanSynthesize);
            if (c != 0) return c;
            c = b.Quantity.CompareTo(a.Quantity);
            if (c != 0) return c;
            c = a.GeneralId.CompareTo(b.GeneralId);
            return c != 0 ? c : string.CompareOrdinal(a.Name, b.Name);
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

        private static string FormatHall(RecruitHall h) => h == RecruitHall.Advanced ? "高级邀贤" : "低级邀贤";
        private static string FormatCount(int count) => count == 1 ? "单抽" : count + "连抽";
        private static string FormatCost(RecruitOfferView o) => string.IsNullOrEmpty(o.CostText) ? FormatPayment(o.Payment) : o.CostText;
        private static string FormatPayment(RecruitPayment p)
        {
            switch (p)
            {
                case RecruitPayment.Token: return "招募令";
                case RecruitPayment.Copper: return "铜钱";
                case RecruitPayment.Gold: return "元宝";
                default: return "免费";
            }
        }
    }
}
