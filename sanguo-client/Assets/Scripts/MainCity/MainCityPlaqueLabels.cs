using System;
using System.Collections.Generic;
using System.Text;
using Sanguo.Config;
using UnityEngine;
using UnityEngine.Rendering;

namespace Sanguo.MainCity
{
    /// <summary>
    /// 零 uGUI 依赖、单 DrawCall 合批渲染主城全部 8 栋建筑的厚重铸金渐变牌匾文字：
    /// - 牌匾文字直接锚定于世界空间建筑坐标，初始化或字体图集重建时仅构建一次静态 Mesh，平时每帧 0 CPU / 0 GC；
    /// - 顶点色实现上亮鎏金 (#FFEBBA) 到下古铜暖金 (#BE8232) 垂直金属渐变，搭配 MainCityPlaqueText Shader 的 8 方向深棕厚描边与投影。
    /// </summary>
    internal sealed class MainCityPlaqueLabels : IDisposable
    {
        private const string FontResourcePath = "CampaignMap/CityLabelsFont";
        private const string ShaderResourcePath = "MainCity/MainCityPlaqueText";
        private const int FontRasterSize = 46;
        private const float WorldTextHeight = 0.34f;
        private const float VerticalStretch = 1.16f;
        private const float ExtraCharSpacing = 0.03f;

        private static readonly Color32 TopGoldColor = new Color32(255, 236, 178, 255);
        private static readonly Color32 BottomGoldColor = new Color32(188, 126, 46, 255);
        private static readonly Color32 LockedTopColor = new Color32(182, 176, 165, 220);
        private static readonly Color32 LockedBottomColor = new Color32(126, 120, 110, 220);

        private readonly MainCityMapConfig _config;
        private readonly MainCityCoord _coord;
        private readonly Dictionary<char, CharacterInfo> _glyphs = new Dictionary<char, CharacterInfo>(64);
        private readonly HashSet<char> _chars = new HashSet<char>();
        private readonly HashSet<string> _lockedBuildings = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        private readonly StringBuilder _sb = new StringBuilder(64);

        private readonly List<Vector3> _vertices = new List<Vector3>(256);
        private readonly List<Vector2> _uvs = new List<Vector2>(256);
        private readonly List<Color32> _colors = new List<Color32>(256);
        private readonly List<int> _triangles = new List<int>(384);

        private readonly GameObject _go;
        private readonly Font _font;
        private readonly Material _material;
        private readonly Mesh _mesh;
        private bool _dirty = true;

        public MainCityPlaqueLabels(Transform parent, MainCityMapConfig config, MainCityCoord coord)
        {
            _config = config;
            _coord = coord;
            _font = Resources.Load<Font>(FontResourcePath);
            var shader = Resources.Load<Shader>(ShaderResourcePath);
            if (_font == null || shader == null)
            {
                Debug.LogWarning("[MainCity] 牌匾字体或 Shader 缺失，跳过文字网格构建。");
                return;
            }

            _go = new GameObject("MainCityPlaqueTexts");
            _go.transform.SetParent(parent, false);
            _mesh = new Mesh { name = "MainCity_PlaqueTexts_Batched" };
            _go.AddComponent<MeshFilter>().sharedMesh = _mesh;
            var mr = _go.AddComponent<MeshRenderer>();
            mr.shadowCastingMode = ShadowCastingMode.Off;
            mr.receiveShadows = false;
            mr.sortingOrder = 120;
            _material = new Material(shader) { name = "MainCity_PlaqueText_Mat" };
            mr.sharedMaterial = _material;

            Font.textureRebuilt += OnFontTextureRebuilt;
            RebuildIfDirty();
        }

        public void SetBuildingLocked(string buildingId, bool locked)
        {
            if (string.IsNullOrEmpty(buildingId)) return;
            bool changed = locked ? _lockedBuildings.Add(buildingId) : _lockedBuildings.Remove(buildingId);
            if (changed) _dirty = true;
        }

        public void RebuildIfDirty()
        {
            if (!_dirty || _mesh == null || _font == null) return;
            _dirty = false;

            _chars.Clear();
            _sb.Clear();
            for (int i = 0; i < _config.Buildings.Count; i++)
            {
                string name = _config.Buildings[i].Name;
                for (int c = 0; c < name.Length; c++)
                {
                    if (_chars.Add(name[c])) _sb.Append(name[c]);
                }
            }

            _font.RequestCharactersInTexture(_sb.ToString(), FontRasterSize, FontStyle.Bold);
            _glyphs.Clear();
            foreach (char ch in _chars)
            {
                if (_font.GetCharacterInfo(ch, out var info, FontRasterSize, FontStyle.Bold))
                {
                    _glyphs[ch] = info;
                }
            }

            if (_font.material != null)
            {
                _material.mainTexture = _font.material.mainTexture;
            }

            _vertices.Clear();
            _uvs.Clear();
            _colors.Clear();
            _triangles.Clear();
            _mesh.Clear();

            float scaleX = WorldTextHeight / FontRasterSize;
            float scaleY = scaleX * VerticalStretch;

            for (int i = 0; i < _config.Buildings.Count; i++)
            {
                var building = _config.Buildings[i];
                if (string.IsNullOrEmpty(building.Name)) continue;

                float totalAdvance = 0f;
                int minY = int.MaxValue;
                int maxY = int.MinValue;
                int validChars = 0;
                for (int c = 0; c < building.Name.Length; c++)
                {
                    if (!_glyphs.TryGetValue(building.Name[c], out var g)) continue;
                    totalAdvance += g.advance * scaleX;
                    if (g.minY < minY) minY = g.minY;
                    if (g.maxY > maxY) maxY = g.maxY;
                    validChars++;
                }
                if (validChars == 0) continue;
                totalAdvance += ExtraCharSpacing * (validChars - 1);

                var (wx, wy) = _coord.PixelToWorld(building.PlaqueX, building.PlaqueY);
                float cursorX = wx - totalAdvance * 0.5f;
                float baselineY = wy - (maxY + minY) * 0.5f * scaleY;
                bool locked = _lockedBuildings.Contains(building.Id);
                Color32 topCol = locked ? LockedTopColor : TopGoldColor;
                Color32 botCol = locked ? LockedBottomColor : BottomGoldColor;

                for (int c = 0; c < building.Name.Length; c++)
                {
                    if (!_glyphs.TryGetValue(building.Name[c], out var g)) continue;
                    if (g.glyphWidth > 0 && g.glyphHeight > 0)
                    {
                        float left = cursorX + g.minX * scaleX;
                        float right = cursorX + g.maxX * scaleX;
                        float bottom = baselineY + g.minY * scaleY;
                        float top = baselineY + g.maxY * scaleY;
                        int first = _vertices.Count;
                        const float z = -0.35f;

                        _vertices.Add(new Vector3(left, bottom, z));
                        _vertices.Add(new Vector3(right, bottom, z));
                        _vertices.Add(new Vector3(right, top, z));
                        _vertices.Add(new Vector3(left, top, z));

                        _uvs.Add(g.uvBottomLeft);
                        _uvs.Add(g.uvBottomRight);
                        _uvs.Add(g.uvTopRight);
                        _uvs.Add(g.uvTopLeft);

                        _colors.Add(botCol);
                        _colors.Add(botCol);
                        _colors.Add(topCol);
                        _colors.Add(topCol);

                        _triangles.Add(first);
                        _triangles.Add(first + 2);
                        _triangles.Add(first + 1);
                        _triangles.Add(first);
                        _triangles.Add(first + 3);
                        _triangles.Add(first + 2);
                    }
                    cursorX += g.advance * scaleX + ExtraCharSpacing;
                }
            }

            _mesh.SetVertices(_vertices);
            _mesh.SetUVs(0, _uvs);
            _mesh.SetColors(_colors);
            _mesh.SetTriangles(_triangles, 0);
            _mesh.RecalculateBounds();
        }

        public float EstimatePlaqueWorldWidth(MainCityBuildingNode building)
        {
            int len = string.IsNullOrEmpty(building?.Name) ? 3 : building.Name.Length;
            return Mathf.Clamp(len * 0.36f + 0.95f, 1.85f, 3.25f);
        }

        private void OnFontTextureRebuilt(Font rebuilt)
        {
            if (rebuilt == _font) _dirty = true;
        }

        public void Dispose()
        {
            Font.textureRebuilt -= OnFontTextureRebuilt;
            if (_go != null) DestroyRuntime(_go);
            if (_mesh != null) DestroyRuntime(_mesh);
            if (_material != null) DestroyRuntime(_material);
        }

        private static void DestroyRuntime(UnityEngine.Object asset)
        {
            if (asset == null) return;
            if (Application.isPlaying) UnityEngine.Object.Destroy(asset);
            else UnityEngine.Object.DestroyImmediate(asset);
        }
    }
}
