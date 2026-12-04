using System;
using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.Domains.Activity;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator ActivityAndCommercialUseFormalPlayerReceipts()
        {
            const string address = "http://127.0.0.1:18092";
            const string fixture = "SANGUO_LIVEOPS_DELIVERY_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, address, value => root = value);
            var app = LoginSessionState.App;
            Click(root, "eventsTabBtn");
            Click(root, "welfareBtn");
            yield return WaitUntil(() => Enabled(root, "activityEntryopening_recharge_streak"), "活动列表未从正式服读取");
            Click(root, "activityEntryopening_recharge_streak");
            Click(root, "activityActionCheckIn_");
            yield return WaitUntil(() => app.Activity.Store.Snapshot.Find("opening_recharge_streak")?.Details is TaskLadderDetails ladder &&
                ladder.SignedToday && Enabled(root, "activityEntrydaily_online_welfare"), "玩家签到没有回到正式列表");

            Click(root, "activityEntrydaily_online_welfare");
            var online = (OnlineRewardDetails)app.Activity.Store.Snapshot.Find("daily_online_welfare").Details;
            Assert.That(online.MaxStepSeconds, Is.EqualTo(60));
            Assert.That(online.Tiers.Count, Is.EqualTo(3));
            Click(root, "activityEntrylucky_wheel");
            long copper = app.Inventory.Store.Snapshot.QuantityOf("copper");
            var drawTen = root.Query<Button>("activityActionDraw_").ToList().Find(button => button.text.Contains("十次"));
            Click(drawTen);
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("copper"), Is.EqualTo(copper));
            Click(root, "activityConfirm");
            yield return WaitUntil(() => app.Activity.Store.Snapshot.Find("lucky_wheel")?.Details is WheelDetails wheel &&
                wheel.Draws == 10 && Enabled(root, "activityActionClaim_wheel_ten"), "十抽及里程碑未返回正式回执");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("copper"), Is.EqualTo(copper - 22500));
            Click(root, "activityActionClaim_wheel_ten");
            yield return WaitUntil(() => app.Activity.Store.Snapshot.Find("lucky_wheel")?.Details is WheelDetails wheel &&
                wheel.Milestones.Any(row => row.Id == "wheel_ten" && row.Claimed) &&
                Enabled(root, "activityEntrycampaign_merit_exchange"), "十抽里程碑未正式入账");

            Click(root, "activityEntrycampaign_merit_exchange");
            Click(root, "activityActionExchange_merit_iron");
            Click(root, "activityConfirm");
            yield return WaitUntil(() => app.Activity.Store.Snapshot.Find("campaign_merit_exchange")?.Details is ExchangeShopDetails shop &&
                shop.Offers.Any(offer => offer.Id == "merit_iron" && offer.Remaining == 1) &&
                Enabled(root, "playerHubClose"), "活动兑换额度未更新");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("sandtable_merit"), Is.EqualTo(12));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("refine_iron"), Is.EqualTo(8));

            Click(root, "playerHubClose");
            Click(root, "btnShop");
            yield return WaitUntil(() => Enabled(root, "commercialRowdragon_jade_exchange"), "商城未显示正式钱包及商品");
            long jade = app.Inventory.Store.Snapshot.QuantityOf("dragon_jade");
            long gold = app.Inventory.Store.Snapshot.QuantityOf("gold");
            Click(root, "commercialActionexchange");
            Click(root, "commercialConfirm");
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("dragon_jade") == jade - 1 &&
                Enabled(root, "commercialSectionMonthlyCards"), "龙璧未走正式兑换入口");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold + 1));
            Click(root, "commercialSectionMonthlyCards");
            const string card = "commercialRowclaim:card:silver_card:0:0";
            yield return WaitUntil(() => Enabled(root, card), "白银月卡日领状态未返回");
            Click(root, card);
            Click(root, "commercialActionclaim");
            yield return WaitUntil(() => app.Commercial.Store.Snapshot.Status?.Claims.Any(claim => claim.Key == "silver_card" && claim.Claimed) == true &&
                Enabled(root, "commercialSectionMonthlyCards"), "白银月卡没有正式日领");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold + 301));
            Click(root, "playerHubClose");

            yield return SignInPreparedRole(fixture, address, value => root = value);
            app = LoginSessionState.App;
            Click(root, "btnShop");
            yield return WaitUntil(() => Enabled(root, "commercialSectionMonthlyCards"), "重登后商城打开失败");
            Click(root, "commercialSectionMonthlyCards");
            yield return WaitUntil(() => Enabled(root, card), "重登后白银月卡档位缺失");
            Click(root, card);
            Assert.That(Enabled(root, "commercialActionclaim"), Is.False, "同日重登后仍可重复领月卡");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold + 301));
        }

        private static bool Enabled(VisualElement root, string name) => root.Q<Button>(name)?.enabledInHierarchy == true;
    }
}
