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
            Assert.AreEqual(26, guids.Length, "应完整导入 26 枚原创透明 HUD 切图");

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

            // 校验聊天窗口浅暖棕战国底图也满足移动端压缩规范（无 Read/Write、无 Mipmap、ASTC 6x6、4px 对齐）
            const string chatBgPath = "Assets/GameRes/UI/Panels/chat_bg_warring_brown.png";
            var chatBgImp = AssetImporter.GetAtPath(chatBgPath) as TextureImporter;
            Assert.IsNotNull(chatBgImp, $"缺少聊天战国暖棕底图: {chatBgPath}");
            chatBgImp.GetSourceTextureWidthAndHeight(out int cw, out int ch);
            Assert.AreEqual(0, cw % 4);
            Assert.AreEqual(0, ch % 4);
            Assert.IsFalse(chatBgImp.isReadable);
            Assert.IsFalse(chatBgImp.mipmapEnabled);
            Assert.AreEqual(TextureImporterFormat.ASTC_6x6, chatBgImp.GetPlatformTextureSettings("Android").format);
            Assert.AreEqual(TextureImporterFormat.ASTC_6x6, chatBgImp.GetPlatformTextureSettings("iPhone").format);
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
                "portraitWrap", "lordNameLabel", "vipButton", "currencyGroup",
                "powerFlameBg", "powerTitleArt", "powerTitleGlow", "powerTitleSheen",
                "worldEmblemBtn", "worldCharLeft", "worldCharRight",
                "eventsTabBtn", "eventsDrawer", "mailBtn",
                "rightIconCol", "btnMinimap", "btnGenerals", "btnTasks", "btnBag",
                "bottomIconRow", "btnLord", "btnBeauties", "btnShop", "btnLegion", "btnDungeons",
                "toggleDockBtn", "chatOpenBtn", "chatDrawer", "chatBackdropClose",
                "chatTabWorld", "chatTabSystem", "chatTabLegion", "chatTabFriends",
                "chatVoiceBtn", "chatInputField", "chatEmojiBtn", "chatSendBtn", "chatBlockListBtn"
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
    }
}
