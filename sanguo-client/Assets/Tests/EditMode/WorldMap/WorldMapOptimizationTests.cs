using System.Collections;
using System.IO;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.WorldMap;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.TestTools;
using UnityEngine.U2D;

namespace Sanguo.Tests.WorldMap
{
    public sealed class WorldMapOptimizationTests
    {
        private CampaignWorldMapConfig _config;

        [OneTimeSetUp]
        public void SetUp()
        {
            string jsonPath = Path.Combine(Application.dataPath, "GameRes", "Map", "campaign_world_map.json");
            Assert.IsTrue(File.Exists(jsonPath), $"Expected world map config at {jsonPath}");
            _config = CampaignWorldMapConfig.LoadFromFile(jsonPath);
        }

        [Test]
        public void ConfigIncludesOverviewLodAndWispyFogAssets()
        {
            Assert.AreEqual(84, _config.Chunks.Count);
            Assert.AreEqual(400, _config.OrderedStages.Count);
            Assert.AreEqual("Assets/GameRes/Map/world_overview_lod.png", _config.OverviewAssetPath);
            Assert.AreEqual("Assets/GameRes/Map/world_overview_lod_high.png", _config.OverviewHighAssetPath);
            Assert.AreEqual("Assets/GameRes/Map/VFX/war_fog_wispy_seamless.png", _config.WispyFogAssetPath);

            string mapAssets = Path.Combine(Application.dataPath, "GameRes", "Map", "Resources", "CampaignMap");
            string overviewFile = Path.Combine(mapAssets, "world_overview_lod.png");
            string wispyFile = Path.Combine(mapAssets, "VFX", "war_fog_wispy_seamless.png");
            Assert.IsTrue(File.Exists(overviewFile), "Overview LOD PNG must exist");
            Assert.IsTrue(File.Exists(wispyFile), "Seamless wispy fog PNG must exist");
            foreach (var chunk in _config.Chunks)
            {
                Assert.IsTrue(File.Exists(Path.Combine(mapAssets, "WorldChunks", Path.GetFileName(chunk.AssetPath))),
                    chunk.AssetPath);
            }
        }

        [Test]
        public void BothMobilePlatformsKeepTerrainCompressedAtItsSourceDimensions()
        {
            AssertTerrainImport("world_overview_lod.png", 2048, 1024, true);
            AssertTerrainImport("world_overview_lod_high.png", 4096, 2048, true);
            foreach (var chunk in _config.Chunks)
                AssertTerrainImport("WorldChunks/" + Path.GetFileName(chunk.AssetPath), chunk.Width, chunk.Height, false);
        }

        private static void AssertTerrainImport(string relativePath, int width, int height, bool mipmaps)
        {
            string path = "Assets/GameRes/Map/Resources/CampaignMap/" + relativePath;
            var importer = AssetImporter.GetAtPath(path) as TextureImporter;
            Assert.IsNotNull(importer, path);
            importer.GetSourceTextureWidthAndHeight(out int sourceWidth, out int sourceHeight);
            Assert.AreEqual(width, sourceWidth, path);
            Assert.AreEqual(height, sourceHeight, path);
            Assert.AreEqual(0, sourceWidth % 4, path);
            Assert.AreEqual(0, sourceHeight % 4, path);
            Assert.AreEqual(mipmaps, importer.mipmapEnabled, path);
            var android = importer.GetPlatformTextureSettings("Android");
            var ios = importer.GetPlatformTextureSettings("iPhone");
            Assert.IsTrue(android.overridden && ios.overridden, path);
            Assert.AreEqual(TextureImporterFormat.ETC2_RGB4, android.format, path);
            Assert.AreEqual(TextureImporterFormat.ASTC_6x6, ios.format, path);
        }

        [Test]
        public void PlayerResourcePathsLoadBothOverviewsAndSharedSprites()
        {
            var provider = new DefaultWorldMapAssetProvider();
            var low = provider.LoadTexture(_config.OverviewAssetPath);
            var high = provider.LoadTexture(_config.OverviewHighAssetPath);
            try
            {
                Assert.IsNotNull(low);
                Assert.IsNotNull(high);
                Assert.AreEqual(2048, low.width);
                Assert.AreEqual(4096, high.width);
                Assert.Greater(high.mipmapCount, 1);
                Assert.AreEqual(SpritePackerMode.AlwaysOnAtlas, EditorSettings.spritePackerMode);
                var atlas = Resources.Load<SpriteAtlas>("CampaignMap/Castles/WorldCastlesAtlas");
                Assert.IsNotNull(atlas);
                SpriteAtlasUtility.PackAtlases(new[] { atlas }, EditorUserBuildSettings.activeBuildTarget, false);
                foreach (string path in _config.CastleSpritePaths.Values)
                {
                    var sprite = provider.LoadSprite(path);
                    Assert.IsNotNull(sprite, path);
                    Assert.IsTrue(atlas.CanBindTo(sprite), path);
                }
                Assert.IsNotNull(provider.LoadSprite(_config.BurningVfxAssetPath));
                Assert.IsNotNull(provider.LoadTexture(_config.WispyFogAssetPath));
            }
            finally
            {
                provider.ReleaseTexture(_config.OverviewAssetPath, low);
                provider.ReleaseTexture(_config.OverviewHighAssetPath, high);
            }
        }

        [UnityTest]
        public IEnumerator PlayerAsyncLoaderResolvesLastTerrainRowAtItsOriginalSize()
        {
            var provider = new DefaultWorldMapAssetProvider();
            var edge = _config.Chunks[_config.Chunks.Count - 1];
            Texture2D texture = null;
            bool completed = false;
            provider.LoadTextureAsync(edge.AssetPath, result => { texture = result; completed = true; });
            double deadline = Time.realtimeSinceStartupAsDouble + 15;
            while (!completed && Time.realtimeSinceStartupAsDouble < deadline) yield return null;
            try
            {
                Assert.IsTrue(completed, edge.AssetPath);
                Assert.IsNotNull(texture);
                Assert.AreEqual(edge.Width, texture.width);
                Assert.AreEqual(edge.Height, texture.height);
            }
            finally
            {
                provider.ReleaseTexture(edge.AssetPath, texture);
            }
        }

        [Test]
        public void CoordConversionRoundTripsAccurately()
        {
            var coord = WorldMapCoord.FromConfig(_config, 100f);
            var (wx, wy) = coord.PixelToWorld(1234.5f, 2345.5f);
            var (px, py) = coord.WorldToPixel(wx, wy);

            Assert.AreEqual(1234.5f, px, 0.01f);
            Assert.AreEqual(2345.5f, py, 0.01f);
        }

        [Test]
        public void ViewportPlannerCapsResidentChunksAndSwitchesToOverviewOnFarZoom()
        {
            var planner = new WorldMapViewportPlanner(
                _config,
                chunkPaddingPx: 512,
                stagePaddingPx: 256,
                maxResidentChunks: 20,
                overviewSwitchChunkThreshold: 16,
                maxLoadsPerFrame: 2);

            // Pan across the entire 12K map at 1080p-sized viewport; verify per-frame rate limit & strict LRU cap
            for (int step = 0; step < 30; step++)
            {
                float x = (step * 380f) % (_config.MapWidth - 1920f);
                float y = (step * 220f) % (_config.MapHeight - 1080f);
                var view = new MapPixelRect(x, y, x + 1920f, y + 1080f);
                var plan = planner.UpdateViewport(view, clearedMaxStage: 100);

                Assert.AreEqual(WorldMapLodMode.StreamedChunks, plan.LodMode);
                Assert.LessOrEqual(plan.ChunksToLoad.Count, 2, "Per-frame chunk loads must be throttled");
                Assert.LessOrEqual(planner.ResidentChunkCount, 20, "Resident chunks must never exceed mobile VRAM cap");
                Assert.Less(plan.VisibleStages.Count, 60, "400 stages must be culled to only visible subset");
            }

            Assert.Greater(planner.ResidentChunkCount, 0);

            // Zoom out to view full 12K map -> must switch to OverviewOnly and unload all HD chunks
            var fullMapView = new MapPixelRect(0, 0, _config.MapWidth, _config.MapHeight);
            var farPlan = planner.UpdateViewport(fullMapView, clearedMaxStage: 100);
            Assert.AreEqual(WorldMapLodMode.OverviewOnly, farPlan.LodMode);
            Assert.AreEqual(0, planner.ResidentChunkCount);
            Assert.Greater(farPlan.ChunksToUnload.Count, 0);
        }

        [Test]
        public void FogEdgesVaryAroundAChapterAndStayFixedWhenReopened()
        {
            var mask = new WorldMapFogMaskBuilder(_config);
            mask.SetClearedMaxStage(0, immediate: true);
            mask.Tick(0f);
            var zone = _config.Chapters[1].FogZone;
            int leastFog = 255, mostFog = 0;
            for (int i = 0; i < 48; i++)
            {
                float angle = 2f * Mathf.PI * i / 48f;
                byte fog = mask.SampleAtMapPixel(zone.CenterX + zone.RadiusX * 0.85f * Mathf.Cos(angle),
                    zone.CenterY + zone.RadiusY * 0.85f * Mathf.Sin(angle));
                leastFog = Mathf.Min(leastFog, fog);
                mostFog = Mathf.Max(mostFog, fog);
            }
            Assert.Greater(mostFog - leastFog, 100, "同一椭圆半径上的遮罩应有明显的缺口和凸起");

            var reopened = new WorldMapFogMaskBuilder(_config);
            reopened.SetClearedMaxStage(0, immediate: true);
            reopened.Tick(0f);
            CollectionAssert.AreEqual(mask.RawBytes, reopened.RawBytes, "同一进度重新进入地图时雾缘应保持位置");
        }

        [Test]
        public void UnlockedCastlesStayClearEvenAtIndentedChapterEdges()
        {
            var mask = new WorldMapFogMaskBuilder(_config);
            foreach (var stage in _config.OrderedStages)
            {
                mask.SetClearedMaxStage(_config.Chapters[stage.ChapterId].FogZone.UnlockAfterStage, immediate: true);
                mask.Tick(0f);
                Assert.LessOrEqual(mask.SampleAtMapPixel(stage.X, stage.Y), 4, $"已解锁城池 {stage.StageId} 应保留视野");
            }
        }

        [Test]
        public void FogMaskBuilderClearsUnlockedChapterAndAnimatesDispersalSmoothly()
        {
            var builder = new WorldMapFogMaskBuilder(_config, maskWidth: 256, maskHeight: 128);
            Assert.AreEqual(256 * 128, builder.RawBytes.Length, "R8 fog mask must be exactly 32 KB");

            // Default clearedMaxStage = 0: Chapter 1 clear, Chapter 2 shrouded
            builder.SetClearedMaxStage(0, immediate: true);
            Assert.IsTrue(builder.Tick(0f));
            Assert.IsFalse(builder.Tick(0.016f), "Idle fog mask must do zero CPU rebuild work");

            var ch1 = _config.Chapters[1].FogZone;
            var ch2 = _config.Chapters[2].FogZone;
            Assert.Less(builder.SampleAtMapPixel(ch1.CenterX, ch1.CenterY), 20, "Chapter 1 center should be clear");
            Assert.Greater(builder.SampleAtMapPixel(ch2.CenterX, ch2.CenterY), 200, "Chapter 2 center should be fogged");

            // Clear stage 10 -> Chapter 2 smoothly disperses over time
            builder.SetClearedMaxStage(10, immediate: false);
            Assert.IsTrue(builder.IsAnimating);

            Assert.IsTrue(builder.Tick(0.8f, disperseDurationSeconds: 1.6f));
            byte midSample = builder.SampleAtMapPixel(ch2.CenterX, ch2.CenterY);
            Assert.Less(midSample, 200);
            Assert.Greater(midSample, 30);

            Assert.IsTrue(builder.Tick(1.0f, disperseDurationSeconds: 1.6f));
            Assert.IsFalse(builder.IsAnimating);
            Assert.Less(builder.SampleAtMapPixel(ch2.CenterX, ch2.CenterY), 20, "Chapter 2 should be clear after dispersal");
            Assert.IsFalse(builder.Tick(0.016f), "After dispersal completes, idle Tick must return false");
        }
    }
}
