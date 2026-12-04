using System.Collections;
using NUnit.Framework;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator MainCityClaimsMealAndBuysStaminaAtTheQuotedPrice()
        {
            const string server = "http://127.0.0.1:18118";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, server, value => root = value);
            var app = LoginSessionState.App;
            var initial = app.Account.Store.Snapshot.Status;
            long gold = app.Inventory.Store.Snapshot.QuantityOf("gold");
            TapSeasonBuilding("training");
            Assert.That(root.Q<Label>("toastText").text, Is.EqualTo("校场尚未开放。"));
            Assert.That(root.Q<Label>("playerHubTitle"), Is.Null);

            Click(root, "addStaminaBtn");
            yield return WaitUntil(() => IsUsable(root, "staminaMeal1Claim"), "正式午膳未按服务时间开放");
            Assert.That(IsUsable(root, "staminaMeal2Claim"), Is.False);
            Click(root, "staminaMeal1Claim");
            yield return WaitUntil(() => app.Account.Store.Snapshot.Status?.Meals[0].Claimed == true &&
                IsShown(root, "staminaReceipt") && IsUsable(root, "staminaBuyButton"), "午膳未实际领取");
            Assert.That(root.Q<Label>("staminaReceiptGained").text, Does.EndWith("+60"));
            Assert.That(app.Account.Store.Snapshot.Status.Stamina, Is.EqualTo(initial.Stamina + 60));

            Click(root, "staminaBuyButton");
            yield return WaitUntil(() => IsUsable(root, "staminaBuyConfirm"), "体力购买未显示正式报价确认");
            Click(root, "staminaBuyCancel");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold));
            Assert.That(app.Account.Store.Snapshot.Status.StaminaBuys, Is.Zero);
            for (int purchase = 1; purchase <= 2; purchase++)
            {
                Click(root, "staminaBuyButton");
                Click(root, "staminaBuyConfirm");
                yield return WaitUntil(() => app.Account.Store.Snapshot.Status?.StaminaBuys == purchase &&
                    app.Inventory.Store.Snapshot.QuantityOf("gold") == gold - 50 * purchase && IsShown(root, "staminaReceipt"),
                    "体力购买没有收到正式扣发回执");
                Assert.That(root.Q<Label>("staminaReceiptGained").text, Does.EndWith("+120"));
                Assert.That(root.Q<Label>("staminaReceiptCost").text, Does.EndWith("50"));
                Assert.That(app.Account.Store.Snapshot.Status.Stamina, Is.EqualTo(initial.Stamina + 60 + 120 * purchase));
            }
            Assert.That(IsUsable(root, "staminaBuyButton"), Is.False);

            yield return SignInPreparedRole(SeasonFieldFixture, server, value => root = value);
            var restored = LoginSessionState.App.Account.Store.Snapshot.Status;
            Assert.That(restored.Meals[0].Claimed, Is.True);
            Assert.That(restored.StaminaBuys, Is.EqualTo(2));
            Assert.That(restored.Stamina, Is.EqualTo(initial.Stamina + 300));
            Assert.That(LoginSessionState.App.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold - 100));
        }
    }
}
