using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Imperial;
using Sanguo.Domains.Shared;
using Sanguo.Pve;
using Sanguo.UI.PlayerHub.Seasons;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private void OpenImperialField(Action<FormationMode, Func<CancellationToken, Task>> openFormation,
            Action<BattleReplay, BattlePresentation, string, IReadOnlyList<AssetAmount>> showReplay)
        {
            var panel = SeasonFieldPanel.TryMount(_host, SeasonLobbyMode.Imperial);
            if (panel == null) { _feedback("皇城战场资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var service = _app.Imperial;
            var rules = _app.Config.GetTable("imperial_rules");
            var final = rules["final"];
            var schedule = rules["schedule"];
            var viewer = _app.Account.Store.Snapshot.Session.Role.RoleId;
            var actions = new List<SeasonFieldActionView>();
            ImperialEvent field = null;
            LegionStatus legion = null;
            string node = null;
            string receipt = null;

            void Render()
            {
                if (field == null || legion == null) return;
                actions.Clear();
                var nodes = new List<SeasonFieldNodeRow>();
                var now = _app.Clock.ShanghaiNow;
                var seconds = now.ToUnixTimeSeconds();
                var monday = now.Date.AddDays(-((int)now.DayOfWeek + 6) % 7);
                var balance = _app.Inventory.Store.Snapshot;
                var room = field.Room;
                var legionId = legion.LegionId;
                var finalRoom = ImperialFinalRoom(field, legionId, viewer, (long)final["contribution"]["min_points_for_reward"]);
                var state = new SeasonFieldViewState
                {
                    Header = "皇城争霸", RoomStatus = room == null ? FormatWeek(field.Week) : $"{FormatWeek(field.Week)} · 战场 {room.Index}",
                    Nodes = nodes, Actions = actions, Receipt = receipt, CanOpenFormation = true, CanOpenReports = true,
                    ImperialFinalRoom = finalRoom, Phase = finalRoom?.SettledRank > 0 ? "本周已结算" : null
                };

                if (room != null)
                {
                    room.Teams.TryGetValue(viewer, out var team);
                    room.Camps.TryGetValue(legionId, out var camp);
                    bool active = !room.Frozen && room.Start <= seconds && seconds < room.End;
                    bool participant = field.Registration?.Roster.Any(member => member.RoleId == viewer) == true &&
                        field.Registration.Excluded.GetValueOrDefault(viewer) == false;
                    bool mayAct = active && participant;
                    bool idle = team != null && team.RespawnAt <= seconds && string.IsNullOrEmpty(team.Moving) &&
                        string.IsNullOrEmpty(team.GateTarget) && team.RepairAt <= seconds;
                    var score = room.Scores.GetValueOrDefault(legionId);
                    var tokens = room.Tokens.GetValueOrDefault(legionId);
                    state.Phase = room.Phase switch
                    {
                        "friday" => "资格赛", "saturday" => "半决赛",
                        "final" => room.StartRank > (int)rules["bracket"]["final_size"] ? "郡王城" : "洛阳决赛",
                        "practice" => "练习赛", _ => room.Phase
                    };
                    state.Resources = $"军团积分 {score?.Points ?? 0:N0} · 军械令 {tokens:N0}";
                    state.Alarms = team?.RespawnAt > seconds ? $"{team.RespawnAt - seconds} 秒后复活" :
                        team?.Arrival > seconds ? $"行军中，{team.Arrival - seconds} 秒后抵达" :
                        team?.GateAt > seconds ? $"{team.GateAt - seconds} 秒后攻门" : null;
                    state.Teams = new[] { new SeasonFieldTeamRow { Team = 1, Name = "皇城出战队", CanSelect = true,
                        Detail = team == null ? "尚未部署" : $"{ImperialNodeName(team.At)} · {team.Units.Count} 名武将" } };
                    state.SelectedTeam = 1;
                    foreach (var target in service.Map.Nodes.Values)
                    {
                        string detail = target.Kind == "gate" && room.Gates.TryGetValue(target.Id, out long hp) ? $"城门耐久 {hp:N0}" :
                            room.Nodes.TryGetValue(target.Id, out var holding) ? $"军团 {holding.LegionId}" : null;
                        nodes.Add(new SeasonFieldNodeRow { Key = target.Id, Name = ImperialNodeName(target.Id), Detail = detail, CanSelect = true });
                    }
                    if (node == null || !service.Map.Nodes.ContainsKey(node)) node = team?.At ?? camp ?? nodes.FirstOrDefault()?.Key;
                    state.SelectedNodeKey = node;
                    state.SelectionDetails = node == null ? null : ImperialNodeName(node);

                    if (team == null)
                    {
                        var waitingForCamp = room.Phase == "final" && string.IsNullOrEmpty(camp) && seconds < room.PickedAt +
                            (int)rules["qualification"]["camp_selection_timeout_seconds"];
                        actions.Add(FieldAction("deploy", "部署出战队", !mayAct ? "未加入本场参赛名单或战场已关闭" :
                            waitingForCamp ? "等待军团选择营地" : null));
                        if (node?.StartsWith("camp", StringComparison.Ordinal) == true && string.IsNullOrEmpty(camp) &&
                            CanRegisterLegion(legion, viewer) && !room.Camps.Values.Contains(node) &&
                            room.Members.FirstOrDefault(member => !room.Camps.ContainsKey(member)) == legionId)
                            actions.Add(FieldAction("camp", "选择营地", mayAct ? null : "战场未开放", option: node.Substring(4)));
                    }
                    else
                    {
                        bool isFinal = room.Phase == "final";
                        bool inCamp = team.At == camp;
                        bool adjacent = service.Map.AreAdjacent(team.At, node);
                        bool intactGate = node != null && room.Gates.GetValueOrDefault(node) > 0;
                        var hallOpens = ImperialScheduleMoment(monday, (string)schedule["hall_start"]);
                        var selected = node == null ? null : service.Map.Nodes[node];
                        string unable = !mayAct ? "战场未开放" : !idle ? "队伍正在执行命令或等待复活" : null;
                        bool mayMove = adjacent && selected != null && (selected.Kind != "camp" || node == camp) &&
                            (!isFinal || !intactGate) && (selected.Kind != "hall" || isFinal && now >= hallOpens && room.Gates.GetValueOrDefault(team.At) <= 0);
                        actions.Add(FieldAction("march", "行军", unable ?? (mayMove ? null : "目标无法从当前位置进入"), node));
                        if (isFinal && selected?.Kind == "gate")
                            actions.Add(FieldAction("hit_gate", "攻打城门", unable ?? (adjacent && intactGate &&
                                (string.IsNullOrEmpty(team.Equipment) || team.Durability > 0) ? null : "城门、位置或军械条件未满足"), node, confirm: true));
                        long wood = (long)final["repair_wood"];
                        if (!string.IsNullOrEmpty(team.Equipment))
                            actions.Add(FieldAction("repair", "修理军械", unable ?? (inCamp && team.Durability < (int)final["equipment_durability"] &&
                                balance.QuantityOf("wood") >= wood ? null : "需在本团营地、军械已损耗且木材充足"), cost: $"木材 ×{wood:N0}", confirm: true));
                        if (isFinal && inCamp)
                            foreach (var equipment in new[] { ("ram", "冲车"), ("catapult", "投石车"), ("siege_tower", "云梯"), ("crossbow_cart", "弩车") })
                                actions.Add(FieldAction("equip", $"装备{equipment.Item2}", unable ?? (tokens > 0 ? null : "军械令不足"),
                                    option: equipment.Item1, cost: "军械令 ×1", confirm: true));
                        if (team.RespawnAt > seconds)
                        {
                            var cost = (long)final["acceleration_copper"];
                            bool canAccelerate = mayAct && team.Accelerated < (int)final["accelerations_per_member_per_match"] &&
                                team.Died + team.Accelerated < team.RespawnAt && balance.QuantityOf("copper") >= cost;
                            actions.Add(FieldAction("accelerate", "加速复活", canAccelerate ? null : "余次或铜钱不足",
                                cost: $"铜钱 ×{cost:N0}", confirm: true));
                        }
                    }
                }

                var voting = schedule["predict"];
                if (field.OddsBasisPoints.Count > 0 && now >= ImperialScheduleMoment(monday, (string)voting[0]) &&
                    now < ImperialScheduleMoment(monday, (string)voting[1]))
                {
                    state.Phase ??= "皇城竞猜";
                    state.Resources ??= $"剩余投票券 {field.RemainingPredictionTickets:N0}";
                    long vote = Math.Min(10, field.RemainingPredictionTickets);
                    foreach (var entry in field.OddsBasisPoints)
                        actions.Add(FieldAction("prediction", $"竞猜军团 {entry.Key}（{entry.Value / 10000m:P1}）", vote > 0 ? null : "投票券已用完",
                            option: entry.Key.ToString(CultureInfo.InvariantCulture), cost: $"投票券 ×{vote}", confirm: true));
                }

                if (field.Auction != null)
                {
                    state.Phase ??= "军团拍卖";
                    for (int i = 1; i <= field.Auction.Lots.Count; i++)
                    {
                        var lot = service.GetAuctionLotState(i, viewer);
                        if (lot.Lot == null) continue;
                        var key = i.ToString(CultureInfo.InvariantCulture);
                        string label = ItemName(lot.Lot.Id);
                        nodes.Add(new SeasonFieldNodeRow { Key = "lot:" + key, Name = label, CanSelect = true,
                            Detail = $"当前 {lot.Lot.Price:N0} 元宝 · {(lot.Lot.Done ? "已成交" : "待结算")}" });
                        if (node == null) state.SelectedNodeKey = node = "lot:" + key;
                        if (node != "lot:" + key) continue;
                        state.SelectionDetails = lot.Dividend > 0 ? $"{label} · 分红 {lot.Dividend:N0} 元宝" : label;
                        var gold = balance.QuantityOf("gold");
                        long escrow = lot.Lot.Buyer?.RoleId == viewer ? lot.Lot.Price : 0;
                        long bidIncrement = Math.Max(0, lot.MinimumBid - escrow);
                        long buyoutIncrement = Math.Max(0, lot.Buyout - escrow);
                        actions.Add(FieldAction("bid", $"出价 {lot.MinimumBid:N0} 元宝", lot.CanBid && lot.MinimumBid < lot.Buyout && gold >= bidIncrement ? null : "竞拍条件或余额不足",
                            option: key, cost: $"需扣元宝 ×{bidIncrement:N0}", confirm: true));
                        actions.Add(FieldAction("buyout", $"一口价 {lot.Buyout:N0} 元宝", lot.CanBid && gold >= buyoutIncrement ? null : "竞拍条件或余额不足",
                            option: key, cost: $"需扣元宝 ×{buyoutIncrement:N0}", confirm: true));
                    }
                    state.SelectedNodeKey = node;
                }
                panel.Show(state);
            }

            async Task Refresh(CancellationToken token)
            {
                legion = await service.StatusAsync(token);
                field = await service.EventAsync(token);
                await _app.Inventory.RefreshAsync(token);
                token.ThrowIfCancellationRequested();
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.RefreshRequested += () => Run(Refresh);
            panel.FormationRequested += () => openFormation(FormationMode.Imperial, Refresh);
            panel.ReportsRequested += () => OpenBattleHistory(showReplay);
            panel.NodeSelected += key => { node = key; Render(); };
            panel.ActionRequested += action =>
            {
                if (!action.CanExecute) return;
                string requestId = _app.NewRequestId();
                long vote = Math.Min(10, field.RemainingPredictionTickets);
                long bid = action.Key == "bid" ? service.GetAuctionLotState((int)ParseIdentity(action.Option), viewer).MinimumBid : 0;
                Run(async token =>
                {
                    switch (action.Key)
                    {
                        case "deploy": await service.DeployAsync(requestId, token); break;
                        case "camp": await service.CampAsync((int)ParseIdentity(action.Option), requestId, token); break;
                        case "march": await service.MarchAsync(action.NodeKey, requestId, token); break;
                        case "hit_gate": await service.HitGateAsync(action.NodeKey, requestId, token); break;
                        case "repair": await service.RepairAsync(requestId, token); break;
                        case "accelerate": await service.AccelerateAsync(requestId, token); break;
                        case "equip": await service.EquipAsync(action.Option switch
                        {
                            "ram" => SiegeEquipment.Ram, "catapult" => SiegeEquipment.Catapult,
                            "siege_tower" => SiegeEquipment.SiegeTower, "crossbow_cart" => SiegeEquipment.CrossbowCart,
                            _ => throw new ArgumentException("未知军械。")
                        }, requestId, token); break;
                        case "prediction": await service.PredictAsync(ParseIdentity(action.Option), vote, requestId, token); break;
                        case "bid": await service.BidAsync((int)ParseIdentity(action.Option), bid, field.Auction.LegionId, requestId, token); break;
                        case "buyout": await service.BuyoutAsync((int)ParseIdentity(action.Option), field.Auction.LegionId, requestId, token); break;
                        default: throw new ArgumentException("未知皇城指令。");
                    }
                    receipt = $"{action.Label}已提交";
                    await Refresh(token);
                });
            };
            panel.ShowLoading();
            Run(Refresh);
        }

        private static string ImperialNodeName(string id)
        {
            if (string.IsNullOrEmpty(id)) return "未部署";
            if (id.StartsWith("camp", StringComparison.Ordinal)) return "营地 " + id.Substring(4);
            if (id.StartsWith("supply", StringComparison.Ordinal)) return "粮站 " + id.Substring(6);
            if (id.StartsWith("forest", StringComparison.Ordinal)) return "林地 " + id.Substring(6);
            if (id.StartsWith("dam", StringComparison.Ordinal)) return "堤坝 " + id.Substring(3);
            return id switch { "gate1" => "北门", "gate2" => "东门", "gate3" => "南门", "gate4" => "西门", "hall" => "内殿", _ => id };
        }

        private static SeasonFieldActionView FieldAction(string key, string label, string reason, string node = null,
            int team = 1, int target = 0, string option = null, string cost = null, bool confirm = false) => new SeasonFieldActionView
            {
                Key = key, Label = label, NodeKey = node, Team = team, TargetSeat = target, Option = option,
                LockReason = reason, CostText = cost, CanExecute = reason == null, RequiresConfirmation = confirm
            };
    }
}
