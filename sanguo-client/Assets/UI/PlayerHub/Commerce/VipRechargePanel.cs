using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Commerce
{
    public enum VipRechargeTab
    {
        Recharge,
        Privilege,
        MonthlyCard
    }

    public sealed class VipRechargePackView
    {
        public string Id { get; set; }
        public string Title { get; set; }
        public string BonusLabel { get; set; }
        public string BonusValue { get; set; }
        public string PriceLabel { get; set; }
        public bool CanExecute { get; set; }
        public string ActionKind { get; set; }
        public string ActionKey { get; set; }
        public long ActionCount { get; set; }
        public string UnavailableReason { get; set; }
    }

    public sealed class VipGiftBoxView
    {
        public string Title { get; set; }
        public IReadOnlyList<PlayerHubReward> Rewards { get; set; }
        public string OriginalPriceText { get; set; }
        public string CurrentPriceText { get; set; }
        public string ButtonText { get; set; }
        public bool CanExecute { get; set; }
        public string ActionKind { get; set; }
        public string ActionKey { get; set; }
        public int Tier { get; set; }
    }

    public sealed class VipTierPrivilegeView
    {
        public int Level { get; set; }
        public IReadOnlyList<string> Bullets { get; set; }
        public VipGiftBoxView SpecialOffer { get; set; }
        public VipGiftBoxView FreeGift { get; set; }
    }

    public sealed class VipMonthlyCardView
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string StatusText { get; set; }
        public string PriceText { get; set; }
        public IReadOnlyList<string> Perks { get; set; }
        public string ButtonText { get; set; }
        public bool CanExecute { get; set; }
        public string ActionKind { get; set; }
        public string ActionKey { get; set; }
    }

    public sealed class VipRechargeViewState
    {
        public VipRechargeTab ActiveTab { get; set; }
        public int CurrentVipLevel { get; set; }
        public int ViewingVipLevel { get; set; }
        public int MaxVipLevel { get; set; }
        public long CurrentVipExp { get; set; }
        public long NextVipExp { get; set; }
        public string ProgressHintText { get; set; }
        public string WalletText { get; set; }
        public string StatusText { get; set; }
        public IReadOnlyList<VipRechargePackView> Packs { get; set; }
        public VipTierPrivilegeView Privilege { get; set; }
        public IReadOnlyList<VipMonthlyCardView> MonthlyCards { get; set; }
    }

    public readonly struct VipRechargeIntent
    {
        public string Kind { get; }
        public string Key { get; }
        public int Tier { get; }
        public long Count { get; }

        public VipRechargeIntent(string kind, string key, int tier = 0, long count = 1)
        {
            Kind = kind;
            Key = key;
            Tier = tier;
            Count = count;
        }
    }

    /// <summary>
    /// 贵族特权与元宝充值专属弹窗（严格对标图 2「充值」与图 3「贵族特权」）：
    /// 左侧竖排 3 枚菱形挂饰标签（充值 / 特权 / 月卡）+ 顶部皇冠红绸标题 + 贵族经验进度条。
    /// </summary>
    public sealed class VipRechargePanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoVipRecharge";

        private readonly VisualElement _overlay;
        private readonly Button _tabRecharge;
        private readonly Button _tabPrivilege;
        private readonly Button _tabMonthly;
        private readonly Label _titleLabel;
        private readonly Button _closeButton;
        private readonly Label _vipLevelLabel;
        private readonly VisualElement _expFill;
        private readonly Label _expText;
        private readonly Label _progressHintLabel;
        private readonly Label _walletLabel;
        private readonly Label _statusBanner;

        private readonly VisualElement _rechargePage;
        private readonly ScrollView _rechargeScroll;
        private readonly VisualElement _rechargeRow;

        private readonly VisualElement _privilegePage;
        private readonly Button _prevVipBtn;
        private readonly Button _nextVipBtn;
        private readonly Label _privBannerText;
        private readonly ScrollView _privListScroll;
        private readonly VisualElement _privListHost;
        private readonly VisualElement _specialGiftHost;
        private readonly VisualElement _freeGiftHost;

        private readonly VisualElement _monthlyPage;
        private readonly VisualElement _monthlyRow;

        private VipRechargeViewState _state;
        private bool _pending;
        private bool _disposed;

        public event Action CloseRequested;
        public event Action<VipRechargeTab> TabSelected;
        public event Action<int> ViewingVipChanged;
        public event Action<VipRechargeIntent> ActionRequested;

        public static VipRechargePanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            return new VipRechargePanel(host);
        }

        private VipRechargePanel(VisualElement host)
        {
            _overlay = new VisualElement { name = "vipRechargeOverlay" };
            _overlay.AddToClassList("vip-overlay");
            var styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            if (styleSheet != null) _overlay.styleSheets.Add(styleSheet);

            var shell = new VisualElement { name = "vipRechargeShell" };
            shell.AddToClassList("vip-shell");

            // 左侧竖排 3 枚菱形导航（充值 / 特权 / 月卡）
            var navRail = new VisualElement { name = "vipNavRail" };
            navRail.AddToClassList("vip-nav-rail");
            _tabRecharge = CreateTab("vipTabRecharge", "充值", VipRechargeTab.Recharge);
            _tabPrivilege = CreateTab("vipTabPrivilege", "特权", VipRechargeTab.Privilege);
            _tabMonthly = CreateTab("vipTabMonthly", "月卡", VipRechargeTab.MonthlyCard);
            navRail.Add(_tabRecharge);
            navRail.Add(_tabPrivilege);
            navRail.Add(_tabMonthly);
            shell.Add(navRail);

            // 主窗口
            var window = new VisualElement { name = "vipRechargeWindow" };
            window.AddToClassList("vip-window");

            var header = new VisualElement();
            header.AddToClassList("vip-header");
            var ribbon = new VisualElement();
            ribbon.AddToClassList("vip-ribbon");
            _titleLabel = CreateLabel("充值", "vip-ribbon-title");
            _titleLabel.name = "vipRechargeTitle";
            ribbon.Add(_titleLabel);
            header.Add(ribbon);

            _closeButton = new Button(() => CloseRequested?.Invoke()) { name = "vipRechargeClose", text = "×" };
            _closeButton.AddToClassList("vip-close-btn");
            header.Add(_closeButton);
            window.Add(header);

            // 顶部贵族经验进度条
            var progressRow = new VisualElement();
            progressRow.AddToClassList("vip-progress-bar-row");
            var progressLeft = new VisualElement();
            progressLeft.AddToClassList("vip-progress-left");
            _vipLevelLabel = CreateLabel("贵族 0", "vip-progress-level");
            _vipLevelLabel.name = "vipCurrentLevelLabel";
            progressLeft.Add(_vipLevelLabel);

            var expTrack = new VisualElement();
            expTrack.AddToClassList("vip-exp-track");
            _expFill = new VisualElement();
            _expFill.AddToClassList("vip-exp-fill");
            _expText = CreateLabel("0/60", "vip-exp-text");
            expTrack.Add(_expFill);
            expTrack.Add(_expText);
            progressLeft.Add(expTrack);

            _progressHintLabel = CreateLabel(string.Empty, "vip-progress-hint");
            progressLeft.Add(_progressHintLabel);
            progressRow.Add(progressLeft);

            _walletLabel = CreateLabel(string.Empty, "vip-wallet-summary");
            progressRow.Add(_walletLabel);
            window.Add(progressRow);

            _statusBanner = CreateLabel(string.Empty, "vip-status-banner");
            _statusBanner.AddToClassList("vip-hidden");
            window.Add(_statusBanner);

            var body = new VisualElement();
            body.AddToClassList("vip-body");

            // 页签 1：充值（横向卡片）
            _rechargePage = new VisualElement { name = "vipRechargePage" };
            _rechargePage.style.flexGrow = 1f;
            _rechargePage.style.minHeight = 0f;
            _rechargePage.style.flexDirection = FlexDirection.Column;

            _rechargeScroll = new ScrollView(ScrollViewMode.Horizontal)
            {
                name = "vipRechargeScroll",
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            _rechargeScroll.AddToClassList("vip-recharge-scroll");
            _rechargeRow = new VisualElement { name = "vipRechargeRow" };
            _rechargeRow.AddToClassList("vip-recharge-row");
            _rechargeScroll.Add(_rechargeRow);
            _rechargePage.Add(_rechargeScroll);

            var footer = new VisualElement();
            footer.AddToClassList("vip-recharge-footer");
            footer.Add(CreateLabel("◆ 月卡与特权可同时生效", "vip-footer-note"));
            footer.Add(CreateLabel("◆ 充值比例：1元 = 10龙璧（1龙璧可兑换1元宝）", "vip-footer-note"));
            _rechargePage.Add(footer);
            body.Add(_rechargePage);

            // 页签 2：贵族特权（左右双栏 + 双礼包）
            _privilegePage = new VisualElement { name = "vipPrivilegePage" };
            _privilegePage.AddToClassList("vip-priv-shell");
            _prevVipBtn = new Button(() => StepVip(-1)) { name = "vipPrevLevelBtn", text = "<" };
            _prevVipBtn.AddToClassList("vip-arrow-btn");
            _nextVipBtn = new Button(() => StepVip(1)) { name = "vipNextLevelBtn", text = ">" };
            _nextVipBtn.AddToClassList("vip-arrow-btn");

            var privCenter = new VisualElement();
            privCenter.AddToClassList("vip-priv-center");

            var privLeft = new VisualElement();
            privLeft.AddToClassList("vip-priv-left");
            var privBanner = new VisualElement();
            privBanner.AddToClassList("vip-priv-banner");
            _privBannerText = CreateLabel("贵族 1 等级特权", "vip-priv-banner-text");
            privBanner.Add(_privBannerText);
            privLeft.Add(privBanner);

            _privListScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            _privListScroll.AddToClassList("vip-priv-list-scroll");
            _privListHost = new VisualElement();
            _privListScroll.Add(_privListHost);
            privLeft.Add(_privListScroll);

            var privRight = new VisualElement();
            privRight.AddToClassList("vip-priv-right");
            _specialGiftHost = new VisualElement();
            _specialGiftHost.AddToClassList("vip-gift-card");
            _freeGiftHost = new VisualElement();
            _freeGiftHost.AddToClassList("vip-gift-card");
            privRight.Add(_specialGiftHost);
            privRight.Add(_freeGiftHost);

            privCenter.Add(privLeft);
            privCenter.Add(privRight);
            _privilegePage.Add(_prevVipBtn);
            _privilegePage.Add(privCenter);
            _privilegePage.Add(_nextVipBtn);
            body.Add(_privilegePage);

            // 页签 3：月卡
            _monthlyPage = new VisualElement { name = "vipMonthlyPage" };
            _monthlyPage.style.flexGrow = 1f;
            _monthlyRow = new VisualElement();
            _monthlyRow.AddToClassList("vip-cards-row");
            _monthlyPage.Add(_monthlyRow);
            body.Add(_monthlyPage);

            window.Add(body);
            shell.Add(window);
            _overlay.Add(shell);
            host.Add(_overlay);
            UiScrollDragHelper.AttachAllInSubtree(_overlay);
        }

        public void ShowLoading(string message = null)
        {
            if (_disposed) return;
            ShowBanner(string.IsNullOrWhiteSpace(message) ? "正在读取贵族与充值信息…" : message);
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            ShowBanner(string.IsNullOrWhiteSpace(message) ? "读取失败，请重试。" : message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _pending = pending;
            if (pending && !string.IsNullOrWhiteSpace(message)) ShowBanner(message);
        }

        public void Show(VipRechargeViewState state)
        {
            if (_disposed || state == null) return;
            _state = state;

            _titleLabel.text = state.ActiveTab switch
            {
                VipRechargeTab.Privilege => "贵族特权",
                VipRechargeTab.MonthlyCard => "月卡特权",
                _ => "充值"
            };
            _tabRecharge.EnableInClassList("vip-nav-diamond--active", state.ActiveTab == VipRechargeTab.Recharge);
            _tabPrivilege.EnableInClassList("vip-nav-diamond--active", state.ActiveTab == VipRechargeTab.Privilege);
            _tabMonthly.EnableInClassList("vip-nav-diamond--active", state.ActiveTab == VipRechargeTab.MonthlyCard);

            _vipLevelLabel.text = $"贵族 {state.CurrentVipLevel}";
            float ratio = state.NextVipExp > 0 ? Mathf.Clamp01((float)state.CurrentVipExp / state.NextVipExp) : 1f;
            _expFill.style.width = Length.Percent(ratio * 100f);
            _expText.text = state.NextVipExp > 0 ? $"{state.CurrentVipExp}/{state.NextVipExp}" : $"{state.CurrentVipExp}/{state.CurrentVipExp}";
            _progressHintLabel.text = state.ProgressHintText ?? string.Empty;
            _walletLabel.text = state.WalletText ?? string.Empty;

            if (!string.IsNullOrWhiteSpace(state.StatusText)) ShowBanner(state.StatusText);
            else _statusBanner.AddToClassList("vip-hidden");

            _rechargePage.EnableInClassList("vip-hidden", state.ActiveTab != VipRechargeTab.Recharge);
            _privilegePage.EnableInClassList("vip-hidden", state.ActiveTab != VipRechargeTab.Privilege);
            _monthlyPage.EnableInClassList("vip-hidden", state.ActiveTab != VipRechargeTab.MonthlyCard);

            RenderRechargePacks(state.Packs);
            RenderPrivilege(state);
            RenderMonthlyCards(state.MonthlyCards);
            UiScrollDragHelper.AttachAllInSubtree(_overlay);
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _overlay.RemoveFromHierarchy();
            CloseRequested = null;
            TabSelected = null;
            ViewingVipChanged = null;
            ActionRequested = null;
        }

        private Button CreateTab(string name, string text, VipRechargeTab tab)
        {
            var btn = new Button(() => { if (!_disposed && !_pending) TabSelected?.Invoke(tab); }) { name = name, text = text };
            btn.AddToClassList("vip-nav-diamond");
            return btn;
        }

        private void StepVip(int delta)
        {
            if (_disposed || _pending || _state == null) return;
            int max = Math.Max(1, _state.MaxVipLevel);
            int next = Mathf.Clamp(_state.ViewingVipLevel + delta, 1, max);
            if (next != _state.ViewingVipLevel) ViewingVipChanged?.Invoke(next);
        }

        private void RenderRechargePacks(IReadOnlyList<VipRechargePackView> packs)
        {
            _rechargeRow.Clear();
            if (packs == null) return;
            for (int i = 0; i < packs.Count; i++)
            {
                var pack = packs[i];
                var card = new VisualElement { name = "vipPack_" + pack.Id };
                card.AddToClassList("vip-pack-card");

                var hdr = new VisualElement();
                hdr.AddToClassList("vip-pack-header");
                hdr.Add(CreateLabel(pack.Title ?? string.Empty, "vip-pack-title"));
                card.Add(hdr);

                var bonusBox = new VisualElement();
                bonusBox.AddToClassList("vip-pack-bonus-box");
                if (!string.IsNullOrWhiteSpace(pack.BonusLabel))
                    bonusBox.Add(CreateLabel(pack.BonusLabel, "vip-pack-bonus-title"));
                if (!string.IsNullOrWhiteSpace(pack.BonusValue))
                    bonusBox.Add(CreateLabel(pack.BonusValue, "vip-pack-bonus-val"));
                card.Add(bonusBox);

                var iconWrap = new VisualElement();
                iconWrap.AddToClassList("vip-pack-icon-wrap");
                var icon = new VisualElement();
                icon.AddToClassList("vip-pack-icon");
                iconWrap.Add(icon);
                card.Add(iconWrap);

                var priceBtn = new Button(() =>
                {
                    if (_disposed || _pending) return;
                    ActionRequested?.Invoke(new VipRechargeIntent(pack.ActionKind, pack.ActionKey, 0, pack.ActionCount));
                })
                {
                    text = pack.PriceLabel ?? "充值"
                };
                priceBtn.AddToClassList("vip-pack-price-btn");
                priceBtn.SetEnabled(!_pending && pack.CanExecute);
                if (!pack.CanExecute && !string.IsNullOrWhiteSpace(pack.UnavailableReason))
                    priceBtn.tooltip = pack.UnavailableReason;
                card.Add(priceBtn);

                _rechargeRow.Add(card);
            }
        }

        private void RenderPrivilege(VipRechargeViewState state)
        {
            var priv = state.Privilege;
            _prevVipBtn.SetEnabled(!_pending && state.ViewingVipLevel > 1);
            _nextVipBtn.SetEnabled(!_pending && state.ViewingVipLevel < Math.Max(1, state.MaxVipLevel));

            _privListHost.Clear();
            _specialGiftHost.Clear();
            _freeGiftHost.Clear();
            if (priv == null) return;

            _privBannerText.text = $"贵族 {priv.Level} 等级特权";
            if (priv.Bullets != null)
            {
                for (int i = 0; i < priv.Bullets.Count; i++)
                {
                    _privListHost.Add(CreateLabel("◆ " + priv.Bullets[i], "vip-priv-bullet"));
                }
            }

            RenderGiftBox(_specialGiftHost, priv.SpecialOffer);
            RenderGiftBox(_freeGiftHost, priv.FreeGift);
        }

        private void RenderGiftBox(VisualElement host, VipGiftBoxView box)
        {
            if (box == null)
            {
                host.Add(CreateLabel("该等级暂无礼包", "vip-gift-orig"));
                return;
            }

            host.Add(CreateLabel(box.Title ?? string.Empty, "vip-gift-title"));
            var itemsRow = new VisualElement();
            itemsRow.AddToClassList("vip-gift-items-row");
            if (box.Rewards != null)
            {
                for (int i = 0; i < box.Rewards.Count; i++)
                {
                    var reward = box.Rewards[i];
                    var chip = new VisualElement();
                    chip.AddToClassList("vip-gift-chip");
                    var ic = new VisualElement();
                    ic.AddToClassList("vip-gift-chip-icon");
                    chip.Add(ic);
                    chip.Add(CreateLabel($"{reward.Name} ×{reward.Quantity:N0}", "vip-gift-chip-text"));
                    itemsRow.Add(chip);
                }
            }
            host.Add(itemsRow);

            var footer = new VisualElement();
            footer.AddToClassList("vip-gift-footer");
            var prices = new VisualElement();
            prices.AddToClassList("vip-gift-prices");
            if (!string.IsNullOrWhiteSpace(box.OriginalPriceText))
                prices.Add(CreateLabel(box.OriginalPriceText, "vip-gift-orig"));
            if (!string.IsNullOrWhiteSpace(box.CurrentPriceText))
                prices.Add(CreateLabel(box.CurrentPriceText, "vip-gift-now"));
            footer.Add(prices);

            var cta = new Button(() =>
            {
                if (_disposed || _pending || !box.CanExecute) return;
                ActionRequested?.Invoke(new VipRechargeIntent(box.ActionKind, box.ActionKey, box.Tier, 1));
            })
            {
                text = box.ButtonText ?? "领取"
            };
            cta.AddToClassList("vip-gift-cta");
            cta.SetEnabled(!_pending && box.CanExecute);
            footer.Add(cta);
            host.Add(footer);
        }

        private void RenderMonthlyCards(IReadOnlyList<VipMonthlyCardView> cards)
        {
            _monthlyRow.Clear();
            if (cards == null) return;
            for (int i = 0; i < cards.Count; i++)
            {
                var c = cards[i];
                var card = new VisualElement();
                card.AddToClassList("vip-month-card");

                var top = new VisualElement();
                top.Add(CreateLabel(c.Name ?? string.Empty, "vip-month-title"));
                top.Add(CreateLabel(c.StatusText ?? "未生效", "vip-month-status"));
                if (c.Perks != null)
                {
                    for (int k = 0; k < c.Perks.Count; k++)
                        top.Add(CreateLabel("◆ " + c.Perks[k], "vip-month-desc"));
                }
                card.Add(top);

                var bottom = new VisualElement();
                bottom.AddToClassList("vip-gift-footer");
                bottom.Add(CreateLabel(c.PriceText ?? string.Empty, "vip-gift-now"));
                var btn = new Button(() =>
                {
                    if (_disposed || _pending || !c.CanExecute) return;
                    ActionRequested?.Invoke(new VipRechargeIntent(c.ActionKind, c.ActionKey, 0, 1));
                })
                {
                    text = c.ButtonText ?? "开通"
                };
                btn.AddToClassList("vip-gift-cta");
                btn.SetEnabled(!_pending && c.CanExecute);
                bottom.Add(btn);
                card.Add(bottom);

                _monthlyRow.Add(card);
            }
        }

        private void ShowBanner(string text)
        {
            _statusBanner.text = text;
            _statusBanner.RemoveFromClassList("vip-hidden");
        }

        private static Label CreateLabel(string text, string className)
        {
            var label = new Label(text);
            label.AddToClassList(className);
            return label;
        }
    }
}
