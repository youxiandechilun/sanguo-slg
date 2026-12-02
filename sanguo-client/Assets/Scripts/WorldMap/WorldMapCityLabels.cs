using System;
using System.Collections.Generic;
using System.Text;
using Sanguo.Config;
using UnityEngine;
using UnityEngine.Rendering;

namespace Sanguo.WorldMap
{
    internal sealed class WorldMapCityLabels : IDisposable
    {
        private const string ResourcePrefix = "CampaignMap/CityLabels";
        private const int FontRasterSize = 38;
        private const int MaxLabelLength = 22;
        private static readonly Color32 TextColor = new Color32(249, 240, 213, 255);
        private static readonly Color32 PanelColor = new Color32(34, 28, 24, 232);
        private static readonly Color32 PlainRim = new Color32(154, 126, 92, 225);
        private static readonly Color32 HighlightRim = new Color32(235, 187, 105, 255);

        private readonly CampaignWorldMapConfig _config;
        private readonly WorldMapCoord _coord;
        private readonly Dictionary<int, string> _texts = new Dictionary<int, string>();
        private readonly Dictionary<char, CharacterInfo> _glyphs = new Dictionary<char, CharacterInfo>();
        private readonly HashSet<char> _requestedText = new HashSet<char>();
        private readonly StringBuilder _textBuffer = new StringBuilder();
        private readonly List<Rect> _placed = new List<Rect>(48);
        private readonly List<Vector3> _vertices = new List<Vector3>(2048);
        private readonly List<Vector3> _uv = new List<Vector3>(2048);
        private readonly List<Color32> _colors = new List<Color32>(2048);
        private readonly List<int> _triangles = new List<int>(3072);
        private readonly GameObject _object;
        private readonly Transform _mapTransform;
        private readonly Font _font;
        private readonly Material _material;
        private readonly Mesh _mesh;
        private bool _fontDirty = true;
        private int _labelRevision = -1;
        private int _spaceAdvance;
        private Vector3 _screenOrigin;
        private Vector3 _screenStepX;
        private Vector3 _screenStepY;
        private Rect _viewport;

        public WorldMapCityLabels(Transform parent, CampaignWorldMapConfig config, WorldMapCoord coord)
        {
            _config = config;
            _coord = coord;
            _mapTransform = parent;
            _font = Resources.Load<Font>(ResourcePrefix + "Font");
            var shader = Resources.Load<Shader>(ResourcePrefix);
            if (_font == null || shader == null)
            {
                Debug.LogError("[WorldMap] 城池标注资源缺失。");
                return;
            }

            _object = new GameObject("WorldMapCityLabels");
            _object.transform.SetParent(parent, false);
            _mesh = new Mesh { name = "Campaign City Labels" };
            _mesh.MarkDynamic();
            _object.AddComponent<MeshFilter>().sharedMesh = _mesh;
            var renderer = _object.AddComponent<MeshRenderer>();
            renderer.shadowCastingMode = ShadowCastingMode.Off;
            renderer.receiveShadows = false;
            renderer.sortingOrder = 25;
            _material = new Material(shader);
            renderer.sharedMaterial = _material;
            Font.textureRebuilt += OnFontAtlasRebuilt;
        }

        public bool NeedsUpdate => _mesh != null && (_fontDirty || _labelRevision != _config.CityLabelRevision);

        public void Update(Camera camera, IReadOnlyList<WorldMapStageNode> stages, int clearedMaxStage, bool overview)
        {
            if (_mesh == null) return;
            if (_labelRevision != _config.CityLabelRevision) RebuildTexts();
            if (_fontDirty) ReadFontAtlas();

            _viewport = camera.pixelRect;
            _placed.Clear();
            _vertices.Clear();
            _uv.Clear();
            _colors.Clear();
            _triangles.Clear();
            _mesh.Clear();
            if (_viewport.height <= 6f || _viewport.width <= 6f) return;

            var anchor = _mapTransform.TransformPoint(new Vector3(0f, 0f, -1.8f));
            float depth = Vector3.Dot(anchor - camera.transform.position, camera.transform.forward);
            var lowerLeft = camera.ViewportToWorldPoint(new Vector3(0f, 0f, depth));
            var lowerRight = camera.ViewportToWorldPoint(new Vector3(1f, 0f, depth));
            var upperLeft = camera.ViewportToWorldPoint(new Vector3(0f, 1f, depth));
            _screenOrigin = _mapTransform.InverseTransformPoint(lowerLeft);
            _screenStepX = _mapTransform.InverseTransformVector(lowerRight - lowerLeft) / _viewport.width;
            _screenStepY = _mapTransform.InverseTransformVector(upperLeft - lowerLeft) / _viewport.height;

            // 下一关优先占位，其次章节主城。前两个层级在远景发生碰撞时可挪到城池另一侧。
            float uiScale = Mathf.Clamp(_viewport.height / 960f, 0.83f, 2.25f);
            for (int priority = 0; priority < 3; priority++)
            {
                for (int i = 0; i < stages.Count; i++)
                {
                    var stage = stages[i];
                    bool next = stage.StageId == clearedMaxStage + 1;
                    if ((next ? 0 : stage.IsChapterBoss ? 1 : 2) != priority) continue;
                    DrawLabel(camera, stage, uiScale, next, overview);
                }
            }

            _mesh.SetVertices(_vertices);
            _mesh.SetUVs(0, _uv);
            _mesh.SetColors(_colors);
            _mesh.SetTriangles(_triangles, 0);
        }

        private void DrawLabel(Camera camera, WorldMapStageNode stage, float uiScale, bool next, bool overview)
        {
            if (!_texts.TryGetValue(stage.StageId, out var text)) return;
            var (worldX, worldY) = _coord.PixelToWorld(stage.X, stage.Y);
            var center = camera.WorldToScreenPoint(_mapTransform.TransformPoint(new Vector3(worldX, worldY, -0.5f)));
            float radius = Mathf.Max(0.35f, stage.Scale) * (stage.IsChapterBoss ? 1.26f : 1.13f);
            float gap = Mathf.Max(4f * uiScale, radius * _viewport.height / (2f * camera.orthographicSize)) + 3f * uiScale;
            if (!_viewport.Overlaps(new Rect(center.x - gap, center.y - gap, gap * 2f, gap * 2f))) return;

            float fontScale = (stage.IsChapterBoss ? 20f : 18f) * uiScale / FontRasterSize;
            float advance = 0f;
            int minY = 0, maxY = 0;
            foreach (char character in text)
            {
                if (character == ' ')
                {
                    advance += _spaceAdvance;
                    continue;
                }
                if (!_glyphs.TryGetValue(character, out var glyph)) continue;
                advance += glyph.advance;
                minY = Math.Min(minY, glyph.minY);
                maxY = Math.Max(maxY, glyph.maxY);
            }
            if (advance <= 0f) return;
            float width = Mathf.Max(24f * uiScale, advance * fontScale + 10f * uiScale);
            if (width > _viewport.width - 6f)
            {
                fontScale *= (_viewport.width - 6f) / width;
                width = _viewport.width - 6f;
            }
            float height = Mathf.Max(24f * uiScale, (maxY - minY) * fontScale + 6f * uiScale);
            var box = FindLabelRect(center, gap, width, height, overview);
            if (box.width <= 0) return;
            _placed.Add(box);

            float border = Mathf.Max(1f, uiScale);
            AddPanel(box, 4f * uiScale, stage.IsChapterBoss || next ? HighlightRim : PlainRim);
            AddPanel(new Rect(box.x + border, box.y + border, box.width - 2f * border, box.height - 2f * border),
                3f * uiScale, PanelColor);

            float x = box.center.x - advance * fontScale * 0.5f;
            float baseline = box.center.y - (maxY + minY) * fontScale * 0.5f;
            foreach (char character in text)
            {
                if (character == ' ')
                {
                    x += _spaceAdvance * fontScale;
                    continue;
                }
                if (!_glyphs.TryGetValue(character, out var glyph)) continue;
                if (glyph.glyphWidth > 0 && glyph.glyphHeight > 0)
                    AddGlyph(x, baseline, fontScale, glyph);
                x += glyph.advance * fontScale;
            }
        }

        private Rect FindLabelRect(Vector2 anchor, float gap, float width, float height, bool overview)
        {
            var below = new Rect(anchor.x - width * 0.5f, anchor.y - gap - height, width, height);
            for (int side = 0; side < 4; side++)
            {
                Rect rect = below;
                if (side == 1) rect.y = anchor.y + gap;
                if (side == 2) rect.position = new Vector2(anchor.x + gap, anchor.y - height * 0.5f);
                if (side == 3) rect.position = new Vector2(anchor.x - gap - width, anchor.y - height * 0.5f);
                rect.x = Mathf.Clamp(rect.x, _viewport.xMin + 3f, _viewport.xMax - width - 3f);
                if (rect.yMin < _viewport.yMin + 3f || rect.yMax > _viewport.yMax - 3f) continue;
                bool overlaps = false;
                foreach (var placed in _placed)
                {
                    if (!rect.Overlaps(placed)) continue;
                    overlaps = true;
                    break;
                }
                if (!overlaps) return rect;
            }

            if (overview) return default;
            below.x = Mathf.Clamp(below.x, _viewport.xMin + 3f, _viewport.xMax - width - 3f);
            below.y = Mathf.Clamp(below.y, _viewport.yMin + 3f, _viewport.yMax - height - 3f);
            return below;
        }

        private void RebuildTexts()
        {
            _texts.Clear();
            _requestedText.Clear();
            _requestedText.Add('?');
            foreach (var stage in _config.OrderedStages)
            {
                string number = _config.GetDisplayNumber(stage.StageId);
                string label = stage.IsChapterBoss || _config.HasCustomDisplayName(stage.StageId)
                    ? number + "  " + _config.GetDisplayName(stage.StageId) : number;
                _textBuffer.Clear();
                for (int i = 0; i < label.Length && _textBuffer.Length < MaxLabelLength; i++)
                {
                    char character = label[i];
                    if (char.IsHighSurrogate(character) && i + 1 < label.Length && char.IsLowSurrogate(label[i + 1])) i++;
                    char supported = char.IsWhiteSpace(character) ? ' ' : _font.HasCharacter(character) ? character : '?';
                    _requestedText.Add(supported);
                    _textBuffer.Append(supported);
                }
                _texts.Add(stage.StageId, _textBuffer.ToString());
            }
            _labelRevision = _config.CityLabelRevision;
            _fontDirty = true;
        }

        private void ReadFontAtlas()
        {
            _textBuffer.Clear();
            foreach (char character in _requestedText) _textBuffer.Append(character);
            _font.RequestCharactersInTexture(_textBuffer.ToString(), FontRasterSize);
            _spaceAdvance = _font.GetCharacterInfo(' ', out var space, FontRasterSize) && space.advance > 0
                ? space.advance : FontRasterSize / 4;
            _glyphs.Clear();
            foreach (char character in _requestedText)
            {
                if (_font.GetCharacterInfo(character, out var glyph, FontRasterSize)) _glyphs.Add(character, glyph);
            }
            if (_glyphs.TryGetValue('?', out var fallback))
            {
                foreach (char character in _requestedText)
                    if (!_glyphs.ContainsKey(character)) _glyphs.Add(character, fallback);
            }
            _material.mainTexture = _font.material.mainTexture;
            _fontDirty = false;
        }

        private void OnFontAtlasRebuilt(Font updated)
        {
            if (updated == _font) _fontDirty = true;
        }

        private void AddPanel(Rect rect, float corner, Color32 color)
        {
            int first = _vertices.Count;
            AddVertex(rect.xMin + corner, rect.yMin, Vector2.zero, 0f, color);
            AddVertex(rect.xMax - corner, rect.yMin, Vector2.zero, 0f, color);
            AddVertex(rect.xMax, rect.yMin + corner, Vector2.zero, 0f, color);
            AddVertex(rect.xMax, rect.yMax - corner, Vector2.zero, 0f, color);
            AddVertex(rect.xMax - corner, rect.yMax, Vector2.zero, 0f, color);
            AddVertex(rect.xMin + corner, rect.yMax, Vector2.zero, 0f, color);
            AddVertex(rect.xMin, rect.yMax - corner, Vector2.zero, 0f, color);
            AddVertex(rect.xMin, rect.yMin + corner, Vector2.zero, 0f, color);
            AddFan(first, 8);
        }

        private void AddGlyph(float x, float baseline, float scale, CharacterInfo glyph)
        {
            int first = _vertices.Count;
            float left = x + glyph.minX * scale, right = x + glyph.maxX * scale;
            float bottom = baseline + glyph.minY * scale, top = baseline + glyph.maxY * scale;
            AddVertex(left, bottom, glyph.uvBottomLeft, 1f, TextColor);
            AddVertex(right, bottom, glyph.uvBottomRight, 1f, TextColor);
            AddVertex(right, top, glyph.uvTopRight, 1f, TextColor);
            AddVertex(left, top, glyph.uvTopLeft, 1f, TextColor);
            AddFan(first, 4);
        }

        private void AddVertex(float x, float y, Vector2 uv, float glyph, Color32 color)
        {
            _vertices.Add(_screenOrigin + _screenStepX * (x - _viewport.x) + _screenStepY * (y - _viewport.y));
            _uv.Add(new Vector3(uv.x, uv.y, glyph));
            _colors.Add(color);
        }

        private void AddFan(int first, int count)
        {
            for (int n = 2; n < count; n++)
            {
                _triangles.Add(first);
                _triangles.Add(first + n - 1);
                _triangles.Add(first + n);
            }
        }

        public void Dispose()
        {
            Font.textureRebuilt -= OnFontAtlasRebuilt;
            if (_object != null) _object.SetActive(false);
            WorldMapStreamRenderer.DestroyRuntimeAsset(_object);
            WorldMapStreamRenderer.DestroyRuntimeAsset(_mesh);
            WorldMapStreamRenderer.DestroyRuntimeAsset(_material);
        }
    }
}
