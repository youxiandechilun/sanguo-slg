using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Pve;
using HubMode = Sanguo.UI.PlayerHub.Pve.PveMode;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenPve(HubMode initial, Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay,
            Action<Func<CancellationToken, Task>> openDefense)
        {
            var panel = PvePanel.TryMount(_host);
            if (panel == null)
            {
                _feedback("副本页面资源尚未就绪。");
                return;
            }
            Attach(panel, panel.ShowError, panel.SetPending, isSubPage: true);

            HubMode mode = initial;
            string key = null;
            int? difficulty = null;
            void Render()
            {
                switch (mode)
                {
                    case HubMode.Daily: panel.Show(MakeDailies(key, difficulty)); break;
                    case HubMode.Elite: panel.Show(MakeElite(key)); break;
                    case HubMode.Afk: panel.Show(MakeAfk()); break;
                    case HubMode.Tower: panel.Show(MakeTower()); break;
                    case HubMode.Drill: panel.Show(MakeDrill()); break;
                }
            }

            async Task Refresh(CancellationToken token)
            {
                switch (mode)
                {
                    case HubMode.Daily: await _app.Pve.ExecuteAsync(PveCommands.DailyList(), token); break;
                    case HubMode.Elite: await _app.Pve.ExecuteAsync(PveCommands.EliteList(), token); break;
                    case HubMode.Tower: await _app.Pve.ExecuteAsync(PveCommands.TowerStatus(), token); break;
                    case HubMode.Afk when (_app.Account.Store.Snapshot.Status?.MainClears ?? 0) >= _app.Config.Pve.CampaignTutorialStage:
                        await _app.Pve.ExecuteAsync(PveCommands.AfkStatus(), token);
                        break;
                    case HubMode.Drill when _app.Account.Store.Snapshot.Status?.Level >= 18:
                        await _app.Arena.StatusAsync(token);
                        break;
                }
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.BattleHistoryRequested += () => OpenBattleHistory(showReplay);
            panel.ModeSelected += next =>
            {
                if (next == HubMode.DemonHunt) { OpenDemonHunt(showReplay); return; }
                if (next == HubMode.BaguaMaze) { OpenBaguaMaze(showReplay); return; }
                mode = next;
                key = null;
                difficulty = null;
                panel.ShowLoading("正在读取玩法进度…");
                Run(Refresh);
            };
            panel.DungeonSelected += selected => { key = selected; difficulty = null; Render(); };
            panel.DifficultySelected += selected => { difficulty = selected; Render(); };

            async Task Execute<T>(PveOperation<T> operation, CancellationToken token)
            {
                var result = await _app.Pve.ExecuteAsync(operation, token);
                await UpdatePveAssets(token);
                if (result.Replay != null)
                    showReplay?.Invoke(result.Replay, result.Presentation, PveTitle(operation.Mode), result.Rewards);
                else if (result.Rewards.Count > 0)
                    _feedback($"已获得 {result.Rewards.Count} 种奖励。");
                Render();
            }

            panel.ActionRequested += intent =>
            {
                string id = _app.NewRequestId();
                if (intent.Mode == HubMode.Drill && intent.Action == PveAction.ArenaEnter)
                {
                    openDefense(async token =>
                    {
                        await _app.Arena.EnterAsync(id, token);
                        Render();
                    });
                    return;
                }
                Run(token => (intent.Mode, intent.Action) switch
                {
                    (HubMode.Daily, PveAction.Challenge) => Execute(PveCommands.DailyChallenge(id, intent.Key, intent.Difficulty ?? 0), token),
                    (HubMode.Daily, PveAction.Sweep) => Execute(PveCommands.DailySweep(id, intent.Key, intent.Difficulty ?? 0, intent.Count), token),
                    (HubMode.Daily, PveAction.Buy) => Execute(PveCommands.DailyBuy(id, intent.Key, intent.Count), token),
                    (HubMode.Daily, PveAction.SweepAll) => Execute(PveCommands.DailySweepAll(id), token),
                    (HubMode.Elite, PveAction.Challenge) => Execute(PveCommands.EliteChallenge(id, intent.Stage ?? 0), token),
                    (HubMode.Elite, PveAction.Sweep) => Execute(PveCommands.EliteSweep(id, intent.Stage ?? 0, intent.Count), token),
                    (HubMode.Elite, PveAction.Reset) => Execute(PveCommands.EliteReset(id, intent.Stage ?? 0), token),
                    (HubMode.Tower, PveAction.Challenge) => Execute(PveCommands.TowerChallenge(id, intent.Stage ?? 0), token),
                    (HubMode.Tower, PveAction.Sweep) => Execute(PveCommands.TowerSweep(id), token),
                    (HubMode.Afk, PveAction.Claim) => ExecuteAfk(id, false, token),
                    (HubMode.Afk, PveAction.Quick) => ExecuteAfk(id, true, token),
                    (HubMode.Drill, PveAction.ArenaRefresh) => RefreshArena(id, token),
                    (HubMode.Drill, PveAction.ArenaChallenge) => ChallengeArena(id, ParseIdentity(intent.Key), token),
                    _ => throw new InvalidOperationException("玩法操作不可用。")
                });
            };

            async Task RefreshArena(string id, CancellationToken token)
            {
                await _app.Arena.RefreshAsync(id, token);
                Render();
            }

            async Task ChallengeArena(string id, long target, CancellationToken token)
            {
                var result = await _app.Arena.ChallengeAsync(id, target, token);
                await UpdatePveAssets(token);
                if (result.Replay != null)
                {
                    var rewards = result.HistoryGold > 0
                        ? new[] { new AssetAmount("gold", result.HistoryGold) }
                        : Array.Empty<AssetAmount>();
                    showReplay?.Invoke(result.Replay, result.Presentation, "校场排位", rewards);
                }
                Render();
            }

            async Task ExecuteAfk(string id, bool quick, CancellationToken token)
            {
                var result = await _app.Pve.ExecuteAsync(quick ? PveCommands.AfkQuick(id) : PveCommands.AfkClaim(id), token);
                await Task.WhenAll(UpdatePveAssets(token), _app.Pve.ExecuteAsync(PveCommands.AfkStatus(), token));
                Render();
                if (result.Rewards.Count > 0) _feedback($"已获得 {result.Rewards.Count} 种挂机奖励。");
            }

            panel.DrillRequested += () =>
            {
                if ((_app.Account.Store.Snapshot.Status?.Level ?? 0) < 18) return;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    var receipt = await _app.Arena.PracticeAsync(id, cancellationToken: token);
                    if (receipt.Replay != null) showReplay?.Invoke(receipt.Replay, receipt.Presentation, "校场练习", Array.Empty<AssetAmount>());
                });
            };
            panel.ShowLoading("正在读取玩法进度…");
            Run(Refresh);
        }

        private Task UpdatePveAssets(CancellationToken token) =>
            Task.WhenAll(_app.Account.RefreshAsync(token), _app.Inventory.RefreshAsync(token), _app.Tasks.RefreshRedPointsAsync(token));

        private static string PveTitle(Sanguo.Pve.PveMode mode) => mode switch
        {
            Sanguo.Pve.PveMode.Daily => "日常副本",
            Sanguo.Pve.PveMode.Elite => "精英征讨",
            Sanguo.Pve.PveMode.Tower => "过关斩将",
            _ => "征战结算"
        };
    }
}
