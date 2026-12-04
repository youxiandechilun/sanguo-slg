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
        public IEnumerator LegionDailySettlesFormalSignChestResearchAndBoss()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18098", value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnLegion");
            yield return WaitUntil(() => IsUsable(root, "legionDailyButton"), "正式军团未显示日常入口");
            Click(root, "legionDailyButton");
            yield return WaitUntil(() => IsUsable(root, "legionSign2"), "符合条件的元宝签到未就绪");
            var initialGold = app.Inventory.Store.Snapshot.QuantityOf("gold");
            var initialWash = app.Inventory.Store.Snapshot.QuantityOf("wash_stone");
            var initialCopper = app.Inventory.Store.Snapshot.QuantityOf("copper");
            Click(root, "legionSign2");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(initialGold));
            Click(root, "legionDailyConfirm");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Daily?.CheckIn.Signed == true &&
                IsUsable(root, "legionChest1"), "签到提交未解锁第一个军团宝箱");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(initialGold - 30));
            Click(root, "legionChest1");
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("wash_stone") == initialWash + 2 &&
                IsUsable(root, "legionResearchattack"), "军团宝箱未实际入账");
            root.Q<TextField>("legionResearchAmount").value = "5";
            Click(root, "legionResearchattack");
            Click(root, "legionDailyConfirm");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Daily?.Research.Donated == 5 &&
                app.Inventory.Store.Snapshot.QuantityOf("copper") == initialCopper - 5000 &&
                IsUsable(root, "legionBossChallenge"), "实际捐献没有保存、扣费或显示正式首领窗口");
            Click(root, "legionBossChallenge");
            yield return WaitUntil(() => IsShown(root, "playbackPage") && app.Imperial.Store.Snapshot.Boss?.Damage > 0,
                "军团首领没有真实战斗与伤害回执");
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsShown(root, "settlementPage"), "军团首领未回放到结算");
            Click(root, "closeButton");
            yield return WaitUntil(() => IsUsable(root, "legionBossParticipation"), "正式军团首领参与奖未解锁");
            Click(root, "legionBossParticipation");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Daily?.Boss.ParticipationClaimed == true &&
                app.Inventory.Store.Snapshot.QuantityOf("wash_stone") == initialWash + 5, "军团首领参与奖没有写入库存和已领奖状态");
        }
    }
}
