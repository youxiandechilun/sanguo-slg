using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator FormalOfflineAfkAndPaidQuickAfkSettleAndRestore()
        {
            const string address = "http://127.0.0.1:18131";
            const string offline = "领取离线收益";
            const string fifty = "快速挂机（50 元宝）";
            const string eighty = "快速挂机（80 元宝）";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            var wallet = app.Inventory.Store.Snapshot;
            long copper = wallet.QuantityOf("copper");
            long books = wallet.QuantityOf("expbook");
            long gold = wallet.QuantityOf("gold");
            long experience = app.Account.Store.Snapshot.Status.AccountExperience;
            Assert.That(app.Account.Store.Snapshot.Status.VipLevel, Is.EqualTo(7));

            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return SelectPveMode(root, "挂机巡营");
            yield return WaitUntil(() => app.Pve.Store.Current.Afk?.Seconds == 86400 &&
                FindHubButton(root, offline) != null && FindHubButton(root, fifty) != null, "未显示正式离线封顶或首付报价");
            Assert.That(app.Pve.Store.Current.Afk.QuickUsed, Is.EqualTo(1));
            Click(FindHubButton(root, offline));
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("copper") == copper + 100990 &&
                app.Inventory.Store.Snapshot.QuantityOf("expbook") == books + 11793 && FindHubButton(root, fifty) != null,
                "正式离线收益未按封顶报价入账");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(gold));
            Assert.That(app.Account.Store.Snapshot.Status.AccountExperience, Is.EqualTo(experience + 1684));
            Click(FindHubButton(root, fifty));
            yield return WaitUntil(() => app.Pve.Store.Current.Afk?.QuickUsed == 2 && FindHubButton(root, eighty) != null &&
                app.Inventory.Store.Snapshot.QuantityOf("gold") == gold - 50, "付费快挂未扣 50 或未显示下一档 80");

            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            app = LoginSessionState.App;
            wallet = app.Inventory.Store.Snapshot;
            Assert.That(wallet.QuantityOf("gold"), Is.EqualTo(gold - 50));
            Assert.That(wallet.QuantityOf("copper"), Is.EqualTo(copper + 109405));
            Assert.That(wallet.QuantityOf("expbook"), Is.EqualTo(books + 12775));
            Assert.That(app.Account.Store.Snapshot.Status.AccountExperience, Is.EqualTo(experience + 1824));
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return SelectPveMode(root, "挂机巡营");
            yield return WaitUntil(() => app.Pve.Store.Current.Afk?.QuickUsed == 2 && FindHubButton(root, eighty) != null,
                "重登未恢复第二档付费价格和用量");
            Assert.That(app.Pve.Store.Current.Afk.Seconds, Is.LessThan(60));
        }

        [UnityTest]
        public IEnumerator DailyPveUsesFormalChallengeSweepTowerAndQuickAfk()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18090", value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnDungeons");
            yield return WaitUntil(() => app.Pve.Store.Current.DailyDungeons.Count == 9 && FindHubButton(root, "挑战") != null, "未读取九种日常本与挑战入口");
            var first = app.Pve.Store.Current.DailyDungeons[0].Id;
            long count = app.Pve.Store.Current.DailyDungeons[0].RemainingAttempts;
            Click(FindHubButton(root, "挑战"));
            yield return FinishPveReplay(root);
            yield return WaitUntil(() => app.Pve.Store.Current.DailyDungeons.First(dungeon => dungeon.Id == first).HighestClearedTier >= 1 &&
                FindHubButton(root, "扫荡") != null, "实际挑战未开放日常扫荡");
            Click(FindHubButton(root, "扫荡"));
            yield return WaitUntil(() => app.Pve.Store.Current.DailyDungeons.First(dungeon => dungeon.Id == first).RemainingAttempts == count - 2,
                "日常挑战与扫荡未各扣一次");

            yield return SelectPveMode(root, "精英征讨");
            const string eliteChallenge = "挑战（胜利消耗体力）";
            yield return WaitUntil(() => app.Pve.Store.Current.EliteBosses.FirstOrDefault()?.Unlocked == true && FindHubButton(root, eliteChallenge) != null,
                "主线通关第十关后首精英未开放");
            Click(FindHubButton(root, eliteChallenge));
            yield return FinishPveReplay(root);
            Assert.That(app.Pve.Store.Current.EliteBosses[0].Stars, Is.GreaterThan(0));

            yield return SelectPveMode(root, "过关斩将");
            yield return WaitUntil(() => FindHubButton(root, "挑战第 1 层") != null, "塔首层未开放");
            Click(FindHubButton(root, "挑战第 1 层"));
            yield return FinishPveReplay(root);
            Assert.That(app.Pve.Store.Current.Tower.HighestFloor, Is.EqualTo(1));

            yield return SelectPveMode(root, "挂机巡营");
            const string freeQuickAfk = "快速挂机（免费）";
            yield return WaitUntil(() => FindHubButton(root, freeQuickAfk) != null, "完成地形关后没有首个免费快速挂机入口");
            int used = app.Pve.Store.Current.Afk.QuickUsed;
            Click(FindHubButton(root, freeQuickAfk));
            yield return WaitUntil(() => app.Pve.Store.Current.Afk?.QuickUsed == used + 1, "快速挂机未按正式回执计次");

            yield return SelectPveMode(root, "校场演武");
            yield return WaitUntil(() => FindHubButton(root, "无排名练习") != null, "校场无排名练习入口未读到");
            Click(FindHubButton(root, "无排名练习"));
            yield return FinishPveReplay(root);
        }

        private static IEnumerator SelectPveMode(VisualElement root, string title)
        {
            yield return WaitUntil(() => FindHubButton(root, title) != null, $"副本页签未就绪 · {title}");
            Click(FindHubButton(root, title));
        }

        private static IEnumerator FinishPveReplay(VisualElement root)
        {
            yield return WaitUntil(() => IsShown(root, "playbackPage"), "正式挑战未进入权威战报回放");
            var replay = LoginSessionState.App.Replay;
            replay.Tick(replay.DurationSeconds);
            yield return WaitUntil(() => IsShown(root, "settlementPage"), "权威回放未进入结算");
            Click(root, "closeButton");
        }
    }
}
