using System.Collections;
using NUnit.Framework;
using Sanguo.Pve;
using Sanguo.UI;
using Sanguo.WorldMap;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator FormalTutorialCoachAndRosterSynthesisRecoverPlayerState()
        {
            const string server = "http://127.0.0.1:18090";
            const string terrain = "SANGUO_TERRAIN_DELIVERY_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(SeasonFieldFixture, server, value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return WaitUntil(() => IsUsable(root, "rosterSynthesisOpen"), "正式武将名册没有碎片合成入口");
            Click(root, "rosterSynthesisOpen");
            yield return WaitUntil(() => IsUsable(root, "rosterSynthesisStart"), "105 本体碎片时合成按钮仍未就绪");
            Click(root, "rosterSynthesisStart");
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("general_shard_6102"), Is.EqualTo(105));
            Click(root, "rosterSynthesisConfirm");
            yield return WaitUntil(() => app.Recruit.Store.Snapshot.LastSynthesis?.GeneralId == 6102 &&
                app.Inventory.Store.Snapshot.QuantityOf("general_shard_6102") == 5 && IsUsable(root, "playerHubClose"), "正式合成和扣减未完成");
            Assert.That(app.Recruit.Store.Snapshot.LastSynthesis.Star, Is.EqualTo(1));
            Click(root, "playerHubClose");
            Click(root, "worldEmblemBtn");
            Click(root, "worldEmblemBtn");
            yield return OpenTutorialStage(root, 3, value => root = value);
            yield return WaitUntil(() => IsUsable(root, "campaignTutorialPrimary"), "正式第三关未显示引导十连");
            Click(root, "campaignTutorialPrimary");
            yield return WaitUntil(() => app.Recruit.Store.Snapshot.Normal?.Results.Count == 10 &&
                app.Inventory.Store.Snapshot.QuantityOf("normal_recruit_token") == 0 && IsShown(root, "campaignTutorialReceipt"),
                "引导十连未消耗十令或显示真实结果");
            Assert.That(app.Recruit.Store.Snapshot.Normal.Results[9].GeneralId, Is.EqualTo(3201));

            yield return SignInPreparedRole(terrain, server, value => root = value);
            yield return OpenTutorialStage(root, 8, value => root = value);
            yield return WaitUntil(() => IsUsable(root, "formationButton"), "正式 1-8 不能进入编队");
            Click(root, "formationButton");
            yield return WaitUntil(() => IsUsable(root, "campaignTutorialPrimary"), "已有正式队伍仍不能点火");
            Click(root, "campaignTutorialPrimary");
            yield return WaitUntil(() => IsShown(root, "campaignTutorialReceipt") && IsUsable(root, "fightButton"), "点火后未显示正式回执或仍不能出战");

            yield return SignInPreparedRole(terrain, server, value => root = value);
            app = LoginSessionState.App;
            yield return OpenTutorialStage(root, 8, value => root = value);
            yield return WaitUntil(() => IsShown(root, "campaignTutorialReceipt"), "重登打开 1-8 后未恢复点火状态");
            Assert.That(IsUsable(root, "campaignTutorialPrimary"), Is.False);
            var resumed = app.Pve.ExecuteAsync(PveCommands.CampaignResume());
            yield return WaitUntil(() => resumed.IsCompleted, "正式回执重读未完成");
            Assert.That(resumed.Result.Data.Ignited, Is.True);
            Click(root, "formationButton");
            yield return WaitUntil(() => IsUsable(root, "fightButton"), "已恢复的正式队伍仍不能出战");
            Click(root, "fightButton");
            yield return WaitUntil(() => IsShown(root, "playbackPage"), "点火后没有播放真实战斗");
            app.Replay.Tick(app.Replay.DurationSeconds);
            yield return WaitUntil(() => IsShown(root, "settlementPage") && app.Account.Store.Snapshot.Status?.MainClears == 8,
                "1-8 权威结算未恢复主线进度");
        }

        private static IEnumerator OpenTutorialStage(VisualElement home, int stage, System.Action<VisualElement> ready)
        {
            Click(home, "worldEmblemBtn");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "CampaignMap", "正式主线地图未加载");
            var hud = UnityEngine.Object.FindFirstObjectByType<MainCityHudController>();
            yield return WaitUntil(() => hud.OnlineSynced, "主线 HUD 未同步角色");
            var root = hud.GetComponent<UIDocument>().rootVisualElement;
            var map = UnityEngine.Object.FindFirstObjectByType<WorldMapStreamRenderer>();
            map.FocusStage(stage, true);
            yield return WaitUntil(() => map.transform.Find($"Stage_{stage}") != null, "教学关城池未进入视口");
            var castle = map.transform.Find($"Stage_{stage}").GetComponent<SpriteRenderer>();
            map.SendMessage("SelectStageAtScreenPoint", (Vector2)Camera.main.WorldToScreenPoint(castle.bounds.center));
            ready(root);
        }
    }
}
