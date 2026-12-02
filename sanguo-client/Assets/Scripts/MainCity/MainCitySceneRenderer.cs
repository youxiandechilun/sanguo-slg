using System;
using System.Collections.Generic;
using Sanguo.Config;
using UnityEngine;
using UnityEngine.Rendering;

namespace Sanguo.MainCity
{
    /// <summary>
    /// 主城单图多建筑可替换渲染器：
    /// - 1 张纯净空地基主城底图（2048x1152 ETC2/ASTC，~1 MiB 显存）；
    /// - N 个独立建筑节点（SpriteAtlas 单图集合批，支持运行时或配置热替换单栋建筑外观）；
    /// - 渐隐金线暗木牌匾底条 + 单 DrawCall 厚重鎏金文字网格 + 脏标记事件驱动红点；
    /// - 零 Physics2D Collider、零 uGUI、平时静默每帧 0 GC / 近 0 CPU。
    /// </summary>
    public sealed class MainCitySceneRenderer : MonoBehaviour
    {
        private const float PlaqueBgWorldHeight = 0.54f;
        private const float RedDotWorldSize = 0.28f;
        private const float ClickBounceDuration = 0.18f;
        private static readonly Color UnlockedTint = Color.white;
        private static readonly Color LockedTint = new Color(0.62f, 0.62f, 0.65f, 1f);

        [SerializeField] private Camera mapCamera;
        [SerializeField] private float pixelsPerUnit;

        private MainCityMapConfig _config;
        private MainCityCoord _coord;
        private IMainCityAssetProvider _provider;
        private MainCityCameraController _cameraController;
        private MainCityPlaqueLabels _plaqueLabels;

        private Mesh _sharedQuad;
        private Material _baseMaterial;
        private Texture2D _baseTexture;
        private GameObject _baseObject;

        private readonly List<BuildingSlot> _slots = new List<BuildingSlot>(12);
        private readonly Dictionary<string, BuildingSlot> _slotsById = new Dictionary<string, BuildingSlot>(12, StringComparer.OrdinalIgnoreCase);

        public event Action<MainCityBuildingNode> BuildingClicked;

        public MainCityMapConfig Config => _config;
        public MainCityCoord Coord => _coord;
        public MainCityCameraController CameraController => _cameraController;
        public int ActiveBuildingCount => _slots.Count;

        private sealed class BuildingSlot
        {
            public MainCityBuildingNode Config;
            public GameObject Root;
            public SpriteRenderer BuildingRenderer;
            public SpriteRenderer PlaqueBgRenderer;
            public SpriteRenderer RedDotRenderer;
            public Vector3 BaseLocalScale;
            public Vector2 HitCenterWorld;
            public Vector2 HitHalfExtentsWorld;
            public Vector2 PlaqueCenterWorld;
            public Vector2 PlaqueHalfExtentsWorld;
            public bool Unlocked = true;
            public bool RedDotVisible;
            public float BounceElapsed = -1f;
        }

        public void Initialize(
            MainCityMapConfig config,
            IMainCityAssetProvider assetProvider = null,
            Camera targetCamera = null)
        {
            if (config == null) throw new ArgumentNullException(nameof(config));
            if (_config != null) DisposeCity();

            _config = config;
            _provider = assetProvider ?? new DefaultMainCityAssetProvider();
            if (targetCamera != null) mapCamera = targetCamera;
            if (mapCamera == null) mapCamera = Camera.main;

            _coord = MainCityCoord.FromConfig(_config, pixelsPerUnit);
            BuildBaseMapLayer();

            _plaqueLabels = new MainCityPlaqueLabels(transform, _config, _coord);
            BuildBuildingsLayer();

            if (mapCamera != null)
            {
                _cameraController = GetComponent<MainCityCameraController>();
                if (_cameraController == null) _cameraController = gameObject.AddComponent<MainCityCameraController>();
                _cameraController.Initialize(mapCamera, _coord, _config.CameraZoomRatio, _config.MinZoomRatio, _config.MaxZoomRatio);
                _cameraController.MapTapped -= HandleMapTapped;
                _cameraController.MapTapped += HandleMapTapped;
                var (fx, fy) = _coord.PixelToWorld(_config.DefaultFocusX, _config.DefaultFocusY);
                _cameraController.FocusWorldPoint(fx, fy, immediate: true);
            }
        }

        public void FocusBuilding(string buildingId, bool immediate = false)
        {
            if (_cameraController == null || !_slotsById.TryGetValue(buildingId, out var slot)) return;
            _cameraController.FocusWorldPoint(slot.HitCenterWorld.x, slot.HitCenterWorld.y, immediate);
        }

        /// <summary>事件驱动脏标记开关单个建筑红点（零每帧轮询）。</summary>
        public void SetBuildingRedDot(string buildingId, bool visible)
        {
            if (!_slotsById.TryGetValue(buildingId, out var slot) || slot.RedDotVisible == visible) return;
            slot.RedDotVisible = visible;
            if (slot.RedDotRenderer != null)
            {
                slot.RedDotRenderer.enabled = visible;
            }
        }

        public bool GetBuildingRedDot(string buildingId)
        {
            return _slotsById.TryGetValue(buildingId, out var slot) && slot.RedDotVisible;
        }

        public void SetBuildingUnlocked(string buildingId, bool unlocked)
        {
            if (!_slotsById.TryGetValue(buildingId, out var slot) || slot.Unlocked == unlocked) return;
            slot.Unlocked = unlocked;
            if (slot.BuildingRenderer != null)
            {
                slot.BuildingRenderer.color = unlocked ? UnlockedTint : LockedTint;
            }
            _plaqueLabels?.SetBuildingLocked(buildingId, !unlocked);
            _plaqueLabels?.RebuildIfDirty();
        }

        /// <summary>运行时替换任意单栋建筑贴图，自动保持在地图上的原始尺寸占位。</summary>
        public bool ReplaceBuildingSprite(string buildingId, Sprite newSprite)
        {
            if (newSprite == null || !_slotsById.TryGetValue(buildingId, out var slot) || slot.BuildingRenderer == null)
            {
                return false;
            }

            slot.BuildingRenderer.sprite = newSprite;
            ApplySpriteScale(slot, newSprite);
            return true;
        }

        public bool ReplaceBuildingSpriteByPath(string buildingId, string assetPath)
        {
            if (_provider == null || string.IsNullOrEmpty(assetPath)) return false;
            var sprite = _provider.LoadSprite(assetPath);
            return ReplaceBuildingSprite(buildingId, sprite);
        }

        public Sprite GetBuildingSprite(string buildingId)
        {
            return _slotsById.TryGetValue(buildingId, out var slot) && slot.BuildingRenderer != null
                ? slot.BuildingRenderer.sprite
                : null;
        }

        /// <summary>世界坐标命中测试（优先检测靠前 SortingOrder 的建筑及其牌匾，无 Physics2D 依赖）。</summary>
        public MainCityBuildingNode HitTestWorldPoint(float worldX, float worldY)
        {
            MainCityBuildingNode best = null;
            int bestOrder = int.MinValue;

            for (int i = 0; i < _slots.Count; i++)
            {
                var slot = _slots[i];
                bool hitPlaque = Mathf.Abs(worldX - slot.PlaqueCenterWorld.x) <= slot.PlaqueHalfExtentsWorld.x
                                 && Mathf.Abs(worldY - slot.PlaqueCenterWorld.y) <= slot.PlaqueHalfExtentsWorld.y;
                bool hitBody = Mathf.Abs(worldX - slot.HitCenterWorld.x) <= slot.HitHalfExtentsWorld.x
                               && Mathf.Abs(worldY - slot.HitCenterWorld.y) <= slot.HitHalfExtentsWorld.y;
                if (!hitPlaque && !hitBody) continue;

                // 牌匾拥有更高交互优先级，其次按前后遮挡顺序（SortingOrder 更大者优先）
                int score = slot.Config.SortingOrder + (hitPlaque ? 1000 : 0);
                if (score > bestOrder)
                {
                    bestOrder = score;
                    best = slot.Config;
                }
            }

            return best;
        }

        private void BuildBaseMapLayer()
        {
            _sharedQuad = CreateUnitQuad();
            _baseTexture = _provider.LoadBaseTexture(_config.BaseMapAssetPath);
            Shader unlit = Shader.Find("Unlit/Texture") ?? Shader.Find("Sprites/Default");
            _baseMaterial = new Material(unlit)
            {
                name = "MainCity_BaseMap_Mat",
                mainTexture = _baseTexture
            };

            _baseObject = new GameObject("MainCityBaseMap");
            _baseObject.transform.SetParent(transform, false);
            _baseObject.transform.localPosition = new Vector3(_coord.WorldWidth * 0.5f, _coord.WorldHeight * 0.5f, 0f);
            _baseObject.transform.localScale = new Vector3(_coord.WorldWidth, _coord.WorldHeight, 1f);

            _baseObject.AddComponent<MeshFilter>().sharedMesh = _sharedQuad;
            var mr = _baseObject.AddComponent<MeshRenderer>();
            mr.sharedMaterial = _baseMaterial;
            mr.shadowCastingMode = ShadowCastingMode.Off;
            mr.receiveShadows = false;
            mr.sortingOrder = 0;
        }

        private void BuildBuildingsLayer()
        {
            Sprite plaqueBgSprite = _provider.LoadSprite(_config.PlaqueBgAssetPath);
            Sprite redDotSprite = _provider.LoadSprite(_config.RedDotAssetPath);

            for (int i = 0; i < _config.Buildings.Count; i++)
            {
                var node = _config.Buildings[i];
                var (bx, by) = _coord.PixelToWorld(node.X, node.Y);
                var (px, py) = _coord.PixelToWorld(node.PlaqueX, node.PlaqueY);

                var root = new GameObject("Building_" + node.Id);
                root.transform.SetParent(transform, false);
                root.transform.localPosition = new Vector3(bx, by, -0.1f);

                // 1. 独立可替换建筑本体
                var sprite = _provider.LoadSprite(node.SpritePath);
                var bldgRenderer = root.AddComponent<SpriteRenderer>();
                bldgRenderer.sprite = sprite;
                bldgRenderer.sortingOrder = node.SortingOrder;
                bldgRenderer.shadowCastingMode = ShadowCastingMode.Off;
                bldgRenderer.receiveShadows = false;

                var slot = new BuildingSlot
                {
                    Config = node,
                    Root = root,
                    BuildingRenderer = bldgRenderer,
                    HitCenterWorld = new Vector2(bx, by),
                    HitHalfExtentsWorld = new Vector2(
                        node.HitHalfWidth / _coord.PixelsPerUnit,
                        node.HitHalfHeight / _coord.PixelsPerUnit),
                    PlaqueCenterWorld = new Vector2(px, py)
                };
                ApplySpriteScale(slot, sprite);

                // 2. 渐隐金线暗木牌匾底条（世界空间独立于建筑缩放，避免点击弹跳时文字错位）
                float plaqueWorldWidth = _plaqueLabels != null
                    ? _plaqueLabels.EstimatePlaqueWorldWidth(node)
                    : 2.3f;
                slot.PlaqueHalfExtentsWorld = new Vector2(plaqueWorldWidth * 0.45f, PlaqueBgWorldHeight * 0.55f);

                if (plaqueBgSprite != null)
                {
                    var plaqueGo = new GameObject("PlaqueBg_" + node.Id);
                    plaqueGo.transform.SetParent(transform, false);
                    plaqueGo.transform.localPosition = new Vector3(px, py, -0.25f);
                    var pRenderer = plaqueGo.AddComponent<SpriteRenderer>();
                    pRenderer.sprite = plaqueBgSprite;
                    pRenderer.sortingOrder = 110;
                    pRenderer.shadowCastingMode = ShadowCastingMode.Off;
                    pRenderer.receiveShadows = false;
                    Vector2 bgSize = plaqueBgSprite.bounds.size;
                    float sx = bgSize.x > 0.001f ? plaqueWorldWidth / bgSize.x : 1f;
                    float sy = bgSize.y > 0.001f ? PlaqueBgWorldHeight / bgSize.y : 1f;
                    plaqueGo.transform.localScale = new Vector3(sx, sy, 1f);
                    slot.PlaqueBgRenderer = pRenderer;
                }

                // 3. 立体高光红点（挂在牌匾右上，默认关闭，由事件脏标记按需开启）
                if (redDotSprite != null)
                {
                    var dotGo = new GameObject("RedDot_" + node.Id);
                    dotGo.transform.SetParent(transform, false);
                    float dotX = px + plaqueWorldWidth * 0.31f;
                    float dotY = py + PlaqueBgWorldHeight * 0.36f;
                    dotGo.transform.localPosition = new Vector3(dotX, dotY, -0.40f);
                    var dRenderer = dotGo.AddComponent<SpriteRenderer>();
                    dRenderer.sprite = redDotSprite;
                    dRenderer.sortingOrder = 130;
                    dRenderer.shadowCastingMode = ShadowCastingMode.Off;
                    dRenderer.receiveShadows = false;
                    dRenderer.enabled = false;
                    Vector2 dotSize = redDotSprite.bounds.size;
                    float ds = dotSize.x > 0.001f ? RedDotWorldSize / dotSize.x : 1f;
                    dotGo.transform.localScale = new Vector3(ds, ds, 1f);
                    slot.RedDotRenderer = dRenderer;
                }

                _slots.Add(slot);
                _slotsById[node.Id] = slot;
            }
        }

        private void ApplySpriteScale(BuildingSlot slot, Sprite sprite)
        {
            float targetW = (slot.Config.Width * slot.Config.Scale) / _coord.PixelsPerUnit;
            float targetH = (slot.Config.Height * slot.Config.Scale) / _coord.PixelsPerUnit;
            if (sprite != null && sprite.bounds.size.x > 0.001f && sprite.bounds.size.y > 0.001f)
            {
                slot.BaseLocalScale = new Vector3(
                    targetW / sprite.bounds.size.x,
                    targetH / sprite.bounds.size.y,
                    1f);
            }
            else
            {
                slot.BaseLocalScale = new Vector3(slot.Config.Scale, slot.Config.Scale, 1f);
            }
            slot.Root.transform.localScale = slot.BaseLocalScale;
        }

        private void HandleMapTapped(Vector2 screenPosition)
        {
            if (mapCamera == null) return;
            Vector3 world = mapCamera.ScreenToWorldPoint(screenPosition);
            var hit = HitTestWorldPoint(world.x, world.y);
            if (hit == null) return;

            if (_slotsById.TryGetValue(hit.Id, out var slot))
            {
                slot.BounceElapsed = 0f;
            }
            BuildingClicked?.Invoke(hit);
        }

        private void Update()
        {
            _plaqueLabels?.RebuildIfDirty();

            // 仅在有建筑点击反馈动画时更新缩放，平时零计算
            float dt = Time.unscaledDeltaTime;
            if (dt <= 0f) return;
            for (int i = 0; i < _slots.Count; i++)
            {
                var slot = _slots[i];
                if (slot.BounceElapsed < 0f) continue;

                slot.BounceElapsed += dt;
                if (slot.BounceElapsed >= ClickBounceDuration)
                {
                    slot.BounceElapsed = -1f;
                    slot.Root.transform.localScale = slot.BaseLocalScale;
                }
                else
                {
                    float t = slot.BounceElapsed / ClickBounceDuration;
                    float pulse = 1f + 0.045f * Mathf.Sin(t * Mathf.PI);
                    slot.Root.transform.localScale = slot.BaseLocalScale * pulse;
                }
            }
        }

        private void OnDestroy()
        {
            DisposeCity();
        }

        public void DisposeCity()
        {
            if (_cameraController != null)
            {
                _cameraController.MapTapped -= HandleMapTapped;
            }

            _plaqueLabels?.Dispose();
            _plaqueLabels = null;

            for (int i = 0; i < _slots.Count; i++)
            {
                var slot = _slots[i];
                if (slot.Root != null) DestroyRuntime(slot.Root);
                if (slot.PlaqueBgRenderer != null) DestroyRuntime(slot.PlaqueBgRenderer.gameObject);
                if (slot.RedDotRenderer != null) DestroyRuntime(slot.RedDotRenderer.gameObject);
            }
            _slots.Clear();
            _slotsById.Clear();

            if (_baseObject != null) DestroyRuntime(_baseObject);
            _baseObject = null;

            if (_baseMaterial != null) DestroyRuntime(_baseMaterial);
            _baseMaterial = null;

            if (_sharedQuad != null) DestroyRuntime(_sharedQuad);
            _sharedQuad = null;

            if (_baseTexture != null && _provider != null && _config != null)
            {
                _provider.ReleaseBaseTexture(_config.BaseMapAssetPath, _baseTexture);
            }
            _baseTexture = null;
            _config = null;
        }

        private static Mesh CreateUnitQuad()
        {
            var mesh = new Mesh
            {
                name = "MainCity_BaseUnitQuad",
                vertices = new[]
                {
                    new Vector3(-0.5f, -0.5f, 0f),
                    new Vector3(0.5f, -0.5f, 0f),
                    new Vector3(-0.5f, 0.5f, 0f),
                    new Vector3(0.5f, 0.5f, 0f)
                },
                uv = new[]
                {
                    new Vector2(0f, 0f),
                    new Vector2(1f, 0f),
                    new Vector2(0f, 1f),
                    new Vector2(1f, 1f)
                },
                triangles = new[] { 0, 2, 1, 2, 3, 1 }
            };
            mesh.RecalculateBounds();
            return mesh;
        }

        private static void DestroyRuntime(UnityEngine.Object asset)
        {
            if (asset == null) return;
            if (Application.isPlaying) Destroy(asset);
            else DestroyImmediate(asset);
        }
    }
}
