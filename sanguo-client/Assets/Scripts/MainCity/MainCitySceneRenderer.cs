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
    /// - N 个独立建筑节点（SpriteAtlas 单图集合批，共享 BuildingHighlight 材质 + MaterialPropertyBlock 零 GC 驱动暖金外发光与微上浮）；
    /// - 支持 PC 鼠标悬停、手机按住/点击脉冲、外部引导常亮；未高亮建筑在 Shader 内走单次采样快速路径零额外开销；
    /// - 渐隐金线暗木牌匾底条 + 单 DrawCall 厚重鎏金文字网格 + 脏标记事件驱动红点。
    /// </summary>
    public sealed class MainCitySceneRenderer : MonoBehaviour
    {
        private const string BuildingHighlightShaderPath = "MainCity/MainCityBuildingHighlight";
        private const float PlaqueBgWorldHeight = 0.54f;
        private const float RedDotWorldSize = 0.28f;
        private const float ClickBounceDuration = 0.24f;
        private const float PopInDuration = 0.18f;
        private const float TapGlowHoldSeconds = 0.36f;
        private const float HoverFloatOffsetY = 0.11f;
        private const float HoverScaleBoost = 0.055f;
        private const float PopOvershootScale = 0.018f;
        private const float ClickBounceScale = 0.045f;
        private const float HighlightFadeSpeed = 14f;

        private static readonly int HighlightPropId = Shader.PropertyToID("_Highlight");
        private static readonly int SpriteUvRectPropId = Shader.PropertyToID("_SpriteUvRect");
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
        private Material _sharedBuildingMaterial;
        private MaterialPropertyBlock _mpb;
        private Texture2D _baseTexture;
        private GameObject _baseObject;
        private GameObject _topExtendObject;
        private Mesh _topExtendQuad;

        private readonly List<BuildingSlot> _slots = new List<BuildingSlot>(12);
        private readonly Dictionary<string, BuildingSlot> _slotsById = new Dictionary<string, BuildingSlot>(12, StringComparer.OrdinalIgnoreCase);

        private string _hoveredBuildingId;
        private string _pressedBuildingId;

        public event Action<MainCityBuildingNode> BuildingClicked;

        public MainCityMapConfig Config => _config;
        public MainCityCoord Coord => _coord;
        public MainCityCameraController CameraController => _cameraController;
        public int ActiveBuildingCount => _slots.Count;
        public string HoveredBuildingId => _hoveredBuildingId;
        public string PressedBuildingId => _pressedBuildingId;

        private sealed class BuildingSlot
        {
            public MainCityBuildingNode Config;
            public GameObject Root;
            public SpriteRenderer BuildingRenderer;
            public SpriteRenderer PlaqueBgRenderer;
            public SpriteRenderer RedDotRenderer;
            public Vector3 BaseLocalPosition;
            public Vector3 BaseLocalScale;
            public Vector4 SpriteUvRect;
            public Vector2 HitCenterWorld;
            public Vector2 HitHalfExtentsWorld;
            public Vector2 PlaqueCenterWorld;
            public Vector2 PlaqueHalfExtentsWorld;
            public bool Unlocked = true;
            public bool RedDotVisible;
            public bool PinnedHighlight;
            public bool WasHighlighted;
            public float HighlightAmount;
            public float LastSentHighlight = -1f;
            public float PopElapsed = -1f;
            public float TapGlowTimer;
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
            _mpb = new MaterialPropertyBlock();

            Shader highlightShader = Resources.Load<Shader>(BuildingHighlightShaderPath)
                                     ?? Shader.Find("Sanguo/MainCity/BuildingHighlight")
                                     ?? Shader.Find("Sprites/Default");
            if (highlightShader != null)
            {
                _sharedBuildingMaterial = new Material(highlightShader)
                {
                    name = "MainCity_BuildingHighlight_SharedMat"
                };
            }

            BuildBaseMapLayer();

            _plaqueLabels = new MainCityPlaqueLabels(transform, _config, _coord);
            BuildBuildingsLayer();

            if (mapCamera != null)
            {
                _cameraController = GetComponent<MainCityCameraController>();
                if (_cameraController == null) _cameraController = gameObject.AddComponent<MainCityCameraController>();
                _cameraController.Initialize(mapCamera, _coord, _config.CameraZoomRatio, _config.MinZoomRatio, _config.MaxZoomRatio);
                BindCameraEvents(_cameraController);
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

        /// <summary>外部代码固定高亮/取消高亮指定建筑（适用于新手引导或弹窗选中态）。</summary>
        public void SetBuildingHighlighted(string buildingId, bool highlighted)
        {
            if (string.IsNullOrEmpty(buildingId) || !_slotsById.TryGetValue(buildingId, out var slot)) return;
            slot.PinnedHighlight = highlighted;
        }

        public void ClearAllPinnedHighlights()
        {
            for (int i = 0; i < _slots.Count; i++)
            {
                _slots[i].PinnedHighlight = false;
            }
        }

        public float GetBuildingHighlightAmount(string buildingId)
        {
            return _slotsById.TryGetValue(buildingId, out var slot) ? slot.HighlightAmount : 0f;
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

        /// <summary>运行时替换任意单栋建筑贴图，自动保持占位尺寸并刷新外发光 UV 边界。</summary>
        public bool ReplaceBuildingSprite(string buildingId, Sprite newSprite)
        {
            if (newSprite == null || !_slotsById.TryGetValue(buildingId, out var slot) || slot.BuildingRenderer == null)
            {
                return false;
            }

            slot.BuildingRenderer.sprite = newSprite;
            ApplySpriteScale(slot, newSprite);
            slot.SpriteUvRect = ComputeSpriteUvRect(newSprite);
            slot.LastSentHighlight = -1f;
            PushHighlightPropertyBlock(slot, slot.HighlightAmount);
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

                int score = slot.Config.SortingOrder + (hitPlaque ? 1000 : 0);
                if (score > bestOrder)
                {
                    bestOrder = score;
                    best = slot.Config;
                }
            }

            return best;
        }

        /// <summary>步进建筑外发光与微微上浮动画（支持测试直接步进验证）。</summary>
        public void StepVisualEffects(float dt)
        {
            _plaqueLabels?.RebuildIfDirty();
            if (dt < 0f) return;

            float pulseWave = 0.90f + 0.10f * Mathf.Sin(Time.unscaledTime * 4.6f);

            for (int i = 0; i < _slots.Count; i++)
            {
                var slot = _slots[i];

                if (slot.TapGlowTimer > 0f)
                {
                    slot.TapGlowTimer = Mathf.Max(0f, slot.TapGlowTimer - dt);
                }

                bool wantsHighlight = slot.PinnedHighlight
                                      || slot.TapGlowTimer > 0f
                                      || string.Equals(slot.Config.Id, _hoveredBuildingId, StringComparison.OrdinalIgnoreCase)
                                      || string.Equals(slot.Config.Id, _pressedBuildingId, StringComparison.OrdinalIgnoreCase);

                // 刚进入高亮态时触发一次轻盈弹性弹出微过冲（1.00 -> 1.073 -> 1.055）
                if (wantsHighlight && !slot.WasHighlighted)
                {
                    slot.PopElapsed = 0f;
                }
                slot.WasHighlighted = wantsHighlight;

                float target = wantsHighlight ? 1f : 0f;
                bool animatingBounce = slot.BounceElapsed >= 0f;
                bool animatingPop = slot.PopElapsed >= 0f;
                if (!wantsHighlight && slot.HighlightAmount <= 0.0005f && !animatingBounce && !animatingPop)
                {
                    continue;
                }

                // 1. 平滑插值方案 D 暖阳聚光与亮金内边强度
                float lerpFactor = dt > 0f ? 1f - Mathf.Exp(-HighlightFadeSpeed * dt) : 1f;
                slot.HighlightAmount = Mathf.Lerp(slot.HighlightAmount, target, lerpFactor);
                if (!wantsHighlight && slot.HighlightAmount < 0.004f)
                {
                    slot.HighlightAmount = 0f;
                }

                float shaderGlow = slot.HighlightAmount > 0f ? slot.HighlightAmount * pulseWave : 0f;
                if (Mathf.Abs(shaderGlow - slot.LastSentHighlight) > 0.002f)
                {
                    PushHighlightPropertyBlock(slot, shaderGlow);
                }

                // 2. 悬停/按住弹性弹出微过冲 + 点击弹跳放大 + 上浮立体位移动画
                float popExtra = 0f;
                if (animatingPop)
                {
                    slot.PopElapsed += dt;
                    if (slot.PopElapsed >= PopInDuration)
                    {
                        slot.PopElapsed = -1f;
                    }
                    else
                    {
                        float pt = slot.PopElapsed / PopInDuration;
                        popExtra = PopOvershootScale * Mathf.Sin(pt * Mathf.PI);
                    }
                }

                float bounceExtra = 0f;
                if (animatingBounce)
                {
                    slot.BounceElapsed += dt;
                    if (slot.BounceElapsed >= ClickBounceDuration)
                    {
                        slot.BounceElapsed = -1f;
                    }
                    else
                    {
                        float t = slot.BounceElapsed / ClickBounceDuration;
                        bounceExtra = ClickBounceScale * Mathf.Sin(t * Mathf.PI);
                    }
                }

                float floatOffset = HoverFloatOffsetY * slot.HighlightAmount;
                slot.Root.transform.localPosition = new Vector3(
                    slot.BaseLocalPosition.x,
                    slot.BaseLocalPosition.y + floatOffset,
                    slot.BaseLocalPosition.z);

                float scaleFactor = 1f + HoverScaleBoost * slot.HighlightAmount + popExtra + bounceExtra;
                slot.Root.transform.localScale = slot.BaseLocalScale * scaleFactor;
            }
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

            // 顶边无缝延伸带：当镜头向上滚动以完整展示太学院/军团殿/观星沙盘台屋顶时，防止顶部通栏下方出现黑边
            float extendH = _coord.WorldHeight * 0.28f;
            _topExtendQuad = CreateTopExtendQuad();
            _topExtendObject = new GameObject("MainCityBaseMapTopExtend");
            _topExtendObject.transform.SetParent(transform, false);
            _topExtendObject.transform.localPosition = new Vector3(_coord.WorldWidth * 0.5f, _coord.WorldHeight + extendH * 0.5f - 0.02f, 0.01f);
            _topExtendObject.transform.localScale = new Vector3(_coord.WorldWidth, extendH, 1f);
            _topExtendObject.AddComponent<MeshFilter>().sharedMesh = _topExtendQuad;
            var extMr = _topExtendObject.AddComponent<MeshRenderer>();
            extMr.sharedMaterial = _baseMaterial;
            extMr.shadowCastingMode = ShadowCastingMode.Off;
            extMr.receiveShadows = false;
            extMr.sortingOrder = -1;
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
                Vector3 basePos = new Vector3(bx, by, -0.1f);
                root.transform.localPosition = basePos;

                var sprite = _provider.LoadSprite(node.SpritePath);
                var bldgRenderer = root.AddComponent<SpriteRenderer>();
                bldgRenderer.sprite = sprite;
                if (_sharedBuildingMaterial != null)
                {
                    bldgRenderer.sharedMaterial = _sharedBuildingMaterial;
                }
                bldgRenderer.sortingOrder = node.SortingOrder;
                bldgRenderer.shadowCastingMode = ShadowCastingMode.Off;
                bldgRenderer.receiveShadows = false;

                var slot = new BuildingSlot
                {
                    Config = node,
                    Root = root,
                    BuildingRenderer = bldgRenderer,
                    BaseLocalPosition = basePos,
                    SpriteUvRect = ComputeSpriteUvRect(sprite),
                    HitCenterWorld = new Vector2(bx, by),
                    HitHalfExtentsWorld = new Vector2(
                        node.HitHalfWidth / _coord.PixelsPerUnit,
                        node.HitHalfHeight / _coord.PixelsPerUnit),
                    PlaqueCenterWorld = new Vector2(px, py)
                };
                ApplySpriteScale(slot, sprite);
                PushHighlightPropertyBlock(slot, 0f);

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

        private void PushHighlightPropertyBlock(BuildingSlot slot, float highlightValue)
        {
            if (slot.BuildingRenderer == null || _mpb == null) return;
            slot.BuildingRenderer.GetPropertyBlock(_mpb);
            _mpb.SetFloat(HighlightPropId, highlightValue);
            _mpb.SetVector(SpriteUvRectPropId, slot.SpriteUvRect);
            slot.BuildingRenderer.SetPropertyBlock(_mpb);
            slot.LastSentHighlight = highlightValue;
        }

        private static Vector4 ComputeSpriteUvRect(Sprite sprite)
        {
            if (sprite == null) return new Vector4(0f, 0f, 1f, 1f);
            Vector2[] uvs = sprite.uv;
            if (uvs == null || uvs.Length == 0) return new Vector4(0f, 0f, 1f, 1f);

            float minU = float.MaxValue, minV = float.MaxValue;
            float maxU = float.MinValue, maxV = float.MinValue;
            for (int i = 0; i < uvs.Length; i++)
            {
                Vector2 uv = uvs[i];
                if (uv.x < minU) minU = uv.x;
                if (uv.y < minV) minV = uv.y;
                if (uv.x > maxU) maxU = uv.x;
                if (uv.y > maxV) maxV = uv.y;
            }
            return new Vector4(minU, minV, maxU, maxV);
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

        private void BindCameraEvents(MainCityCameraController controller)
        {
            UnbindCameraEvents(controller);
            controller.MapTapped += HandleMapTapped;
            controller.PointerHoverMoved += HandlePointerHoverMoved;
            controller.PointerHoverCleared += HandlePointerHoverCleared;
            controller.PointerPressed += HandlePointerPressed;
            controller.PointerReleased += HandlePointerReleased;
        }

        private void UnbindCameraEvents(MainCityCameraController controller)
        {
            if (controller == null) return;
            controller.MapTapped -= HandleMapTapped;
            controller.PointerHoverMoved -= HandlePointerHoverMoved;
            controller.PointerHoverCleared -= HandlePointerHoverCleared;
            controller.PointerPressed -= HandlePointerPressed;
            controller.PointerReleased -= HandlePointerReleased;
        }

        private void HandlePointerHoverMoved(Vector2 screenPosition)
        {
            if (mapCamera == null) return;
            Vector3 world = mapCamera.ScreenToWorldPoint(screenPosition);
            var hit = HitTestWorldPoint(world.x, world.y);
            _hoveredBuildingId = hit?.Id;
        }

        private void HandlePointerHoverCleared()
        {
            _hoveredBuildingId = null;
        }

        private void HandlePointerPressed(Vector2 screenPosition)
        {
            if (mapCamera == null) return;
            Vector3 world = mapCamera.ScreenToWorldPoint(screenPosition);
            var hit = HitTestWorldPoint(world.x, world.y);
            _pressedBuildingId = hit?.Id;
        }

        private void HandlePointerReleased()
        {
            _pressedBuildingId = null;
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
                slot.TapGlowTimer = TapGlowHoldSeconds;
            }
            BuildingClicked?.Invoke(hit);
        }

        private void Update()
        {
            StepVisualEffects(Time.unscaledDeltaTime);
        }

        private void OnDestroy()
        {
            DisposeCity();
        }

        public void DisposeCity()
        {
            UnbindCameraEvents(_cameraController);
            _hoveredBuildingId = null;
            _pressedBuildingId = null;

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

            if (_topExtendObject != null) DestroyRuntime(_topExtendObject);
            _topExtendObject = null;

            if (_topExtendQuad != null) DestroyRuntime(_topExtendQuad);
            _topExtendQuad = null;

            if (_baseObject != null) DestroyRuntime(_baseObject);
            _baseObject = null;

            if (_baseMaterial != null) DestroyRuntime(_baseMaterial);
            _baseMaterial = null;

            if (_sharedBuildingMaterial != null) DestroyRuntime(_sharedBuildingMaterial);
            _sharedBuildingMaterial = null;

            if (_sharedQuad != null) DestroyRuntime(_sharedQuad);
            _sharedQuad = null;

            if (_baseTexture != null && _provider != null && _config != null)
            {
                _provider.ReleaseBaseTexture(_config.BaseMapAssetPath, _baseTexture);
            }
            _baseTexture = null;
            _config = null;
        }

        private static Mesh CreateTopExtendQuad()
        {
            var mesh = new Mesh
            {
                name = "MainCity_TopExtendQuad",
                vertices = new[]
                {
                    new Vector3(-0.5f, -0.5f, 0f),
                    new Vector3(0.5f, -0.5f, 0f),
                    new Vector3(-0.5f, 0.5f, 0f),
                    new Vector3(0.5f, 0.5f, 0f)
                },
                uv = new[]
                {
                    new Vector2(0f, 0.992f),
                    new Vector2(1f, 0.992f),
                    new Vector2(0f, 0.998f),
                    new Vector2(1f, 0.998f)
                },
                triangles = new[] { 0, 2, 1, 2, 3, 1 }
            };
            mesh.RecalculateBounds();
            return mesh;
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
