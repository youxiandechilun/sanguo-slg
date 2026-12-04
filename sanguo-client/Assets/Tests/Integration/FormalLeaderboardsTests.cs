using System.Collections;
using System.Globalization;
using System.Linq;
using NUnit.Framework;
using Sanguo.App;
using Sanguo.UI;
using Sanguo.UI.PlayerHub.Leaderboard;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator MainCityReadsFourFormalLeaderboards()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_LEADERBOARD_DELIVERY_FIXTURE", "http://127.0.0.1:18095", value => root = value);
            var app = LoginSessionState.App;
            var power = app.Leaderboards.ListAsync(PlayerLeaderboard.Power);
            var legion = app.Leaderboards.ListAsync(PlayerLeaderboard.Legion);
            yield return WaitUntil(() => power.IsCompleted && legion.IsCompleted, "正式个人与军团排名未返回");
            var individual = power.Result.Mine;
            var group = legion.Result.Mine;
            Assert.That(individual.Id, Is.EqualTo(app.Account.Store.Snapshot.Session.Role.RoleId.ToString(CultureInfo.InvariantCulture)));
            Assert.That(individual.Score, Is.GreaterThan(0));
            Assert.That(group, Is.Not.Null);
            Assert.That(group.Id, Is.Not.EqualTo(individual.Id));

            Click(root, "eventsTabBtn");
            yield return WaitUntil(() => IsUsable(root, "leaderboardOpen"), "主城活动抽屉未显示排行榜");
            Click(root, "leaderboardOpen");
            yield return WaitUntil(() => IsUsable(root, "leaderboardTabPower"), "社稷榜未正常返回并开启榜单切换");
            Click(root, "leaderboardTabPower");
            yield return WaitUntil(() => BoardContains(root, individual), "个人战力榜未显示未经舍入的正式 ID 与积分");
            Click(root, "leaderboardTabLegion");
            yield return WaitUntil(() => BoardContains(root, group), "军团榜未按本团 ID 及分数显示当前排名");
            Click(root, "leaderboardTabSandtable");
            yield return WaitUntil(() => root.Q<Label>("leaderboardStatus")?.text.Contains("尚未报名") == true &&
                root.Q<ListView>("leaderboardRows")?.itemsSource?.Count == 0, "未报名的正式九州榜应显示服务端锁定原因及空列表");
        }

        private static bool BoardContains(VisualElement root, PlayerLeaderboardEntry expected) =>
            root.Q<ListView>("leaderboardRows")?.itemsSource?.Cast<LeaderboardRow>()
                .Any(row => row.SubjectId == expected.Id && row.Value == expected.Score && row.IsCurrent) == true;
    }
}
