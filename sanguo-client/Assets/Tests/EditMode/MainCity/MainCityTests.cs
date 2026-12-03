using System.Collections.Generic;
using System.IO;
using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.Editor.MainCity;
using Sanguo.MainCity;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.U2D;

namespace Sanguo.Tests.MainCity
{
    public sealed class MainCityTests
    {
        private MainCityMapConfig _config;

        [OneTimeSetUp]
        public void SetUp()
        {
            string jsonPath = Path.Combine(Application.dataPath, "GameRes", "MainCity", "main_city_map.json");
            Assert.IsTrue(File.Exists(jsonPath), $"Expected main city config at {jsonPath}");
            _config = MainCityMapConfig.LoadFromFile(jsonPath);
        }

        [Test]
        public void MainCityConfigMatchesAllEightAccountHomeBuildings()
        {
            string homePath = Path.Combine(Application.dataPath, "Configs", "account_home.json");
            var homeRoot = JObject.Parse(File.ReadAllText(homePath));
            var homeIds = new HashSet<string>();
            foreach (var item in (JArray)homeRoot["home"])
            {
                homeIds.Add((string)item["id"]);
            }

            Assert.AreEqual(homeIds.Count, _config.Buildings.Count);
            foreach (string id in homeIds)
            {
                Assert.IsTrue(_config.TryGetBuilding(id, out var building), $"主城地图缺少配置建筑: {id}");
                Assert.IsFalse(string.IsNullOrEmpty(building.Name));
                Assert.IsFalse(string.IsNullOrEmpty(building.SpritePath));
            }
        }

        [Test]
        public void MainCityAssetsUseMobileCompressionNoMipmapNoReadWriteAndSingleAtlas()
        {
            // 1. 校验单张不透明主城底图（2048x1152，ETC2_RGB4 / ASTC_6x6，关 Read/Write 与 Mipmap）
            var baseImporter = AssetImporter.GetAtPath(MainCityAssetImportOptimizer.BaseMapAssetPath) as TextureImporter;
            Assert.IsNotNull(baseImporter);
            baseImporter.GetSourceTextureWidthAndHeight(out int bw, out int bh);
            Assert.AreEqual(2048, bw);
            Assert.AreEqual(1152, bh);
            Assert.AreEqual(0, bw % 4);
            Assert.AreEqual(0, bh % 4);
            Assert.IsFalse(baseImporter.isReadable, "主城底图必须关闭 Read/Write 节省 CPU 内存");
            Assert.IsFalse(baseImporter.mipmapEnabled, "主城底图无需 Mipmap 节省 33% 显存");
            Assert.AreEqual(TextureImporterAlphaSource.None, baseImporter.alphaSource);

            var baseAndroid = baseImporter.GetPlatformTextureSettings("Android");
            var baseIos = baseImporter.GetPlatformTextureSettings("iPhone");
            Assert.IsTrue(baseAndroid.overridden && baseIos.overridden);
            Assert.AreEqual(TextureImporterFormat.ETC2_RGB4, baseAndroid.format);
            Assert.AreEqual(TextureImporterFormat.ASTC_6x6, baseIos.format);

            // 2. 校验 8 栋独立透明建筑 + UI 牌匾/红点全部绑定到单张 MainCityAtlas
            var atlas = Resources.Load<SpriteAtlas>("MainCity/MainCityAtlas");
            Assert.IsNotNull(atlas, "MainCityAtlas 必须存在于 Resources/MainCity 下");
            SpriteAtlasUtility.PackAtlases(new[] { atlas }, EditorUserBuildSettings.activeBuildTarget, false);

            var provider = new DefaultMainCityAssetProvider();
            foreach (var b in _config.Buildings)
            {
                string assetPath = "Assets/GameRes/MainCity/Resources/MainCity/Buildings/" + Path.GetFileName(b.SpritePath);
                var imp = AssetImporter.GetAtPath(assetPath) as TextureImporter;
                Assert.IsNotNull(imp, assetPath);
                imp.GetSourceTextureWidthAndHeight(out int w, out int h);
                Assert.AreEqual(0, w % 4, assetPath);
                Assert.AreEqual(0, h % 4, assetPath);
                Assert.IsFalse(imp.isReadable, assetPath);
                Assert.IsFalse(imp.mipmapEnabled, assetPath);

                var sprite = provider.LoadSprite(b.SpritePath);
                Assert.IsNotNull(sprite, b.SpritePath);
                Assert.IsTrue(atlas.CanBindTo(sprite), $"建筑未打入合批图集: {b.SpritePath}");
            }

            var plaqueSprite = provider.LoadSprite(_config.PlaqueBgAssetPath);
            var redDotSprite = provider.LoadSprite(_config.RedDotAssetPath);
            Assert.IsNotNull(plaqueSprite);
            Assert.IsNotNull(redDotSprite);
            Assert.IsTrue(atlas.CanBindTo(plaqueSprite));
            Assert.IsTrue(atlas.CanBindTo(redDotSprite));
        }

        [Test]
        public void CameraAllowsSlightPanInAllFourDirectionsAndClampsWithoutBlackBorders()
        {
            var camGo = new GameObject("TestMainCityCam");
            var cam = camGo.AddComponent<Camera>();
            cam.pixelRect = new Rect(0f, 0f, 1920f, 1080f);
            cam.aspect = 16f / 9f;

            var controller = camGo.AddComponent<MainCityCameraController>();
            var coord = MainCityCoord.FromConfig(_config);
            try
            {
                controller.Initialize(cam, coord, _config.CameraZoomRatio, _config.MinZoomRatio, _config.MaxZoomRatio);
                Assert.Greater(controller.PanRangeX, 1.0f, "横屏手机上左右应允许轻微移动");
                Assert.Greater(controller.PanRangeY, 0.5f, "横屏手机上上下应允许轻微移动");

                Vector3 clampedLow = controller.ClampPosition(new Vector3(-999f, -999f, -10f));
                Vector3 clampedHigh = controller.ClampPosition(new Vector3(999f, 999f, -10f));
                Assert.AreEqual(controller.MinX, clampedLow.x, 0.001f);
                Assert.AreEqual(controller.MinY, clampedLow.y, 0.001f);
                Assert.AreEqual(controller.MaxX, clampedHigh.x, 0.001f);
                Assert.AreEqual(controller.MaxY, clampedHigh.y, 0.001f);
            }
            finally
            {
                Object.DestroyImmediate(camGo);
            }
        }

        [Test]
        public void RendererSupportsRuntimeBuildingSwapRedDotsAndHitTesting()
        {
            var camGo = new GameObject("TestCam");
            var cam = camGo.AddComponent<Camera>();
            cam.pixelRect = new Rect(0f, 0f, 1920f, 1080f);
            cam.aspect = 16f / 9f;

            var rootGo = new GameObject("TestMainCityRenderer");
            var renderer = rootGo.AddComponent<MainCitySceneRenderer>();
            var customTex = new Texture2D(64, 64, TextureFormat.RGBA32, false);
            var customSprite = Sprite.Create(customTex, new Rect(0, 0, 64, 64), new Vector2(0.5f, 0.5f), 100f);

            try
            {
                renderer.Initialize(_config, targetCamera: cam);
                Assert.AreEqual(8, renderer.ActiveBuildingCount);

                // 命中测试：点中招贤馆中心
                Assert.IsTrue(_config.TryGetBuilding("recruit", out var recruit));
                var (rx, ry) = renderer.Coord.PixelToWorld(recruit.X, recruit.Y);
                var hit = renderer.HitTestWorldPoint(rx, ry);
                Assert.IsNotNull(hit);
                Assert.AreEqual("recruit", hit.Id);

                // 红点脏标记开关
                Assert.IsFalse(renderer.GetBuildingRedDot("recruit"));
                renderer.SetBuildingRedDot("recruit", true);
                Assert.IsTrue(renderer.GetBuildingRedDot("recruit"));

                // 单栋建筑无缝运行时替换
                Assert.IsTrue(renderer.ReplaceBuildingSprite("recruit", customSprite));
                Assert.AreSame(customSprite, renderer.GetBuildingSprite("recruit"));

                // 悬停/高亮：方案 D 暖阳聚光 + 亮金内边 + 弹出放大上浮平滑过渡
                var highlightShader = Resources.Load<Shader>("MainCity/MainCityBuildingHighlight");
                Assert.IsNotNull(highlightShader, "必须存在主城建筑外发光 Shader");
                var recruitTf = renderer.transform.Find("Building_recruit");
                Assert.IsNotNull(recruitTf);
                float baseY = recruitTf.localPosition.y;
                float baseScaleX = recruitTf.localScale.x;

                renderer.SetBuildingHighlighted("recruit", true);
                renderer.StepVisualEffects(0.25f);
                Assert.Greater(renderer.GetBuildingHighlightAmount("recruit"), 0.85f, "高亮状态应快速点亮");
                Assert.Greater(recruitTf.localPosition.y, baseY + 0.08f, "高亮状态应有明显上浮弹出位移");
                Assert.Greater(recruitTf.localScale.x, baseScaleX * 1.045f, "高亮状态应有明显弹出放大效果");

                renderer.SetBuildingHighlighted("recruit", false);
                for (int step = 0; step < 12; step++) renderer.StepVisualEffects(0.1f);
                Assert.AreEqual(0f, renderer.GetBuildingHighlightAmount("recruit"), 0.01f, "取消高亮后应平滑回落归零");
                Assert.AreEqual(baseY, recruitTf.localPosition.y, 0.002f, "取消高亮后位置应复原");
                Assert.AreEqual(baseScaleX, recruitTf.localScale.x, 0.002f, "取消高亮后缩放应复原");
            }
            finally
            {
                renderer.DisposeCity();
                Object.DestroyImmediate(rootGo);
                Object.DestroyImmediate(camGo);
                Object.DestroyImmediate(customSprite);
                Object.DestroyImmediate(customTex);
            }
        }
    }
}
