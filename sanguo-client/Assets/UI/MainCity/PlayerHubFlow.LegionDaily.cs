using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Imperial;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Legion;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private void OpenLegionDaily(Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay,
            Action<Func<CancellationToken, Task>> configureTeam)
        {
            var panel = LegionDailyPanel.TryMount(_host);
            if (panel == null) { _feedback("军团日常资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var rules = _app.Config.GetTable("legion_operations")["legion"];
            var checkInRules = rules["checkin"];
            var researchRules = rules["research"];
            long copperPerPoint = (long)researchRules["donation_copper_per_point"];
            var rewards = Array.Empty<AssetAmount>();
            BattleReplay latest = null;
            BattlePresentation latestPresentation = null;
            string receipt = null;

            void Render(LegionStatus status)
            {
                var daily = status.Daily;
                if (daily == null) { panel.ShowError("主服未返回军团日常状态。"); return; }
                var check = daily.CheckIn;
                var research = daily.Research;
                var boss = daily.Boss;
                var balance = _app.Inventory.Store.Snapshot;
                var signs = new List<LegionSignOption>();
                foreach (var tier in checkInRules["tiers"])
                {
                    string currency = (string)tier["currency"];
                    long cost = (long)tier["cost"];
                    signs.Add(new LegionSignOption
                    {
                        Tier = signs.Count + 1, Name = $"{ItemName(currency)}签到", CostText = $"{cost:N0} {ItemName(currency)}",
                        CanExecute = status.Legion != null && check?.Signed != true && balance.QuantityOf(currency) >= cost
                    });
                }
                var chests = new List<LegionChestRow>();
                if (check != null)
                {
                    foreach (var chest in check.Chests)
                    {
                        var rulesForChest = checkInRules["daily_chests"][chest.Index - 1];
                        var rewardLines = new List<PlayerHubReward>();
                        if (rulesForChest["items"] is JObject items)
                            foreach (var item in items.Properties()) rewardLines.Add(new PlayerHubReward(ItemName(item.Name), (long)item.Value));
                        chests.Add(new LegionChestRow
                        {
                            Index = chest.Index, RequiredProgress = chest.RequiredProgress, Claimed = chest.Claimed,
                            Claimable = chest.Claimable, Rewards = rewardLines
                        });
                    }
                }
                var branches = new List<LegionResearchRow>();
                if (research != null)
                {
                    int cap = (int)researchRules["max_level"];
                    foreach (var branch in researchRules["branches"])
                    {
                        string key = (string)branch["id"];
                        research.Branches.TryGetValue(key, out var value);
                        int level = value?.Level ?? 0;
                        branches.Add(new LegionResearchRow
                        {
                            Key = key, Name = key switch { "attack" => "攻击科技", "defense" => "防御科技", "siege" => "攻城科技", _ => key },
                            Level = level, Points = value?.Extra ?? 0,
                            CanDonate = level < cap && research.Remaining > 0 && balance.QuantityOf("copper") >= copperPerPoint
                        });
                    }
                }

                panel.Show(new LegionDailyViewState
                {
                    DayText = DateTime.TryParseExact(daily.Day.ToString(CultureInfo.InvariantCulture), "yyyyMMdd", CultureInfo.InvariantCulture,
                        DateTimeStyles.None, out var day) ? day.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture) : null,
                    CheckInProgress = check?.Progress ?? 0, Signed = check?.Signed == true, SignOptions = signs, Chests = chests,
                    Research = branches, Donated = research?.Donated ?? 0, Remaining = research?.Remaining ?? 0,
                    DailyLimit = research?.DailyLimit ?? 0, DonationCostPerPoint = $"每点 {copperPerPoint:N0} 铜钱",
                    Boss = boss == null ? null : new LegionBossDailyView
                    {
                        Name = "军团首领", Open = boss.Open, RemainingAttempts = boss.RemainingAttempts,
                        AttemptsLimit = boss.AttemptsLimit, Damage = boss.Damage, RemainingHp = boss.RemainingHp, MaxHp = boss.MaxHp,
                        ParticipationClaimed = boss.ParticipationClaimed, ClearClaimed = boss.ClearClaimed,
                        ParticipationClaimable = boss.ParticipationClaimable, ClearClaimable = boss.ClearClaimable
                    },
                    ReceiptText = receipt, Rewards = Rewards(rewards), CanReplay = latest != null
                });
            }

            async Task Refresh(CancellationToken token)
            {
                var status = await _app.Imperial.StatusAsync(token);
                await _app.Inventory.RefreshAsync(token);
                Render(status);
            }

            void RunDaily(Func<string, CancellationToken, Task> operation)
            {
                string id = _app.NewRequestId();
                Run(async token => { await operation(id, token); await Refresh(token); });
            }

            void Replay()
            {
                if (latest != null) showReplay?.Invoke(latest, latestPresentation, "军团首领", Array.Empty<AssetAmount>());
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.ReplayRequested += Replay;
            panel.CheckInRequested += tier => RunDaily(async (id, token) =>
            {
                long progress = await _app.Imperial.CheckInAsync(tier, id, token);
                receipt = $"签到完成，军团进度 {progress}";
                rewards = Array.Empty<AssetAmount>();
            });
            panel.ChestRequested += index => RunDaily(async (id, token) =>
            {
                var assets = await _app.Imperial.ClaimCheckInAsync(index, id, token);
                rewards = new AssetAmount[assets.Count];
                for (int i = 0; i < rewards.Length; i++) rewards[i] = new AssetAmount(assets[i].ItemId, assets[i].Quantity);
                receipt = "军团签到宝箱已领取";
            });
            panel.ResearchRequested += (branch, amount) => RunDaily(async (id, token) =>
            {
                var key = branch switch
                {
                    "attack" => LegionResearchBranch.Attack, "defense" => LegionResearchBranch.Defense,
                    "siege" => LegionResearchBranch.Siege, _ => throw new ArgumentException("军团科技分支无效。")
                };
                var result = await _app.Imperial.ResearchAsync(key, amount, id, token);
                receipt = $"科技捐献完成，当前 Lv.{result.Level}";
                rewards = Array.Empty<AssetAmount>();
            });
            panel.BossRequested += () =>
            {
                if (_app.Formation.Store.Snapshot.PresetFor(FormationMode.Imperial).Draft.Squads is not { Count: > 0 } squads || squads[0].Slots.Count != 6)
                {
                    _feedback("军团首领需要六人皇城编队，保存后可挑战。");
                    configureTeam(Refresh);
                    return;
                }
                RunDaily(async (id, token) =>
                {
                    var result = await _app.Imperial.BossAsync(id, token);
                    latest = result.Replay;
                    latestPresentation = result.Presentation;
                    receipt = $"首领挑战完成，本次伤害 {result.Data?.Damage ?? 0:N0}";
                    rewards = Array.Empty<AssetAmount>();
                    Replay();
                });
            };
            panel.BossClaimRequested += key => RunDaily(async (id, token) =>
            {
                var mode = key switch
                {
                    "participation" => LegionBossReward.Participation, "clear" => LegionBossReward.Clear,
                    _ => throw new ArgumentException("首领奖励类型无效。")
                };
                var assets = await _app.Imperial.ClaimBossAsync(mode, id, token);
                rewards = new AssetAmount[assets.Count];
                for (int i = 0; i < rewards.Length; i++) rewards[i] = new AssetAmount(assets[i].ItemId, assets[i].Quantity);
                receipt = "军团首领奖励已领取";
            });
            panel.ShowLoading("正在读取军团日常…");
            Run(async token => { await _app.Formation.RefreshAsync(token); await Refresh(token); });
        }
    }
}
