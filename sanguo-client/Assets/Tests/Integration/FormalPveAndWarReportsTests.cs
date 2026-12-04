using System;
using System.Collections;
using System.IO;
using System.Globalization;
using System.Linq;
using NUnit.Framework;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Formation;
using Sanguo.MainCity;
using Sanguo.UI;
using Sanguo.UI.Campaign.Statistics;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator DemonAndBaguaUseFormalBattleAndSettlement()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_PVE_DELIVERY_FIXTURE", LocalSeasonServer, value => root = value);
            var app = LoginSessionState.App;
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => FindHubButton(root, "魔将讨伐") != null, "正式副本入口未开放魔将讨伐");
            Click(FindHubButton(root, "魔将讨伐"));
            yield return WaitUntil(() => IsUsable(root, "demonChallenge") && app.Pve.Store.Current.Demon != null,
                "魔将状态、今日次数或挑战未就绪");
            int demonAttempts = app.Pve.Store.Current.Demon.AttemptsUsed;
            long damage = app.Pve.Store.Current.Demon.TotalDamage;
            Click(root, "demonChallenge");
            yield return WaitUntil(() => IsShown(root, "playbackPage") && app.Pve.Store.Current.Demon.AttemptsUsed == demonAttempts + 1,
                "魔将实际挑战未产生正式战报和次数回执");
            Assert.That(app.Pve.Store.Current.Demon.TotalDamage, Is.GreaterThan(damage));
            Assert.That(root.Q<Label>("playbackTitle").text, Is.EqualTo("魔将讨伐"));
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "魔将权威战报未到结算");
            Click(root, "closeButton");
            Click(root, "playerHubClose");

            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => FindHubButton(root, "八卦奇门") != null, "正式副本入口未开放八卦奇门");
            Click(FindHubButton(root, "八卦奇门"));
            yield return WaitUntil(() => FindMazeChallenge(root) != null && app.Pve.Store.Current.Maze != null,
                "八卦正式首层战斗节点未就绪");
            int floor = app.Pve.Store.Current.Maze.Floor;
            Click(FindMazeChallenge(root));
            yield return WaitUntil(() => IsShown(root, "playbackPage") && app.Pve.Store.Current.Maze.Floor > floor,
                "八卦正式战斗未推进楼层及播放战报");
            Assert.That(root.Q<Label>("playbackTitle").text, Is.EqualTo("八卦奇门"));
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "八卦权威战报未到结算");
            Click(root, "closeButton");
            Assert.That(root.Q<Button>("baguaReplay").enabledInHierarchy, Is.True);
            Click(root, "playerHubClose");
        }

        [UnityTest]
        public IEnumerator FormalLowPrivilegePvpSkipUnlocksAtThreeSeconds()
        {
            const string address = "http://127.0.0.1:18128";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, address, value => root = value);
            var app = LoginSessionState.App;
            var role = app.Account.Store.Snapshot.Status;
            Assert.That(role.Level, Is.EqualTo(25));
            Assert.That(role.VipLevel, Is.Zero);
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "校场练习的正式战报入口不可用");
            Click(root, "battleHistoryButton");
            yield return WaitUntil(() => FindHistoryReplay(root, "校场练习")?.enabledInHierarchy == true,
                "正式练习战报未保存");
            Click(FindHistoryReplay(root, "校场练习"));
            yield return WaitUntil(() => IsShown(root, "playbackPage") && app.Replay.DurationSeconds > 3.5,
                "没有打开可测试跳过时限的权威战报");

            var replay = app.Replay;
            replay.SetSpeed(BattlePlaybackSpeed.Normal);
            replay.Pause();
            Assert.That(replay.ElapsedSeconds, Is.LessThan(2.9));
            Assert.That(IsUsable(root, "skipButton"), Is.False);
            replay.Play();
            replay.Tick(2.9 - replay.ElapsedSeconds);
            replay.Pause();
            yield return null;
            Assert.That(IsUsable(root, "skipButton"), Is.False, "2.9 秒已提前放开跳过");

            replay.Play();
            replay.Tick(3.0 - replay.ElapsedSeconds);
            replay.Pause();
            yield return WaitUntil(() => IsUsable(root, "skipButton"), "恰到 3 秒时跳过按钮仍未开放");
            Assert.That(replay.ElapsedSeconds, Is.EqualTo(3.0).Within(0.001));
            Click(root, "skipButton");
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "允许跳过后未打开练习结算");
        }

        [UnityTest]
        public IEnumerator ArenaRankChallengeCreditsAndRestoresTheOfficialResult()
        {
            const string fixture = "SANGUO_ARENA_RANK_DELIVERY_FIXTURE";
            const string address = "http://127.0.0.1:18103";
            const string mode = "校场演武";
            const string report = "校场排位";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, address, value => root = value);
            var app = LoginSessionState.App;
            long goldBefore = app.Inventory.Store.Snapshot.QuantityOf("gold");

            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => FindHubButton(root, mode) != null, "正式校场入口未开放");
            Click(FindHubButton(root, mode));
            yield return WaitUntil(() => app.Arena.Store.Current.Seat != null && FindHubButton(root, "刷新对手") != null,
                "校场未读取正式席位或刷新未就绪");
            var start = app.Arena.Store.Current;
            Assert.That(start.Seat.Rank, Is.InRange(2, 3));
            Assert.That(start.RemainingAttempts, Is.EqualTo(5));
            Click(FindHubButton(root, "刷新对手"));
            yield return WaitUntil(() => FindHubButton(root, "挑战第 1 名") != null, "未出现正式榜首候选");
            Click(FindHubButton(root, "挑战第 1 名"));
            yield return WaitUntil(() => IsShown(root, "playbackPage") && root.Q<Label>("playbackTitle")?.text == report,
                "正式排位挑战未打开权威回放");
            var result = app.Arena.Store.Current;
            Assert.That(result.Seat.Rank, Is.EqualTo(1));
            Assert.That(result.RemainingAttempts, Is.EqualTo(4));
            Assert.That(result.LastBattle.HistoryGold, Is.EqualTo(100));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(goldBefore + 100));
            long seed = app.Replay.Replay.Seed;
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "正式排位战报未进入结算");
            Assert.That(root.Q<VisualElement>("settlementRewards").Query<Label>().ToList().Any(label => label.text == "元宝 x100"));

            yield return SignInPreparedRole(fixture, address, value => root = value);
            app = LoginSessionState.App;
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(goldBefore + 100));
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => FindHubButton(root, mode) != null, "重登后校场入口不可用");
            Click(FindHubButton(root, mode));
            yield return WaitUntil(() => app.Arena.Store.Current.Seat?.Rank == 1 && app.Arena.Store.Current.RemainingAttempts == 4,
                "重登未恢复榜首及次数");
            yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "重登后战报录入口不可用");
            Click(root, "battleHistoryButton");
            yield return WaitUntil(() => FindHistoryReplay(root, report)?.enabledInHierarchy == true, "重登后查不到正式排位战报");
            Click(FindHistoryReplay(root, report));
            yield return WaitUntil(() => IsShown(root, "playbackPage") && app.Replay.Replay?.Seed == seed,
                "重开战报未恢复本场原始种子");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("gold"), Is.EqualTo(goldBefore + 100));
        }

        [UnityTest]
        public IEnumerator CompetitiveRecentReportsOpenOriginalReplays()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_REPORT_DELIVERY_FIXTURE", "http://127.0.0.1:18088", value => root = value);
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "副本入口未显示战报录");
            Click(root, "battleHistoryButton");
            yield return WaitUntil(() => FindHistoryReplay(root, "社稷百城") != null &&
                FindHistoryReplay(root, "校场排位") != null && FindHistoryReplay(root, "校场练习") != null,
                "角色实际校场和社稷的三份战报未汇入战报录");

            var app = LoginSessionState.App;
            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            long copper = hud.SyncedCopper;
            foreach (string source in new[] { "社稷百城", "校场排位", "校场练习" })
            {
                Click(FindHistoryReplay(root, source));
                yield return WaitUntil(() => IsShown(root, "playbackPage") && root.Q<Label>("playbackTitle")?.text == source,
                    $"{source}没有打开该域的原始回放");
                var replay = app.Replay.Replay;
                Assert.That(replay?.Events.Count, Is.GreaterThan(0));
                yield return WaitUntil(() => IsUsable(root, "skipButton"), $"{source}未开放跳过动画");
                Click(root, "skipButton");
                yield return WaitUntil(() => IsUsable(root, "closeButton"), $"{source}没有到达结算");
                Click(root, "battleStatisticsButton");
                yield return WaitUntil(() => IsShown(root, "battleStatsRows"), $"{source}没有展示战报伤害统计");
                var attackers = replay.FinalUnits.Where(unit => unit.Side == 0).Select(unit => unit.UnitId).ToHashSet();
                var damage = replay.Events.Where(entry => (entry.Type is "hit" or "skill" or "tactic") &&
                    attackers.Contains(entry.ActorId)).Sum(entry => (decimal)entry.Damage);
                var list = root.Q<ListView>("battleStatsRows");
                Assert.That(list.itemsSource.Count, Is.EqualTo(attackers.Count));
                Assert.That(list.itemsSource.Cast<BattleStatisticsRow>().Sum(row =>
                    decimal.Parse(row.DamageDealt, CultureInfo.InvariantCulture)), Is.EqualTo(damage));
                Click(root, "battleStatsDefenseTab");
                Assert.That(list.itemsSource.Count, Is.EqualTo(replay.FinalUnits.Count(unit => unit.Side == 1)));
                Click(root.Q<VisualElement>("battleStatisticsHost").Q<Button>("playerHubClose"));
                yield return WaitUntil(() => !IsShown(root, "battleStatsRows") && IsUsable(root, "closeButton"),
                    $"{source}关闭统计后未返回结算");
                Click(root, "closeButton");
            }
            Assert.That(hud.SyncedCopper, Is.EqualTo(copper));
            Click(root, "playerHubClose");
        }

        [UnityTest]
        public IEnumerator SandtableReportUsesFormalStatistics()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18117", value => root = value);
            var input = JsonUtility.FromJson<SeasonFieldFixtureInput>(File.ReadAllText(Environment.GetEnvironmentVariable(SeasonFieldFixture)));
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "副本入口未显示战报录");
            Click(root, "battleHistoryButton");
            yield return WaitUntil(() => FindHistoryReplay(root, "九州沙盘")?.enabledInHierarchy == true,
                "正式九州战报未进入战报录");
            Click(FindHistoryReplay(root, "九州沙盘"));
            yield return WaitUntil(() => IsUsable(root, "skipButton"), "九州回放未开放跳过动画");
            var app = LoginSessionState.App;
            Assert.That(app.Replay.Replay.Seed.ToString(CultureInfo.InvariantCulture), Is.EqualTo(input.prepared.replay_seed));
            Assert.That(app.Replay.UnitCount, Is.GreaterThan(1));
            Click(root, "skipButton");
            yield return WaitUntil(() => IsUsable(root, "battleStatisticsButton"), "九州战报未进入可统计的结算");
            Click(root, "battleStatisticsButton");
            yield return WaitUntil(() => IsShown(root, "battleStatsRows"), "九州战报未显示权威数值");
            Click(root, "battleStatsDefenseTab");
            Assert.That(root.Q<ListView>("battleStatsRows").itemsSource.Count, Is.GreaterThan(0));
        }

        [UnityTest]
        public IEnumerator ImperialReportUsesTheResultForEachParticipant()
        {
            const string address = "http://127.0.0.1:18089";
            VisualElement root = null;
            long firstSeed = 0;
            for (int side = 0; side < 2; side++)
            {
                string fixture = side == 0 ? "SANGUO_IMPERIAL_ATTACKER_FIXTURE" : "SANGUO_IMPERIAL_DEFENDER_FIXTURE";
                yield return SignInPreparedRole(fixture, address, value => root = value);
                yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
                yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "皇城战报入口不可用");
                Click(root, "battleHistoryButton");
                const string title = "洛阳皇城战";
                yield return WaitUntil(() => FindHistoryReplay(root, title)?.enabledInHierarchy == true, "皇城战报未出现在角色列表");
                var row = FindHistoryReplay(root, title);
                string outcome = row.parent.Q<Label>("battleHistoryOutcome").text;
                Click(row);
                yield return WaitUntil(() => IsShown(root, "playbackPage") && root.Q<Label>("playbackTitle")?.text == title,
                    "皇城历史未加载权威回放");
                var app = LoginSessionState.App;
                Assert.That(outcome, Is.EqualTo(app.Replay.Replay.WinnerSide == side ? "胜利" : "未获胜"));
                Assert.That(app.Replay.UnitCount, Is.GreaterThan(1));
                if (side == 0) firstSeed = app.Replay.Replay.Seed;
                else Assert.That(app.Replay.Replay.Seed, Is.EqualTo(firstSeed));
                yield return WaitUntil(() => IsUsable(root, "skipButton"), "皇城回放未开放跳过动画");
                Click(root, "skipButton");
                yield return WaitUntil(() => IsUsable(root, "closeButton"), "皇城权威回放未到结算");
                Click(root, "closeButton");
                Click(root, "playerHubClose");
            }
        }

        [UnityTest]
        public IEnumerator ShejiAttackAndSandtableFormationUseIndependentPresets()
        {
            const string address = "http://127.0.0.1:18089";
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_SHEJI_DELIVERY_FIXTURE", address, value => root = value);
            var app = LoginSessionState.App;
            var city = UnityEngine.Object.FindFirstObjectByType<MainCitySceneRenderer>();
            Assert.That(city, Is.Not.Null);
            var building = city.transform.Find("Building_sheji");
            Assert.That(building, Is.Not.Null);
            Assert.That(city.HitTestWorldPoint(building.position.x, building.position.y)?.Id, Is.EqualTo("sheji"));
            city.SendMessage("HandleMapTapped", (Vector2)Camera.main.WorldToScreenPoint(building.position));
            yield return WaitUntil(() => root.Q<ListView>("shejiCityList")?.itemsSource?.Count == 100 && IsUsable(root, "shejiFormation"),
                "主城社稷未显示百城与实际布阵入口");

            long originalVersion = app.Formation.Store.Snapshot.PresetFor(FormationMode.Sheji).Version;
            Click(root, "shejiFormation");
            yield return WaitUntil(() => IsUsable(root, "formationModeSandtable"), "社稷未打开通用布阵");
            Click(root, "formationModeSandtable");
            var owned = app.Formation.Store.Snapshot.Owned;
            Assert.That(owned.Count, Is.GreaterThanOrEqualTo(3));
            for (int squad = 0; squad < 3; squad++)
            {
                Click(root, $"formationSquad{squad}");
                Click(root, "formationSlot0_0");
                string hero = "formationHero" + owned[squad].GeneralInstanceId.ToString(CultureInfo.InvariantCulture);
                yield return WaitUntil(() => IsUsable(root, hero), $"九州第 {squad + 1} 队未显示可上阵武将");
                Click(root, hero);
                yield return WaitUntil(() => IsUsable(root, "formationSave"), $"九州第 {squad + 1} 队无法保存");
            }
            Click(root, "formationSave");
            yield return WaitUntil(() => app.Formation.Store.Snapshot.PresetFor(FormationMode.Sandtable).Draft.Squads.Count == 3,
                "正式保存未得到三个独立九州编队");
            Assert.That(app.Formation.Store.Snapshot.PresetFor(FormationMode.Sheji).Version, Is.EqualTo(originalVersion));
            var panels = root.Query<VisualElement>("playerHubRoot").ToList();
            Click(panels[panels.Count - 1].Q<Button>("playerHubClose"));

            var cities = root.Q<ListView>("shejiCityList");
            cities.ScrollToItem(50);
            yield return WaitUntil(() => IsUsable(root, "shejiCity_51"), "百城无法滚动至第 51 城");
            Click(root, "shejiCity_51");
            yield return WaitUntil(() => app.Sheji.Store.Snapshot.SelectedCity?.Id == 51 && IsUsable(root, "shejiChallenge"),
                "已选的中立城无法提交正式挑战");
            long orders = app.Sheji.CurrentOrderQuantity;
            Click(root, "shejiChallenge");
            yield return WaitUntil(() => app.Sheji.Store.Snapshot.OwnedCity?.Id == 51 && IsShown(root, "playbackPage"),
                "中立城未实际占领或缺正式回放");
            Assert.That(app.Sheji.CurrentOrderQuantity, Is.EqualTo(orders));
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsUsable(root, "closeButton"), "社稷正式战报未到结算");
            Click(root, "closeButton");
            yield return WaitUntil(() => IsUsable(root, "shejiDefend"), "社稷护罩内未开放正式换防");
            long occupiedVersion = app.Sheji.Store.Snapshot.OwnedCity.Version;
            Click(root, "shejiDefend");
            yield return WaitUntil(() => app.Sheji.Store.Snapshot.OwnedCity?.Version > occupiedVersion, "护罩内阵容未实际换防");
            Click(root, "playerHubClose");
        }

        private static IEnumerator SignInPreparedRole(string variable, string address, Action<VisualElement> ready)
        {
            string path = Environment.GetEnvironmentVariable(variable);
            if (Environment.GetEnvironmentVariable("SANGUO_API_BASE_URL") != address || string.IsNullOrEmpty(path))
                Assert.Ignore("此回归仅使用明确提供夹具的本机隔离主服。");
            Assert.That(File.Exists(path), Is.True, "找不到正式测试夹具");
            var fixture = JsonUtility.FromJson<ChatFixture>(File.ReadAllText(path));
            Assert.That(fixture.game_url, Is.EqualTo(address));
            Assert.That(fixture.players, Is.Not.Empty);
            var player = fixture.players[0];
            yield return SceneManager.LoadSceneAsync("Login");
            yield return WaitUntil(LoginUiReady, "正式测试无法加载登录场景");
            var login = UnityEngine.Object.FindFirstObjectByType<LoginSceneController>();
            var root = login.GetComponent<UIDocument>().rootVisualElement;
            Submit(root, player.account, player.password, false);
            yield return WaitUntil(() => login.IsLoggedIn, "隔离角色正式登录失败");
            Assert.That(login.SelectedServer.Id, Is.EqualTo(player.origin_server_id));
            Click(root, "btnEnterGame");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "选角未进入正式主城");
            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            yield return WaitUntil(() => hud.OnlineSynced, "主城正式角色快照未返回");
            ready(hud.GetComponent<UIDocument>().rootVisualElement);
        }

        private static Button FindMazeChallenge(VisualElement root) => root.Q<VisualElement>("playerHubBody")?.Query<Button>()
            .ToList().Find(button => button.enabledInHierarchy && button.name?.StartsWith("baguaChoice", StringComparison.Ordinal) == true &&
                button.text?.Contains("（挑战") == true);

        private static Button FindHistoryReplay(VisualElement root, string mode) => root.Q<ListView>("battleHistoryList")?
            .Query<Label>("battleHistoryMode").ToList().Find(label => label.text == mode)?.parent?.Q<Button>("battleHistoryReplayButton");
    }
}
