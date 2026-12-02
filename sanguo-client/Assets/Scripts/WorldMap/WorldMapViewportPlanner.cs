using System;
using System.Collections.Generic;
using Sanguo.Config;

namespace Sanguo.WorldMap
{
    public enum WorldMapLodMode
    {
        StreamedChunks = 0,
        OverviewOnly = 1
    }

    public sealed class WorldMapViewportPlan
    {
        public WorldMapLodMode LodMode { get; internal set; }
        public bool ViewChanged { get; internal set; }
        public bool StagesChanged { get; internal set; }
        public List<int> ChunksToLoad { get; } = new List<int>(16);
        public List<int> ChunksToUnload { get; } = new List<int>(16);
        public List<WorldMapStageNode> VisibleStages { get; } = new List<WorldMapStageNode>(48);
    }

    /// <summary>视口变动时裁剪关卡和排序地形。等待读盘时复用上次排序，优先覆盖屏内。</summary>
    public sealed class WorldMapViewportPlanner
    {
        private readonly CampaignWorldMapConfig _config;
        private readonly int _chunkPaddingPx;
        private readonly int _stagePaddingPx;
        private readonly int _maxResidentChunks;
        private readonly int _overviewSwitchChunkThreshold;
        private readonly int _maxLoadsPerFrame;

        private readonly Dictionary<int, long> _residentLastTouch = new Dictionary<int, long>(24);
        private readonly HashSet<int> _desired = new HashSet<int>();
        private readonly HashSet<int> _failedLoads = new HashSet<int>();
        private readonly List<(int index, bool visible, float distance)> _priority =
            new List<(int, bool, float)>(32);
        private readonly WorldMapViewportPlan _plan = new WorldMapViewportPlan();
        private MapPixelRect _lastView;
        private bool _hasView;
        private bool _lastNativeDetail;
        private int _lastProgress;
        private bool _lastIncludeFogged;
        private int _nextDesired;
        private long _tick;

        public WorldMapViewportPlanner(CampaignWorldMapConfig config, int chunkPaddingPx = 512,
            int stagePaddingPx = 320, int maxResidentChunks = 20, int overviewSwitchChunkThreshold = 20,
            int maxLoadsPerFrame = 2)
        {
            _config = config ?? throw new ArgumentNullException(nameof(config));
            _chunkPaddingPx = Math.Max(0, chunkPaddingPx);
            _stagePaddingPx = Math.Max(0, stagePaddingPx);
            _maxResidentChunks = Math.Max(1, maxResidentChunks);
            _overviewSwitchChunkThreshold = Math.Clamp(overviewSwitchChunkThreshold, 1, _maxResidentChunks);
            _maxLoadsPerFrame = Math.Max(1, maxLoadsPerFrame);
        }

        public int ResidentChunkCount => _residentLastTouch.Count;
        public int MaxResidentChunks => _maxResidentChunks;
        public bool HasFailedLoads => _failedLoads.Count > 0;
        public bool IsResident(int index) => _residentLastTouch.ContainsKey(index);

        public WorldMapViewportPlan UpdateViewport(MapPixelRect viewRect, int clearedMaxStage,
            bool includeFoggedStages = false, int availableLoads = int.MaxValue, bool atNativeDetail = false)
        {
            _plan.ChunksToLoad.Clear();
            _plan.ChunksToUnload.Clear();
            _plan.ViewChanged = !_hasView || viewRect.MinX != _lastView.MinX || viewRect.MinY != _lastView.MinY ||
                viewRect.MaxX != _lastView.MaxX || viewRect.MaxY != _lastView.MaxY ||
                _lastNativeDetail != atNativeDetail;
            _plan.StagesChanged = _plan.ViewChanged || _lastProgress != clearedMaxStage ||
                _lastIncludeFogged != includeFoggedStages;
            if (_plan.ViewChanged)
            {
                _lastView = viewRect;
                int threshold = _hasView && !atNativeDetail && _plan.LodMode == WorldMapLodMode.OverviewOnly
                    ? Math.Max(1, _overviewSwitchChunkThreshold - 2) : _overviewSwitchChunkThreshold;
                _hasView = true;
                _lastNativeDetail = atNativeDetail;
                BuildChunkPriorities(viewRect, threshold);
            }
            if (_plan.StagesChanged)
            {
                _lastProgress = clearedMaxStage;
                _lastIncludeFogged = includeFoggedStages;
                CollectStages(viewRect, clearedMaxStage, includeFoggedStages);
            }

            int loads = Math.Min(_maxLoadsPerFrame, availableLoads);
            while (_nextDesired < _desired.Count && _plan.ChunksToLoad.Count < loads)
            {
                int index = _priority[_nextDesired++].index;
                if (_residentLastTouch.ContainsKey(index) || _failedLoads.Contains(index)) continue;
                if (_residentLastTouch.Count == _maxResidentChunks) EvictOldestOutsideView();
                _residentLastTouch.Add(index, _tick);
                _plan.ChunksToLoad.Add(index);
            }
            return _plan;
        }

        private void BuildChunkPriorities(MapPixelRect view, int overviewThreshold)
        {
            _tick++;
            _nextDesired = 0;
            _priority.Clear();
            _desired.Clear();
            var padded = view.Expand(_chunkPaddingPx, _chunkPaddingPx);
            int visibleCount = 0;
            for (int i = 0; i < _config.Chunks.Count; i++)
            {
                var chunk = _config.Chunks[i];
                if (!padded.Intersects(chunk.X, chunk.Y, chunk.Width, chunk.Height)) continue;
                bool visible = view.Intersects(chunk.X, chunk.Y, chunk.Width, chunk.Height);
                if (visible) visibleCount++;
                float dx = chunk.X + chunk.Width * 0.5f - view.CenterX;
                float dy = chunk.Y + chunk.Height * 0.5f - view.CenterY;
                _priority.Add((i, visible, dx * dx + dy * dy));
            }
            if (visibleCount > overviewThreshold)
            {
                _plan.LodMode = WorldMapLodMode.OverviewOnly;
                foreach (int index in _residentLastTouch.Keys) _plan.ChunksToUnload.Add(index);
                _residentLastTouch.Clear();
                return;
            }
            _plan.LodMode = WorldMapLodMode.StreamedChunks;
            _priority.Sort((a, b) =>
            {
                int order = b.visible.CompareTo(a.visible);
                if (order != 0) return order;
                order = a.distance.CompareTo(b.distance);
                return order != 0 ? order : a.index.CompareTo(b.index);
            });
            int count = Math.Min(_priority.Count, _maxResidentChunks);
            for (int i = 0; i < count; i++)
            {
                int index = _priority[i].index;
                _desired.Add(index);
                if (_residentLastTouch.ContainsKey(index)) _residentLastTouch[index] = _tick;
            }
        }

        private void EvictOldestOutsideView()
        {
            int oldestIndex = -1;
            long oldestTouch = long.MaxValue;
            foreach (var entry in _residentLastTouch)
            {
                if (!_desired.Contains(entry.Key) && entry.Value < oldestTouch)
                {
                    oldestIndex = entry.Key;
                    oldestTouch = entry.Value;
                }
            }
            // 目标集合不超过预算，当前要加入的新块保证至少一个旧块在集合外。
            _residentLastTouch.Remove(oldestIndex);
            _plan.ChunksToUnload.Add(oldestIndex);
        }

        private void CollectStages(MapPixelRect viewRect, int clearedMaxStage, bool includeFoggedStages)
        {
            var stageRect = viewRect.Expand(_stagePaddingPx, _stagePaddingPx);
            _plan.VisibleStages.Clear();
            for (int i = 0; i < _config.OrderedStages.Count; i++)
            {
                var stage = _config.OrderedStages[i];
                if (!stageRect.Contains(stage.X, stage.Y)) continue;
                if (_plan.LodMode == WorldMapLodMode.OverviewOnly && !stage.IsChapterBoss &&
                    stage.StageId != clearedMaxStage + 1) continue;
                if (!includeFoggedStages && !_config.IsChapterFogUnlocked(stage.ChapterId, clearedMaxStage)) continue;
                _plan.VisibleStages.Add(stage);
            }
        }

        public void DeferChunk(int index)
        {
            _residentLastTouch.Remove(index);
            _nextDesired = 0;
        }

        public void MarkLoadFailed(int index)
        {
            _residentLastTouch.Remove(index);
            _failedLoads.Add(index);
        }

        public void RetryFailedLoads()
        {
            _failedLoads.Clear();
            _nextDesired = 0;
        }

        public void Reset()
        {
            _residentLastTouch.Clear();
            _failedLoads.Clear();
            _hasView = false;
            _tick = 0;
        }
    }
}
