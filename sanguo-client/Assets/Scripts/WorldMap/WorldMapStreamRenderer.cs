using System;
using System.Collections.Generic;
using Sanguo.Config;
using UnityEngine;

namespace Sanguo.WorldMap
{
    /// <summary>
    /// 主线地图使用一张随设备选择的概览作为底图，近景叠加按视口读取的高清块。
    /// 复用关卡节点、火焰与单层章节迷雾。默认最多容纳 20 块高清地形。
    /// </summary>
    public sealed partial class WorldMapStreamRenderer : MonoBehaviour
    {
        private static readonly int MainTexId = Shader.PropertyToID("_MainTex");

        [Header("Camera & Scale")]
        [SerializeField] private Camera mapCamera;
        [SerializeField] private float pixelsPerUnit = 100f;
        private WorldMapCameraController _cameraController;

        [Header("Mobile Streaming Budget")]
        [SerializeField] private int maxResidentChunks = 20;
        [SerializeField] private int overviewSwitchChunkThreshold = 20;
        [SerializeField] private int maxChunkLoadsPerFrame = 2;
        [SerializeField] private int chunkPaddingPx = 512;

        [Header("Materials")]
        [SerializeField] private Material terrainChunkMaterialTemplate;
        [SerializeField] private Material castleBurnMaterialTemplate;
        [SerializeField] private WorldMapFogController fogController;

        private CampaignWorldMapConfig _config;
        private WorldMapCoord _coord;
        private WorldMapViewportPlanner _planner;
        private IWorldMapAssetProvider _provider;
        private int _clearedMaxStage;
        private WorldMapCityLabels _cityLabels;
        private Rect _cityLabelPixelRect;

        private MeshRenderer _overviewRenderer;
        private Texture2D _overviewTexture;
        private string _overviewPath;
        private Texture2D _wispyTexture;
        private Material _sharedTerrainMaterial;
        private Material _sharedBurnMaterial;
        private MaterialPropertyBlock _mpb;

        private readonly Dictionary<int, ChunkSlot> _activeChunks = new Dictionary<int, ChunkSlot>(24);
        private readonly Stack<ChunkSlot> _chunkPool = new Stack<ChunkSlot>(24);

        private readonly Dictionary<string, Sprite> _castleSpriteCache = new Dictionary<string, Sprite>(20);
        private Sprite _burningVfxSprite;
        private readonly Dictionary<int, StageSlot> _activeStages = new Dictionary<int, StageSlot>(48);
        private readonly Stack<StageSlot> _stagePool = new Stack<StageSlot>(48);
        private readonly HashSet<int> _visibleStageIdsScratch = new HashSet<int>();
        private readonly List<int> _stagesToRecycleScratch = new List<int>(32);

        private sealed class ChunkSlot
        {
            public GameObject Root;
            public MeshRenderer Renderer;
            public Texture2D Texture;
            public string AssetPath;
        }

        private sealed class StageSlot
        {
            public GameObject Root;
            public SpriteRenderer CastleRenderer;
            public SpriteRenderer BurnRenderer;
        }

        public event Action<int> StageSelected;

        public void Initialize(
            CampaignWorldMapConfig config,
            int clearedMaxStage = 0,
            IWorldMapAssetProvider assetProvider = null,
            Camera targetCamera = null)
        {
            if (config == null) throw new ArgumentNullException(nameof(config));
            if (_config != null) DisposeMap(reinitializing: true);
            _config = config;
            _clearedMaxStage = Math.Max(0, clearedMaxStage);
            _provider = assetProvider ?? new DefaultWorldMapAssetProvider();
            if (targetCamera != null) mapCamera = targetCamera;
            if (mapCamera == null) mapCamera = Camera.main;

            _coord = WorldMapCoord.FromConfig(_config, pixelsPerUnit);
            if (mapCamera != null)
            {
                _cameraController = GetComponent<WorldMapCameraController>();
                if (_cameraController == null) _cameraController = gameObject.AddComponent<WorldMapCameraController>();
                _cameraController.MapTapped -= SelectStageAtScreenPoint;
                _cameraController.MapTapped += SelectStageAtScreenPoint;
                _cameraController.enabled = true;
                _cameraController.Initialize(mapCamera, _coord);
            }
            _planner = new WorldMapViewportPlanner(
                _config,
                chunkPaddingPx: chunkPaddingPx,
                stagePaddingPx: 320,
                maxResidentChunks: maxResidentChunks,
                overviewSwitchChunkThreshold: overviewSwitchChunkThreshold,
                maxLoadsPerFrame: maxChunkLoadsPerFrame);

            _mpb = new MaterialPropertyBlock();

            Shader unlitShader = terrainChunkMaterialTemplate != null
                ? terrainChunkMaterialTemplate.shader
                : Shader.Find("Unlit/Texture");
            _sharedTerrainMaterial = terrainChunkMaterialTemplate != null
                ? new Material(terrainChunkMaterialTemplate)
                : new Material(unlitShader);
            _sharedTerrainMaterial.name = "WorldMapChunk_SharedUnlit";

            Shader burnShader = castleBurnMaterialTemplate != null
                ? castleBurnMaterialTemplate.shader
                : Shader.Find("Sanguo/WorldMap/CastleBurn");
            if (burnShader != null)
            {
                _sharedBurnMaterial = castleBurnMaterialTemplate != null
                    ? new Material(castleBurnMaterialTemplate)
                    : new Material(burnShader);
                _sharedBurnMaterial.enableInstancing = true;
            }

            SetupOverviewLayer();
            PreloadSharedCastleAndVfxSprites();
            SetupFogLayer();
            SetupRouteLayer();
            _cityLabels = new WorldMapCityLabels(transform, _config, _coord);
            RefreshViewportImmediate();
        }

        public void SetClearedMaxStage(int clearedMaxStage, bool animateFog = true)
        {
            int next = Math.Max(0, clearedMaxStage);
            if (next == _clearedMaxStage) return;
            _clearedMaxStage = next;
            if (fogController != null)
            {
                fogController.SetClearedMaxStage(_clearedMaxStage, animateFog);
            }
            RefreshViewportImmediate();
        }

        private void SelectStageAtScreenPoint(Vector2 position)
        {
            if (mapCamera == null) return;

            int nearest = 0;
            float distance = float.PositiveInfinity;
            foreach (var entry in _activeStages)
            {
                var castle = entry.Value.CastleRenderer;
                if (castle == null || !castle.enabled || castle.sprite == null) continue;
                var center = (Vector2)mapCamera.WorldToScreenPoint(castle.bounds.center);
                var corner = (Vector2)mapCamera.WorldToScreenPoint(castle.bounds.max);
                float radius = Mathf.Max(24f, Mathf.Max(Mathf.Abs(corner.x - center.x), Mathf.Abs(corner.y - center.y)));
                float offset = (position - center).sqrMagnitude;
                if (offset > radius * radius || offset >= distance) continue;
                nearest = entry.Key;
                distance = offset;
            }
            if (nearest > 0) StageSelected?.Invoke(nearest);
        }

        public void FocusStage(int stageId, bool showDetail = false)
        {
            if (_config == null || mapCamera == null) return;
            if (!_config.StagesById.TryGetValue(stageId, out var stage)) return;
            if (showDetail) _cameraController?.ShowDetail();

            var (wx, wy) = _coord.PixelToWorld(stage.X, stage.Y);
            Vector3 pos = mapCamera.transform.position;
            mapCamera.transform.position = ClampCameraPosition(new Vector3(wx, wy, pos.z));
            RefreshViewportImmediate();
        }

        public Vector3 ClampCameraPosition(Vector3 targetPos)
        {
            return _cameraController == null ? targetPos : _cameraController.ClampPosition(targetPos);
        }

        public void ClampCameraZoom()
        {
            if (_cameraController != null) _cameraController.ClampView();
        }

        public void ShowFullMap()
        {
            if (_cameraController == null) return;
            _cameraController.ShowFullMap();
            RefreshViewportImmediate();
        }

        private void LateUpdate()
        {
            RefreshViewportImmediate();
        }

        public void RefreshViewportImmediate()
        {
            if (_config == null || _planner == null || mapCamera == null) return;

            float halfH = mapCamera.orthographicSize;
            float halfW = halfH * mapCamera.aspect;
            Vector3 camPos = mapCamera.transform.position;
            var viewRect = _coord.WorldViewToPixelRect(camPos.x, camPos.y, halfW, halfH);

            var plan = _planner.UpdateViewport(viewRect, _clearedMaxStage, availableLoads: GetLoadAllowance(),
                atNativeDetail: mapCamera.pixelHeight > 0 && viewRect.Height <= mapCamera.pixelHeight * 1.2f);
            for (int i = 0; i < plan.ChunksToUnload.Count; i++)
            {
                ReleaseChunk(plan.ChunksToUnload[i]);
            }
            for (int i = 0; i < plan.ChunksToLoad.Count; i++)
            {
                RequestChunk(plan.ChunksToLoad[i]);
            }
            bool overview = plan.LodMode == WorldMapLodMode.OverviewOnly;
            if (plan.StagesChanged)
            {
                SyncVisibleStages(plan.VisibleStages);
                UpdateRouteLayer(overview);
            }
            if (plan.StagesChanged || _cityLabels.NeedsUpdate || _cityLabelPixelRect != mapCamera.pixelRect)
            {
                _cityLabels.Update(mapCamera, plan.VisibleStages, _clearedMaxStage, overview);
                _cityLabelPixelRect = mapCamera.pixelRect;
            }
        }

        private void SetupOverviewLayer()
        {
            _overviewPath = _config.OverviewAssetPath;
            if (mapCamera != null && SystemInfo.maxTextureSize >= 4096 && SystemInfo.systemMemorySize >= 3072 &&
                (mapCamera.pixelHeight >= 1080 || mapCamera.pixelWidth >= 1920) &&
                !string.IsNullOrEmpty(_config.OverviewHighAssetPath))
            {
                _overviewTexture = _provider.LoadTexture(_config.OverviewHighAssetPath);
                if (_overviewTexture != null) _overviewPath = _config.OverviewHighAssetPath;
            }
            if (_overviewTexture == null) _overviewTexture = _provider.LoadTexture(_overviewPath);
            _overviewRenderer = WorldMapQuadMesh.CreateQuadObject("WorldOverview_LOD", transform);
            _overviewRenderer.transform.localPosition = new Vector3(_coord.WorldWidth * 0.5f, _coord.WorldHeight * 0.5f, 0.2f);
            _overviewRenderer.transform.localScale = new Vector3(_coord.WorldWidth, _coord.WorldHeight, 1f);
            _overviewRenderer.sharedMaterial = _sharedTerrainMaterial;

            if (_overviewTexture != null)
            {
                _mpb.Clear();
                _mpb.SetTexture(MainTexId, _overviewTexture);
                _overviewRenderer.SetPropertyBlock(_mpb);
            }
        }

        private void SetupFogLayer()
        {
            if (fogController == null)
            {
                var fogGo = new GameObject("WorldMapFogController");
                fogGo.transform.SetParent(transform, false);
                fogController = fogGo.AddComponent<WorldMapFogController>();
            }

            _wispyTexture = _provider.LoadTexture(_config.WispyFogAssetPath);
            fogController.Initialize(_config, _coord, _wispyTexture, _clearedMaxStage);
        }

        private void PreloadSharedCastleAndVfxSprites()
        {
            foreach (var kv in _config.CastleSpritePaths)
            {
                var sp = _provider.LoadSprite(kv.Value);
                if (sp != null) _castleSpriteCache[kv.Key] = sp;
            }

            _burningVfxSprite = _provider.LoadSprite(_config.BurningVfxAssetPath);
        }

        private void DisplayChunk(int chunkIndex, Texture2D tex)
        {
            var info = _config.Chunks[chunkIndex];

            var slot = _chunkPool.Count > 0 ? _chunkPool.Pop() : CreateChunkSlot();
            var (wx, wy, sx, sy) = _coord.ChunkToWorldQuad(info);
            slot.Root.name = $"Chunk_r{info.Row}_c{info.Col}";
            slot.Root.transform.localPosition = new Vector3(wx, wy, 0f);
            slot.Root.transform.localScale = new Vector3(sx, sy, 1f);
            slot.Texture = tex;
            slot.AssetPath = info.AssetPath;

            // Use MaterialPropertyBlock to avoid creating 84 separate Material instances
            _mpb.Clear();
            _mpb.SetTexture(MainTexId, tex);
            slot.Renderer.SetPropertyBlock(_mpb);
            slot.Root.SetActive(true);

            _activeChunks[chunkIndex] = slot;
        }

        private void ReleaseChunk(int chunkIndex)
        {
            if (!_activeChunks.TryGetValue(chunkIndex, out var slot)) return;
            _activeChunks.Remove(chunkIndex);

            slot.Root.SetActive(false);
            slot.Renderer.SetPropertyBlock(null);
            if (slot.Texture != null)
            {
                _provider.ReleaseTexture(slot.AssetPath, slot.Texture);
                slot.Texture = null;
            }
            slot.AssetPath = null;
            _chunkPool.Push(slot);
        }

        private ChunkSlot CreateChunkSlot()
        {
            var mr = WorldMapQuadMesh.CreateQuadObject("PooledChunkQuad", transform);
            mr.sharedMaterial = _sharedTerrainMaterial;
            mr.gameObject.SetActive(false);

            return new ChunkSlot { Root = mr.gameObject, Renderer = mr };
        }

        private void SyncVisibleStages(List<WorldMapStageNode> visibleStages)
        {
            _visibleStageIdsScratch.Clear();
            _stagesToRecycleScratch.Clear();

            for (int i = 0; i < visibleStages.Count; i++)
            {
                _visibleStageIdsScratch.Add(visibleStages[i].StageId);
            }

            foreach (var kv in _activeStages)
            {
                if (!_visibleStageIdsScratch.Contains(kv.Key))
                {
                    _stagesToRecycleScratch.Add(kv.Key);
                }
            }

            for (int i = 0; i < _stagesToRecycleScratch.Count; i++)
            {
                int id = _stagesToRecycleScratch[i];
                var slot = _activeStages[id];
                _activeStages.Remove(id);
                slot.Root.SetActive(false);
                _stagePool.Push(slot);
            }

            for (int i = 0; i < visibleStages.Count; i++)
            {
                var stage = visibleStages[i];
                if (!_activeStages.TryGetValue(stage.StageId, out var slot))
                {
                    slot = _stagePool.Count > 0 ? _stagePool.Pop() : CreateStageSlot();
                    var (wx, wy) = _coord.PixelToWorld(stage.X, stage.Y);
                    slot.Root.name = $"Stage_{stage.StageId}";
                    slot.Root.transform.localPosition = new Vector3(wx, wy, -0.5f);
                    float s = Math.Max(0.35f, stage.Scale);
                    slot.Root.transform.localScale = new Vector3(s, s, 1f);

                    slot.CastleRenderer.sprite = stage.SpriteKey != null &&
                        _castleSpriteCache.TryGetValue(stage.SpriteKey, out var sp) ? sp : null;
                    slot.Root.SetActive(true);
                    _activeStages[stage.StageId] = slot;
                }

                bool burning = _config.IsStageBurning(stage.StageId, _clearedMaxStage);
                slot.BurnRenderer.enabled = burning && _burningVfxSprite != null;
            }
        }

        private StageSlot CreateStageSlot()
        {
            var root = new GameObject("PooledStageNode");
            root.transform.SetParent(transform, false);

            var castleRenderer = root.AddComponent<SpriteRenderer>();
            castleRenderer.sortingOrder = 10;

            var burnGo = new GameObject("BurnVfx");
            burnGo.transform.SetParent(root.transform, false);
            burnGo.transform.localPosition = new Vector3(0f, 0.35f, -0.05f);
            var burnRenderer = burnGo.AddComponent<SpriteRenderer>();
            burnRenderer.sprite = _burningVfxSprite;
            burnRenderer.sortingOrder = 12;
            if (_sharedBurnMaterial != null)
            {
                burnRenderer.sharedMaterial = _sharedBurnMaterial;
            }
            burnRenderer.enabled = false;

            root.SetActive(false);
            return new StageSlot
            {
                Root = root,
                CastleRenderer = castleRenderer,
                BurnRenderer = burnRenderer
            };
        }

    }
}
