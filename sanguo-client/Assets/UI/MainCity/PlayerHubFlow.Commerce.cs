using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.LiveOps.Commercial;
using Sanguo.Domains.Shared;
using Sanguo.UI.PlayerHub.Commerce;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenCommercial(CommercialSection initialSection)
        {
            var panel = CommercialPanel.TryMount(_host);
            if (panel == null) { _feedback("商城界面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var commercial = _app.Commercial;
            var section = initialSection;
            string selected = null;
            string receipt = null;
            IReadOnlyList<AssetAmount> delivered = Array.Empty<AssetAmount>();

            void Render()
            {
                var snapshot = commercial.Store.Snapshot;
                var status = snapshot.Status;
                var inventory = _app.Inventory.Store.Snapshot;
                long jade = inventory.QuantityOf("dragon_jade");
                long gold = inventory.QuantityOf("gold");
                var state = new CommercialViewState
                {
                    Section = section, WalletText = $"龙璧 {jade:N0} · 元宝 {gold:N0}",
                    VipText = $"VIP {status?.Vip?.Level ?? 0}", Receipt = receipt, ReceiptRewards = Rewards(delivered)
                };
                var rows = new List<CommercialRow>();
                switch (section)
                {
                    case CommercialSection.Products:
                        rows.Add(DragonJadeExchange(jade));
                        rows.AddRange(snapshot.Shops.SelectMany(shop => shop.Offers.Select(offer => CommercialOfferRow(shop, offer))));
                        rows.AddRange(snapshot.Products.Select(CommercialProductRow));
                        break;
                    case CommercialSection.Vip:
                        if (status?.Vip != null)
                        {
                            var vip = status.Vip;
                            state.SectionDetail = $"体力购次 {vip.StaminaBuys} · 快速挂机 {vip.QuickAfk} · 副本购次 {vip.DungeonBuys} · 挂机收益 +{vip.AfkBonus:P0}";
                        }
                        rows.AddRange(snapshot.Shops.SelectMany(shop => shop.Offers.Where(offer => offer.MinimumVip > 0)
                            .Select(offer => CommercialOfferRow(shop, offer))));
                        break;
                    case CommercialSection.FirstRecharge:
                        if (status != null) state.SectionDetail = $"累计有效充值 ¥{status.NetPaidFen / 100m:F2}";
                        break;
                    case CommercialSection.MonthlyCards:
                        foreach (var product in snapshot.Products.Where(product => product.Days > 0 && product.Daily.Count > 0))
                        {
                            var row = CommercialProductRow(product);
                            var card = product.SkuId == "silver_card" ? CommercialCard.Silver : CommercialCard.Supreme;
                            var window = status?.GetActiveCard(card, _app.Clock.UnixTimeMilliseconds);
                            row.Status = window == null ? "未生效" : $"生效至 {BeijingTime(window.End)}";
                            rows.Add(row);
                        }
                        break;
                    case CommercialSection.GrowthFund:
                        rows.AddRange(snapshot.Products.Where(product => product.SkuId == "growth_fund").Select(CommercialProductRow));
                        break;
                    case CommercialSection.SeasonPass:
                        if (status != null) state.SectionDetail = $"战令 Lv.{status.PassLevel} · 经验 {status.PassExperience:N0}";
                        rows.AddRange(snapshot.Products.Where(product => product.SkuId.StartsWith("season_pass_", StringComparison.Ordinal))
                            .Select(CommercialProductRow));
                        break;
                    case CommercialSection.Ranking:
                        state.RankRows = CommercialRankingRows(snapshot.Rankings);
                        break;
                }

                if (status != null)
                    rows.AddRange(status.Claims.Where(claim => CommercialClaimSection(claim.Kind) == section)
                        .Select(claim => CommercialClaimRow(claim)));
                state.Rows = rows;
                var choices = state.RankRows ?? rows;
                if (!choices.Any(row => row.Id == selected)) selected = choices.FirstOrDefault()?.Id;
                state.SelectedId = selected;
                panel.Show(state);
            }

            async Task Refresh(CancellationToken token)
            {
                await Task.WhenAll(commercial.StatusAsync(token), _app.Inventory.RefreshAsync(token));
                if (section == CommercialSection.Ranking)
                    await commercial.RankingAsync(cancellationToken: token);
                else
                {
                    if (commercial.Store.Snapshot.Products.Count == 0) await commercial.ProductsAsync(token);
                    if (section == CommercialSection.Products || section == CommercialSection.Vip)
                        await commercial.ShopAsync(cancellationToken: token);
                }
                token.ThrowIfCancellationRequested();
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.RefreshRequested += () => Run(Refresh);
            panel.RowSelected += id => { selected = id; Render(); };
            panel.SectionSelected += next =>
            {
                section = next;
                selected = null;
                Render();
                Run(Refresh);
            };
            panel.ActionRequested += action =>
            {
                if (!action.CanExecute) return;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    switch (action.Kind)
                    {
                        case "shop_buy":
                            var purchase = await commercial.ShopBuyAsync(action.Key, action.Count, id, token);
                            delivered = purchase.Grants;
                            receipt = $"兑换成功，本期剩余 {purchase.Remaining:N0} 份";
                            break;
                        case "claim":
                            delivered = await ClaimCommercial(action, id, token);
                            receipt = delivered.Count > 0 ? "奖励已领取" : "服务器已确认领取，实际到账为空";
                            break;
                        case "exchange":
                            await _app.Inventory.ExchangeAsync("dragon_jade", "gold", action.Count, id, token);
                            delivered = new[] { new AssetAmount("gold", action.Count) };
                            receipt = "龙璧兑换成功";
                            break;
                        default:
                            throw new ArgumentException("未知商城操作。");
                    }
                    if (action.Kind == "claim")
                        await Task.WhenAll(Refresh(token), _app.Tasks.RefreshRedPointsAsync(token));
                    else
                        await Refresh(token);
                });
            };
            panel.ShowLoading();
            Run(Refresh);
        }

        private CommercialRow DragonJadeExchange(long jade)
        {
            return new CommercialRow
            {
                Id = "dragon_jade_exchange", Name = "龙璧兑换元宝", PriceText = "1 龙璧兑换 1 元宝",
                Actions = new[] { 1L, 10L }.Select(count => new CommercialActionView
                {
                    Kind = "exchange", Label = $"兑换 {count} 元宝", CostText = $"{count} 龙璧",
                    Count = count, RequiresConfirmation = true, CanExecute = jade >= count,
                    LockReason = jade >= count ? null : "龙璧不足"
                }).ToArray()
            };
        }

        private CommercialRow CommercialOfferRow(CommercialShop shop, CommercialShopOffer offer)
        {
            var balance = _app.Inventory.Store.Snapshot;
            bool affordable = offer.Price.All(price => balance.QuantityOf(price.ItemId) >= price.Quantity);
            string priceText = string.Join("、", offer.Price.Select(price => $"{ItemName(price.ItemId)} ×{price.Quantity:N0}"));
            string name = offer.Grants.Count > 0 ? ItemName(offer.Grants[0].ItemId) : shop.Name;
            string reason = offer.Remaining <= 0 ? "本期限购已用完" : !offer.Available
                ? $"需 VIP {offer.MinimumVip}，开服第 {Math.Max(1, offer.MinimumServerDay)} 日后开放"
                : !affordable ? "余额不足" : null;
            return new CommercialRow
            {
                Id = "offer:" + offer.Id, Name = name, PriceText = priceText, Detail = shop.Name,
                Status = $"本期剩余 {offer.Remaining:N0}/{offer.Limit:N0} 份", Rewards = Rewards(offer.Grants),
                Actions = new[] { new CommercialActionView { Kind = "shop_buy", Key = offer.Id, Count = 1,
                    Label = "兑换购买", CostText = priceText, CanExecute = reason == null, LockReason = reason } }
            };
        }

        private CommercialRow CommercialProductRow(CommercialProduct product)
        {
            string price = $"¥{product.PriceFen / 100m:F2}";
            var grants = product.Grants.Count > 0 ? product.Grants : product.OnPurchase;
            return new CommercialRow
            {
                Id = "sku:" + product.SkuId, Name = product.Name, PriceText = price, Rewards = Rewards(grants),
                Detail = product.Days > 0 ? $"有效期 {product.Days} 日" : null,
                Actions = new[] { new CommercialActionView { Kind = "purchase_product", Key = product.SkuId,
                    CostText = price, CanExecute = false, LockReason = "支付渠道暂未开通" } }
            };
        }

        private static CommercialSection? CommercialClaimSection(string kind) => kind switch
        {
            "vip" => CommercialSection.Vip,
            "first" or "first_day" or "consecutive" => CommercialSection.FirstRecharge,
            "card" => CommercialSection.MonthlyCards,
            "fund" => CommercialSection.GrowthFund,
            "pass" => CommercialSection.SeasonPass,
            _ => null
        };

        private CommercialRow CommercialClaimRow(CommercialClaimStatus claim)
        {
            string name = claim.Kind switch
            {
                "vip" => $"VIP {claim.Tier} 礼包", "first" => $"首充第 {claim.Tier} 档",
                "first_day" => $"首充第 {claim.Tier} 档 · 第 {claim.Day} 日",
                "consecutive" => $"本周连充 · {ItemName(claim.Key)}",
                "card" => claim.Key == "silver_card" ? "白银月卡每日奖励" : "至尊月卡每日奖励",
                "fund" => $"成长基金 · 主公 Lv.{claim.Tier}",
                "pass" => $"{(claim.Key == "plus" ? "尊享" : claim.Key == "premium" ? "进阶" : "免费")}战令 · Lv.{claim.Tier}",
                _ => "福利奖励"
            };
            return new CommercialRow
            {
                Id = $"claim:{claim.Kind}:{claim.Key}:{claim.Tier}:{claim.Day}", Name = name,
                Status = claim.Claimed ? "已领取" : claim.Claimable ? "可领取" : "未解锁",
                Eligibility = claim.Condition, Rewards = Rewards(claim.Grants),
                Actions = new[] { new CommercialActionView
                {
                    Kind = "claim", ClaimKind = claim.Kind, Key = claim.Key, Tier = claim.Tier, Day = claim.Day,
                    CanExecute = claim.Claimable, LockReason = claim.Claimed ? "已领取" : claim.Condition,
                    Label = claim.Kind == "consecutive" ? "确认选此奖励" : "领取奖励",
                    RequiresConfirmation = claim.Kind == "consecutive"
                } }
            };
        }

        private async Task<IReadOnlyList<AssetAmount>> ClaimCommercial(CommercialActionView action, string id, CancellationToken token)
        {
            var service = _app.Commercial;
            return action.ClaimKind switch
            {
                "vip" => await service.ClaimVipAsync(action.Tier, id, token),
                "first" => await service.ClaimFirstRechargeAsync(action.Tier, id, token),
                "first_day" => await service.ClaimFirstRechargeDayAsync(action.Tier, action.Day, id, token),
                "card" => await service.ClaimCardAsync(action.Key == "silver_card" ? CommercialCard.Silver : CommercialCard.Supreme, id, token),
                "fund" => await service.ClaimFundAsync(action.Tier, id, token),
                "pass" => await service.ClaimPassAsync(action.Key == "plus" ? CommercialPassTrack.Plus
                    : action.Key == "premium" ? CommercialPassTrack.Premium : CommercialPassTrack.Free, action.Tier, id, token),
                "consecutive" => await service.ClaimConsecutiveAsync(action.Key == "treasure_yuxi"
                    ? CommercialConsecutiveReward.Yuxi : CommercialConsecutiveReward.Chitu, id, token),
                _ => throw new ArgumentException("未知福利领取类型。")
            };
        }

        private IReadOnlyList<CommercialRow> CommercialRankingRows(IReadOnlyList<CommercialRanking> rankings)
        {
            var rows = new List<CommercialRow>();
            var viewer = _app.Account.Store.Snapshot.Session?.Role.RoleId;
            foreach (var board in rankings)
            {
                var name = board.Board switch { "opening" => "开服风云榜", "weekly" => "每周风云榜", "merge" => "合服风云榜", _ => board.Board };
                rows.Add(new CommercialRow { Id = board.Period, Name = name, Detail = $"{BeijingTime(board.StartsAt)} 至 {BeijingTime(board.EndsAt)}",
                    Status = board.Leaders.Count > 0 ? $"已公布 {board.Leaders.Count} 位" : "暂无上榜玩家" });
                for (int i = 0; i < board.Leaders.Count; i++)
                {
                    var leader = board.Leaders[i];
                    long roleId = leader.Role.RoleId;
                    int rank = leader.Rank ?? i + 1;
                    rows.Add(new CommercialRow { Id = $"{board.Period}:{roleId}", Name = $"第 {rank} 名 · 主公 {roleId}",
                        Detail = name, Status = $"积分 {leader.Score:N0}", IsMine = roleId == viewer });
                }
            }
            return rows;
        }
    }
}
