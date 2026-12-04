using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Activity;
using Sanguo.Domains.Shared;
using Sanguo.UI.PlayerHub;
using Sanguo.UI.PlayerHub.Activities;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenActivities()
        {
            var panel = ActivityHubPanel.TryMount(_host);
            if (panel == null) { _feedback("活动界面资源尚未就绪。"); return; }
            var service = _app.Activity;
            string selected = null;
            ActivityReceipt receipt = null;

            void Render(ActivitySnapshot snapshot)
            {
                var entries = new List<ActivityHubEntry>(snapshot.Activities.Count);
                foreach (var entry in snapshot.Activities)
                {
                    entries.Add(new ActivityHubEntry
                    {
                        Id = entry.Id, Title = entry.Name, CanOpen = true,
                        Template = (ActivityTemplateKind)entry.Template,
                        WindowText = $"{BeijingTime(entry.Window.StartAt)} 至 {BeijingTime(entry.Window.EndAt)}",
                        StatusText = entry.Gate?.Met == false ? ActivityConditionText(entry.Gate) : null,
                        ClaimableCount = entry.ClaimableCount
                    });
                }

                var current = snapshot.Find(selected) ?? snapshot.Activities.FirstOrDefault();
                selected = current?.Id;
                var state = new ActivityHubViewState { Entries = entries, SelectedActivityId = selected };
                if (current != null) BindActivity(state, current);
                if (receipt?.ActivityId == selected)
                {
                    switch (receipt?.Result)
                    {
                        case ActivityClaim claim:
                            state.ReceiptText = "活动奖励已领取";
                            state.ReceiptRewards = Rewards(claim.Rewards);
                            break;
                        case ActivityCheckIn sign when sign.SignedToday:
                            state.ReceiptText = "今日签到成功";
                            break;
                        case ActivityDraw draw:
                            state.ReceiptText = $"已抽取 {draw.Outcomes.Count} 次，触发保底 {draw.Outcomes.Count(outcome => outcome.Pity)} 次";
                            state.ReceiptRewards = Rewards(draw.Outcomes.SelectMany(outcome => outcome.Rewards)
                                .GroupBy(reward => reward.ItemId)
                                .Select(group => new AssetAmount(group.Key, group.Sum(reward => reward.Quantity))).ToArray());
                            break;
                        case ActivityExchange exchange:
                            state.ReceiptText = $"已兑换 {exchange.Quantity:N0} 份，本期剩余 {exchange.Remaining:N0} 份";
                            state.ReceiptRewards = Rewards(exchange.Rewards);
                            break;
                    }
                }
                panel.Show(state);
            }

            void OnActivityChanged(ActivitySnapshot snapshot)
            {
                if (_pending == null || _pending.IsCompleted) Render(snapshot);
            }

            async Task Refresh(CancellationToken token)
            {
                await _app.Inventory.RefreshAsync(token);
                var snapshot = await service.RefreshAsync(token);
                token.ThrowIfCancellationRequested();
                Render(snapshot);
            }

            Attach(panel, panel.ShowError, panel.SetPending, () => service.Store.Changed -= OnActivityChanged);
            service.Store.Changed += OnActivityChanged;
            panel.CloseRequested += Close;
            panel.RefreshRequested += () => Run(Refresh);
            panel.RetryRequested += Retry;
            panel.ActivitySelected += id => { selected = id; Render(service.Store.Snapshot); };
            panel.ActionRequested += action =>
            {
                if (!action.CanExecute || selected != action.ActivityId) return;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    receipt = action.Kind switch
                    {
                        ActivityHubActionKind.Claim => await service.ClaimAsync(action.ActivityId, action.Key, id, token),
                        ActivityHubActionKind.CheckIn => await service.CheckInAsync(action.ActivityId, id, token),
                        ActivityHubActionKind.Draw => await service.DrawAsync(action.ActivityId, action.Quantity, id, token),
                        ActivityHubActionKind.Exchange => await service.ExchangeAsync(action.ActivityId, action.Key, action.Quantity, id, token),
                        _ => throw new ArgumentException("未知活动操作。")
                    };
                    await Refresh(token);
                });
            };
            panel.ShowLoading();
            Run(Refresh);
        }

        private void BindActivity(ActivityHubViewState state, ActivityEntry entry)
        {
            var rows = new List<ActivityHubRow>();
            var actions = new List<ActivityHubAction>();
            state.Rows = rows;
            state.Actions = actions;
            var now = _app.Clock.UnixTimeMilliseconds;
            string blocked = !entry.Window.Contains(now) ? "活动尚未开始或已结束"
                : entry.Gate?.Met == false ? ActivityConditionText(entry.Gate) : null;

            void RewardRow(string key, string title, string progress, bool claimed, bool eligible,
                IReadOnlyList<AssetAmount> rewards, string condition = null)
            {
                var reason = claimed ? "已领取" : blocked ?? (eligible ? null : condition ?? "尚未达成");
                rows.Add(new ActivityHubRow
                {
                    Id = key, Title = title, ProgressText = progress, LockReason = reason, Rewards = Rewards(rewards),
                    Action = ActivityCommand(entry, ActivityHubActionKind.Claim, key, "领取", reason)
                });
            }

            switch (entry.Details)
            {
                case TaskLadderDetails tasks:
                    state.ProgressText = $"已领取 {tasks.Tasks.Count(task => task.Claimed)}/{tasks.Tasks.Count} 项";
                    if (tasks.SignIn)
                        actions.Add(ActivityCommand(entry, ActivityHubActionKind.CheckIn, null, "签到",
                            tasks.SignedToday ? "今日已签到" : blocked));
                    for (int i = 0; i < tasks.Tasks.Count; i++)
                    {
                        var task = tasks.Tasks[i];
                        RewardRow(task.Id, $"悬赏 {i + 1}", ActivityConditionText(task.Condition), task.Claimed,
                            task.Condition?.Met == true, task.Rewards);
                    }
                    break;
                case OnlineRewardDetails online:
                    state.ProgressText = $"今日累计在线 {online.Seconds:N0} 秒";
                    foreach (var tier in online.Tiers)
                        RewardRow(tier.Id, $"在线 {tier.Seconds:N0} 秒", $"{online.Seconds:N0}/{tier.Seconds:N0} 秒",
                            tier.Claimed, tier.Claimable, tier.Rewards);
                    break;
                case WheelDetails wheel:
                    state.ProgressText = $"累计抽取 {wheel.Draws:N0} 次 · 今日免费 {wheel.FreeRemaining:N0} 次";
                    if (wheel.PityIn.HasValue) state.ProgressText += $" · 距保底 {wheel.PityIn.Value:N0} 次";
                    var wheelBlocked = blocked ?? (wheel.UnlockGate?.Met == false ? ActivityConditionText(wheel.UnlockGate) : null);
                    foreach (var milestone in wheel.Milestones)
                        RewardRow(milestone.Id, $"累计抽取 {milestone.Draws:N0} 次", $"{wheel.Draws:N0}/{milestone.Draws:N0}",
                            milestone.Claimed, milestone.Claimable, milestone.Rewards, wheelBlocked);
                    AddActivityPrizes(rows, wheel.Pool, "奖池", "prize");
                    AddActivityPrizes(rows, wheel.PityPool, "保底奖池", "pity");
                    foreach (long count in new[] { 1L, 10L })
                    {
                        long paid = Math.Max(0, count - wheel.FreeRemaining);
                        bool payable = paid == 0 || wheel.Cost != null && wheel.Cost.Quantity <= long.MaxValue / paid;
                        long cost = paid == 0 || !payable ? 0 : wheel.Cost.Quantity * paid;
                        string reason = wheelBlocked ?? (!payable ? "当前抽取费用无效" :
                            paid > 0 && _app.Inventory.Store.Snapshot.QuantityOf(wheel.Cost.ItemId) < cost ? "余额不足" : null);
                        actions.Add(ActivityCommand(entry, ActivityHubActionKind.Draw, null, count == 1 ? "抽取一次" : "抽取十次",
                            reason, count, paid == 0 ? "免费" : payable ? $"{ItemName(wheel.Cost.ItemId)} ×{cost:N0}" : null, paid > 0));
                    }
                    break;
                case ExchangeShopDetails shop:
                    foreach (var offer in shop.Offers)
                    {
                        var cost = string.Join("、", offer.Costs.Select(amount => $"{ItemName(amount.ItemId)} ×{amount.Quantity:N0}"));
                        string reason = blocked ?? (offer.Remaining <= 0 ? "本期已兑完" :
                            offer.Require?.Met == false ? ActivityConditionText(offer.Require) :
                            !offer.Available ? "尚未开放" :
                            offer.Costs.Any(amount => _app.Inventory.Store.Snapshot.QuantityOf(amount.ItemId) < amount.Quantity) ? "余额不足" : null);
                        rows.Add(new ActivityHubRow
                        {
                            Id = offer.Id, Title = "兑换奖励", ProgressText = $"本期剩余 {offer.Remaining:N0}/{offer.Limit:N0} 份",
                            LockReason = reason, Rewards = Rewards(offer.Rewards),
                            Action = ActivityCommand(entry, ActivityHubActionKind.Exchange, offer.Id, "兑换", reason, 1, cost, true)
                        });
                    }
                    break;
            }
        }

        private void AddActivityPrizes(List<ActivityHubRow> rows, IReadOnlyList<WheelPrize> prizes, string title, string prefix)
        {
            long total = prizes.Sum(prize => prize.Weight);
            for (int i = 0; i < prizes.Count; i++)
            {
                var prize = prizes[i];
                rows.Add(new ActivityHubRow { Id = $"{prefix}:{i}", Title = title,
                    ProgressText = $"{(double)prize.Weight / total:P2}", Rewards = Rewards(prize.Rewards) });
            }
        }

        private static ActivityHubAction ActivityCommand(ActivityEntry entry, ActivityHubActionKind kind, string key,
            string label, string reason, long quantity = 0, string cost = null, bool confirm = false) => new ActivityHubAction
            {
                ActivityId = entry.Id, Kind = kind, Key = key, Label = label, LockReason = reason,
                Quantity = quantity, CostText = cost, RequiresConfirmation = confirm, CanExecute = reason == null
            };

        private string ActivityConditionText(ActivityCondition condition)
        {
            if (condition == null) return "条件未满足";
            if (condition.All.Count > 0) return string.Join(" 且 ", condition.All.Select(ActivityConditionText));
            if (condition.Any.Count > 0) return "满足其一（" + string.Join(" 或 ", condition.Any.Select(ActivityConditionText)) + "）";
            string metric = condition.Metric switch
            {
                "account_level" => "主公等级", "main_clears" => "主线累计通关", "battle_win" => "战斗胜场",
                "enemies_killed" => "击败敌军", "recharge_fen" => "充值金额（分）", "battle_damage" => "战斗伤害",
                "asset_spent" => $"消耗{ItemName(condition.Subject)}", "item_balance" => $"持有{ItemName(condition.Subject)}",
                "sign_in" => "签到天数", "pvp_battle_win" => "对战胜场", "online_seconds" => "在线秒数", _ => "活动进度"
            };
            if (condition.WireOperator == "distinct_days" && condition.Metric != "sign_in") metric = "达标天数";
            if (condition.WireOperator == "count") metric += "达标次数";
            return $"{metric} {condition.Value:N0}/{condition.Target:N0}";
        }
    }
}
