using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.SpecialPve;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private void OpenDemonHunt(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var panel = DemonHuntPanel.TryMount(_host, ItemName);
            if (panel == null) { _feedback("魔将讨伐页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);

            DemonStatus status = null;
            PveResult<DemonStatus> latestBattle = null;
            bool rankingLoaded = false;
            long roleId = _app.Account.Store.Snapshot.Session?.Role.RoleId ?? 0;

            void Render(DemonStatus next)
            {
                if (status != null && next.Date != status.Date)
                {
                    rankingLoaded = false;
                    latestBattle = null;
                    panel.ShowReceipt(Array.Empty<PlayerHubReward>(), null, false);
                }
                status = next;
                panel.Show(status, _app.Pve.Store.Current.DemonLeaderboard, rankingLoaded, roleId);
            }

            async Task Refresh(CancellationToken token) => Render((await _app.Pve.ExecuteAsync(PveCommands.DemonStatus(), token)).Data);

            void Replay()
            {
                if (latestBattle?.Replay != null)
                    showReplay?.Invoke(latestBattle.Replay, latestBattle.Presentation, "魔将讨伐", latestBattle.Rewards);
            }

            void Execute(PveOperation<DemonStatus> operation) => Run(async token =>
            {
                var previous = status;
                var result = await _app.Pve.ExecuteAsync(operation, token);
                await UpdatePveAssets(token);
                if (rankingLoaded && previous?.Date == result.Data.Date && result.Replay != null)
                    await _app.Pve.ExecuteAsync(PveCommands.DemonRank(), token);
                Render(result.Data);
                if (result.Replay != null) latestBattle = result;
                string summary = result.Replay == null ? null : result.Data.Date == previous?.Date
                    ? $"本次伤害 {Math.Max(0, result.Data.TotalDamage - previous.TotalDamage):N0}"
                    : $"今日累计伤害 {result.Data.TotalDamage:N0}";
                panel.ShowReceipt(Rewards(result.Rewards), summary, latestBattle?.Replay != null);
                if (result.Replay != null) Replay();
            });

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.BattleHistoryRequested += () => OpenBattleHistory(showReplay);
            panel.ReplayRequested += Replay;
            panel.ChallengeRequested += () => Execute(PveCommands.DemonChallenge(_app.NewRequestId()));
            panel.BuyRequested += () => Execute(PveCommands.DemonBuy(_app.NewRequestId()));
            panel.ClaimRequested += tier => Execute(PveCommands.DemonClaim(_app.NewRequestId(), tier));
            panel.RankRequested += () => Run(async token =>
            {
                var next = (await _app.Pve.ExecuteAsync(PveCommands.DemonStatus(), token)).Data;
                Render(next);
                await _app.Pve.ExecuteAsync(PveCommands.DemonRank(), token);
                rankingLoaded = true;
                Render(next);
            });
            panel.ShowLoading("正在读取魔将讨伐进度…");
            Run(Refresh);
        }

        private void OpenBaguaMaze(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var relics = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (var entry in _app.Config.Pve.GetBaguaTable()["relic_buffs"])
                relics.Add((string)entry["id"], (string)entry["name"]);
            var panel = BaguaMazePanel.TryMount(_host, ItemName,
                id => _app.Config.Generals.TryGetValue(id, out var general) ? general.Name : $"武将 {id}",
                id => relics.TryGetValue(id, out var name) ? name : id);
            if (panel == null) { _feedback("八卦奇门页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            PveResult<MazeStatus> latestBattle = null;

            void Replay()
            {
                if (latestBattle?.Replay != null)
                    showReplay?.Invoke(latestBattle.Replay, latestBattle.Presentation, "八卦奇门", latestBattle.Rewards);
            }

            void Execute(PveOperation<MazeStatus> operation) => Run(async token =>
            {
                var result = await _app.Pve.ExecuteAsync(operation, token);
                await UpdatePveAssets(token);
                panel.Show(result.Data);
                if (result.Replay != null) latestBattle = result;
                string summary = result.Replay == null ? null : result.Replay.WinnerSide switch
                {
                    0 => "奇门挑战胜利", 1 => "奇门挑战未获胜", _ => "奇门挑战平局"
                };
                panel.ShowReceipt(Rewards(result.Rewards), summary, latestBattle?.Replay != null);
                if (result.Replay != null) Replay();
            });

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.BattleHistoryRequested += () => OpenBattleHistory(showReplay);
            panel.ReplayRequested += Replay;
            panel.ChallengeRequested += (floor, choice) => Execute(PveCommands.BaguaChallenge(_app.NewRequestId(), choice, floor));
            panel.ChooseRequested += (floor, choice, generalId) => Execute(PveCommands.BaguaChoose(_app.NewRequestId(), choice, floor, generalId: generalId));
            panel.RelicRequested += (floor, choice) => Execute(PveCommands.BaguaRelic(_app.NewRequestId(), choice, floor));
            panel.ReviveRequested += paid => Execute(PveCommands.BaguaRevive(_app.NewRequestId(), paid));
            panel.BuyRequested += id => Execute(PveCommands.BaguaBuy(_app.NewRequestId(), id));
            panel.SkipRequested += () => Execute(PveCommands.BaguaSkip(_app.NewRequestId()));
            panel.ShowLoading("正在读取八卦奇门进度…");
            Run(async token => panel.Show((await _app.Pve.ExecuteAsync(PveCommands.BaguaStatus(), token)).Data));
        }
    }
}
