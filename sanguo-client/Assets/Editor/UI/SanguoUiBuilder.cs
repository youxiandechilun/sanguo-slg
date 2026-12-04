using System;
using System.IO;
using System.Text.RegularExpressions;
using Sanguo.MainCity;
using Sanguo.UI;
using Sanguo.WorldMap;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.TextCore.LowLevel;
using UnityEngine.TextCore.Text;
using UnityEngine.UIElements;

namespace Sanguo.Editor.UI
{
    /// <summary>
    /// 一键装配主城与世界地图统一常驻原创三国 UI Toolkit 资产与场景：
    /// 1. 压缩全部 23 枚 HUD 图标并打包单张 1024x1024 ASTC 6x6 MainCityHudAtlas.spriteatlas；
    /// 2. 基于随包中文字体生成动态 SDF FontAsset、PanelTextSettings 与 SanguoPanelSettings（1920x1080 自适应）；
    /// 3. 重新导入 SanguoTheme.uss 消除字体引用警告；
    /// 4. 装配 MainCity.unity（MainCity 模式，右上显示「世界」）与 CampaignMap.unity（WorldMap 模式，完整保留同套 HUD，右上显示「回城」）；
    /// 5. 确保 YAML 中 m_PanelSettings GUID 正确落盘，并配置 EditorBuildSettings 为 [MainCity.unity, CampaignMap.unity]。
    /// </summary>
    public static class SanguoUiBuilder
    {
        public const string SourceFontPath = "Assets/GameRes/Map/Resources/CampaignMap/CityLabelsFont.ttf";
        public const string RareFallbackFontPath = "Assets/UI/Theme/SanguoRareGlyphsFallback.ttf";
        public const string TroopCalligraphyFontPath = "Assets/UI/Theme/SanguoTroopCalligraphy.ttf";
        public const string FontAssetPath = "Assets/UI/Theme/SanguoUiFontAsset.asset";
        public const string RareFallbackFontAssetPath = "Assets/UI/Theme/SanguoRareGlyphsFontAsset.asset";
        public const string TroopCalligraphyFontAssetPath = "Assets/UI/Theme/SanguoTroopCalligraphyFontAsset.asset";
        public const string TextSettingsPath = "Assets/UI/Theme/SanguoTextSettings.asset";
        public const string PanelSettingsPath = "Assets/UI/SanguoPanelSettings.asset";
        public const string ThemeUssPath = "Assets/UI/Theme/SanguoTheme.uss";
        public const string MainCityUxmlPath = "Assets/UI/MainCity/MainCityHud.uxml";
        public const string LoginUxmlPath = "Assets/UI/Login/LoginScreen.uxml";
        public const string LoginScenePath = "Assets/Scenes/Login.unity";
        public const string MainCityScenePath = "Assets/Scenes/MainCity.unity";
        public const string WorldMapScenePath = "Assets/Scenes/CampaignMap.unity";

        [MenuItem("Sanguo/UI/Setup UI Toolkit HUD And Scenes")]
        public static void SetupUiToolkitAndScenes()
        {
            SanguoUiImportOptimizer.OptimizeAllHudIconsAndAtlas();

            FontAsset fontAsset = EnsureChineseFontAsset();
            PanelTextSettings textSettings = EnsurePanelTextSettings(fontAsset);
            PanelSettings panelSettings = EnsurePanelSettings(textSettings);

            AssetDatabase.SaveAssets();
            AssetDatabase.ImportAsset(ThemeUssPath, ImportAssetOptions.ForceUpdate);
            AssetDatabase.Refresh();

            string panelSettingsGuid = AssetDatabase.AssetPathToGUID(PanelSettingsPath);
            if (string.IsNullOrEmpty(panelSettingsGuid))
            {
                throw new InvalidOperationException($"Failed to resolve GUID for {PanelSettingsPath}");
            }

            SetupLoginScene(panelSettings);
            SetupSceneWithUnifiedHud(MainCityScenePath, "MainCityHud", HudSceneMode.MainCity, panelSettings);
            SetupSceneWithUnifiedHud(WorldMapScenePath, "WorldMapHud", HudSceneMode.WorldMap, panelSettings);
            ConfigureBuildSettings();

            AssetDatabase.SaveAssets();
            string loginUxmlGuid = AssetDatabase.AssetPathToGUID(LoginUxmlPath);
            string mainUxmlGuid = AssetDatabase.AssetPathToGUID(MainCityUxmlPath);
            EnsureSceneUiDocumentGuids(LoginScenePath, panelSettingsGuid, loginUxmlGuid);
            EnsureSceneUiDocumentGuids(MainCityScenePath, panelSettingsGuid, mainUxmlGuid);
            EnsureSceneUiDocumentGuids(WorldMapScenePath, panelSettingsGuid, mainUxmlGuid);
            AssetDatabase.Refresh();

            Debug.Log($"[SanguoUiBuilder] Completed Login & unified HUD setup. PanelSettings GUID={panelSettingsGuid}");
        }

        [MenuItem("Sanguo/UI/Setup Login Scene Only")]
        public static void SetupLoginSceneOnly()
        {
            var panelSettings = AssetDatabase.LoadAssetAtPath<PanelSettings>(PanelSettingsPath);
            if (panelSettings == null)
            {
                SetupUiToolkitAndScenes();
                return;
            }
            string panelSettingsGuid = AssetDatabase.AssetPathToGUID(PanelSettingsPath);
            string loginUxmlGuid = AssetDatabase.AssetPathToGUID(LoginUxmlPath);
            SetupLoginScene(panelSettings);
            ConfigureBuildSettings();
            AssetDatabase.SaveAssets();
            EnsureSceneUiDocumentGuids(LoginScenePath, panelSettingsGuid, loginUxmlGuid);
            AssetDatabase.Refresh();
            Debug.Log($"[SanguoUiBuilder] Built Login.unity. PanelSettings GUID={panelSettingsGuid}, UXML GUID={loginUxmlGuid}");
        }

        private static void SetupLoginScene(PanelSettings panelSettings)
        {
            var uxml = AssetDatabase.LoadAssetAtPath<VisualTreeAsset>(LoginUxmlPath);
            if (uxml == null) throw new FileNotFoundException($"Missing {LoginUxmlPath}");

            var scene = EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);
            var camGo = new GameObject("Main Camera");
            camGo.tag = "MainCamera";
            var cam = camGo.AddComponent<Camera>();
            cam.clearFlags = CameraClearFlags.SolidColor;
            cam.backgroundColor = new Color(0.055f, 0.04f, 0.028f, 1f);
            cam.orthographic = true;

            var uiGo = new GameObject("LoginUi");
            var doc = uiGo.AddComponent<UIDocument>();
            AssignUiDocument(doc, panelSettings, uxml, 200f);
            uiGo.AddComponent<LoginSceneController>();

            EditorUtility.SetDirty(uiGo);
            EditorSceneManager.MarkSceneDirty(scene);
            EditorSceneManager.SaveScene(scene, LoginScenePath);
        }

        private static FontAsset EnsureChineseFontAsset()
        {
            var sourceFont = AssetDatabase.LoadAssetAtPath<Font>(SourceFontPath);
            if (sourceFont == null)
            {
                throw new FileNotFoundException($"Source TTF not found at {SourceFontPath}");
            }

            var existing = AssetDatabase.LoadAssetAtPath<FontAsset>(FontAssetPath);
            if (existing != null)
            {
                AssetDatabase.DeleteAsset(FontAssetPath);
            }

            FontAsset fontAsset = FontAsset.CreateFontAsset(
                sourceFont,
                48,
                6,
                GlyphRenderMode.SDFAA,
                1024,
                1024,
                AtlasPopulationMode.Dynamic,
                true);

            fontAsset.name = "SanguoUiFontAsset";
            AssetDatabase.CreateAsset(fontAsset, FontAssetPath);

            if (fontAsset.atlasTextures != null)
            {
                for (int i = 0; i < fontAsset.atlasTextures.Length; i++)
                {
                    var tex = fontAsset.atlasTextures[i];
                    if (tex == null) continue;
                    tex.name = $"SanguoUiFontAtlas_{i}";
                    AssetDatabase.AddObjectToAsset(tex, fontAsset);
                }
            }

            if (fontAsset.material != null)
            {
                fontAsset.material.name = "SanguoUiFontMaterial";
                AssetDatabase.AddObjectToAsset(fontAsset.material, fontAsset);
            }

            // 挂载三国生僻字（郃/惇/彧/傕/毦/釭/槃等）极简回退字体，彻底杜绝名将缺字方框
            var rareFont = AssetDatabase.LoadAssetAtPath<Font>(RareFallbackFontPath);
            if (rareFont != null)
            {
                var oldRare = AssetDatabase.LoadAssetAtPath<FontAsset>(RareFallbackFontAssetPath);
                if (oldRare != null) AssetDatabase.DeleteAsset(RareFallbackFontAssetPath);

                FontAsset rareAsset = FontAsset.CreateFontAsset(
                    rareFont, 48, 6, GlyphRenderMode.SDFAA, 256, 256, AtlasPopulationMode.Dynamic, true);
                rareAsset.name = "SanguoRareGlyphsFontAsset";
                AssetDatabase.CreateAsset(rareAsset, RareFallbackFontAssetPath);
                if (rareAsset.atlasTextures != null)
                {
                    for (int i = 0; i < rareAsset.atlasTextures.Length; i++)
                    {
                        var tex = rareAsset.atlasTextures[i];
                        if (tex == null) continue;
                        tex.name = $"SanguoRareFontAtlas_{i}";
                        AssetDatabase.AddObjectToAsset(tex, rareAsset);
                    }
                }
                if (rareAsset.material != null)
                {
                    rareAsset.material.name = "SanguoRareFontMaterial";
                    AssetDatabase.AddObjectToAsset(rareAsset.material, rareAsset);
                }
                EditorUtility.SetDirty(rareAsset);

                if (fontAsset.fallbackFontAssetTable == null)
                {
                    fontAsset.fallbackFontAssetTable = new System.Collections.Generic.List<FontAsset>();
                }
                fontAsset.fallbackFontAssetTable.Clear();
                fontAsset.fallbackFontAssetTable.Add(rareAsset);
            }

            EditorUtility.SetDirty(fontAsset);
            EnsureTroopCalligraphyFontAsset();
            return fontAsset;
        }

        [MenuItem("Sanguo/UI/Rebuild Troop Calligraphy Font Asset")]
        public static void EnsureTroopCalligraphyFontAsset()
        {
            var calFont = AssetDatabase.LoadAssetAtPath<Font>(TroopCalligraphyFontPath);
            if (calFont == null) return;

            var oldAsset = AssetDatabase.LoadAssetAtPath<FontAsset>(TroopCalligraphyFontAssetPath);
            if (oldAsset != null) AssetDatabase.DeleteAsset(TroopCalligraphyFontAssetPath);

            FontAsset calAsset = FontAsset.CreateFontAsset(
                calFont, 64, 6, GlyphRenderMode.SDFAA, 512, 512, AtlasPopulationMode.Dynamic, true);
            calAsset.name = "SanguoTroopCalligraphyFontAsset";
            AssetDatabase.CreateAsset(calAsset, TroopCalligraphyFontAssetPath);
            if (calAsset.atlasTextures != null)
            {
                for (int i = 0; i < calAsset.atlasTextures.Length; i++)
                {
                    var tex = calAsset.atlasTextures[i];
                    if (tex == null) continue;
                    tex.name = $"SanguoTroopCalligraphyAtlas_{i}";
                    AssetDatabase.AddObjectToAsset(tex, calAsset);
                }
            }
            if (calAsset.material != null)
            {
                calAsset.material.name = "SanguoTroopCalligraphyMaterial";
                AssetDatabase.AddObjectToAsset(calAsset.material, calAsset);
            }
            EditorUtility.SetDirty(calAsset);
            AssetDatabase.SaveAssets();
            AssetDatabase.ImportAsset("Assets/UI/Generals/GeneralsUi.uss", ImportAssetOptions.ForceUpdate);
            AssetDatabase.Refresh();
        }

        private static PanelTextSettings EnsurePanelTextSettings(FontAsset fontAsset)
        {
            var textSettings = AssetDatabase.LoadAssetAtPath<PanelTextSettings>(TextSettingsPath);
            if (textSettings == null)
            {
                textSettings = ScriptableObject.CreateInstance<PanelTextSettings>();
                AssetDatabase.CreateAsset(textSettings, TextSettingsPath);
            }

            textSettings.defaultFontAsset = fontAsset;
            EditorUtility.SetDirty(textSettings);
            return textSettings;
        }

        private static PanelSettings EnsurePanelSettings(PanelTextSettings textSettings)
        {
            var panelSettings = AssetDatabase.LoadAssetAtPath<PanelSettings>(PanelSettingsPath);
            if (panelSettings == null)
            {
                panelSettings = ScriptableObject.CreateInstance<PanelSettings>();
                AssetDatabase.CreateAsset(panelSettings, PanelSettingsPath);
            }

            panelSettings.scaleMode = PanelScaleMode.ScaleWithScreenSize;
            panelSettings.referenceResolution = new Vector2Int(1920, 1080);
            panelSettings.screenMatchMode = PanelScreenMatchMode.MatchWidthOrHeight;
            panelSettings.match = 0.5f;
            panelSettings.sortingOrder = 200f;
            panelSettings.textSettings = textSettings;
            panelSettings.clearColor = false;
            panelSettings.clearDepthStencil = true;

            EditorUtility.SetDirty(panelSettings);
            return panelSettings;
        }

        private static void SetupSceneWithUnifiedHud(string scenePath, string hudObjectName, HudSceneMode mode, PanelSettings panelSettings)
        {
            var scene = EditorSceneManager.OpenScene(scenePath, OpenSceneMode.Single);
            var uxml = AssetDatabase.LoadAssetAtPath<VisualTreeAsset>(MainCityUxmlPath);
            if (uxml == null) throw new FileNotFoundException($"Missing {MainCityUxmlPath}");

            GameObject hudGo = GameObject.Find(hudObjectName);
            if (hudGo == null)
            {
                hudGo = new GameObject(hudObjectName);
            }

            // 清理旧世界地图独立控制器（如有），统一使用常驻 MainCityHudController
            var oldWorldCtrl = hudGo.GetComponent("WorldMapHudController");
            if (oldWorldCtrl != null)
            {
                UnityEngine.Object.DestroyImmediate(oldWorldCtrl);
            }

            var doc = hudGo.GetComponent<UIDocument>();
            if (doc == null) doc = hudGo.AddComponent<UIDocument>();
            AssignUiDocument(doc, panelSettings, uxml, 200f);

            var controller = hudGo.GetComponent<MainCityHudController>();
            if (controller == null) controller = hudGo.AddComponent<MainCityHudController>();

            var so = new SerializedObject(controller);
            so.FindProperty("sceneMode").enumValueIndex = (int)mode;
            so.FindProperty("cityRenderer").objectReferenceValue =
                mode == HudSceneMode.MainCity ? UnityEngine.Object.FindFirstObjectByType<MainCitySceneRenderer>() : null;
            so.FindProperty("worldMapRenderer").objectReferenceValue =
                mode == HudSceneMode.WorldMap ? UnityEngine.Object.FindFirstObjectByType<WorldMapStreamRenderer>() : null;
            so.ApplyModifiedPropertiesWithoutUndo();

            EditorUtility.SetDirty(hudGo);
            EditorSceneManager.MarkSceneDirty(scene);
            EditorSceneManager.SaveScene(scene, scenePath);
        }

        private static void AssignUiDocument(UIDocument doc, PanelSettings panelSettings, VisualTreeAsset uxml, float sortingOrder)
        {
            doc.panelSettings = panelSettings;
            doc.visualTreeAsset = uxml;
            doc.sortingOrder = sortingOrder;

            var so = new SerializedObject(doc);
            var psProp = so.FindProperty("m_PanelSettings");
            if (psProp != null) psProp.objectReferenceValue = panelSettings;
            var srcProp = so.FindProperty("sourceAsset");
            if (srcProp != null) srcProp.objectReferenceValue = uxml;
            var sortProp = so.FindProperty("m_SortingOrder");
            if (sortProp != null) sortProp.floatValue = sortingOrder;
            so.ApplyModifiedPropertiesWithoutUndo();
            EditorUtility.SetDirty(doc);
        }

        private static void ConfigureBuildSettings()
        {
            EditorBuildSettings.scenes = new[]
            {
                new EditorBuildSettingsScene(LoginScenePath, true),
                new EditorBuildSettingsScene(MainCityScenePath, true),
                new EditorBuildSettingsScene(WorldMapScenePath, true)
            };
        }

        private static void EnsureSceneUiDocumentGuids(string sceneAssetPath, string panelSettingsGuid, string uxmlGuid)
        {
            string fullPath = Path.GetFullPath(sceneAssetPath);
            if (!File.Exists(fullPath)) return;

            string yaml = File.ReadAllText(fullPath);
            bool changed = false;
            if (!string.IsNullOrEmpty(panelSettingsGuid) && yaml.Contains("m_PanelSettings: {fileID: 0}"))
            {
                yaml = Regex.Replace(
                    yaml,
                    @"m_PanelSettings:\s*\{fileID:\s*0\}",
                    $"m_PanelSettings: {{fileID: 11400000, guid: {panelSettingsGuid}, type: 2}}");
                changed = true;
            }
            if (!string.IsNullOrEmpty(uxmlGuid) && yaml.Contains("sourceAsset: {fileID: 0}"))
            {
                yaml = Regex.Replace(
                    yaml,
                    @"sourceAsset:\s*\{fileID:\s*0\}",
                    $"sourceAsset: {{fileID: 9197481963319205126, guid: {uxmlGuid}, type: 3}}");
                changed = true;
            }
            if (changed)
            {
                File.WriteAllText(fullPath, yaml);
                Debug.Log($"[SanguoUiBuilder] Patched UIDocument GUIDs in {sceneAssetPath}");
            }
        }
    }
}
