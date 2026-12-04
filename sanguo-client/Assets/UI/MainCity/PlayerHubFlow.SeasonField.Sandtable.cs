using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Sandtable;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Seasons;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private void OpenSandtableField(Action<FormationMode, Func<CancellationToken, Task>> openFormation,
            Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var panel = SeasonFieldPanel.TryMount(_host, SeasonLobbyMode.Sandtable);
            if (panel == null) { _feedback("九州沙盘资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var service = _app.Sandtable;
            var rules = _app.Config.GetTable("sandtable_rules");
            var orders = rules["orders"];
            var campRules = orders["build_camp"];
            long scoutCost = (long)orders["scout"]["cost_grain"];
            long campCost = (long)campRules["grain_cost"];
            long resupplyCost = (long)rules["movement"]["restore_army_grain"];
            var tacticCosts = rules["tactics"].ToDictionary(row => (string)row["id"], row => (int?)row["token_cost"] ?? 0);
            SandtableResult field = null;
            SandtableResult route = null;
            SandReportPage reports = null;
            int team = 1;
            int node = 0;
            int seat = 0;
            string receipt = null;

            void Render()
            {
                if (field == null) return;
                var player = field.Player;
                var armies = player?.Teams;
                var army = team <= armies?.Count ? armies[team - 1] : null;
                var now = _app.Clock.ShanghaiNow;
                long seconds = now.ToUnixTimeSeconds();
                bool active = field.Window != null && now >= field.Window.StartsAt && now < field.Window.EndsAt &&
                    field.Phase != "settled" && !field.Cancelled;
                bool alive = army?.Units.Any(unit => unit.Hp > 0) == true;
                bool stationary = army != null && army.ArrivalAt == 0;
                string blocked = player?.Eliminated == true ? "本周已出局" : !active ? "赛季当前不可执行战场指令" :
                    army == null || army.Position <= 0 ? "该队尚未出战" : null;
                string mayMove = blocked ?? (!alive ? "队伍已无存活武将" : !stationary && army.BuildingCamp == false ? "队伍仍在行军" : null);
                var forecast = service.GetWeatherQueue();
                string weather = forecast.Count == 0 ? null : forecast[0].Weather;
                string weatherName = weather switch { "fog" => "浓雾", "rain" => "降雨", "southeast_wind" => "东南风", "clear" => "晴", _ => weather };
                var state = new SeasonFieldViewState
                {
                    Header = "九州沙盘", RoomStatus = $"{FormatWeek(field.Window?.Week ?? 0)} · 赛区 {field.Shard} · 席位 {field.Seat}",
                    Phase = field.Phase switch
                    {
                        "frontier" => "领土争夺", "frontier_odd_abandoned" => "第一批边地弃守", "frontier_all_abandoned" => "边地弃守",
                        "throne_open_last_life" => "王座争夺", "final_rush" => "终局冲刺", "settled" => "本周已结算", _ => field.Phase
                    },
                    Resources = player == null ? null : $"粮草 {player.Grain:N0} · 计策令 {player.TacticTokens:N0} · 积分 {player.Score:N0}",
                    Alarms = player?.Eliminated == true ? "本周已出局" : player?.ShieldUntil > seconds ? "流亡保护中" :
                        army?.CutUntil > seconds ? "所选队伍粮道中断" : field.EvacuationAt.HasValue ? $"弃守预告 {BeijingTime(field.EvacuationAt.Value)}" : null,
                    CanOpenFormation = true, CanOpenReports = true, Receipt = receipt
                };
                if (!string.IsNullOrEmpty(weatherName)) state.Phase += $" · {weatherName}";
                state.Teams = Enumerable.Range(1, SandtableService.TeamCount).Select(index =>
                {
                    var value = index <= armies?.Count ? armies[index - 1] : null;
                    return new SeasonFieldTeamRow { Team = index, Name = $"第 {index} 队", CanSelect = true,
                        Detail = value?.Position > 0 ? $"地块 {value.Position} · {value.Units.Count(unit => unit.Hp > 0)} 名存活" : "尚未出战" };
                }).ToArray();
                state.SelectedTeam = team;
                if (node == 0) node = army?.Position ?? player?.Base ?? 0;
                var tile = field.Nodes.FirstOrDefault(value => value.Id == node);
                state.SelectedNodeKey = tile?.Id.ToString(CultureInfo.InvariantCulture);
                state.Nodes = field.Nodes.Select(value => new SeasonFieldNodeRow
                {
                    Key = value.Id.ToString(CultureInfo.InvariantCulture), Name = SandNodeName(value), CanSelect = true,
                    Detail = value.Owner == field.Seat ? "己方领地" : value.Owner > 0 ? $"席位 {value.Owner}" : value.Bandit > 0 ? "有匪贼" : "无人占据"
                }).ToArray();
                state.SelectionDetails = tile == null ? null : $"{SandNodeName(tile)} · {tile.X},{tile.Y}";
                if (tile?.FireUntil > seconds) state.SelectionDetails += " · 火势持续";
                if (tile?.FloodUntil > seconds) state.SelectionDetails += " · 水淹";
                if (tile?.Camp == true) state.SelectionDetails += " · 已建营地";
                if (tile?.ScoutedTroops.Count > 0) state.SelectionDetails += "\n" + string.Join("、", tile.ScoutedTroops);
                state.Targets = tile?.ExileCamps.Where(value => value != field.Seat).Select(value => new SeasonFieldTargetRow
                {
                    Seat = value, Name = $"席位 {value}", Detail = "流亡营地"
                }).ToArray();
                state.SelectedTarget = seat;
                if (route != null)
                    state.RoutePreview = $"{string.Join(" → ", route.Route)} · {route.TravelSeconds:N0} 秒 · 粮草 ×{route.GrainCost:N0}";

                var actions = new List<SeasonFieldActionView>();
                state.Actions = actions;
                string nodeKey = state.SelectedNodeKey;
                if (tile != null)
                {
                    var movementReason = mayMove ?? (army.Position == node ? "请选择另一地块" : null);
                    actions.Add(FieldAction("route", "预览路线", movementReason, nodeKey, team, seat));
                    var usableGrain = army?.BuildingCamp == true ? Math.Min((long)rules["movement"]["grain_cap"], player.Grain + campCost) : player?.Grain ?? 0;
                    var marchReason = movementReason ?? (route == null ? "请先预览路线" :
                        route.Route.Count <= 0 ? "没有可用路线" : usableGrain < route.GrainCost ? "粮草不足" : null);
                    actions.Add(FieldAction("march", "出发", marchReason, nodeKey, team, seat,
                        cost: route == null ? null : $"粮草 ×{route.GrainCost:N0}{(army?.BuildingCamp == true ? " · 将取消建营" : "")}", confirm: true));
                    bool scout = alive && player.ScoutAfter <= seconds && player.Grain >= scoutCost;
                    actions.Add(FieldAction("scout", "侦察", blocked ?? (scout ? null : "侦察冷却、队伍或粮草条件未满足"), nodeKey, team,
                        cost: $"粮草 ×{scoutCost:N0}", confirm: true));
                    string kind = tile.Kind.ToString().ToLowerInvariant();
                    bool canCamp = stationary && alive && army.Connected && army.Position == node && tile.Owner == field.Seat && !tile.Camp &&
                        tile.FireUntil <= seconds && tile.FloodUntil <= seconds && player.Grain >= campCost && campRules["allowed_kinds"].Any(value => (string)value == kind);
                    actions.Add(FieldAction("build_camp", "建营", blocked ?? (canCamp ? null : "需在相连的己方可筑营地块驻军且粮草充足"), nodeKey, team,
                        cost: $"粮草 ×{campCost:N0}", confirm: true));
                    if (tile.Owner == field.Seat && (tile.Camp || army?.BuildingCamp == true && army.Position == node))
                        actions.Add(FieldAction("abandon_camp", "撤营", blocked, nodeKey, team, confirm: true));
                    foreach (var tactic in new[] { ("fire", "火攻"), ("flood", "决堤"), ("ambush", "伏击") })
                    {
                        if (!tacticCosts.TryGetValue(tactic.Item1, out int tokens)) continue;
                        bool terrain = tactic.Item1 switch
                        {
                            "fire" => tile.FloodUntil <= seconds && (tile.Kind == SandNodeKind.Forest || tile.Camp),
                            "flood" => tile.Kind == SandNodeKind.Dam && tile.Owner == field.Seat,
                            _ => tile.Kind == SandNodeKind.Forest && weather == "fog" && army?.Position == tile.Id
                        };
                        var reason = blocked ?? (stationary && alive && terrain && player.TacticTokens >= tokens ? null : "地形、天气、队伍或计策令条件未满足");
                        actions.Add(FieldAction("tactic", tactic.Item2, reason, nodeKey, team, option: tactic.Item1,
                            cost: $"计策令 ×{tokens}", confirm: true));
                    }
                }
                actions.Add(FieldAction("recall", "召回", blocked ?? (army.ArrivalAt != 0 ? null : "当前队伍没有正在执行的行军或建营"), team: team));
                var current = army == null ? null : field.Nodes.FirstOrDefault(value => value.Id == army.Position);
                bool canResupply = stationary && army.Connected && army.CutUntil <= seconds && army.RestoreAfter <= seconds &&
                    current != null && current.FireUntil <= seconds && player.Grain >= resupplyCost &&
                    (army.Position == player.Base || current.Owner == field.Seat && (current.Camp || current.Kind == SandNodeKind.Supply));
                actions.Add(FieldAction("resupply", "补给", blocked ?? (canResupply ? null : "补给地点、冷却或粮草条件未满足"), team: team,
                    cost: $"粮草 ×{resupplyCost:N0}", confirm: true));

                state.Reports = reports?.Entries.Select(report => new SeasonFieldReportRow
                {
                    Id = report.Id, Name = $"地块 {report.Node} 交战", CanReplay = true,
                    Detail = $"{BeijingTime(DateTimeOffset.FromUnixTimeSeconds(report.ResolvedAt))} · {(report.WinnerSide == 0 ? "攻方胜" : report.WinnerSide == 1 ? "守方胜" : "平局")}"
                }).ToArray();
                panel.Show(state);
            }

            async Task Refresh(CancellationToken token)
            {
                field = await service.StatusAsync(token);
                await service.ForecastAsync(token);
                reports = (await service.ReportsAsync(cancellationToken: token)).Reports;
                token.ThrowIfCancellationRequested();
                Render();
            }

            void SelectNode(int value)
            {
                node = value;
                seat = 0;
                route = null;
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.RefreshRequested += () => Run(Refresh);
            panel.FormationRequested += () => openFormation(FormationMode.Sandtable, Refresh);
            panel.ReportsRequested += () => OpenBattleHistory(showReplay);
            panel.NodeSelected += key => SelectNode((int)ParseIdentity(key));
            panel.TeamSelected += index => { team = index; SelectNode(node); };
            panel.TargetSelected += index => { seat = index; route = null; Render(); };
            panel.ReportRequested += id => Run(async token =>
            {
                var report = (await service.ReportAsync(id, token)).Report;
                if (report?.Replay == null) throw new ArgumentException("九州战报缺少回放数据。");
                showReplay?.Invoke(report.Replay, report.Presentation, "九州沙盘", Array.Empty<AssetAmount>());
            });
            panel.ActionRequested += action =>
            {
                if (!action.CanExecute) return;
                int targetNode = action.NodeKey == null ? 0 : (int)ParseIdentity(action.NodeKey);
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    switch (action.Key)
                    {
                        case "route":
                            route = await service.RouteAsync(action.Team, targetNode, action.TargetSeat, token);
                            Render();
                            return;
                        case "march": await service.MarchAsync(action.Team, targetNode, action.TargetSeat, id, token); break;
                        case "recall": await service.RecallAsync(action.Team, id, token); break;
                        case "scout": await service.ScoutAsync(action.Team, targetNode, id, token); break;
                        case "build_camp": await service.BuildCampAsync(action.Team, targetNode, id, token); break;
                        case "abandon_camp": await service.AbandonCampAsync(action.Team, targetNode, id, token); break;
                        case "resupply": await service.ResupplyAsync(action.Team, id, token); break;
                        case "tactic": await service.TacticAsync(action.Team, targetNode, action.Option switch
                        {
                            "fire" => SandtableTactic.Fire, "flood" => SandtableTactic.Flood, "ambush" => SandtableTactic.Ambush,
                            _ => throw new ArgumentException("未知九州计策。")
                        }, id, token); break;
                        default: throw new ArgumentException("未知九州指令。");
                    }
                    receipt = $"{action.Label}已提交";
                    route = null;
                    await Refresh(token);
                });
            };
            panel.ShowLoading();
            Run(Refresh);
        }

        private static string SandNodeName(SandNode node)
        {
            if (!string.IsNullOrWhiteSpace(node.Name)) return node.Name;
            string terrain = node.Kind switch
            {
                SandNodeKind.Spawn => "基地", SandNodeKind.Supply => "粮站", SandNodeKind.Forest => "林地", SandNodeKind.Dam => "堤坝",
                SandNodeKind.Town => "城镇", SandNodeKind.Pass => "关隘", SandNodeKind.Capital => "都城", SandNodeKind.Fort => "要塞",
                SandNodeKind.Throne => "王座", _ => "地块"
            };
            return $"{terrain} {node.Id}";
        }
    }
}
