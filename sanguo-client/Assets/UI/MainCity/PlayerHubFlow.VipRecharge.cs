using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.LiveOps.Commercial;
using Sanguo.Domains.Shared;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Commerce;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenVipRecharge(VipRechargeTab initialTab)
        {
            var panel = VipRechargePanel.TryMount(_host);
            if (panel == null) { _feedback("贵族与充值界面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);

            var commercial = _app.Commercial;
            var vipTable = _app.Config.GetTable("vip_commercial");
            var vipLevels = vipTable?["vip_levels"] as JArray ?? new JArray();
            int maxVip = 18;
            foreach (var row in vipLevels)
            {
                int lv = (int?)row["vip"] ?? 0;
                if (lv > maxVip) maxVip = lv;
            }

            VipRechargeTab activeTab = initialTab;
            int viewingVip = Math.Max(1, _app.Account.Store.Snapshot.Status?.VipLevel ?? 1);
            string statusMessage = null;

            void Render()
            {
                var snapshot = commercial.Store.Snapshot;
                var status = snapshot.Status;
                var inv = _app.Inventory.Store.Snapshot;
                long jade = inv.QuantityOf("dragon_jade");
                long gold = inv.QuantityOf("gold");
                int curVip = status?.Vip?.Level ?? (_app.Account.Store.Snapshot.Status?.VipLevel ?? 0);
                long curExp = (status?.NetPaidFen ?? 0L) / 10L;

                long nextExp = curExp;
                string hint = "已满级";
                if (curVip < maxVip)
                {
                    var nextRow = FindVipRow(vipLevels, curVip + 1);
                    long reqRmb = (long?)nextRow?["rmb"] ?? 0L;
                    nextExp = reqRmb * 10L;
                    long remain = Math.Max(0L, nextExp - curExp);
                    hint = $"再充值 {remain:N0} 龙璧即可升级至贵族 {curVip + 1}";
                }
                else
                {
                    var maxRow = FindVipRow(vipLevels, maxVip);
                    nextExp = Math.Max(curExp, ((long?)maxRow?["rmb"] ?? 0L) * 10L);
                }

                // 1. 充值档位卡片（图 2）
                var packs = new List<VipRechargePackView>();
                foreach (var product in snapshot.Products)
                {
                    if (product.SkuId == null || !product.SkuId.StartsWith("jade_", StringComparison.Ordinal)) continue;
                    long amount = product.Grants.FirstOrDefault(g => g.ItemId == "dragon_jade").Quantity;
                    long bonus = amount >= 120 ? amount / 10 : 0;
                    packs.Add(new VipRechargePackView
                    {
                        Id = product.SkuId,
                        Title = amount > 0 ? $"{amount}元宝包" : product.Name,
                        BonusLabel = bonus > 0 ? "含龙璧返利" : "即时到账",
                        BonusValue = amount > 0 ? $"{amount} 龙璧" : product.Name,
                        PriceLabel = $"¥{product.PriceFen / 100m:F2}",
                        CanExecute = false,
                        ActionKind = "purchase_product",
                        ActionKey = product.SkuId,
                        UnavailableReason = "支付渠道暂未开通"
                    });
                }
                // 补充龙璧直接兑换元宝卡片（可使用已有龙璧真实操作）
                foreach (long count in new[] { 10L, 100L })
                {
                    packs.Add(new VipRechargePackView
                    {
                        Id = $"exchange_{count}",
                        Title = $"{count}元宝兑换",
                        BonusLabel = "龙璧直兑",
                        BonusValue = $"消耗 {count} 龙璧",
                        PriceLabel = $"{count} 龙璧",
                        CanExecute = jade >= count,
                        ActionKind = "exchange",
                        ActionKey = "gold",
                        ActionCount = count,
                        UnavailableReason = jade >= count ? null : "龙璧不足"
                    });
                }

                // 2. 贵族特权与双礼包（图 3）
                var priv = BuildVipPrivilege(viewingVip, curVip, vipLevels, snapshot, status, jade);

                // 3. 月卡（白银 / 至尊）
                var cards = BuildMonthlyCards(snapshot, status);

                panel.Show(new VipRechargeViewState
                {
                    ActiveTab = activeTab,
                    CurrentVipLevel = curVip,
                    ViewingVipLevel = viewingVip,
                    MaxVipLevel = maxVip,
                    CurrentVipExp = curExp,
                    NextVipExp = nextExp,
                    ProgressHintText = hint,
                    WalletText = $"龙璧 {jade:N0} · 元宝 {gold:N0}",
                    StatusText = statusMessage,
                    Packs = packs,
                    Privilege = priv,
                    MonthlyCards = cards
                });
            }

            async Task Refresh(CancellationToken token)
            {
                await Task.WhenAll(commercial.StatusAsync(token), _app.Inventory.RefreshAsync(token));
                if (commercial.Store.Snapshot.Products.Count == 0) await commercial.ProductsAsync(token);
                await commercial.ShopAsync(cancellationToken: token);
                int curVip = commercial.Store.Snapshot.Status?.Vip?.Level ?? 0;
                if (viewingVip < 1) viewingVip = Math.Max(1, curVip);
                Render();
            }

            panel.CloseRequested += Close;
            panel.TabSelected += tab => { activeTab = tab; statusMessage = null; Render(); };
            panel.ViewingVipChanged += next => { viewingVip = next; statusMessage = null; Render(); };
            panel.ActionRequested += intent =>
            {
                if (intent.Kind == "purchase_product")
                {
                    statusMessage = "正式支付渠道暂未开通。";
                    _feedback(statusMessage);
                    Render();
                    return;
                }
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    switch (intent.Kind)
                    {
                        case "exchange":
                            await _app.Inventory.ExchangeAsync("dragon_jade", "gold", intent.Count, id, token);
                            statusMessage = $"成功使用 {intent.Count:N0} 龙璧兑换 {intent.Count:N0} 元宝！";
                            break;
                        case "claim_vip":
                            await commercial.ClaimVipAsync(intent.Tier, id, token);
                            statusMessage = $"已领取贵族 {intent.Tier} 免费礼包！";
                            break;
                        case "shop_buy":
                            await commercial.ShopBuyAsync(intent.Key, intent.Count, id, token);
                            statusMessage = "特惠礼包购买成功！";
                            break;
                        case "claim_card":
                            var cardType = intent.Key == "silver_card" ? CommercialCard.Silver : CommercialCard.Supreme;
                            await commercial.ClaimCardAsync(cardType, id, token);
                            statusMessage = "今日月卡奖励已领取！";
                            break;
                    }
                    await Task.WhenAll(Refresh(token), _app.Tasks.RefreshRedPointsAsync(token));
                    _feedback(statusMessage);
                });
            };

            panel.ShowLoading();
            Run(Refresh);
        }

        private VipTierPrivilegeView BuildVipPrivilege(
            int level,
            int currentVip,
            JArray vipLevels,
            CommercialSnapshot snapshot,
            CommercialStatus status,
            long jade)
        {
            var row = FindVipRow(vipLevels, level);
            var bullets = new List<string>();
            if (level > 1) bullets.Add($"包含贵族 {level - 1} 等级所有特权");
            if (row != null)
            {
                int staminaBuys = (int?)row["stamina_buys"] ?? 0;
                int quickAfk = (int?)row["quick_afk"] ?? 0;
                int dungeonBuys = (int?)row["dungeon_buys"] ?? 0;
                double afkBonus = (double?)row["afk_bonus"] ?? 0d;
                bullets.Add($"每日可购买体力 {staminaBuys} 次");
                bullets.Add($"每日快速挂机上限 {quickAfk} 次");
                bullets.Add($"日常资源副本额外可购 {dungeonBuys} 次");
                bullets.Add($"主线挂机收益加成 +{afkBonus:P0}");
                var unlocks = row["unlocks"] as JObject;
                if (unlocks != null)
                {
                    if ((bool?)unlocks["skip_normal_draw_animation"] == true) bullets.Add("解锁普通招募 10 连免动画");
                    if ((int?)unlocks["playback_speed"] is { } spd) bullets.Add($"解锁 {spd} 倍速战斗");
                    if ((bool?)unlocks["equip_batch_enhance"] == true) bullets.Add("解锁装备一键强化");
                    if ((bool?)unlocks["elite_batch_sweep"] == true) bullets.Add("解锁精英挑战一键批量扫荡");
                    if ((int?)unlocks["pvp_skip_sec"] == 0) bullets.Add("解锁 PVP 开场 0 秒直接跳过");
                    if ((bool?)unlocks["dungeon_batch_sweep"] == true) bullets.Add("解锁每日副本一键扫荡");
                    if ((int?)unlocks["city_command_cap_add"] is { } cap) bullets.Add($"社稷抢城军令上限 +{cap}");
                    if ((int?)unlocks["wash_batch"] is { } wash) bullets.Add($"装备洗练开启 {wash} 连洗");
                    if (!string.IsNullOrEmpty((string)unlocks["unlock_shop"])) bullets.Add("开放贵族特惠黑市每日 5 折商品");
                    if ((int?)unlocks["elite_free_reset"] is { } rst) bullets.Add($"精英挑战每日免费重置 {rst} 次");
                    if ((int?)unlocks["sandtable_speed_bonus_bp"] is { } sb) bullets.Add($"大逃杀行军速度 +{sb / 100.0:0.#}%");
                    if ((int?)unlocks["army_base_stat_bonus_bp"] is { } stat) bullets.Add($"全军基础属性永久 +{stat / 100.0:0.#}%");
                    if ((int?)unlocks["final_damage_up_and_down_bp"] is { } dmg) bullets.Add($"全军最终增伤/减伤永久 +{dmg / 100.0:0.#}%");
                    if (!string.IsNullOrEmpty((string)unlocks["title"])) bullets.Add($"专属动态称号【{(string)unlocks["title"]}】");
                }
            }

            // 特惠礼包
            VipGiftBoxView specialBox = null;
            var shopOffer = snapshot.Shops
                .SelectMany(s => s.Offers)
                .FirstOrDefault(o => o.MinimumVip == level);
            var offerToken = row?["vip_offer"];
            if (shopOffer != null)
            {
                long price = shopOffer.Price.FirstOrDefault().Quantity;
                bool canBuy = shopOffer.Available && shopOffer.Remaining > 0 && jade >= price;
                specialBox = new VipGiftBoxView
                {
                    Title = $"贵族 {level} 特惠礼包",
                    Rewards = Rewards(shopOffer.Grants),
                    OriginalPriceText = $"原价：{price * 3:N0} 龙璧",
                    CurrentPriceText = $"现价：{price:N0} 龙璧",
                    ButtonText = shopOffer.Remaining <= 0 ? "已购买" : (currentVip < level ? $"需贵族{level}" : "特惠购买"),
                    CanExecute = canBuy,
                    ActionKind = "shop_buy",
                    ActionKey = shopOffer.Id,
                    Tier = level
                };
            }
            else if (offerToken != null)
            {
                long price = (long?)offerToken["price"] ?? 0;
                specialBox = new VipGiftBoxView
                {
                    Title = $"贵族 {level} 特惠礼包",
                    Rewards = ParseJsonRewards(offerToken["grants"] as JArray),
                    OriginalPriceText = $"原价：{price * 3:N0} 龙璧",
                    CurrentPriceText = $"现价：{price:N0} 龙璧",
                    ButtonText = currentVip < level ? $"需贵族{level}" : "暂不可购",
                    CanExecute = false,
                    ActionKind = "shop_buy",
                    Tier = level
                };
            }

            // 免费礼包
            var claim = status?.Claims?.FirstOrDefault(c => c.Kind == "vip" && c.Tier == level);
            var freeRewards = claim != null ? Rewards(claim.Grants) : ParseJsonRewards(row?["free_once"] as JArray);
            bool claimed = claim?.Claimed == true;
            bool claimable = claim?.Claimable == true;
            var freeBox = new VipGiftBoxView
            {
                Title = $"贵族 {level} 免费礼包",
                Rewards = freeRewards,
                OriginalPriceText = $"原价：{level * 200:N0} 元宝",
                CurrentPriceText = "现价：0 元宝",
                ButtonText = claimed ? "已领取" : (claimable ? "免费领取" : $"需贵族{level}"),
                CanExecute = claimable,
                ActionKind = "claim_vip",
                Tier = level
            };

            return new VipTierPrivilegeView
            {
                Level = level,
                Bullets = bullets,
                SpecialOffer = specialBox,
                FreeGift = freeBox
            };
        }

        private List<VipMonthlyCardView> BuildMonthlyCards(CommercialSnapshot snapshot, CommercialStatus status)
        {
            var list = new List<VipMonthlyCardView>();
            foreach (var product in snapshot.Products.Where(p => p.Days > 0 && p.Daily.Count > 0))
            {
                var cardType = product.SkuId == "silver_card" ? CommercialCard.Silver : CommercialCard.Supreme;
                var active = status?.GetActiveCard(cardType, _app.Clock.UnixTimeMilliseconds);
                var claim = status?.Claims?.FirstOrDefault(c => c.Kind == "card" && c.Key == product.SkuId);
                var perks = new List<string> { $"有效期 {product.Days} 天（可叠加续期）" };
                if (product.OnPurchase.Count > 0)
                    perks.Add("购买立返：" + string.Join("、", product.OnPurchase.Select(a => $"{ItemName(a.ItemId)} ×{a.Quantity:N0}")));
                if (product.Daily.Count > 0)
                    perks.Add("每日领取：" + string.Join("、", product.Daily.Select(a => $"{ItemName(a.ItemId)} ×{a.Quantity:N0}")));
                if (product.SkuId == "supreme_card")
                    perks.Add("社稷城池资源收益额外 +20%");

                bool canClaim = claim?.Claimable == true;
                list.Add(new VipMonthlyCardView
                {
                    Id = product.SkuId,
                    Name = product.Name,
                    StatusText = active == null ? "当前未开通" : $"生效至 {BeijingTime(active.End)}",
                    PriceText = $"¥{product.PriceFen / 100m:F2}",
                    Perks = perks,
                    ButtonText = canClaim ? "领取今日奖励" : (claim?.Claimed == true ? "今日已领" : (active != null ? "已生效" : "暂未开通支付")),
                    CanExecute = canClaim,
                    ActionKind = canClaim ? "claim_card" : "purchase_product",
                    ActionKey = product.SkuId
                });
            }
            return list;
        }

        private static JToken FindVipRow(JArray levels, int vip)
        {
            foreach (var item in levels)
                if ((int?)item["vip"] == vip) return item;
            return null;
        }

        private IReadOnlyList<PlayerHubReward> ParseJsonRewards(JArray grants)
        {
            if (grants == null || grants.Count == 0) return Array.Empty<PlayerHubReward>();
            var list = new List<PlayerHubReward>(grants.Count);
            foreach (var g in grants)
            {
                string itemId = (string)g["item_id"];
                long qty = (long?)g["quantity"] ?? 0;
                if (!string.IsNullOrEmpty(itemId) && qty > 0)
                    list.Add(new PlayerHubReward(ItemName(itemId), qty));
            }
            return list;
        }
    }
}
