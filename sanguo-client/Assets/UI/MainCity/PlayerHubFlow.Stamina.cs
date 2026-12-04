using System;
using System.Globalization;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Account;
using Sanguo.Network;
using Sanguo.UI.PlayerHub.Stamina;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        public void OpenStaminaRecovery()
        {
            var panel = StaminaRecoveryPanel.TryMount(_host);
            if (panel == null) { _feedback("体力补充界面尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);

            void Render(AccountStatus status)
            {
                var now = _app.Clock.UnixTimeMilliseconds;
                var meals = new StaminaMealRow[status.Meals.Count];
                for (int i = 0; i < meals.Length; i++)
                {
                    var meal = status.Meals[i];
                    meals[i] = new StaminaMealRow
                    {
                        Id = meal.Meal,
                        Name = meal.Meal switch { 1 => "午膳", 2 => "晚膳", 3 => "夜宵", _ => "定时补给" },
                        Window = $"{MealTime(meal.StartsAt)} – {MealTime(meal.EndsAt)}",
                        Amount = meal.Quantity,
                        Status = meal.Claimed ? StaminaMealStatus.Claimed :
                            meal.CanClaimAt(now) ? StaminaMealStatus.Available :
                            now < meal.StartsAt.ToUnixTimeMilliseconds() ? StaminaMealStatus.Upcoming : StaminaMealStatus.Ended
                    };
                }
                var gold = _app.Inventory.Store.Snapshot.QuantityOf("gold");
                panel.Show(new StaminaRecoveryViewState
                {
                    Stamina = status.Stamina,
                    StaminaCap = status.StaminaCap,
                    Gold = gold,
                    BuyAmount = _app.Config.Pve.StaminaPurchaseAmount,
                    PurchasesUsed = status.StaminaBuys,
                    PurchaseLimit = status.StaminaBuyLimit,
                    NextBuyGold = status.NextStaminaBuyGold,
                    RegenerationText = status.Stamina >= status.StaminaCap ? "已达自然恢复上限" :
                        status.NextStaminaAt is { } next ? $"下次自然恢复 {BeijingTime(next)}" : null,
                    BuyUnavailableReason = status.StaminaBuys >= status.StaminaBuyLimit ? "今日购买次数已用完" :
                        status.NextStaminaBuyGold > gold ? "元宝不足" : null,
                    Meals = meals
                });
            }

            async Task Refresh(CancellationToken token)
            {
                await Task.WhenAll(_app.Account.RefreshAsync(token), _app.Inventory.RefreshAsync(token));
                Render(_app.Account.Store.Snapshot.Status);
            }

            void Submit(Func<CancellationToken, Task<AccountMutation>> operation, StaminaRecoveryAction action,
                long recovered, long spent)
            {
                Run(async token =>
                {
                    try
                    {
                        await operation(token);
                    }
                    catch (GameApiException error) when (error.Code is 1108 or 1110 or 1114)
                    {
                        _retry = Refresh;
                        await Refresh(token);
                        throw;
                    }
                    await _app.Inventory.RefreshAsync(token);
                    var status = _app.Account.Store.Snapshot.Status;
                    Render(status);
                    panel.ShowReceipt(new StaminaRecoveryReceipt
                    {
                        Action = action,
                        CurrentStamina = status.Stamina,
                        RecoveredStamina = recovered,
                        GoldSpent = spent
                    });
                    if (action == StaminaRecoveryAction.Meal)
                        await _app.Tasks.RefreshRedPointsAsync(token);
                });
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.MealRequested += mealId =>
            {
                var meal = _app.Account.Store.Snapshot.Status?.Meals.FirstOrDefault(entry => entry.Meal == mealId);
                if (meal == null) { Run(Refresh); return; }
                string request = _app.NewRequestId();
                Submit(token => _app.Account.ClaimMealAsync(mealId, request, token), StaminaRecoveryAction.Meal, meal.Quantity, 0);
            };
            panel.BuyRequested += gold =>
            {
                string request = _app.NewRequestId();
                Submit(token => _app.Account.BuyStaminaAtPriceAsync(gold, request, token), StaminaRecoveryAction.Buy,
                    _app.Config.Pve.StaminaPurchaseAmount, gold);
            };
            panel.ShowLoading("正在读取体力余额与补给时间…");
            Run(Refresh);
        }

        private static string MealTime(DateTimeOffset moment) =>
            moment.ToOffset(TimeSpan.FromHours(8)).ToString("HH:mm", CultureInfo.InvariantCulture);
    }
}
