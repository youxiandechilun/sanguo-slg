using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text;
using NUnit.Framework;
using Sanguo.Config;
using Sanguo.WorldMap;
using UnityEngine;
using UnityEngine.SceneManagement;
using UnityEngine.TestTools;
using Object = UnityEngine.Object;

namespace Sanguo.Tests.WorldMap
{
    public sealed class CampaignMapSceneTests
    {
        private const int ScreenWidth = 1920;
        private const int ScreenHeight = 1080;
        private static readonly int MainTexture = Shader.PropertyToID("_MainTex");
        private Scene _scene;
        private Camera _camera;
        private WorldMapStreamRenderer _map;
        private RenderTexture _screen;
        private WorldMapCoord _coord;
        private CampaignWorldMapConfig _config;

        [UnityTest]
        public IEnumerator FirstStageStreamsFullDetailThenRecoversAfterFullMap()
        {
            Assert.GreaterOrEqual(SceneUtility.GetBuildIndexByScenePath("Assets/Scenes/CampaignMap.unity"), 0);
            _screen = new RenderTexture(ScreenWidth, ScreenHeight, 24);
            // 在 Start 之前提供固定画幅，使场景入口选择与 1080p 手机相同的镜头和概览贴图。
            SceneManager.sceneLoaded += OnSceneLoaded;
            var load = SceneManager.LoadSceneAsync("CampaignMap", LoadSceneMode.Additive);
            yield return WaitFor(() => load.isDone, "CampaignMap 场景加载超时");
            yield return null;
            Assert.IsNotNull(_camera);
            Assert.IsNotNull(_map);

            var definition = Resources.FindObjectsOfTypeAll<TextAsset>().First(asset => asset.name == "campaign_world_map");
            _config = CampaignWorldMapConfig.LoadFromJson(definition.text);
            _coord = WorldMapCoord.FromConfig(_config);
            var stage = _config.StagesById[1];
            var (x, y) = _coord.PixelToWorld(stage.X, stage.Y);
            var expectedCenter = _map.ClampCameraPosition(new Vector3(x, y, _camera.transform.position.z));
            Assert.Less(Vector3.Distance(expectedCenter, _camera.transform.position), 0.001f, "进入场景后应定位第一关");
            var castle = _map.transform.Find("Stage_1");
            Assert.IsNotNull(castle);
            Assert.IsNotNull(castle.GetComponent<SpriteRenderer>().sprite);
            Assert.AreEqual(x, castle.position.x, 0.001f);
            Assert.AreEqual(y, castle.position.y, 0.001f);

            // 玩家向外拉开手指到最大放大，第一关附近的所有可见分块都应呈现原图。
            var controls = _map.GetComponent<WorldMapCameraController>();
            var viewportCenter = new Vector2(ScreenWidth * 0.5f, ScreenHeight * 0.5f);
            controls.ApplyGesture(viewportCenter, viewportCenter, 0.01f);
            _map.FocusStage(1);
            yield return VerifyVisibleDetail();
            var route = _map.transform.Find("WorldMapRoute").GetComponent<MeshFilter>();
            Assert.AreEqual(36, route.sharedMesh.vertexCount, "开局路线仅连接第一章九条边");
            Assert.IsTrue(_map.transform.Find("WorldMapCityLabels").GetComponent<MeshFilter>().sharedMesh.vertexCount > 0);
            CapturePreview("near");

            controls.ApplyGesture(viewportCenter, viewportCenter, 1000f);
            yield return null;
            yield return null;
            var view = CurrentView();
            Assert.LessOrEqual(view.MinX, 0.02f);
            Assert.LessOrEqual(view.MinY, 0.02f);
            Assert.GreaterOrEqual(view.MaxX, _config.MapWidth - 0.02f);
            Assert.GreaterOrEqual(view.MaxY, _config.MapHeight - 0.02f);
            var overview = _map.transform.Find("WorldOverview_LOD").GetComponent<MeshRenderer>();
            Assert.IsTrue(overview.enabled && overview.gameObject.activeInHierarchy);
            var overviewTexture = BoundTexture(overview);
            Assert.IsNotNull(overviewTexture, "全图需绑定随包概览纹理");
            Assert.That(overviewTexture.name, Does.StartWith("world_overview"));
            foreach (var chunk in _map.GetComponentsInChildren<MeshRenderer>(true).Where(IsChunk))
            {
                Assert.IsFalse(chunk.gameObject.activeInHierarchy, chunk.name);
                Assert.IsNull(BoundTexture(chunk), chunk.name);
            }
            Assert.AreEqual(36, route.sharedMesh.vertexCount, "全图开局仍展示第一章路线");
            CapturePreview("full");

            controls.ApplyGesture(viewportCenter, viewportCenter, 0.01f);
            _map.FocusStage(1);
            yield return VerifyVisibleDetail();

            _camera.orthographicSize = 7.5f;
            _camera.transform.position = new Vector3(12.8f, 53.6f, _camera.transform.position.z);
            controls.ClampView();
            _map.RefreshViewportImmediate();
            Assert.AreEqual("焚破藤甲", _config.GetDisplayName(10));
            Assert.IsTrue(_config.StagesById[10].IsChapterBoss);
            var labels = _map.transform.Find("WorldMapCityLabels").GetComponent<MeshFilter>().sharedMesh;
            var labelUvs = new List<Vector3>();
            labels.GetUVs(0, labelUvs);
            Assert.AreEqual(60, labelUvs.Count(uv => uv.z == 1f), "九个单字编号加主城编号与四个汉字，共 15 个字形");
            yield return null;
            CapturePreview("chapter");

            _map.SetClearedMaxStage(10, animateFog: false);
            Assert.AreEqual(76, route.sharedMesh.vertexCount, "第二章开放后应补齐 10→11 与章内连线");
            _map.ShowFullMap();
            Assert.AreEqual(4, route.sharedMesh.vertexCount, "全图以一段虚线连起已解锁的两座主城");
            _map.SetClearedMaxStage(400, animateFog: false);
            Assert.AreEqual(156, route.sharedMesh.vertexCount, "全图应串起全部 40 座主城");
            CapturePreview("network");
        }

        private void OnSceneLoaded(Scene scene, LoadSceneMode mode)
        {
            if (scene.name != "CampaignMap") return;
            _scene = scene;
            var roots = scene.GetRootGameObjects();
            _camera = roots.SelectMany(root => root.GetComponentsInChildren<Camera>()).Single();
            _map = roots.SelectMany(root => root.GetComponentsInChildren<WorldMapStreamRenderer>()).Single();
            _camera.targetTexture = _screen;
            _camera.aspect = (float)ScreenWidth / ScreenHeight;
        }

        [UnityTearDown]
        public IEnumerator TearDown()
        {
            SceneManager.sceneLoaded -= OnSceneLoaded;
            if (_camera != null) _camera.targetTexture = null;
            if (_scene.IsValid() && _scene.isLoaded)
                yield return SceneManager.UnloadSceneAsync(_scene);
            if (_screen != null)
            {
                _screen.Release();
                Object.Destroy(_screen);
            }
            yield return Resources.UnloadUnusedAssets();
        }

        private MapPixelRect CurrentView()
        {
            float halfHeight = _camera.orthographicSize;
            Vector3 pos = _camera.transform.position;
            return _coord.WorldViewToPixelRect(pos.x, pos.y, halfHeight * _camera.aspect, halfHeight);
        }

        private IEnumerator VerifyVisibleDetail()
        {
            var view = CurrentView();
            Assert.AreEqual(ScreenHeight, view.Height, 0.02f, "最大放大应达到原图 1:1");
            var expected = _config.Chunks.Where(tile => view.Intersects(tile.X, tile.Y, tile.Width, tile.Height)).ToList();
            Assert.IsNotEmpty(expected);
            var chunks = new Dictionary<string, MeshRenderer>();
            yield return WaitFor(() =>
            {
                chunks.Clear();
                foreach (var node in _map.GetComponentsInChildren<MeshRenderer>().Where(IsChunk))
                    if (node.enabled && BoundTexture(node) != null) chunks.Add(node.name, node);
                return expected.All(tile => chunks.ContainsKey($"Chunk_r{tile.Row}_c{tile.Col}"));
            }, "第一关可见的高清分块未全部加载");

            foreach (var tile in expected)
            {
                var node = chunks[$"Chunk_r{tile.Row}_c{tile.Col}"];
                var texture = BoundTexture(node);
                Assert.AreEqual(Path.GetFileNameWithoutExtension(tile.AssetPath), texture.name);
                Assert.AreEqual(tile.Width, texture.width, texture.name);
                Assert.AreEqual(tile.Height, texture.height, texture.name);
                var (x, y, width, height) = _coord.ChunkToWorldQuad(tile);
                Assert.AreEqual(x, node.bounds.center.x, 0.001f, texture.name);
                Assert.AreEqual(y, node.bounds.center.y, 0.001f, texture.name);
                Assert.AreEqual(width, node.bounds.size.x, 0.001f, texture.name);
                Assert.AreEqual(height, node.bounds.size.y, 0.001f, texture.name);
            }
        }

        private static bool IsChunk(MeshRenderer node) => node.name.StartsWith("Chunk_r", StringComparison.Ordinal);

        private static Texture BoundTexture(MeshRenderer node)
        {
            var block = new MaterialPropertyBlock();
            node.GetPropertyBlock(block);
            return block.GetTexture(MainTexture);
        }

        private static IEnumerator WaitFor(Func<bool> ready, string failureMessage)
        {
            double deadline = Time.realtimeSinceStartupAsDouble + 30d;
            while (!ready())
            {
                Assert.Less(Time.realtimeSinceStartupAsDouble, deadline, failureMessage);
                yield return null;
            }
        }

        private void CapturePreview(string fileName)
        {
            string directory = Environment.GetEnvironmentVariable("SANGUO_MAP_PREVIEW_DIR");
            if (string.IsNullOrWhiteSpace(directory)) return;
            Directory.CreateDirectory(directory);
            var previous = RenderTexture.active;
            var pixels = new Texture2D(ScreenWidth, ScreenHeight, TextureFormat.RGB24, false);
            try
            {
                _camera.Render();
                RenderTexture.active = _screen;
                pixels.ReadPixels(new Rect(0, 0, ScreenWidth, ScreenHeight), 0, 0);
                var samples = new HashSet<Color32>();
                for (int y = 50; y < ScreenHeight; y += 110)
                    for (int x = 50; x < ScreenWidth; x += 120)
                        samples.Add(pixels.GetPixel(x, y));
                Assert.Greater(samples.Count, 8, $"{fileName} 镜头输出缺少可辨识的地图纹理");
#if SANGUO_TEST_PNG
                File.WriteAllBytes(Path.Combine(directory, fileName + ".png"), pixels.EncodeToPNG());
#else
                // 项目未启用 ImageConversion 包时写标准 PPM，按从上到下的行序保存 RGB。
                using var stream = File.Create(Path.Combine(directory, fileName + ".ppm"));
                var header = Encoding.ASCII.GetBytes($"P6\n{ScreenWidth} {ScreenHeight}\n255\n");
                stream.Write(header, 0, header.Length);
                var rgb = pixels.GetRawTextureData();
                int stride = ScreenWidth * 3;
                for (int row = ScreenHeight - 1; row >= 0; row--)
                    stream.Write(rgb, row * stride, stride);
#endif
            }
            finally
            {
                RenderTexture.active = previous;
                Object.Destroy(pixels);
            }
        }
    }
}
