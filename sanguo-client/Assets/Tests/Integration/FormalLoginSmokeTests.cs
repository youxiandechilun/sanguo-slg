using System;
using System.Collections;
using NUnit.Framework;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using UnityEngine.UIElements;
using Sanguo.MainCity;
using Sanguo.WorldMap;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        private const string LocalGameServer = "http://127.0.0.1:18080";
        private static readonly bool[] TrialModes = { false, true };

        [UnityTest]
        public IEnumerator RegistrationCampaignGrowthAndReloginUseFormalServer([ValueSource(nameof(TrialModes))] bool playTrial)
        {
            if (Environment.GetEnvironmentVariable("SANGUO_RUN_LOCAL_DELIVERY_SMOKE") != "1" ||
                Environment.GetEnvironmentVariable("SANGUO_API_BASE_URL") != LocalGameServer)
                Assert.Ignore("此用例仅向已显式启用的本机隔离主服写入测试账号。");

            yield return SceneManager.LoadSceneAsync("Login");
            yield return WaitUntil(LoginUiReady, "登录场景没有加载 UI Document");

            string account = "sg" + Guid.NewGuid().ToString("N").Substring(0, 12);
            string password = "T" + Guid.NewGuid().ToString("N").Substring(0, 18);
            var controller = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.LoginSceneController>();
            Assert.That(controller, Is.Not.Null);
            var root = controller.GetComponent<UIDocument>().rootVisualElement;

            Submit(root, account, password, true);
            yield return WaitUntil(() => controller.IsLoggedIn, "正式注册失败");
            Assert.That(controller.LastApiCode, Is.Zero);
            Click(root, "btnEnterGame");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "选角后未加载主城");

            var hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            Assert.That(hud, Is.Not.Null);
            yield return WaitUntil(() => hud.OnlineSynced, "主城未完成正式快照同步");
            Assert.That(hud.SyncedCopper, Is.EqualTo(15000));
            Assert.That(hud.SyncedStamina, Is.EqualTo(120));
            var name = hud.GetComponent<UIDocument>().rootVisualElement.Q<Label>("lordNameLabel").text;
            Assert.That(name, Does.StartWith("主公_"));

            root = hud.GetComponent<UIDocument>().rootVisualElement;
            yield return OpenPlayerHub(root, "btnBag", "府库行囊");
            yield return WaitUntil(() => root.Q<VisualElement>("playerHubBody")?.Q<ListView>()?.itemsSource?.Count > 0,
                "背包未展示正式资产");
            Click(root, "playerHubClose");
            yield return OpenPlayerHub(root, "btnTasks", "军务任务");
            Click(root, "playerHubClose");
            yield return VerifyProfileSettings(root, name);
            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => root.Q<VisualElement>("playerHubBody")?.Query<Label>().ToList()
                .Exists(label => label.text.Contains("铜雀敛财")) == true, "未读到正式日常副本列表");
            Click(root, "playerHubClose");
            Click(root, "eventsTabBtn");
            yield return OpenPlayerHub(root, "mailBtn", "军驿书信");
            Click(root, "playerHubClose");
            Click(root, "eventsTabBtn");
            Click(root, "worldEmblemBtn");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "CampaignMap", "未进入主线地图");
            yield return OpenFirstStage();
            hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            root = hud.GetComponent<UIDocument>().rootVisualElement;
            string trialButton = playTrial ? "trialButton" : "skipTrialButton";
            yield return WaitUntil(() => IsUsable(root, trialButton), "没有出现新手试炼入口");
            Click(root, trialButton);
            if (playTrial)
            {
                yield return WaitUntil(() => IsShown(root, "playbackPage"), "试玩没有播放权威战报");
                Assert.That(root.Q<Label>("playbackTitle").text, Does.Contain("新手试玩"));
                yield return WaitUntil(() => IsShown(root, "settlementPage"), "未显示试玩结算");
                yield return WaitUntil(() => IsUsable(root, "closeButton"), "试玩结束后还未确认引导状态");
                Click(root, "closeButton");
            }
            yield return WaitUntil(() => IsUsable(root, "recruitStarterButton"), "试玩后未开放首抽");
            Click(root, "recruitStarterButton");
            yield return WaitUntil(() => IsShown(root, "formationPage"), "首抽后未收到布阵数据");
            var slots = root.Q<VisualElement>("formationSlots");
            Assert.That(slots.childCount, Is.EqualTo(12));
            Click((Button)slots[7]);
            Click(root.Q<ScrollView>("formationHeroes").Q<Button>());
            Click(root, "saveFormationButton");
            yield return WaitUntil(() => root.Q<Button>("fightButton").enabledInHierarchy, "编队保存后未开放出战");
            Click(root, "fightButton");
            yield return WaitUntil(() => IsShown(root, "playbackPage"), "开战后未进入战报播放");
            yield return WaitUntil(() => root.Q<VisualElement>("playbackUnits").childCount > 0, "未呈现权威战报单位");
            yield return WaitUntil(() => IsShown(root, "settlementPage"), "未显示首关结算");
            Assert.That(root.Q<Label>("settlementDetails").text, Does.Contain("首次通关"));
            yield return WaitUntil(() => hud.SyncedCopper == 15580, "首通铜钱未刷新到 HUD");
            Assert.That(hud.SyncedStamina, Is.EqualTo(120));
            Click(root, "closeButton");
            Click(root, "worldEmblemBtn");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "结算后无法返回主城");

            hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            yield return WaitUntil(() => hud.OnlineSynced, "返回主城后未同步");
            root = hud.GetComponent<UIDocument>().rootVisualElement;
            Click(root, "btnGenerals");
            yield return WaitUntil(() => root.Q<Button>(className: "gen-card") != null, "名册没有已拥有武将");
            Click(root.Q<Button>(className: "gen-card"));
            yield return WaitUntil(() => root.Q<Button>("btnGeneralLevelUp1").enabledInHierarchy, "未收到武将成长快照");
            Click(root, "btnGeneralLevelUp1");
            yield return WaitUntil(() => hud.SyncedCopper == 14780, "养成扣款未刷新到 HUD");
            Assert.That(root.Q<Label>("statsLvLabel").text, Does.StartWith("Lv.2"));

            yield return SceneManager.LoadSceneAsync("Login");
            yield return WaitUntil(LoginUiReady, "重登时登录界面没有加载");
            controller = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.LoginSceneController>();
            root = controller.GetComponent<UIDocument>().rootVisualElement;
            Assert.That(controller.IsLoggedIn, Is.False);
            Submit(root, account, password + "x", false);
            yield return WaitUntil(() => controller.LastApiCode == 1113, "错误密码未返回正式服拒绝");
            Assert.That(SceneManager.GetActiveScene().name, Is.EqualTo("Login"));
            Assert.That(controller.IsLoggedIn, Is.False);

            Submit(root, account, password, false);
            yield return WaitUntil(() => controller.IsLoggedIn, "正式重登失败");
            Click(root, "btnEnterGame");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "重登后未加载主城");
            hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            Assert.That(hud, Is.Not.Null);
            yield return WaitUntil(() => hud.OnlineSynced, "重登后未同步主城");
            Assert.That(hud.GetComponent<UIDocument>().rootVisualElement.Q<Label>("lordNameLabel").text,
                Is.EqualTo(name));
            Assert.That(hud.SyncedCopper, Is.EqualTo(14780));
            root = hud.GetComponent<UIDocument>().rootVisualElement;
            Click(root, "worldEmblemBtn");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "CampaignMap", "重登后无法进入主线地图");
            yield return OpenFirstStage();
            root = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>()
                .GetComponent<UIDocument>().rootVisualElement;
            yield return WaitUntil(() => IsUsable(root, "stageReplayButton"), "重登后未显示首关战报入口");
            Assert.That(root.Q<Label>("stageStars").text, Does.Contain("3/3"));
            var map = UnityEngine.Object.FindFirstObjectByType<WorldMapStreamRenderer>();
            var stageFlame = map.transform.Find("Stage_1/BurnVfx").GetComponent<SpriteRenderer>();
            Assert.That(stageFlame.enabled, Is.False, "重登后首关仍显示为未攻克");
            Click(root, "stageReplayButton");
            yield return WaitUntil(() => IsShown(root, "settlementPage"), "重登后战报未能重放至原结算");
            Assert.That(root.Q<Label>("settlementDetails").text, Does.Contain("首次通关"));
            if (playTrial) yield return VerifySweepAndReward();

        }

        private static IEnumerator VerifySweepAndReward()
        {
            var hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            var root = hud.GetComponent<UIDocument>().rootVisualElement;
            Click(root, "closeButton");
            yield return OpenFirstStage();
            for (int sweep = 1; sweep <= 4; sweep++)
            {
                yield return WaitUntil(() => IsUsable(root, "stageSweepButton"), $"未开放第 {sweep} 次三星扫荡");
                Click(root, "stageSweepButton");
                yield return WaitUntil(() => IsShown(root, "settlementPage") &&
                    root.Q<Label>("settlementDetails")?.text.Contains("本次扫荡奖励已入账") == true,
                    "扫荡回执未显示");
                int expectedStamina = 120 - sweep * 6;
                yield return WaitUntil(() => hud.SyncedStamina == expectedStamina, "扫荡体力未按回执同步");
                yield return WaitUntil(() => IsUsable(root, "closeButton"), "扫荡结算正在提交");
                Click(root, "closeButton");
            }
            Click(root, "closeButton");
            Click(root, "worldEmblemBtn");
            yield return WaitUntil(() => SceneManager.GetActiveScene().name == "MainCity", "扫荡后无法返回主城");
            hud = UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.MainCityHudController>();
            yield return WaitUntil(() => hud.OnlineSynced, "扫荡后主城未刷新资源");
            root = hud.GetComponent<UIDocument>().rootVisualElement;

            long gold = hud.SyncedJade;
            yield return OpenPlayerHub(root, "btnTasks", "军务任务");
            yield return WaitUntil(() => FindHubButton(root, "领取") != null, "未开放实际活跃度领取");
            Click(FindHubButton(root, "领取"));
            yield return WaitUntil(() => hud.SyncedJade == gold + 50, "活跃宝箱元宝未入账");
            Click(root, "playerHubClose");

            yield return OpenPlayerHub(root, "btnBag", "府库行囊");
            yield return WaitUntil(() => FindHubButton(root, "行囊") != null, "背包读取完成前行囊页签不可用");
            Click(FindHubButton(root, "行囊"));
            var body = root.Q<VisualElement>("playerHubBody");
            body.Q<TextField>().value = "铜钱箱";
            yield return WaitUntil(() => body.Q<ListView>()?.itemsSource?.Count == 1, "活跃宝箱道具未入背包");
            body.Q<ListView>().selectedIndex = 0;
            yield return WaitUntil(() => FindHubButton(root, "确认开启") != null, "铜钱箱无法开启");
            long copper = hud.SyncedCopper;
            Click(FindHubButton(root, "确认开启"));
            yield return WaitUntil(() => hud.SyncedCopper == copper + 50000, "开箱铜钱未按实际资产刷新");
            Click(root, "playerHubClose");

            yield return OpenPlayerHub(root, "btnLord", "主公养成");
            Assert.That(root.Q<Button>("lordGrowthModule_13"), Is.Not.Null, "点击主公未打开主公养成板块");
            Click(root, "playerHubClose");

            yield return OpenPlayerHub(root, "portraitWrap", "档案与设置");
            Click(root, "profileChangeAvatarButton");
            var avatars = root.Q<ListView>("profileAvatarList");
            yield return WaitUntil(() => avatars?.itemsSource?.Count == 2, "正式头像列表没有返回已拥有武将");
            avatars.selectedIndex = 1;
            yield return WaitUntil(() => IsUsable(root, "profileAvatarApplyButton"), "已拥有武将头像无法选择");
            Click(root, "profileAvatarApplyButton");
            yield return WaitUntil(() => root.Q<Label>("profileAvatarLabel")?.text.Contains("骁锐·吕布") == true,
                "头像未按正式回执更新");
            Click(root, "playerHubClose");

            yield return OpenPlayerHub(root, "btnDungeons", "征战演武");
            yield return WaitUntil(() => IsUsable(root, "battleHistoryButton"), "副本未显示战报入口");
            Click(root, "battleHistoryButton");
            yield return WaitUntil(() => root.Q<ListView>("battleHistoryList")?.itemsSource?.Count > 0 &&
                IsUsable(root, "battleHistoryReplayButton"), "未加载正式战报索引");
            Assert.That(root.Q<Label>("playerHubTitle").text, Is.EqualTo("战报录"));
            Assert.That(root.Q<Label>("battleHistoryMode").text, Is.EqualTo("主线征战"));
            long assetsBeforeReplay = hud.SyncedCopper;
            Click(root, "battleHistoryReplayButton");
            yield return WaitUntil(() => IsShown(root, "playbackPage"), "战报录未打开真实回放");
            yield return WaitUntil(() => IsShown(root, "settlementPage"), "战报录回放未到达结算");
            Assert.That(hud.SyncedCopper, Is.EqualTo(assetsBeforeReplay));
            Click(root, "closeButton");
            Click(root, "playerHubClose");

            Click(root, "btnGenerals");
            yield return WaitUntil(() => root.Q<Button>(className: "gen-card") != null, "重生前未显示已拥有武将");
            Click(root.Q<Button>(className: "gen-card"));
            yield return WaitUntil(() => root.Q<Label>("statsLvLabel")?.text.StartsWith("Lv.2") == true,
                "重生前未恢复已升级武将");
            Click(root, "detailTabGear");
            yield return WaitUntil(() => FindGrowthButton(root, "强化") != null, "未显示正式战装强化动作");
            Click(root, "detailTabRebirth");
            yield return WaitUntil(() => FindGrowthButton(root, "预览重生") != null, "未显示正式重生预览入口");
            Assert.That(FindGrowthButton(root, "重生").enabledInHierarchy, Is.False);
            Click(FindGrowthButton(root, "预览重生"));
            yield return WaitUntil(() => FindGrowthButton(root, "重生")?.enabledInHierarchy == true, "收到正式返还预览后重生仍不可用");
            var preview = root.Q<VisualElement>("heroGrowthPreview");
            Assert.That(preview.Query<Label>().ToList().Exists(label => label.text.Contains("铜钱") && label.text.Contains("800")), Is.True);
            Click(FindGrowthButton(root, "重生"));
            yield return WaitUntil(() => FindGrowthButton(root, "确认重生")?.enabledInHierarchy == true, "重生缺二次确认");
            long beforeRebirth = hud.SyncedCopper;
            Click(FindGrowthButton(root, "确认重生"));
            yield return WaitUntil(() => hud.SyncedCopper == beforeRebirth + 800, "重生的实际铜钱返还未入账");
            Assert.That(root.Q<Label>("statsLvLabel").text, Does.StartWith("Lv.1"));

            Click(root, "worldEmblemBtn");
            Click(root, "worldEmblemBtn");
            yield return WaitUntil(() => !hud.IsSubPageOpen, "重生后未退出武将页面");
            var city = UnityEngine.Object.FindFirstObjectByType<MainCitySceneRenderer>();
            Assert.That(city, Is.Not.Null);
            var recruit = city.transform.Find("Building_recruit");
            Assert.That(recruit, Is.Not.Null);
            var hit = city.HitTestWorldPoint(recruit.position.x, recruit.position.y);
            Assert.That(hit?.Id, Is.EqualTo("recruit"));
            city.SendMessage("HandleMapTapped", (Vector2)Camera.main.WorldToScreenPoint(recruit.position));
            yield return WaitUntil(() => root.Q<Label>("playerHubTitle")?.text == "聚贤招募" &&
                FindPaidRecruitButton(root)?.enabledInHierarchy == true, "招募建筑未开放正式铜钱单抽");
            long beforeDraw = hud.SyncedCopper;
            Click(FindPaidRecruitButton(root));
            yield return WaitUntil(() => FindHubButton(root, "确认招募") is { } button && button.resolvedStyle.display != DisplayStyle.None,
                "铜钱招募无法进入确认");
            Assert.That(hud.SyncedCopper, Is.EqualTo(beforeDraw));
            Click(FindHubButton(root, "确认招募"));
            yield return WaitUntil(() => hud.SyncedCopper == beforeDraw - 50000, "铜钱单抽未实际扣款");
            yield return WaitUntil(() => root.Q<VisualElement>("playerHubBody").Query<Label>().ToList()
                .Exists(label => label.text?.Contains("今日余 9 次") == true), "招募余量未按服务器更新");
            Click(root, "playerHubClose");
        }

        private static Button FindPaidRecruitButton(VisualElement root) =>
            root.Q<VisualElement>("playerHubBody")?.Query<Label>().ToList()
                .Find(label => label.text == "单次招募 · 铜钱")?.parent?.parent?.Q<Button>();

        private static Button FindGrowthButton(VisualElement root, string text) =>
            root.Q<VisualElement>("detailPaneDynamic")?.Query<Button>().ToList().Find(button => button.text == text);

        private static Button FindHubButton(VisualElement root, string text) =>
            root.Q<VisualElement>("playerHubBody")?.Query<Button>().ToList()
                .Find(button => button.enabledInHierarchy &&
                    (button.text == text || button.text?.StartsWith(text + " (", StringComparison.Ordinal) == true));

        private static void Submit(VisualElement root, string account, string password, bool register)
        {
            Click(root, "btnOpenAuth");
            Click(root, register ? "tabAuthRegister" : "tabAuthLogin");
            root.Q<TextField>("authAccountInput").value = account;
            root.Q<TextField>("authPasswordInput").value = password;
            if (register) root.Q<TextField>("authConfirmInput").value = password;
            Click(root, "btnAuthSubmit");
        }

        private static bool LoginUiReady() =>
            UnityEngine.Object.FindFirstObjectByType<Sanguo.UI.LoginSceneController>()?.GetComponent<UIDocument>()
                ?.rootVisualElement?.Q<Button>("btnOpenAuth") != null;

        private static void Click(VisualElement root, string name)
        {
            Click(root.Q<Button>(name), name);
        }

        private static void Click(Button button, string label = null)
        {
            Assert.That(button, Is.Not.Null, label);
            using var submit = NavigationSubmitEvent.GetPooled();
            submit.target = button;
            button.SendEvent(submit);
        }

        private static bool IsShown(VisualElement root, string name)
        {
            var element = root.Q<VisualElement>(name);
            if (element == null) return false;
            for (var parent = element; parent != null; parent = parent.parent)
                if (parent.ClassListContains("campaign-hidden") || !parent.visible ||
                    parent.style.display.value == DisplayStyle.None) return false;
            return true;
        }

        private static bool IsUsable(VisualElement root, string name) =>
            IsShown(root, name) && root.Q<Button>(name).enabledInHierarchy;

        private static IEnumerator OpenPlayerHub(VisualElement root, string entry, string title)
        {
            Click(root, entry);
            yield return WaitUntil(() => root.Q<Label>("playerHubTitle")?.text == title &&
                root.Q<VisualElement>("playerHubBody") is { } body &&
                !body.ClassListContains("player-hub-hidden") && body.resolvedStyle.display != DisplayStyle.None &&
                body.childCount > 0, $"{title}未完成正式读取");
        }

        private static IEnumerator VerifyProfileSettings(VisualElement root, string nickname)
        {
            yield return OpenPlayerHub(root, "portraitWrap", "档案与设置");
            yield return WaitUntil(() => root.Q<Label>("profileCurrentNickname")?.text.Contains(nickname) == true,
                "档案未读取正式昵称");
            var settings = root.Q<VisualElement>("playerHubRoot").Query<Button>().ToList().Find(button => button.text == "系统设置");
            Click(settings, "系统设置");
            var slider = root.Q<Slider>("profileMasterVolume");
            Assert.That(slider, Is.Not.Null);

            const string masterPreference = "sanguo_settings_master_v1";
            var restoreMaster = CapturePreference(masterPreference, true);
            var restoreMusic = CapturePreference("sanguo_settings_music_v1", true);
            var restoreEffects = CapturePreference("sanguo_settings_effects_v1", true);
            var restoreGraphics = CapturePreference("sanguo_settings_graphics_v1", false);
            var restoreSpeed = CapturePreference("sanguo_settings_speed_v1", false);
            float activeVolume = AudioListener.volume;
            try
            {
                float newValue = Mathf.Abs(slider.value - 0.41f) < 0.01f ? 0.62f : 0.41f;
                slider.value = newValue;
                yield return WaitUntil(() => IsUsable(root, "profileSaveButton"), "主音量变更未开放保存");
                Click(root, "profileSaveButton");
                yield return WaitUntil(() => Mathf.Abs(PlayerPrefs.GetFloat(masterPreference) - newValue) < 0.001f,
                    "主音量没有保存");
                bool muted = PlayerPrefs.GetInt("sanguo_settings_muted_v1", 0) == 1;
                Assert.That(AudioListener.volume, Is.EqualTo(muted ? 0f : newValue).Within(0.001f));
            }
            finally
            {
                restoreMaster();
                restoreMusic();
                restoreEffects();
                restoreGraphics();
                restoreSpeed();
                PlayerPrefs.Save();
                AudioListener.volume = activeVolume;
            }
            Click(root, "playerHubClose");
        }

        private static Action CapturePreference(string key, bool decimalValue)
        {
            if (!PlayerPrefs.HasKey(key)) return () => PlayerPrefs.DeleteKey(key);
            if (decimalValue)
            {
                float value = PlayerPrefs.GetFloat(key);
                return () => PlayerPrefs.SetFloat(key, value);
            }
            int integer = PlayerPrefs.GetInt(key);
            return () => PlayerPrefs.SetInt(key, integer);
        }

        private static IEnumerator OpenFirstStage()
        {
            var map = UnityEngine.Object.FindFirstObjectByType<WorldMapStreamRenderer>();
            Assert.That(map, Is.Not.Null);
            yield return WaitUntil(() => map.transform.Find("Stage_1") != null, "首关城池未进入视口");
            yield return null;
            var castle = map.transform.Find("Stage_1").GetComponent<SpriteRenderer>();
            var camera = Camera.main;
            Assert.That(camera, Is.Not.Null);
            map.SendMessage("SelectStageAtScreenPoint", (Vector2)camera.WorldToScreenPoint(castle.bounds.center));
        }

        private static IEnumerator WaitUntil(Func<bool> ready, string message)
        {
            var deadline = Time.realtimeSinceStartupAsDouble + 18;
            while (!ready() && Time.realtimeSinceStartupAsDouble < deadline) yield return null;
            Assert.That(ready(), Is.True, message);
        }
    }
}
