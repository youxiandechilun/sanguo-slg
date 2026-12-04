using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.UI.Generals.Synthesis;
using Sanguo.UI.PlayerHub.Recruit;
using RecruitDomain = Sanguo.Domains.Recruit;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenRecruit()
        {
            var panel = RecruitPanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("招募页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending, () =>
            {
                if (_activeRecruitPanel == panel) _activeRecruitPanel = null;
                SubPageStateChanged?.Invoke();
            });
            _activeRecruitPanel = panel;

            var hall = RecruitHall.Normal;
            RecruitDomain.RecruitStatus conditions = null;
            var halls = _app.Config.GetTable("gacha_pools")["halls"];
            var unlockShards = (int)_app.Config.GetTable("hero_growth")["stars"]["unlock_same_hero_shards"];
            void Render(bool playSummonReveal = false)
            {
                var snapshot = _app.Recruit.Store.Snapshot;
                var balances = _app.Inventory.Store.Snapshot;
                bool normal = hall == RecruitHall.Normal;
                var receipt = normal ? snapshot.Normal : snapshot.Advanced;
                var normalPityRaw = conditions?.PityFor(RecruitDomain.RecruitHall.Normal);
                var advancedPityRaw = conditions?.PityFor(RecruitDomain.RecruitHall.Advanced);
                var activePityRaw = normal ? normalPityRaw : advancedPityRaw;
                var normalOffers = RecruitOffers(halls, true, conditions);
                var advancedOffers = RecruitOffers(halls, false, conditions);
                int vipLevel = _app.Account.Store.Snapshot?.Status?.VipLevel ?? 0;
                panel.Show(new RecruitViewState
                {
                    Hall = hall,
                    Offers = normal ? normalOffers : advancedOffers,
                    NormalOffers = normalOffers,
                    AdvancedOffers = advancedOffers,
                    LastDraw = RecruitCards(receipt),
                    Pity = ToPityView(activePityRaw),
                    NormalPity = ToPityView(normalPityRaw),
                    AdvancedPity = ToPityView(advancedPityRaw),
                    NormalTokenCount = balances.QuantityOf("normal_recruit_token"),
                    AdvancedTokenCount = balances.QuantityOf("advanced_recruit_token"),
                    VipLevel = vipLevel > 0 ? vipLevel : 15,
                    PlaySummonReveal = playSummonReveal,
                    Shards = RecruitShards(unlockShards)
                });
                SubPageStateChanged?.Invoke();
            }

            static RecruitPityView ToPityView(RecruitDomain.RecruitPity pity) => pity == null ? null : new RecruitPityView
            {
                Blue = pity.Blue, Purple = pity.Purple, Red = pity.Red
            };

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.BlockedActionClicked += _feedback;
            panel.HallSelected += next => { hall = next; Render(); };
            panel.DrawRequested += intent =>
            {
                hall = intent.Hall;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    var mode = intent.Hall == RecruitHall.Normal ? RecruitDomain.RecruitHall.Normal : RecruitDomain.RecruitHall.Advanced;
                    var payment = intent.Payment switch
                    {
                        RecruitPayment.Copper => RecruitDomain.RecruitPayment.Copper,
                        RecruitPayment.Gold => RecruitDomain.RecruitPayment.Gold,
                        RecruitPayment.Free => RecruitDomain.RecruitPayment.Free,
                        _ => RecruitDomain.RecruitPayment.Token
                    };
                    var tutorial = intent.Tutorial switch
                    {
                        RecruitTutorial.FreeFirstSingle => RecruitDomain.RecruitTutorial.FreeFirstSingle,
                        RecruitTutorial.FirstGuidedTen => RecruitDomain.RecruitTutorial.FirstGuidedTen,
                        _ => RecruitDomain.RecruitTutorial.None
                    };
                    await _app.Recruit.DrawAsync(mode, intent.Count, payment, tutorial, id, token);
                    var read = _app.Recruit.GetStatusAsync(token);
                    await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Formation.RefreshOwnedAsync(token),
                        _app.Account.RefreshAsync(token), _app.Tasks.RefreshRedPointsAsync(token), read);
                    conditions = read.Result;
                    Render(playSummonReveal: true);
                });
            };
            panel.SynthesizeRequested += generalId =>
            {
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    await _app.Recruit.SynthesizeAsync(generalId, id, token);
                    await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Formation.RefreshOwnedAsync(token));
                    Render(playSummonReveal: false);
                    _feedback("武将已收入名册。");
                });
            };
            panel.ShowLoading("正在读取招募令与武将碎片…");
            SubPageStateChanged?.Invoke();
            Run(async token =>
            {
                var read = _app.Recruit.GetStatusAsync(token);
                await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Formation.RefreshOwnedAsync(token),
                    _app.Account.RefreshAsync(token), read);
                conditions = read.Result;
                Render(playSummonReveal: false);
            });
        }

        public void OpenRosterSynthesis()
        {
            var panel = RosterSynthesisPanel.TryMount(_host);
            if (panel == null) { _feedback("碎片合成页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            int required = (int)_app.Config.GetTable("hero_growth")["stars"]["unlock_same_hero_shards"];
            int selected = 0;
            RecruitDomain.SynthesisReceipt receipt = null;

            void Render()
            {
                var shards = RecruitShards(required);
                if (selected == 0) selected = shards.FirstOrDefault(value => value.CanSynthesize)?.GeneralId ?? 0;
                var state = new RosterSynthesisViewState { Shards = shards, SelectedGeneralId = selected };
                if (receipt != null)
                {
                    _app.Config.Generals.TryGetValue(receipt.GeneralId, out var general);
                    state.Receipt = new RosterSynthesisReceiptView
                    {
                        GeneralId = receipt.GeneralId, Name = general?.Name, Star = receipt.Star,
                        ShardsSpent = -receipt.Shards, ShardsRemaining = _app.Inventory.Store.Snapshot.QuantityOf($"general_shard_{receipt.GeneralId}")
                    };
                }
                panel.Show(state);
            }

            async Task Refresh(CancellationToken token)
            {
                await Task.WhenAll(_app.Inventory.RefreshAsync(token), _app.Formation.RefreshOwnedAsync(token));
                token.ThrowIfCancellationRequested();
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.GeneralSelected += id => { selected = id; Render(); };
            panel.SynthesizeRequested += generalId =>
            {
                var id = _app.NewRequestId();
                Run(async token =>
                {
                    receipt = await _app.Recruit.SynthesizeAsync(generalId, id, token);
                    await Refresh(token);
                });
            };
            panel.ShowLoading();
            Run(Refresh);
        }

        private IReadOnlyList<RecruitOfferView> RecruitOffers(JToken halls, bool normal, RecruitDomain.RecruitStatus status)
        {
            var offers = new List<RecruitOfferView>(6);
            JToken rule = null;
            foreach (var row in halls)
                if ((string)row["hall_id"] == (normal ? "normal_recruit" : "advanced_recruit")) { rule = row; break; }
            if (rule == null) return offers;
            string ticket = (string)rule["cost_item"];
            var balances = _app.Inventory.Store.Snapshot;
            void Add(int count, RecruitPayment payment, long cost, string asset, RecruitTutorial? tutorial = null)
            {
                bool hasFunds = cost == 0 || balances.QuantityOf(asset) >= cost;
                int remaining = status?.NormalCopper?.Remaining ?? 0;
                bool copper = payment == RecruitPayment.Copper;
                bool withinLimit = !copper || remaining >= count;
                string costText = cost == 0 ? "新手免费" : $"{cost:N0} {ItemName(asset)}";
                offers.Add(new RecruitOfferView
                {
                    Count = count, Payment = payment, Tutorial = tutorial, CanDraw = hasFunds && withinLimit,
                    CostText = copper ? $"{costText} · 今日余 {remaining} 次" : costText,
                    UnavailableReason = !withinLimit ? "今日铜钱招募次数不足" : hasFunds ? null : $"{ItemName(asset)}不足"
                });
            }
            if (normal && status?.Tutorials?.FreeFirstSingle == true)
                Add(1, RecruitPayment.Free, 0, ticket, RecruitTutorial.FreeFirstSingle);
            if (normal && status?.Tutorials?.FirstGuidedTen == true)
                Add(10, RecruitPayment.Token, 10, ticket, RecruitTutorial.FirstGuidedTen);
            Add(1, RecruitPayment.Token, 1, ticket);
            Add(10, RecruitPayment.Token, 10, ticket);
            if (normal)
            {
                long price = (long)rule["copper_single_cost"];
                Add(1, RecruitPayment.Copper, price, "copper");
                Add(10, RecruitPayment.Copper, price * 10, "copper");
            }
            else
            {
                Add(1, RecruitPayment.Gold, (long)rule["gold_single_cost"], "gold");
                Add(10, RecruitPayment.Gold, (long)rule["gold_ten_cost"], "gold");
            }
            return offers;
        }

        private IReadOnlyList<RecruitCardView> RecruitCards(RecruitDomain.DrawReceipt receipt)
        {
            if (receipt == null) return Array.Empty<RecruitCardView>();
            var cards = new RecruitCardView[receipt.Results.Count];
            for (int i = 0; i < cards.Length; i++)
            {
                var value = receipt.Results[i];
                _app.Config.Generals.TryGetValue(value.GeneralId, out var catalog);
                cards[i] = new RecruitCardView
                {
                    GeneralId = value.GeneralId, Name = catalog?.Name ?? $"武将 {value.GeneralId}",
                    Quality = catalog?.QualityLabel ?? value.Quality, IsNew = value.New, Star = value.Star, Shards = value.Shards
                };
            }
            return cards;
        }

        private IReadOnlyList<RecruitShardView> RecruitShards(int required)
        {
            var owned = new HashSet<int>();
            foreach (var hero in _app.Formation.Store.Snapshot.Owned) owned.Add(hero.GeneralId);
            var views = new List<RecruitShardView>();
            foreach (var hero in _app.Config.Generals.Values)
            {
                long count = _app.Inventory.Store.Snapshot.QuantityOf($"general_shard_{hero.Id}");
                if (count <= 0) continue;
                bool alreadyOwned = owned.Contains(hero.Id);
                views.Add(new RecruitShardView
                {
                    GeneralId = hero.Id, Name = hero.Name, Quantity = count, Required = required,
                    CanSynthesize = !alreadyOwned && count >= required,
                    UnavailableReason = alreadyOwned ? "已拥有" : count < required ? "碎片不足" : null
                });
            }
            return views;
        }
    }
}
