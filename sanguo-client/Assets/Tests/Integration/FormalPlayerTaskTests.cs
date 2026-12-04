using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.Domains.Recruit;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        private const string TasksFixtureAddress = "http://127.0.0.1:18125";

        [UnityTest]
        public IEnumerator RecruitHallsDisplayBothOfficialTenDraws()
        {
            const string address = "http://127.0.0.1:18128";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            TapSeasonBuilding("recruit");
            yield return WaitUntil(() => RecruitTenTokenOffer(root) != null, "普通十连未显示正式令牌报价");
            const string normal = "normal_recruit_token";
            const string advanced = "advanced_recruit_token";
            long startNormal = app.Inventory.Store.Snapshot.QuantityOf(normal);
            long startAdvanced = app.Inventory.Store.Snapshot.QuantityOf(advanced);
            Click(RecruitTenTokenOffer(root));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf(normal), Is.EqualTo(startNormal));
            Click(FindHubButton(root, "确认招募"));
            yield return WaitUntil(() => app.Recruit.Store.Snapshot.Normal?.Results.Count == 10 &&
                ShownRecruitResults(root) == 10 && app.Inventory.Store.Snapshot.QuantityOf(normal) == startNormal - 10,
                "普通十连未展示完整权威结果和余额");
            var receipt = app.Recruit.Store.Snapshot.Normal;
            Assert.That(receipt.Cost.Asset, Is.EqualTo(normal));
            Assert.That(receipt.Results.Any(value => value.Quality == "blue"), Is.True);
            Assert.That(receipt.Results.All(value => value.Quality is "white" or "green" or "blue"), Is.True);

            yield return WaitUntil(() => FindHubButton(root, "名将招贤") != null, "高级池页签不可用");
            Click(FindHubButton(root, "名将招贤"));
            yield return WaitUntil(() => RecruitTenTokenOffer(root) != null && ShownRecruitResults(root) == 0,
                "高级池未显示报价或沿用了普通池结果");
            Click(RecruitTenTokenOffer(root));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf(advanced), Is.EqualTo(startAdvanced));
            Click(FindHubButton(root, "确认招募"));
            yield return WaitUntil(() => app.Recruit.Store.Snapshot.Advanced?.Results.Count == 10 &&
                ShownRecruitResults(root) == 10 && app.Inventory.Store.Snapshot.QuantityOf(advanced) == startAdvanced - 10,
                "高级十连未显示完整正式结果和余额");
            receipt = app.Recruit.Store.Snapshot.Advanced;
            Assert.That(receipt.Cost.Asset, Is.EqualTo(advanced));
            Assert.That(receipt.Results.Any(value => value.Quality is "purple" or "red"), Is.True);
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf(normal), Is.EqualTo(startNormal - 10));

            var pity = receipt.Pity;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            app = LoginSessionState.App;
            var read = app.Recruit.GetStatusAsync();
            yield return WaitUntil(() => read.IsCompleted, "重登后未读取正式高级保底");
            Assert.That(read.IsCompletedSuccessfully, Is.True);
            var restored = read.Result.PityFor(RecruitHall.Advanced);
            Assert.That((restored.Purple, restored.Red), Is.EqualTo((pity.Purple, pity.Red)));
        }

        private static int ShownRecruitResults(VisualElement root) => root.Q("playerHubBody")?
            .Query<VisualElement>(className: "player-hub-result-row").ToList().Count ?? 0;

        private static Button RecruitTenTokenOffer(VisualElement root) => root.Q("playerHubBody")?.Query<Label>().ToList()
            .Where(label => label.text == "10连招募 · 招募令" && !label.parent.Query<Label>().ToList().Any(tag => tag.text == "引导十连"))
            .Select(label => label.parent.parent.Q<Button>()).FirstOrDefault(button => button?.enabledInHierarchy == true);

        [UnityTest]
        public IEnumerator MainCityRedPointsTrackOfficialActions()
        {
            const string address = "http://127.0.0.1:18123";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var points = LoginSessionState.App.RedPoints;
            foreach (string badge in new[] { "dungeonsRedDot", "tasksRedDot", "eventsRedDot", "mailRedDot", "shopRedDot",
                "generalsRedDot", "chatRedDot", "chatFriendsRedDot", "legionRedDot" })
                Assert.That(RedPointShown(root, badge), Is.True, badge);
            Assert.That(RedPointShown(root, "staminaRedDot"), Is.EqualTo(points.GetCount("daily.meal") > 0));

            Click(root, "chatOpenBtn");
            Click(root, "chatTabFriends");
            yield return WaitUntil(() => IsUsable(root, "chatContactsAcceptButton"), "好友红点未打开正式待处理申请");
            Click(root, "chatContactsAcceptButton");
            yield return WaitUntil(() => points.GetCount("social.friend_request") == 0 &&
                !RedPointShown(root, "chatRedDot") && !RedPointShown(root, "chatFriendsRedDot"), "确认好友后红点未消失");
            Click(root, "chatContactsCloseButton");
            Click(root, "chatCloseBtn");

            yield return OpenPlayerHub(root, "btnLegion", "军团");
            yield return WaitUntil(() => IsUsable(root, "legionApproveButton"), "军团红点未打开正式待审批的入团申请");
            Click(root, "legionApproveButton");
            yield return WaitUntil(() => points.GetCount("social.legion_invite") == 0 && !RedPointShown(root, "legionRedDot"),
                "审批入团后军团红点未清除");
            Assert.That(RedPointShown(root, "mailRedDot"), Is.True);
        }

        [UnityTest]
        public IEnumerator DailyChestsAndOpeningTaskUseFormalClaims()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, TasksFixtureAddress, value => root = value);
            var app = LoginSessionState.App;
            long startingGold = app.Inventory.Store.Snapshot.QuantityOf("gold");
            long startingCopper = app.Inventory.Store.Snapshot.QuantityOf("copper");
            yield return OpenPlayerHub(root, "btnTasks", "军务任务");
            yield return WaitUntil(() => app.Tasks.Store.Snapshot.Status?.DailyPoints == 100 &&
                root.Q<Label>("taskSummaryTitle")?.text == "每日活跃度：100", "正式日常进度未加载");
            foreach (string chest in new[] { "20", "40", "60", "80", "100" })
            {
                string row = "taskRow-DailyChest-" + chest;
                yield return WaitUntil(() => IsTaskClaimUsable(root, row), $"{chest} 活跃宝箱不可领取");
                Click(root.Q<VisualElement>(row), "taskRowClaim");
                yield return WaitUntil(() => TaskRowState(root, row) == "已领取", $"{chest} 活跃宝箱未恢复已领状态");
            }
            yield return WaitUntil(() => app.Inventory.Store.Snapshot.QuantityOf("gold") == startingGold + 500,
                "五档正式宝箱未入账 500 元宝");
            yield return WaitUntil(() => IsUsable(root, "taskTabOpening"), "开服页签不可操作");
            Click(root, "taskTabOpening");
            const string opening = "taskRow-OpeningTask-opening_1_1_1";
            yield return WaitUntil(() => root.Q<Label>("taskSummaryTitle")?.text == "个人第 1 日" &&
                IsTaskClaimUsable(root, opening), "未展示可领的个人第 1 日目标");
            Assert.That(root.Q<Label>("taskSummaryMeta").text, Does.Contain("截止时间"));
            Click(root.Q<VisualElement>(opening), "taskRowClaim");
            yield return WaitUntil(() => TaskRowState(root, opening) == "已领取" &&
                app.Inventory.Store.Snapshot.QuantityOf("copper") == startingCopper + 1000, "个人目标未领取并入账");
        }

        [UnityTest]
        public IEnumerator OpeningWindowClosesButAchievementsStayClaimable()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, TasksFixtureAddress, value => root = value);
            var app = LoginSessionState.App;
            long startingTokens = app.Inventory.Store.Snapshot.QuantityOf("normal_recruit_token");
            yield return OpenPlayerHub(root, "btnTasks", "军务任务");
            yield return WaitUntil(() => app.Tasks.Store.Snapshot.Status?.OpeningDay == 15 && IsUsable(root, "taskTabOpening"),
                "未读取正式个人截止后的任务进度");
            Click(root, "taskTabOpening");
            const string claimed = "taskRow-OpeningTask-opening_1_1_1";
            const string expired = "taskRow-OpeningTask-opening_1_1_2";
            yield return WaitUntil(() => root.Q<Label>("taskSummaryTitle")?.text == "开服活动已结束" &&
                TaskRowState(root, expired) == "已结束", "领取窗口截止后未展示关闭状态");
            Assert.That(root.Q<Label>("taskSummaryMeta").text, Does.Contain("截止时间"));
            Assert.That(TaskRowState(root, claimed), Is.EqualTo("已领取"));
            Assert.That(IsTaskClaimUsable(root, expired), Is.False);

            Click(root, "taskTabAchievements");
            const string achievement = "taskRow-Achievement-ach_campaign_1";
            yield return WaitUntil(() => IsTaskClaimUsable(root, achievement), "终身成就被开服截止误锁");
            Click(root.Q<VisualElement>(achievement), "taskRowClaim");
            yield return WaitUntil(() => TaskRowState(root, achievement) == "已领取" &&
                app.Inventory.Store.Snapshot.QuantityOf("normal_recruit_token") == startingTokens + 2, "正式成就奖励未持久化");
        }

        private static string TaskRowState(VisualElement root, string row) =>
            root.Q<VisualElement>(row)?.Q<Label>("taskRowStatus")?.text;

        private static bool IsTaskClaimUsable(VisualElement root, string row) =>
            root.Q<VisualElement>(row) is { } entry && IsUsable(entry, "taskRowClaim");

        private static bool RedPointShown(VisualElement root, string name)
        {
            var badge = root.Q<VisualElement>(name);
            Assert.That(badge, Is.Not.Null, name);
            return !badge.ClassListContains("sg-hidden");
        }
    }
}
