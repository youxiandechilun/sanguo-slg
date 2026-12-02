using System;
using System.Collections.Generic;
using Sanguo.Config;

namespace Sanguo.WorldMap
{
    /// <summary>
    /// Generates a tiny single-channel (R8, 256x128 = 32 KB) fog-of-war mask for all 40 chapters.
    /// Pixel value 255 = covered by wispy fog, 0 = fully cleared.
    /// Supports per-chapter smooth disperse animation when the player clears a chapter boss stage.
    /// </summary>
    public sealed class WorldMapFogMaskBuilder
    {
        private readonly CampaignWorldMapConfig _config;
        private readonly int _width;
        private readonly int _height;
        private readonly float _featherOuterScale;
        private readonly float _featherInnerScale;
        private readonly byte[] _maskBuffer;
        private readonly Dictionary<int, float> _currentFogWeights = new Dictionary<int, float>(48);
        private readonly Dictionary<int, float> _targetFogWeights = new Dictionary<int, float>(48);
        private readonly List<WorldMapChapterNode> _orderedChapters = new List<WorldMapChapterNode>(48);
        private readonly Dictionary<int, ChapterClearing> _clearings = new Dictionary<int, ChapterClearing>(48);
        private const float MaxEdgeScale = 1.05f;

        private sealed class ChapterClearing
        {
            public int Left, Bottom, Width, Height;
            public byte[] Openness;
        }

        public WorldMapFogMaskBuilder(
            CampaignWorldMapConfig config,
            int maskWidth = 256,
            int maskHeight = 128,
            float featherInnerScale = 0.68f,
            float featherOuterScale = 1.04f)
        {
            _config = config ?? throw new ArgumentNullException(nameof(config));
            if (maskWidth < 16 || maskHeight < 16) throw new ArgumentOutOfRangeException(nameof(maskWidth));
            _width = maskWidth;
            _height = maskHeight;
            _featherInnerScale = Math.Max(0.1f, featherInnerScale);
            _featherOuterScale = Math.Max(_featherInnerScale + 0.1f, featherOuterScale);
            _maskBuffer = new byte[_width * _height];

            foreach (var kv in _config.Chapters)
            {
                _orderedChapters.Add(kv.Value);
                _currentFogWeights[kv.Key] = 1f;
                _targetFogWeights[kv.Key] = 1f;
            }
            _orderedChapters.Sort((a, b) => a.ChapterId.CompareTo(b.ChapterId));
            IsDirty = true;
        }

        public int Width => _width;
        public int Height => _height;
        public bool IsDirty { get; private set; }
        public bool IsAnimating { get; private set; }
        public byte[] RawBytes => _maskBuffer;

        public void SetClearedMaxStage(int clearedMaxStage, bool immediate = false)
        {
            bool changed = false;
            for (int i = 0; i < _orderedChapters.Count; i++)
            {
                var ch = _orderedChapters[i];
                bool unlocked = _config.IsChapterFogUnlocked(ch.ChapterId, clearedMaxStage);
                float target = unlocked ? 0f : 1f;

                if (Math.Abs(_targetFogWeights[ch.ChapterId] - target) > 0.0001f)
                {
                    _targetFogWeights[ch.ChapterId] = target;
                    changed = true;
                }

                if (immediate && Math.Abs(_currentFogWeights[ch.ChapterId] - target) > 0.0001f)
                {
                    _currentFogWeights[ch.ChapterId] = target;
                    changed = true;
                }
            }

            if (changed)
            {
                IsDirty = true;
                IsAnimating = !immediate && HasPendingTransitions();
            }
        }

        public float GetChapterFogWeight(int chapterId)
        {
            return _currentFogWeights.TryGetValue(chapterId, out float w) ? w : 1f;
        }

        /// <summary>
        /// Advances fog dispersal animation. Returns true when the mask buffer was updated and should be uploaded.
        /// Zero CPU cost when idle.
        /// </summary>
        public bool Tick(float deltaTime, float disperseDurationSeconds = 1.6f)
        {
            if (IsAnimating && deltaTime > 0f)
            {
                float step = deltaTime / Math.Max(0.05f, disperseDurationSeconds);
                bool anyRemaining = false;
                for (int i = 0; i < _orderedChapters.Count; i++)
                {
                    int id = _orderedChapters[i].ChapterId;
                    float cur = _currentFogWeights[id];
                    float dst = _targetFogWeights[id];
                    if (Math.Abs(cur - dst) <= 0.0005f) continue;

                    if (cur > dst)
                    {
                        cur = Math.Max(dst, cur - step);
                    }
                    else
                    {
                        cur = Math.Min(dst, cur + step);
                    }

                    _currentFogWeights[id] = cur;
                    IsDirty = true;
                    if (Math.Abs(cur - dst) > 0.0005f) anyRemaining = true;
                }

                IsAnimating = anyRemaining;
            }

            if (!IsDirty) return false;

            RebuildMaskBytes();
            IsDirty = false;
            return true;
        }

        public byte SampleAtMapPixel(float mapX, float mapY)
        {
            float u = Math.Clamp(mapX / _config.MapWidth, 0f, 0.9999f);
            // Texture UV v=0 is bottom (mapY = MapHeight), v=1 is top (mapY = 0)
            float v = Math.Clamp(1f - (mapY / _config.MapHeight), 0f, 0.9999f);
            int px = (int)(u * _width);
            int py = (int)(v * _height);
            return _maskBuffer[py * _width + px];
        }

        private bool HasPendingTransitions()
        {
            for (int i = 0; i < _orderedChapters.Count; i++)
            {
                int id = _orderedChapters[i].ChapterId;
                if (Math.Abs(_currentFogWeights[id] - _targetFogWeights[id]) > 0.0005f) return true;
            }
            return false;
        }

        private void RebuildMaskBytes()
        {
            Array.Fill(_maskBuffer, (byte)255);
            for (int c = 0; c < _orderedChapters.Count; c++)
            {
                var ch = _orderedChapters[c];
                float fogWeight = _currentFogWeights[ch.ChapterId];
                if (ch.FogZone == null || fogWeight >= 0.999f) continue;
                if (!_clearings.TryGetValue(ch.ChapterId, out var clearing))
                {
                    clearing = CreateClearing(ch);
                    _clearings.Add(ch.ChapterId, clearing);
                }

                float clearStrength = 1f - fogWeight;
                for (int y = 0; y < clearing.Height; y++)
                {
                    int dest = (clearing.Bottom + y) * _width + clearing.Left;
                    int src = y * clearing.Width;
                    for (int x = 0; x < clearing.Width; x++)
                    {
                        byte fog = (byte)(255 - (int)(clearing.Openness[src + x] * clearStrength + 0.5f));
                        if (fog < _maskBuffer[dest + x]) _maskBuffer[dest + x] = fog;
                    }
                }
            }
        }

        // 每章首次显露时烘出局部轮廓。消散动画只混合已缓存的字节，拖动镜头不会改变轮廓。
        private ChapterClearing CreateClearing(WorldMapChapterNode chapter)
        {
            var zone = chapter.FogZone;
            float rx = Math.Max(64f, zone.RadiusX);
            float ry = Math.Max(64f, zone.RadiusY);
            float outer = _featherOuterScale * MaxEdgeScale;
            float left = zone.CenterX - rx * outer, right = zone.CenterX + rx * outer;
            float top = zone.CenterY - ry * outer, bottom = zone.CenterY + ry * outer;
            float townRadius = Math.Max(80f, Math.Min(rx, ry) * 0.17f);
            float townFeather = townRadius * 2f;
            var stages = new List<WorldMapStageNode>();
            foreach (var stage in _config.OrderedStages)
            {
                if (stage.ChapterId != chapter.ChapterId) continue;
                stages.Add(stage);
                left = Math.Min(left, stage.X - townFeather);
                right = Math.Max(right, stage.X + townFeather);
                top = Math.Min(top, stage.Y - townFeather);
                bottom = Math.Max(bottom, stage.Y + townFeather);
            }

            float cellW = (float)_config.MapWidth / _width, cellH = (float)_config.MapHeight / _height;
            int minCol = Math.Clamp((int)Math.Floor(left / cellW), 0, _width);
            int maxCol = Math.Clamp((int)Math.Ceiling(right / cellW), minCol, _width);
            int minRow = Math.Clamp((int)Math.Floor((_config.MapHeight - bottom) / cellH), 0, _height);
            int maxRow = Math.Clamp((int)Math.Ceiling((_config.MapHeight - top) / cellH), minRow, _height);
            var clearing = new ChapterClearing
            {
                Left = minCol, Bottom = minRow, Width = maxCol - minCol, Height = maxRow - minRow,
                Openness = new byte[(maxCol - minCol) * (maxRow - minRow)]
            };

            for (int row = minRow; row < maxRow; row++)
            {
                float mapY = _config.MapHeight - (row + 0.5f) * cellH;
                for (int col = minCol; col < maxCol; col++)
                {
                    float mapX = (col + 0.5f) * cellW;
                    float dx = (mapX - zone.CenterX) / rx, dy = (mapY - zone.CenterY) / ry;
                    // 以地图坐标采样两种尺度的连续噪声，使相邻方向的雾缘有宽浅的缺口和细小凸起。
                    float broad = UnityEngine.Mathf.PerlinNoise(4.73f + mapX / 557f, 9.26f + mapY / 493f);
                    float fine = UnityEngine.Mathf.PerlinNoise(12.8f + mapY / 197f, 6.1f + mapX / 233f);
                    float edge = Math.Clamp(0.91f + 0.68f * (broad - 0.5f) + 0.27f * (fine - 0.5f), 0.61f, MaxEdgeScale);
                    float distance = (float)Math.Sqrt(dx * dx + dy * dy) / edge;
                    float fog = SmoothStep(_featherInnerScale, _featherOuterScale, distance);
                    // 边缘可收缩到城池之间，已解锁的城池及其周边仍留出视野。
                    for (int i = 0; i < stages.Count && fog > 0f; i++)
                    {
                        float sx = mapX - stages[i].X, sy = mapY - stages[i].Y;
                        float square = sx * sx + sy * sy;
                        if (square < townFeather * townFeather)
                            fog = Math.Min(fog, SmoothStep(townRadius, townFeather, (float)Math.Sqrt(square)));
                    }
                    clearing.Openness[(row - minRow) * clearing.Width + col - minCol] = (byte)((1f - fog) * 255f + 0.5f);
                }
            }
            return clearing;
        }

        private static float SmoothStep(float edge0, float edge1, float x)
        {
            float t = Math.Clamp((x - edge0) / (edge1 - edge0), 0f, 1f);
            return t * t * (3f - 2f * t);
        }
    }
}
