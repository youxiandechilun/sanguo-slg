using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.SandboxShared;
using Sanguo.Domains.Sheji;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Sheji;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenSheji(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay,
            Action<Func<CancellationToken, Task>> openFormation)
        {
            var rules = _app.Config.GetTable("pvp_seasons")["sheji"];
            int minLevel = (int)rules["unlock_level"];
            if (_app.Account.Store.Snapshot.Status?.Level < minLevel) { _feedback($"主公 Lv.{minLevel} 开放社稷。"); return; }
            var panel = ShejiCityPanel.TryMount(_host);
            if (panel == null) { _feedback("社稷页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);

            long roleId = _app.Account.Store.Snapshot.Session?.Role.RoleId ?? 0;
            long trialCost = (long)rules["first_neutral_normal_order_cost"];
            long normalCost = (long)rules["capture_order_cost"];
            int selectedId = 0;
            ShejiResult lastResult = null;
            ShejiResult lastBattle = null;

            void Render()
            {
                var snapshot = _app.Sheji.Store.Snapshot;
                var selected = snapshot.SelectedCity;
                var owned = snapshot.OwnedCity;
                var rows = new ShejiCityRow[snapshot.Cities.Count];
                for (int i = 0; i < rows.Length; i++) rows[i] = ShejiRow(snapshot.Cities[i], roleId);
                var rankings = new ShejiRankRow[snapshot.Rankings.Count];
                for (int i = 0; i < rankings.Length; i++)
                {
                    var entry = snapshot.Rankings[i];
                    long player = entry.Role?.RoleId ?? 0;
                    rankings[i] = new ShejiRankRow
                    {
                        Rank = entry.Rank, RoleName = player == roleId ? _app.Account.Store.Snapshot.Status.Nickname : RoleDisplay(player),
                        Score = entry.Score, IsMine = player == roleId
                    };
                }

                var view = new ShejiCityViewState
                {
                    Cities = rows, SelectedCity = ShejiRow(selected, roleId), OwnedCity = ShejiRow(owned, roleId),
                    OrderQuantity = _app.Sheji.CurrentOrderQuantity, OrderCap = snapshot.OrderCap,
                    OrderRecoveryText = _app.Sheji.NextOrderSeconds > 0 ? $"下次恢复 {ShortDuration(_app.Sheji.NextOrderSeconds)}" : null,
                    Rankings = rankings, RankingLoaded = snapshot.RankingWeek != 0,
                    RankingWeek = FormatWeek(snapshot.RankingWeek), LatestOutcome = ShejiOutcome(lastResult?.Outcome),
                    LatestRewards = ShejiRewards(lastResult?.Rewards), CanReplay = lastBattle?.Replay != null
                };
                if (selected != null)
                {
                    bool own = selected.Owner?.RoleId == roleId;
                    var timers = _app.Sheji.GetTimers(selected);
                    long orders = (selected.Owner?.RoleId ?? 0) == 0 && selected.Tier == "normal" && snapshot.Orders?.FreeNormalUsed == false
                        ? trialCost : normalCost;
                    bool hasTeam = _app.Formation.Store.Snapshot.PresetFor(FormationMode.Sheji).Draft.Squads.Count > 0;
                    view.ShieldText = timers.ShieldSeconds > 0 ? $"护罩剩余 {ShortDuration(timers.ShieldSeconds)}" : null;
                    view.FatigueText = timers.FatigueStacks > 0 ? $"疲劳 {timers.FatigueStacks} 层" : null;
                    view.ProductionText = $"每小时铜钱 {selected.CopperPerHour:N0} · 军功 {selected.ScorePerHour:N0}";
                    view.RareCycleText = timers.RareCycleSeconds > 0 ? $"下一轮稀有产出 {ShortDuration(timers.RareCycleSeconds)}" : null;
                    view.ChallengeLockReason = own ? "当前已占领此城" : timers.ShieldSeconds > 0 ? "护罩期间不能攻城" :
                        !hasTeam ? "请先保存社稷出战编队" : view.OrderQuantity < orders ? $"需要 {orders} 枚军令" : null;
                    view.CanChallenge = view.ChallengeLockReason == null;
                    view.CanDefend = own && timers.ShieldSeconds > 0 && hasTeam;
                    view.CanLeave = own;
                    if (selected.Id == owned?.Id && own)
                    {
                        view.ClaimPreview = ShejiRewards(snapshot.ClaimPreview);
                        view.CanClaim = snapshot.ClaimPreview.Count > 0;
                    }
                }
                panel.Show(view);
            }

            async Task Refresh(CancellationToken token)
            {
                var listing = await _app.Sheji.ListAsync(token);
                var status = await _app.Sheji.StatusAsync(token);
                if (selectedId == 0) selectedId = status.City?.Id ?? (listing.Cities.Count > 0 ? listing.Cities[0].Id : 0);
                if (selectedId > 0) await _app.Sheji.CityAsync(selectedId, token);
                await _app.Formation.RefreshAsync(token);
                Render();
            }

            void Replay()
            {
                if (lastBattle?.Replay == null) return;
                var rewards = new AssetAmount[lastBattle.Rewards.Count];
                for (int i = 0; i < rewards.Length; i++)
                    rewards[i] = new AssetAmount(lastBattle.Rewards[i].ItemId, lastBattle.Rewards[i].Quantity);
                showReplay?.Invoke(lastBattle.Replay, null, "社稷百城", rewards);
            }

            void Execute(Func<string, CancellationToken, Task<ShejiResult>> operation)
            {
                string requestId = _app.NewRequestId();
                Run(async token =>
                {
                    try { lastResult = await operation(requestId, token); }
                    catch (GameApiException error) when (error.HttpStatus == 409)
                    {
                        await Refresh(token);
                        _feedback(error.Message);
                        return;
                    }
                    if (lastResult.Replay != null && lastResult.Outcome != "stale") lastBattle = lastResult;
                    await UpdatePveAssets(token);
                    await Refresh(token);
                    if (ReferenceEquals(lastResult, lastBattle)) Replay();
                });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.CitySelected += id => Run(async token =>
            {
                selectedId = id;
                await _app.Sheji.CityAsync(id, token);
                Render();
            });
            panel.RankRequested += () => Run(async token => { await _app.Sheji.RankAsync(cancellationToken: token); Render(); });
            panel.FormationRequested += () => openFormation(Refresh);
            panel.ReplayRequested += Replay;
            panel.ChallengeRequested += (city, version) => Execute((id, token) => _app.Sheji.ChallengeAsync(city, version, id, token));
            panel.ClaimRequested += (city, version) => Execute((id, token) => _app.Sheji.ClaimAsync(city, version, id, token));
            panel.DefendRequested += (city, version) => Execute((id, token) => _app.Sheji.DefendAsync(city, version, id, token));
            panel.LeaveRequested += (city, version) => Execute((id, token) => _app.Sheji.LeaveAsync(city, version, id, token));
            panel.ShowLoading("正在读取社稷百城…");
            Run(Refresh);
        }

        private IReadOnlyList<PlayerHubReward> ShejiRewards(IReadOnlyList<AssetDelta> rewards)
        {
            if (rewards == null || rewards.Count == 0) return Array.Empty<PlayerHubReward>();
            var rows = new PlayerHubReward[rewards.Count];
            for (int i = 0; i < rows.Length; i++) rows[i] = new PlayerHubReward(ItemName(rewards[i].ItemId), rewards[i].Quantity);
            return rows;
        }

        private static ShejiCityRow ShejiRow(ShejiCity city, long roleId)
        {
            if (city == null) return null;
            long owner = city.Owner?.RoleId ?? 0;
            return new ShejiCityRow
            {
                Id = city.Id, Name = city.Name, Version = city.Version, DefensePower = city.DefensePower,
                OwnerName = owner == 0 ? "中立" : owner == roleId ? "我方占领" : RoleDisplay(owner), IsOwned = owner == roleId,
                TierName = city.Tier switch { "normal" => "普通城", "rare" => "稀有城", "legend" => "传说城", "mythic" => "神话城", _ => city.Tier }
            };
        }

        private static string ShejiOutcome(string outcome) => outcome switch
        {
            "win" => "攻占成功", "loss" => "攻城失败", "timeout" => "攻城超时", "stale" => "城池状态已更新",
            "claim" => "产出已领取", "defend" => "防守编队已更新", "leave" => "已撤离城池", _ => null
        };

        private static string RoleDisplay(long id) => id > 0 ? $"主公 {id.ToString(CultureInfo.InvariantCulture)}" : string.Empty;

        private static string ShortDuration(long seconds) => seconds >= 3600 ? $"{seconds / 3600} 小时 {(seconds / 60) % 60} 分" : $"{(seconds + 59) / 60} 分";

        private static string FormatWeek(int value) => DateTime.TryParseExact(value.ToString(CultureInfo.InvariantCulture), "yyyyMMdd",
            CultureInfo.InvariantCulture, DateTimeStyles.None, out var start) ? $"{start:MM-dd} 至 {start.AddDays(6):MM-dd}" : null;
    }
}
