using System.IO;
using System.Linq;
using NUnit.Framework;
using Sanguo.Editor.UI;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.TextCore.Text;
using UnityEngine.U2D;
using UnityEngine.UIElements;

namespace Sanguo.Tests.UI
{
    public sealed class SanguoUiTests
    {
        [Test]
        public void ManifestUsesUiElementsWithoutUgui()
        {
            string manifestPath = Path.GetFullPath(Path.Combine(Application.dataPath, "..", "Packages", "manifest.json"));
            Assert.IsTrue(File.Exists(manifestPath), manifestPath);
            string json = File.ReadAllText(manifestPath);
            Assert.IsTrue(json.Contains("com.unity.modules.uielements"), "必须启用 UI Toolkit 模块");
            Assert.IsFalse(json.Contains("com.unity.ugui"), "严禁引入 com.unity.ugui");
        }

        [Test]
        public void HudIconsUseAstc6x6NoReadWriteNoMipmapAndSingleAtlas()
        {
            string[] guids = AssetDatabase.FindAssets("t:Texture2D", new[] { SanguoUiImportOptimizer.HudIconsFolder });
            Assert.AreEqual(36, guids.Length, "应完整导入 36 枚原创透明 HUD 切图");

            var atlas = AssetDatabase.LoadAssetAtPath<SpriteAtlas>(SanguoUiImportOptimizer.HudAtlasPath);
            Assert.IsNotNull(atlas, $"缺少单图集 {SanguoUiImportOptimizer.HudAtlasPath}");
            SpriteAtlasUtility.PackAtlases(new[] { atlas }, EditorUserBuildSettings.activeBuildTarget, false);

            foreach (string guid in guids)
            {
                string path = AssetDatabase.GUIDToAssetPath(guid);
                var imp = AssetImporter.GetAtPath(path) as TextureImporter;
                Assert.IsNotNull(imp, path);

                imp.GetSourceTextureWidthAndHeight(out int w, out int h);
                Assert.AreEqual(0, w % 4, $"宽度必须 4 像素对齐: {path} ({w}x{h})");
                Assert.AreEqual(0, h % 4, $"高度必须 4 像素对齐: {path} ({w}x{h})");
                Assert.IsFalse(imp.isReadable, $"必须关闭 Read/Write: {path}");
                Assert.IsFalse(imp.mipmapEnabled, $"UI 图标必须关闭 Mipmap: {path}");

                var android = imp.GetPlatformTextureSettings("Android");
                var ios = imp.GetPlatformTextureSettings("iPhone");
                Assert.IsTrue(android.overridden && ios.overridden, path);
                Assert.AreEqual(TextureImporterFormat.ASTC_6x6, android.format, path);
                Assert.AreEqual(TextureImporterFormat.ASTC_6x6, ios.format, path);

                var sprite = AssetDatabase.LoadAssetAtPath<Sprite>(path);
                Assert.IsNotNull(sprite, $"图标应以 Sprite 模式导入: {path}");
                Assert.IsTrue(atlas.CanBindTo(sprite), $"图标未打入 MainCityHudAtlas: {path}");
            }

            // 校验聊天与武将界面的全部面板底图和兵种立绘均满足移动端压缩规范（无 Read/Write、无 Mipmap、ASTC 6x6、4px 对齐）
            string[] panelTextures =
            {
                "Assets/GameRes/UI/Panels/topbar_warm_pattern_bg.png",
                "Assets/GameRes/UI/Panels/panel_rough_bronze_frame.png",
                "Assets/GameRes/UI/Panels/card_rough_battle_bg.png",
                "Assets/GameRes/UI/Panels/maincity_battle_vignette.png",
                "Assets/GameRes/UI/Panels/chat_bg_warring_brown.png",
                "Assets/GameRes/UI/Panels/generals_stage_bg.png",
                "Assets/GameRes/UI/Panels/hero_portrait_spear.png",
                "Assets/GameRes/UI/Panels/hero_portrait_shield.png",
                "Assets/GameRes/UI/Panels/hero_portrait_cav.png",
                "Assets/GameRes/UI/Panels/hero_portrait_archer.png"
            };
            foreach (string pPath in panelTextures)
            {
                var pImp = AssetImporter.GetAtPath(pPath) as TextureImporter;
                Assert.IsNotNull(pImp, $"缺少 UI 贴图: {pPath}");
                pImp.GetSourceTextureWidthAndHeight(out int pw, out int ph);
                Assert.AreEqual(0, pw % 4, pPath);
                Assert.AreEqual(0, ph % 4, pPath);
                Assert.IsFalse(pImp.isReadable, pPath);
                Assert.IsFalse(pImp.mipmapEnabled, pPath);
                Assert.AreEqual(TextureImporterFormat.ASTC_6x6, pImp.GetPlatformTextureSettings("Android").format, pPath);
                Assert.AreEqual(TextureImporterFormat.ASTC_6x6, pImp.GetPlatformTextureSettings("iPhone").format, pPath);
            }
        }

        [Test]
        public void PanelSettingsChineseFontAndBuildSettingsAreConfigured()
        {
            var panelSettings = AssetDatabase.LoadAssetAtPath<PanelSettings>(SanguoUiBuilder.PanelSettingsPath);
            Assert.IsNotNull(panelSettings, "缺少 SanguoPanelSettings.asset");
            Assert.AreEqual(PanelScaleMode.ScaleWithScreenSize, panelSettings.scaleMode);
            Assert.AreEqual(new Vector2Int(1920, 1080), panelSettings.referenceResolution);
            Assert.IsNotNull(panelSettings.textSettings, "PanelSettings 必须绑定中文 TextSettings");

            var fontAsset = AssetDatabase.LoadAssetAtPath<FontAsset>(SanguoUiBuilder.FontAssetPath);
            Assert.IsNotNull(fontAsset, "缺少动态中文 SDF FontAsset");
            Assert.AreSame(fontAsset, panelSettings.textSettings.defaultFontAsset);
            Assert.AreEqual(AtlasPopulationMode.Dynamic, fontAsset.atlasPopulationMode);

            var scenes = EditorBuildSettings.scenes.Where(s => s.enabled).Select(s => s.path).ToArray();
            Assert.Contains(SanguoUiBuilder.MainCityScenePath, scenes);
            Assert.Contains(SanguoUiBuilder.WorldMapScenePath, scenes);
            Assert.AreEqual(SanguoUiBuilder.MainCityScenePath, scenes[0], "首场景应为主城 MainCity.unity");
        }

        [Test]
        public void UnifiedHudUxmlAndBothScenesAreComplete()
        {
            var mainUxml = AssetDatabase.LoadAssetAtPath<VisualTreeAsset>(SanguoUiBuilder.MainCityUxmlPath);
            Assert.IsNotNull(mainUxml);
            var mainRoot = mainUxml.Instantiate();
            string[] requiredNodes =
            {
                "portraitWrap", "accountExpTrack", "accountExpFill", "lordNameLabel", "vipButton", "currencyGroup",
                "powerFlameBg", "powerTitleArt", "powerTitleGlow", "powerTitleSheen",
                "worldEmblemBtn", "worldCharLeft", "worldCharRight",
                "eventsTabBtn", "eventsDrawer", "mailBtn",
                "rightIconCol", "btnMinimap", "btnGenerals", "btnTasks", "btnBag",
                "bottomIconRow", "btnLord", "btnBeauties", "btnShop", "btnLegion", "btnDungeons",
                "toggleDockBtn", "chatOpenBtn", "chatDrawer", "chatBackdropClose",
                "chatTabWorld", "chatTabSystem", "chatTabLegion", "chatTabFriends",
                "chatVoiceBtn", "chatInputField", "chatEmojiBtn", "chatSendBtn", "chatBlockListBtn",
                "subPageHost", "generalsLayer1Roster", "generalsLayer2Detail",
                "troopFilterAll", "troopFilterSpear", "troopFilterShield", "troopFilterCav", "troopFilterArcher",
                "detailTabStats", "detailTabSkills", "detailTabAwaken", "detailTabWeapon",
                "btnGeneralLevelUp1", "btnGeneralLevelUp5", "btnGeneralAwaken", "btnGeneralForgeWeapon"
            };
            foreach (string id in requiredNodes)
            {
                Assert.IsNotNull(mainRoot.Q<VisualElement>(id), $"MainCityHud.uxml 缺少节点: {id}");
            }

            // 确认不含 CityLabelsFont.ttf 缺失的间隔号字符 U+00B7
            Assert.IsFalse(File.ReadAllText(Path.GetFullPath(SanguoUiBuilder.MainCityUxmlPath)).Contains("·"));

            // 确认主城与世界地图两个场景均复用统一 MainCityHud.uxml 且绑定了真实的 SanguoPanelSettings GUID
            string panelGuid = AssetDatabase.AssetPathToGUID(SanguoUiBuilder.PanelSettingsPath);
            string uxmlGuid = AssetDatabase.AssetPathToGUID(SanguoUiBuilder.MainCityUxmlPath);
            Assert.IsFalse(string.IsNullOrEmpty(panelGuid));
            Assert.IsFalse(string.IsNullOrEmpty(uxmlGuid));

            string mainSceneYaml = File.ReadAllText(Path.GetFullPath(SanguoUiBuilder.MainCityScenePath));
            string worldSceneYaml = File.ReadAllText(Path.GetFullPath(SanguoUiBuilder.WorldMapScenePath));
            Assert.IsTrue(mainSceneYaml.Contains(panelGuid) && mainSceneYaml.Contains(uxmlGuid), "MainCity.unity 未绑定统一 HUD");
            Assert.IsTrue(worldSceneYaml.Contains(panelGuid) && worldSceneYaml.Contains(uxmlGuid), "CampaignMap.unity 未绑定统一常驻 HUD");
        }

        [Test]
        public void GeneralsRosterLoadsAll280HeroesSupportsTroopFilteringAndGrowth()
        {
            var repo = Sanguo.UI.GeneralRosterRepository.LoadDefault();
            Assert.AreEqual(280, repo.Count, "应加载全部 280 位真实三国武将");

            int sum = repo.CountByTroop(Sanguo.UI.GeneralTroopFilter.Spear)
                    + repo.CountByTroop(Sanguo.UI.GeneralTroopFilter.Shield)
                    + repo.CountByTroop(Sanguo.UI.GeneralTroopFilter.Cavalry)
                    + repo.CountByTroop(Sanguo.UI.GeneralTroopFilter.Archer);
            Assert.AreEqual(280, sum, "四大兵种筛选数量之和必须等于 280");

            foreach (var g in repo.All)
            {
                Assert.IsFalse(g.DisplayName.Contains("·"), $"武将名称不应包含缺字间隔号: {g.DisplayName}");
            }

            var top = repo.All[0];
            long p0 = top.CombatPower;
            Assert.IsTrue(repo.TryLevelUp(top, 5, out long lvCost, out long lvDelta));
            Assert.Greater(lvCost, 0);
            Assert.Greater(lvDelta, 0);
            Assert.AreEqual(p0 + lvDelta, top.CombatPower);

            Assert.IsTrue(repo.TryAwaken(top, out long awCost, out long awDelta));
            Assert.Greater(awCost, 0);
            Assert.Greater(awDelta, 0);

            Assert.IsTrue(repo.TryForgeWeapon(top, out long wpCost, out long wpDelta));
            Assert.Greater(wpCost, 0);
            Assert.Greater(wpDelta, 0);
        }
    }
}
