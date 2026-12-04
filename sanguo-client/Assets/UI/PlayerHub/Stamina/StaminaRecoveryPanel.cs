using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Stamina
{
    public enum StaminaMealStatus
    {
        Upcoming,
        Available,
        Claimed,
        Ended
    }

    public enum StaminaRecoveryAction
    {
        Meal,
        Buy
    }

    public sealed class StaminaMealRow
    {
        public int Id { get; set; }
        public string Name { get; set; }
        public string Window { get; set; }
        public long Amount { get; set; }
        public StaminaMealStatus Status { get; set; }
    }

    public sealed class StaminaRecoveryViewState
    {
        public long Stamina { get; set; }
        public long StaminaCap { get; set; }
        public long Gold { get; set; }
        public long BuyAmount { get; set; }
        public int PurchasesUsed { get; set; }
        public int PurchaseLimit { get; set; }
        public long? NextBuyGold { get; set; }
        public string RegenerationText { get; set; }
        public string BuyUnavailableReason { get; set; }
        public IReadOnlyList<StaminaMealRow> Meals { get; set; }
    }

    public sealed class StaminaRecoveryReceipt
    {
        public StaminaRecoveryAction Action { get; set; }
        public long CurrentStamina { get; set; }
        public long RecoveredStamina { get; set; }
        public long GoldSpent { get; set; }
    }

    public sealed class StaminaRecoveryPanel : IDisposable
    {
        private readonly PlayerHubShell shell;
        private readonly VisualElement root;
        private readonly Label staminaValue;
        private readonly Label regenLabel;
        private readonly Label goldValue;
        private readonly VisualElement receiptBox;
        private readonly Label receiptTitle;
        private readonly Label receiptCurrent;
        private readonly Label receiptGained;
        private readonly Label receiptCost;
        private readonly ScrollView mealList;
        private readonly Label emptyMealsLabel;
        private readonly Label quotaValue;
        private readonly Label buyAmountValue;
        private readonly Label buyCostValue;
        private readonly Label buyReasonLabel;
        private readonly Button buyButton;
        private readonly VisualElement confirmBox;
        private readonly Label confirmSummary;
        private readonly Button confirmButton;
        private readonly Button cancelButton;
        private readonly List<KeyValuePair<Button, Action>> mealBindings = new List<KeyValuePair<Button, Action>>();

        private StaminaRecoveryViewState currentState;
        private long? confirmQuote;
        private bool confirmOpen;
        private bool pending;
        private bool disposed;

        public event Action<int> MealRequested;
        public event Action<long> BuyRequested;
        public event Action CloseRequested;
        public event Action RetryRequested;

        public static StaminaRecoveryPanel TryMount(VisualElement host)
        {
            var shell = PlayerHubShell.TryMount(host, "体力补充");
            return shell == null ? null : new StaminaRecoveryPanel(shell);
        }

        private StaminaRecoveryPanel(PlayerHubShell shell)
        {
            this.shell = shell;

            root = new VisualElement { name = "staminaRecoveryRoot" };
            root.AddToClassList("stamina-root");

            var styleSheet = Resources.Load<StyleSheet>("SanguoStaminaRecovery");
            if (styleSheet != null)
            {
                root.styleSheets.Add(styleSheet);
            }

            var header = new VisualElement();
            header.AddToClassList("stamina-header");

            var staminaBlock = new VisualElement();
            staminaBlock.AddToClassList("stamina-stat-block");
            staminaValue = new Label();
            staminaValue.AddToClassList("stamina-stat-primary");
            regenLabel = new Label();
            regenLabel.AddToClassList("stamina-stat-sub");
            regenLabel.style.display = DisplayStyle.None;
            staminaBlock.Add(staminaValue);
            staminaBlock.Add(regenLabel);

            goldValue = new Label();
            goldValue.AddToClassList("stamina-gold-badge");
            header.Add(staminaBlock);
            header.Add(goldValue);
            root.Add(header);

            receiptBox = new VisualElement { name = "staminaReceipt" };
            receiptBox.AddToClassList("stamina-receipt");
            receiptBox.style.display = DisplayStyle.None;
            receiptTitle = new Label();
            receiptTitle.AddToClassList("stamina-receipt-title");
            var receiptMetrics = new VisualElement();
            receiptMetrics.AddToClassList("stamina-receipt-metrics");
            receiptCurrent = new Label { name = "staminaReceiptCurrent" };
            receiptCurrent.AddToClassList("stamina-receipt-item");
            receiptGained = new Label { name = "staminaReceiptGained" };
            receiptGained.AddToClassList("stamina-receipt-item");
            receiptCost = new Label { name = "staminaReceiptCost" };
            receiptCost.AddToClassList("stamina-receipt-item");
            receiptMetrics.Add(receiptCurrent);
            receiptMetrics.Add(receiptGained);
            receiptMetrics.Add(receiptCost);
            receiptBox.Add(receiptTitle);
            receiptBox.Add(receiptMetrics);
            root.Add(receiptBox);

            var mealsSection = new VisualElement();
            mealsSection.AddToClassList("stamina-card");
            var mealsTitle = new Label("定时补给");
            mealsTitle.AddToClassList("stamina-section-title");
            mealsSection.Add(mealsTitle);

            mealList = new ScrollView();
            mealList.AddToClassList("stamina-meal-list");
            emptyMealsLabel = new Label("当前无补给时段");
            emptyMealsLabel.AddToClassList("stamina-empty");
            emptyMealsLabel.style.display = DisplayStyle.None;
            mealsSection.Add(mealList);
            mealsSection.Add(emptyMealsLabel);
            root.Add(mealsSection);

            var buySection = new VisualElement();
            buySection.AddToClassList("stamina-card");
            var buyTop = new VisualElement();
            buyTop.AddToClassList("stamina-buy-top");
            var buyTitle = new Label("元宝购买");
            buyTitle.AddToClassList("stamina-section-title");
            quotaValue = new Label();
            quotaValue.AddToClassList("stamina-quota");
            buyTop.Add(buyTitle);
            buyTop.Add(quotaValue);
            buySection.Add(buyTop);

            var buyBody = new VisualElement();
            buyBody.AddToClassList("stamina-buy-body");
            var buyDetails = new VisualElement();
            buyDetails.AddToClassList("stamina-buy-details");
            buyAmountValue = new Label();
            buyAmountValue.AddToClassList("stamina-buy-amount");
            buyCostValue = new Label();
            buyCostValue.AddToClassList("stamina-buy-cost");
            buyReasonLabel = new Label();
            buyReasonLabel.AddToClassList("stamina-buy-reason");
            buyReasonLabel.style.display = DisplayStyle.None;
            buyDetails.Add(buyAmountValue);
            buyDetails.Add(buyCostValue);
            buyDetails.Add(buyReasonLabel);

            buyButton = new Button { name = "staminaBuyButton", text = "购买体力" };
            buyButton.AddToClassList("stamina-btn-primary");
            buyBody.Add(buyDetails);
            buyBody.Add(buyButton);
            buySection.Add(buyBody);

            confirmBox = new VisualElement();
            confirmBox.AddToClassList("stamina-confirm");
            confirmBox.style.display = DisplayStyle.None;
            confirmSummary = new Label();
            confirmSummary.AddToClassList("stamina-confirm-text");
            var confirmActions = new VisualElement();
            confirmActions.AddToClassList("stamina-confirm-actions");
            confirmButton = new Button { name = "staminaBuyConfirm", text = "确认购买" };
            confirmButton.AddToClassList("stamina-btn-confirm");
            cancelButton = new Button { name = "staminaBuyCancel", text = "取消" };
            cancelButton.AddToClassList("stamina-btn-cancel");
            confirmActions.Add(confirmButton);
            confirmActions.Add(cancelButton);
            confirmBox.Add(confirmSummary);
            confirmBox.Add(confirmActions);
            buySection.Add(confirmBox);
            root.Add(buySection);

            shell.Body.Add(root);
            shell.CloseRequested += OnShellClose;
            shell.RetryRequested += OnShellRetry;
            buyButton.clicked += OnBuyClicked;
            confirmButton.clicked += OnConfirmBuyClicked;
            cancelButton.clicked += OnCancelConfirmClicked;
        }

        public void Show(StaminaRecoveryViewState state)
        {
            if (disposed)
            {
                return;
            }

            if (state == null)
            {
                ShowError("体力补充数据为空");
                return;
            }

            currentState = state;
            pending = false;
            CloseConfirm();
            shell.SetPending(false);

            staminaValue.text = $"体力 {state.Stamina}/{state.StaminaCap}";
            if (string.IsNullOrWhiteSpace(state.RegenerationText))
            {
                regenLabel.text = string.Empty;
                regenLabel.style.display = DisplayStyle.None;
            }
            else
            {
                regenLabel.text = state.RegenerationText;
                regenLabel.style.display = DisplayStyle.Flex;
            }

            goldValue.text = $"元宝 {state.Gold}";
            RenderMeals(state.Meals);
            RenderPurchase(state);
            RefreshInteractables();
            shell.Show();
        }

        public void ShowReceipt(StaminaRecoveryReceipt receipt)
        {
            if (disposed)
            {
                return;
            }

            if (receipt == null)
            {
                receiptBox.style.display = DisplayStyle.None;
                return;
            }

            receiptTitle.text = receipt.Action == StaminaRecoveryAction.Buy ? "购买体力结果" : "定时补给结果";
            receiptCurrent.text = $"当前体力 {receipt.CurrentStamina}";
            receiptGained.text = $"恢复体力 +{receipt.RecoveredStamina}";
            receiptCost.text = $"消耗元宝 {receipt.GoldSpent}";
            receiptBox.style.display = DisplayStyle.Flex;
        }

        public void ShowLoading(string message)
        {
            if (disposed)
            {
                return;
            }

            CloseConfirm();
            pending = false;
            shell.SetPending(false);
            RefreshInteractables();
            shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (disposed)
            {
                return;
            }

            CloseConfirm();
            pending = false;
            shell.SetPending(false);
            RefreshInteractables();
            shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (disposed)
            {
                return;
            }

            this.pending = pending;
            shell.SetPending(pending, message);
            RefreshInteractables();
        }

        public void Hide()
        {
            if (disposed)
            {
                return;
            }

            CloseConfirm();
            receiptBox.style.display = DisplayStyle.None;
            pending = false;
            shell.SetPending(false);
            RefreshInteractables();
            shell.Hide();
        }

        public void Dispose()
        {
            if (disposed)
            {
                return;
            }

            disposed = true;
            ClearMealBindings();
            buyButton.clicked -= OnBuyClicked;
            confirmButton.clicked -= OnConfirmBuyClicked;
            cancelButton.clicked -= OnCancelConfirmClicked;
            shell.CloseRequested -= OnShellClose;
            shell.RetryRequested -= OnShellRetry;
            MealRequested = null;
            BuyRequested = null;
            CloseRequested = null;
            RetryRequested = null;
            root.RemoveFromHierarchy();
            shell.Dispose();
        }

        private void RenderMeals(IReadOnlyList<StaminaMealRow> meals)
        {
            ClearMealBindings();
            mealList.Clear();

            if (meals == null || meals.Count == 0)
            {
                mealList.style.display = DisplayStyle.None;
                emptyMealsLabel.style.display = DisplayStyle.Flex;
                return;
            }

            mealList.style.display = DisplayStyle.Flex;
            emptyMealsLabel.style.display = DisplayStyle.None;

            for (int i = 0; i < meals.Count; i++)
            {
                var row = meals[i];
                if (row == null)
                {
                    continue;
                }

                var rowElement = new VisualElement();
                rowElement.AddToClassList("stamina-meal-row");

                var nameLabel = new Label(row.Name ?? string.Empty);
                nameLabel.AddToClassList("stamina-meal-name");
                var windowLabel = new Label(row.Window ?? string.Empty);
                windowLabel.AddToClassList("stamina-meal-window");
                var amountLabel = new Label($"体力 +{row.Amount}");
                amountLabel.AddToClassList("stamina-meal-amount");

                rowElement.Add(nameLabel);
                rowElement.Add(windowLabel);
                rowElement.Add(amountLabel);

                if (row.Status == StaminaMealStatus.Available)
                {
                    int mealId = row.Id;
                    var claimButton = new Button { name = $"staminaMeal{mealId}Claim", text = "领取" };
                    claimButton.AddToClassList("stamina-btn-claim");
                    Action handler = () => OnMealClicked(mealId);
                    claimButton.clicked += handler;
                    mealBindings.Add(new KeyValuePair<Button, Action>(claimButton, handler));
                    rowElement.Add(claimButton);
                }
                else
                {
                    var statusLabel = new Label(FormatMealStatus(row.Status));
                    statusLabel.AddToClassList("stamina-meal-status");
                    statusLabel.AddToClassList(row.Status == StaminaMealStatus.Claimed ? "is-claimed" : "is-inactive");
                    rowElement.Add(statusLabel);
                }

                mealList.Add(rowElement);
            }
        }

        private void ClearMealBindings()
        {
            for (int i = 0; i < mealBindings.Count; i++)
            {
                mealBindings[i].Key.clicked -= mealBindings[i].Value;
            }

            mealBindings.Clear();
        }

        private void RenderPurchase(StaminaRecoveryViewState state)
        {
            quotaValue.text = $"今日已购 {state.PurchasesUsed}/{state.PurchaseLimit}";
            buyAmountValue.text = $"恢复体力 +{state.BuyAmount}";
            buyCostValue.text = state.NextBuyGold.HasValue && state.NextBuyGold.Value >= 0
                ? $"本次消耗 {state.NextBuyGold.Value} 元宝"
                : "暂无有效报价";

            string unavailable = GetUnavailableReason(state);
            if (string.IsNullOrWhiteSpace(unavailable))
            {
                buyReasonLabel.text = string.Empty;
                buyReasonLabel.style.display = DisplayStyle.None;
            }
            else
            {
                buyReasonLabel.text = unavailable;
                buyReasonLabel.style.display = DisplayStyle.Flex;
            }
        }

        private void RefreshInteractables()
        {
            bool canBuy = CanBuy(currentState);
            buyButton.SetEnabled(!pending && !confirmOpen && canBuy);
            confirmButton.SetEnabled(!pending && confirmOpen && canBuy);
            cancelButton.SetEnabled(!pending && confirmOpen);

            for (int i = 0; i < mealBindings.Count; i++)
            {
                mealBindings[i].Key.SetEnabled(!pending);
            }
        }

        private void OnMealClicked(int mealId)
        {
            if (disposed || pending || currentState == null)
            {
                return;
            }

            CloseConfirm();
            receiptBox.style.display = DisplayStyle.None;
            SetPending(true, "正在领取体力...");
            MealRequested?.Invoke(mealId);
        }

        private void OnBuyClicked()
        {
            if (disposed || pending || confirmOpen || !CanBuy(currentState))
            {
                return;
            }

            long quote = currentState.NextBuyGold.Value;
            confirmQuote = quote;
            confirmOpen = true;
            confirmSummary.text = $"确认消耗 {quote} 元宝，获得 {currentState.BuyAmount} 点体力？";
            confirmBox.style.display = DisplayStyle.Flex;
            RefreshInteractables();
        }

        private void OnConfirmBuyClicked()
        {
            if (disposed || pending || !confirmOpen || !CanBuy(currentState) || !confirmQuote.HasValue)
            {
                return;
            }

            long quote = confirmQuote.Value;
            if (currentState.NextBuyGold != quote)
            {
                CloseConfirm();
                RefreshInteractables();
                return;
            }

            CloseConfirm();
            receiptBox.style.display = DisplayStyle.None;
            SetPending(true, "正在购买体力...");
            BuyRequested?.Invoke(quote);
        }

        private void OnCancelConfirmClicked()
        {
            if (disposed || pending || !confirmOpen)
            {
                return;
            }

            CloseConfirm();
            RefreshInteractables();
        }

        private void CloseConfirm()
        {
            confirmOpen = false;
            confirmQuote = null;
            confirmSummary.text = string.Empty;
            confirmBox.style.display = DisplayStyle.None;
        }

        private void OnShellClose()
        {
            if (!disposed)
            {
                CloseRequested?.Invoke();
            }
        }

        private void OnShellRetry()
        {
            if (disposed || pending)
            {
                return;
            }

            CloseConfirm();
            RetryRequested?.Invoke();
        }

        private static bool CanBuy(StaminaRecoveryViewState state)
        {
            return state != null
                && state.NextBuyGold.HasValue
                && state.NextBuyGold.Value >= 0
                && state.BuyAmount > 0
                && state.PurchasesUsed < state.PurchaseLimit
                && state.Gold >= state.NextBuyGold.Value
                && string.IsNullOrWhiteSpace(state.BuyUnavailableReason);
        }

        private static string GetUnavailableReason(StaminaRecoveryViewState state)
        {
            if (state == null)
            {
                return "当前不可购买";
            }

            if (!string.IsNullOrWhiteSpace(state.BuyUnavailableReason))
            {
                return state.BuyUnavailableReason;
            }

            if (state.PurchasesUsed >= state.PurchaseLimit)
            {
                return "今日购买次数已达上限";
            }

            if (!state.NextBuyGold.HasValue || state.NextBuyGold.Value < 0 || state.BuyAmount <= 0)
            {
                return "当前暂无可购买档位";
            }

            if (state.Gold < state.NextBuyGold.Value)
            {
                return "元宝不足";
            }

            return null;
        }

        private static string FormatMealStatus(StaminaMealStatus status)
        {
            switch (status)
            {
                case StaminaMealStatus.Upcoming:
                    return "未开始";
                case StaminaMealStatus.Claimed:
                    return "已领取";
                case StaminaMealStatus.Ended:
                    return "已结束";
                default:
                    return "可领取";
            }
        }
    }
}
