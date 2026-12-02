using System;
using System.Collections.Generic;
using Sanguo.Config;
using UnityEngine;
using UnityEngine.Rendering;

namespace Sanguo.WorldMap
{
    internal sealed class WorldMapRouteLayer : IDisposable
    {
        private static readonly Color32 ChapterColor = new Color32(240, 201, 110, 250);
        private static readonly Color32 ConnectionColor = new Color32(255, 220, 120, 188);

        private readonly CampaignWorldMapConfig _config;
        private readonly WorldMapCoord _coord;
        private readonly List<ChapterRoute> _chapters = new List<ChapterRoute>(40);
        private readonly List<Vector3> _vertices = new List<Vector3>(1600);
        private readonly List<Vector3> _uvs = new List<Vector3>(1600);
        private readonly List<Color32> _colors = new List<Color32>(1600);
        private readonly List<int> _triangles = new List<int>(2400);
        private readonly GameObject _root;
        private readonly MeshRenderer _renderer;
        private readonly Mesh _mesh;
        private readonly Material _material;

        private int _lastProgress = -1;
        private bool _lastOverview;

        private sealed class ChapterRoute
        {
            public int Id;
            public List<WorldMapStageNode> Stages = new List<WorldMapStageNode>(10);
            public WorldMapStageNode MainCity;
        }

        public WorldMapRouteLayer(Transform parent, CampaignWorldMapConfig config, WorldMapCoord coord, Shader shader)
        {
            _config = config;
            _coord = coord;
            CollectChapters();

            _root = new GameObject("WorldMapRoute", typeof(MeshFilter), typeof(MeshRenderer));
            _root.layer = parent.gameObject.layer;
            _root.transform.SetParent(parent, false);
            _root.transform.localPosition = new Vector3(0f, 0f, -0.28f);
            _mesh = new Mesh { name = "WorldMapRouteMesh" };
            _mesh.MarkDynamic();
            _root.GetComponent<MeshFilter>().sharedMesh = _mesh;

            _material = new Material(shader) { name = "WorldMapRouteMaterial" };
            _renderer = _root.GetComponent<MeshRenderer>();
            _renderer.sharedMaterial = _material;
            _renderer.sortingOrder = 5;
            _renderer.shadowCastingMode = ShadowCastingMode.Off;
            _renderer.receiveShadows = false;
            _renderer.lightProbeUsage = LightProbeUsage.Off;
            _renderer.reflectionProbeUsage = ReflectionProbeUsage.Off;
            _renderer.enabled = false;
        }

        private void CollectChapters()
        {
            var byId = new SortedDictionary<int, ChapterRoute>();
            foreach (var stage in _config.OrderedStages)
            {
                if (!byId.TryGetValue(stage.ChapterId, out var chapter))
                {
                    chapter = new ChapterRoute { Id = stage.ChapterId };
                    byId.Add(stage.ChapterId, chapter);
                }
                chapter.Stages.Add(stage);
            }

            foreach (var chapter in byId.Values)
            {
                chapter.Stages.Sort((left, right) =>
                {
                    int order = left.Ordinal.CompareTo(right.Ordinal);
                    return order != 0 ? order : left.StageId.CompareTo(right.StageId);
                });
                chapter.MainCity = chapter.Stages[chapter.Stages.Count - 1];
                if (_config.Chapters.TryGetValue(chapter.Id, out var definition))
                {
                    var boss = chapter.Stages.Find(stage => stage.StageId == definition.BossStageId);
                    if (boss != null) chapter.MainCity = boss;
                }
                _chapters.Add(chapter);
            }
        }

        public void Update(int clearedMaxStage, bool overview)
        {
            if (_lastProgress == clearedMaxStage && _lastOverview == overview) return;
            _lastProgress = clearedMaxStage;
            _lastOverview = overview;

            _vertices.Clear();
            _uvs.Clear();
            _colors.Clear();
            _triangles.Clear();

            ChapterRoute previous = null;
            ChapterRoute firstVisible = null;
            int visibleCount = 0;
            foreach (var chapter in _chapters)
            {
                if (!_config.IsChapterFogUnlocked(chapter.Id, clearedMaxStage))
                {
                    previous = null;
                    continue;
                }

                if (firstVisible == null) firstVisible = chapter;
                visibleCount++;
                if (!overview) AddChapterPath(chapter, false);
                if (previous != null && previous.Id + 1 == chapter.Id)
                {
                    // 近景接实际末关与首关。远景的虚线直接标明主城的先后顺序。
                    var start = overview ? previous.MainCity : previous.Stages[previous.Stages.Count - 1];
                    var end = overview ? chapter.MainCity : chapter.Stages[0];
                    AddSegment(start, end, true, overview);
                }
                previous = chapter;
            }

            // 新玩家只有一座可见主城。用首章的实际路径把这一小片地图串起来。
            if (overview && visibleCount == 1) AddChapterPath(firstVisible, true);

            _mesh.Clear(keepVertexLayout: true);
            _mesh.SetVertices(_vertices);
            _mesh.SetUVs(0, _uvs);
            _mesh.SetColors(_colors);
            _mesh.SetTriangles(_triangles, 0);
            _renderer.enabled = _vertices.Count > 0;
        }

        private void AddChapterPath(ChapterRoute chapter, bool overview)
        {
            for (int i = 1; i < chapter.Stages.Count; i++)
                AddSegment(chapter.Stages[i - 1], chapter.Stages[i], false, overview);
        }

        private void AddSegment(WorldMapStageNode start, WorldMapStageNode end, bool dashed, bool overview)
        {
            var (fromX, fromY) = _coord.PixelToWorld(start.X, start.Y);
            var (toX, toY) = _coord.PixelToWorld(end.X, end.Y);
            var from = new Vector3(fromX, fromY, 0f);
            var to = new Vector3(toX, toY, 0f);
            var direction = to - from;
            float length = direction.magnitude;
            if (length < 0.0001f) return;

            float widthInMapPixels = overview ? 27f : 12f;
            float halfWidth = widthInMapPixels / (2f * _coord.PixelsPerUnit);
            var normal = new Vector3(-direction.y, direction.x, 0f) * (halfWidth / length);
            float dashSpacing = (overview ? 92f : 48f) / _coord.PixelsPerUnit;
            float periods = dashed ? Mathf.Max(1f, Mathf.Round(length / dashSpacing)) : 0f;
            int vertex = _vertices.Count;
            _vertices.Add(from + normal);
            _vertices.Add(from - normal);
            _vertices.Add(to + normal);
            _vertices.Add(to - normal);

            float style = dashed ? 1f : 0f;
            _uvs.Add(new Vector3(0f, 1f, style));
            _uvs.Add(new Vector3(0f, -1f, style));
            _uvs.Add(new Vector3(periods, 1f, style));
            _uvs.Add(new Vector3(periods, -1f, style));
            var color = dashed ? ConnectionColor : ChapterColor;
            for (int i = 0; i < 4; i++) _colors.Add(color);

            _triangles.Add(vertex);
            _triangles.Add(vertex + 2);
            _triangles.Add(vertex + 1);
            _triangles.Add(vertex + 2);
            _triangles.Add(vertex + 3);
            _triangles.Add(vertex + 1);
        }

        public void Dispose()
        {
            if (_root != null)
            {
                _root.SetActive(false);
                WorldMapStreamRenderer.DestroyRuntimeAsset(_root);
            }
            WorldMapStreamRenderer.DestroyRuntimeAsset(_mesh);
            WorldMapStreamRenderer.DestroyRuntimeAsset(_material);
        }
    }
}
