using System;
using System.Collections;
using System.Globalization;
using System.IO;
using NUnit.Framework;
using Sanguo.MainCity;
using Sanguo.UI;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        private const string SeasonFieldFixture = "SANGUO_SEASON_FIELD_DELIVERY_FIXTURE";

        [UnityTest]
        public IEnumerator OfficialEightCityBuildingsOpenTheirPages()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_REPORT_DELIVERY_FIXTURE", "http://127.0.0.1:18088", value => root = value);
            var status = LoginSessionState.App.Account.Store.Snapshot.Status;
            Assert.That(status.Home.Count, Is.EqualTo(8));
            foreach (var building in status.Home)
                Assert.That(building.Unlocked, Is.True, $"正式角色尚未开放 {building.Name}");

            var panels = new[]
            {
                (Building: "recruit", Title: "聚贤招募"), (Building: "training", Title: "征战演武"),
                (Building: "academy", Title: "主公养成"), (Building: "sheji", Title: "社稷百城"),
                (Building: "observation", Title: "九州沙盘"), (Building: "legion", Title: "皇城争夺")
            };
            foreach (var (building, title) in panels)
            {
                TapSeasonBuilding(building);
                yield return WaitUntil(() => root.Q<Label>("playerHubTitle")?.text == title && IsUsable(root, "playerHubClose"),
                    $"点击 {building} 未进入 {title}");
                Click(root, "playerHubClose");
            }

            TapSeasonBuilding("generals");
            yield return WaitUntil(() => IsUsable(root, "generalArchiveOpenButton"), "点将台未进入正式武将名册");
            Click(root, "worldEmblemBtn");
            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            yield return WaitUntil(() => !hud.IsSubPageOpen, "退出点将台后未返回主城");

            TapSeasonBuilding("gate");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "CampaignMap", "出征城门未进入正式地图");
        }

        [UnityTest]
        public IEnumerator SandtableFieldUsesFormalRouteMarchAndRecall()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18096", value => root = value);
            var input = JsonUtility.FromJson<SeasonFieldFixtureInput>(File.ReadAllText(Environment.GetEnvironmentVariable(SeasonFieldFixture)));
            Assert.That(input.prepared.node, Is.InRange(1, 180));
            TapSeasonBuilding("observation");
            yield return WaitUntil(() => IsUsable(root, "seasonRoom"), "九州正式大厅未收到当前赛区");
            Click(root, "seasonRoom");
            ListView tiles = null;
            yield return WaitUntil(() =>
            {
                tiles = root.Q<VisualElement>("seasonFieldRoot")?.Q<ListView>();
                return tiles?.itemsSource?.Count == 180;
            }, "九州战场未收到真实 180 地块");
            tiles.ScrollToItem(input.prepared.node - 1);
            string nodeName = "seasonFieldNode" + input.prepared.node.ToString(CultureInfo.InvariantCulture);
            yield return WaitUntil(() => IsUsable(root, nodeName), "未能滚动到真实目标地块");
            Click(root, nodeName);
            yield return WaitUntil(() => IsUsable(root, "seasonFieldActionroute"), "真实行军路线预览不可用");
            Click(root, "seasonFieldActionroute");
            yield return WaitUntil(() => IsUsable(root, "seasonFieldActionmarch"), "正式预览路线未开放出发");
            var app = LoginSessionState.App;
            Assert.That(app.Sandtable.Store.Snapshot.Player.Grain, Is.EqualTo(300));
            Click(root, "seasonFieldActionmarch");
            Assert.That(app.Sandtable.Store.Snapshot.Player.Grain, Is.EqualTo(300));
            Click(root, "seasonFieldConfirm");
            yield return WaitUntil(() => app.Sandtable.Store.Snapshot.Player?.Teams[0].ArrivalAt > 0 &&
                IsUsable(root, "seasonFieldActionrecall"), "正式行军未扣粮并进入行军状态");
            Assert.That(app.Sandtable.Store.Snapshot.Player.Grain, Is.EqualTo(290));
            Click(root, "seasonFieldActionrecall");
            yield return WaitUntil(() => app.Sandtable.Store.Snapshot.Player?.Teams[0].ArrivalAt == 0 &&
                IsUsable(root, "seasonFieldActionroute"), "正式召回未取消行军");
            Assert.That(app.Sandtable.Store.Snapshot.Player.Grain, Is.EqualTo(295));
        }

        [UnityTest]
        public IEnumerator ImperialFieldUsesFormalDeploymentEquipmentAndMarch()
        {
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, "http://127.0.0.1:18094", value => root = value);
            var app = LoginSessionState.App;
            long role = app.Account.Store.Snapshot.Session.Role.RoleId;
            TapSeasonBuilding("legion");
            yield return WaitUntil(() => IsUsable(root, "seasonRoom"), "皇城大厅未收到正式决赛房间");
            Click(root, "seasonRoom");
            yield return WaitUntil(() => IsUsable(root, "seasonFieldActiondeploy"), "皇城军团队伍无法部署");
            Click(root, "seasonFieldActiondeploy");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Teams.TryGetValue(role, out var team) && team.At == "camp1" &&
                IsUsable(root, "seasonFieldActionequip"), "正式部署没有进入营地或开启军械");
            var ram = root.Query<Button>("seasonFieldActionequip").ToList().Find(button => button.text.Contains("冲车"));
            Click(ram);
            var noEquipment = app.Imperial.Store.Snapshot.Teams[role].Equipment;
            Assert.That(noEquipment, Is.Null.Or.Empty);
            Click(root, "seasonFieldConfirm");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Teams[role].Equipment == "ram" &&
                IsUsable(root, "seasonFieldNodesupply1"), "确认后正式军械没有写入");
            Click(root, "seasonFieldNodesupply1");
            yield return WaitUntil(() => IsUsable(root, "seasonFieldActionmarch"), "相邻粮站未开放行军");
            Click(root, "seasonFieldActionmarch");
            yield return WaitUntil(() => app.Imperial.Store.Snapshot.Teams[role].Moving == "supply1", "正式行军未保留目标");
        }

        [UnityTest]
        public IEnumerator ImperialFinalDivisionSurvivesRelogin()
        {
            const string server = "http://127.0.0.1:18120";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, server, value => root = value);
            var input = JsonUtility.FromJson<SeasonFieldFixtureInput>(File.ReadAllText(Environment.GetEnvironmentVariable(SeasonFieldFixture))).prepared;
            string division = input.imperial_room == 1 ? "乙区" : "丙区";
            TapSeasonBuilding("legion");
            yield return WaitUntil(() => root.Q<Label>("imperialFinalRoomTitle")?.text.StartsWith(division) == true &&
                IsUsable(root, "seasonRoom"), "皇城大厅未显示正式结算分组");
            Assert.That(root.Q<Label>("imperialFinalRoomSettlement").text, Does.Contain($"第 {input.imperial_rank} 名"));
            Click(root, "seasonRoom");
            yield return WaitUntil(() => IsShown(root, "seasonFieldRoot") &&
                root.Q<Label>("imperialFinalRoomTitle")?.text.StartsWith(division) == true, "正式分组未带到皇城战场");
            Assert.That(root.Q<Label>("imperialFinalRoomSettlement").text, Does.Contain($"第 {input.imperial_rank} 名"));

            yield return SignInPreparedRole(SeasonFieldFixture, server, value => root = value);
            TapSeasonBuilding("legion");
            yield return WaitUntil(() => root.Q<Label>("imperialFinalRoomTitle")?.text.StartsWith(division) == true,
                "重登后未从正式结算恢复房间");
            Assert.That(root.Q<Label>("imperialFinalRoomSettlement").text, Does.Contain($"第 {input.imperial_rank} 名"));
        }

        private static void TapSeasonBuilding(string buildingId)
        {
            var city = UnityEngine.Object.FindFirstObjectByType<MainCitySceneRenderer>();
            Assert.That(city, Is.Not.Null);
            var building = city.transform.Find("Building_" + buildingId);
            Assert.That(building, Is.Not.Null);
            Assert.That(city.HitTestWorldPoint(building.position.x, building.position.y)?.Id, Is.EqualTo(buildingId));
            city.SendMessage("HandleMapTapped", (Vector2)Camera.main.WorldToScreenPoint(building.position));
        }

        [Serializable]
        private sealed class SeasonFieldFixtureInput
        {
            public PreparedSeasonField prepared;
        }

        [Serializable]
        private sealed class PreparedSeasonField
        {
            public int node;
            public string replay_seed;
            public string instance_id;
            public int imperial_room;
            public int imperial_rank;
        }
    }
}
