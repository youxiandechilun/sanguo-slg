using System;
using System.Collections.Generic;
using System.IO;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.WorldMap;
using UnityEngine;

namespace Sanguo.Tests.WorldMap
{
    public sealed class WorldMapStreamingTests
    {
        private CampaignWorldMapConfig _config;

        [OneTimeSetUp]
        public void LoadMap()
        {
            _config = CampaignWorldMapConfig.LoadFromFile(Path.Combine(Application.dataPath,
                "GameRes", "Map", "campaign_world_map.json"));
        }

        [Test]
        public void FourKDetailLoadsAllVisibleChunksBeforePreloadAndStaysWithinBudget()
        {
            var planner = new WorldMapViewportPlanner(_config);
            var full = new MapPixelRect(0, 0, _config.MapWidth, _config.MapHeight);
            planner.UpdateViewport(full, 400);
            var view = new MapPixelRect(2000, 2000, 5840, 4160); // 横跨 5×4 块，外侧预取还会命中其他块。
            var visible = new HashSet<int>();
            for (int i = 0; i < _config.Chunks.Count; i++)
            {
                var chunk = _config.Chunks[i];
                if (view.Intersects(chunk.X, chunk.Y, chunk.Width, chunk.Height)) visible.Add(i);
            }
            Assert.AreEqual(20, visible.Count);
            for (int i = 0; i < 10; i++)
            {
                var plan = planner.UpdateViewport(view, 400, atNativeDetail: true);
                Assert.AreEqual(WorldMapLodMode.StreamedChunks, plan.LodMode);
                Assert.AreEqual(i == 0, plan.StagesChanged);
                Assert.AreEqual(2, plan.ChunksToLoad.Count);
                foreach (int index in plan.ChunksToLoad) Assert.IsTrue(visible.Remove(index));
                Assert.LessOrEqual(planner.ResidentChunkCount, 20);
            }
            Assert.IsEmpty(visible);
            var idle = planner.UpdateViewport(view, 400, atNativeDetail: true);
            Assert.IsFalse(idle.ViewChanged);
            Assert.IsEmpty(idle.ChunksToLoad);
            Assert.IsEmpty(idle.ChunksToUnload);
        }

        [Test]
        public void OverviewShowsChapterLandmarksAndCurrentStageThenReleasesAllTerrain()
        {
            var planner = new WorldMapViewportPlanner(_config);
            planner.UpdateViewport(new MapPixelRect(500, 500, 2420, 1580), 100);
            var full = new MapPixelRect(0, 0, _config.MapWidth, _config.MapHeight);
            var plan = planner.UpdateViewport(full, 100);
            Assert.AreEqual(WorldMapLodMode.OverviewOnly, plan.LodMode);
            Assert.IsNotEmpty(plan.ChunksToUnload);
            Assert.Zero(planner.ResidentChunkCount);
            Assert.AreEqual(12, plan.VisibleStages.Count);
            Assert.IsTrue(plan.VisibleStages.Exists(stage => stage.StageId == 101));
            Assert.IsTrue(plan.VisibleStages.TrueForAll(stage => stage.IsChapterBoss || stage.StageId == 101));
            var completed = planner.UpdateViewport(full, 400);
            Assert.IsFalse(completed.ViewChanged);
            Assert.IsTrue(completed.StagesChanged);
            Assert.AreEqual(40, completed.VisibleStages.Count);
        }

        [Test]
        public void FailedChunksDoNotOccupyBudgetAndCanBeRetriedWithoutMoving()
        {
            var planner = new WorldMapViewportPlanner(_config, chunkPaddingPx: 0);
            var view = new MapPixelRect(100, 100, 900, 900);
            int index = planner.UpdateViewport(view, 0).ChunksToLoad[0];
            planner.MarkLoadFailed(index);
            Assert.Zero(planner.ResidentChunkCount);
            Assert.IsEmpty(planner.UpdateViewport(view, 0).ChunksToLoad);
            planner.RetryFailedLoads();
            CollectionAssert.AreEqual(new[] { index }, planner.UpdateViewport(view, 0).ChunksToLoad);
        }

        [TestCase(false)]
        [TestCase(true)]
        public void AsyncChunksFinishingAfterZoomOutOrDestroyReleaseTheirTextures(bool destroy)
        {
            var root = new GameObject("Map under test");
            var cameraObject = new GameObject("Map camera under test");
            var camera = cameraObject.AddComponent<Camera>();
            camera.orthographicSize = 6;
            camera.aspect = 16f / 9f;
            camera.pixelRect = new Rect(0, 0, 1920, 1080);
            camera.transform.position = new Vector3(25, 25, -10);
            var provider = new DelayedTextureProvider();
            var map = root.AddComponent<WorldMapStreamRenderer>();
            try
            {
                map.Initialize(_config, assetProvider: provider, targetCamera: camera);
                Assert.AreEqual(2, provider.Pending.Count);
                var terrainMaterial = root.transform.Find("WorldOverview_LOD").GetComponent<MeshRenderer>().sharedMaterial;
                var fogMaterial = root.GetComponentInChildren<WorldMapFogController>()
                    .GetComponentInChildren<MeshRenderer>().sharedMaterial;
                var mask = fogMaterial.GetTexture("_FogMaskTex");
                if (destroy) UnityEngine.Object.DestroyImmediate(root);
                else map.ShowFullMap();
                foreach (var pending in provider.Pending)
                {
                    pending.complete(Texture2D.whiteTexture);
                    Assert.Contains(pending.path, provider.Released);
                }
                if (!destroy)
                {
                    Assert.IsFalse(Array.Exists(root.GetComponentsInChildren<MeshRenderer>(),
                        mesh => mesh.name.StartsWith("Chunk_", StringComparison.Ordinal)));
                    map.CloseMap();
                }
                Assert.IsTrue(terrainMaterial == null, "地形运行时材质须随地图释放");
                Assert.IsTrue(fogMaterial == null, "迷雾运行时材质须随地图释放");
                Assert.IsTrue(mask == null, "迷雾遮罩须随地图释放");
            }
            finally
            {
                map.CloseMap();
                if (root != null) UnityEngine.Object.DestroyImmediate(root);
                UnityEngine.Object.DestroyImmediate(cameraObject);
            }
        }

        private sealed class DelayedTextureProvider : IWorldMapAssetProvider, IWorldMapAsyncAssetProvider
        {
            public readonly List<(string path, Action<Texture2D> complete)> Pending =
                new List<(string, Action<Texture2D>)>();
            public readonly List<string> Released = new List<string>();
            public Texture2D LoadTexture(string assetPath) => Texture2D.whiteTexture;
            public void ReleaseTexture(string assetPath, Texture2D texture) => Released.Add(assetPath);
            public Sprite LoadSprite(string assetPath) => null;
            public void LoadTextureAsync(string assetPath, Action<Texture2D> completed) =>
                Pending.Add((assetPath, completed));
        }
    }
}
