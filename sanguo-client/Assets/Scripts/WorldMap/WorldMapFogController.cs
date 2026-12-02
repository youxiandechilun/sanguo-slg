using System;
using Sanguo.Config;
using UnityEngine;

namespace Sanguo.WorldMap
{
    /// <summary>
    /// Renders the entire 12K Three Kingdoms world map fog-of-war in a SINGLE DrawCall
    /// using an elongated, semi-transparent wispy cloud shader + a 32 KB R8 chapter unlock mask.
    /// </summary>
    public sealed class WorldMapFogController : MonoBehaviour
    {
        private static readonly int FogMaskTexId = Shader.PropertyToID("_FogMaskTex");
        private static readonly int NoiseTexId = Shader.PropertyToID("_NoiseTex");
        private static readonly int BaseVeilAlphaId = Shader.PropertyToID("_BaseVeilAlpha");
        private static readonly int CloudOpacityId = Shader.PropertyToID("_CloudOpacity");
        private static readonly int MaxOpacityId = Shader.PropertyToID("_MaxOpacity");

        [Header("Shader & Textures")]
        [SerializeField] private Material fogMaterialTemplate;
        [SerializeField] private Texture2D wispyNoiseTexture;

        [Header("Wispy Fog Visuals")]
        [Range(0f, 0.5f)] [SerializeField] private float baseVeilAlpha = 0.22f;
        [Range(0f, 1f)] [SerializeField] private float cloudOpacity = 0.62f;
        [Range(0.2f, 0.95f)] [SerializeField] private float maxOpacity = 0.84f;
        [SerializeField] private float disperseDurationSeconds = 1.6f;
        [SerializeField] private float fogZOffset = -1.5f;

        private WorldMapFogMaskBuilder _maskBuilder;
        private Texture2D _maskTexture;
        private Material _runtimeMaterial;
        private MeshRenderer _quadRenderer;

        public bool IsInitialized => _maskBuilder != null;

        public void Initialize(CampaignWorldMapConfig config, WorldMapCoord coord, Texture2D noiseOverride = null, int initialClearedMaxStage = 0)
        {
            if (config == null) throw new ArgumentNullException(nameof(config));

            DisposeRuntimeAssets();

            if (noiseOverride != null)
            {
                wispyNoiseTexture = noiseOverride;
            }

            _maskBuilder = new WorldMapFogMaskBuilder(config, maskWidth: 256, maskHeight: 128);
            _maskBuilder.SetClearedMaxStage(initialClearedMaxStage, immediate: true);

            // R8 single-channel texture: 256 * 128 * 1 byte = 32 KB VRAM!
            _maskTexture = new Texture2D(_maskBuilder.Width, _maskBuilder.Height, TextureFormat.R8, mipChain: false, linear: true)
            {
                name = "WorldMapFogMask_R8",
                wrapMode = TextureWrapMode.Clamp,
                filterMode = FilterMode.Bilinear
            };

            Shader shader = fogMaterialTemplate != null ? fogMaterialTemplate.shader : Shader.Find("Sanguo/WorldMap/WispyFog");
            if (shader == null)
            {
                Debug.LogError("[WorldMapFog] 未找到 Shader 'Sanguo/WorldMap/WispyFog'，请确认 Shader 在打包列表中。");
                return;
            }

            _runtimeMaterial = fogMaterialTemplate != null ? new Material(fogMaterialTemplate) : new Material(shader);
            _runtimeMaterial.name = "WorldWispyFog_Runtime";
            _runtimeMaterial.SetTexture(FogMaskTexId, _maskTexture);
            if (wispyNoiseTexture != null)
            {
                _runtimeMaterial.SetTexture(NoiseTexId, wispyNoiseTexture);
            }
            ApplyVisualParams();

            EnsureFogQuad(coord);
            UploadMaskIfNeeded(0f);
        }

        public void SetClearedMaxStage(int clearedMaxStage, bool animate = true)
        {
            if (_maskBuilder == null) return;
            _maskBuilder.SetClearedMaxStage(clearedMaxStage, immediate: !animate);
            if (!animate)
            {
                UploadMaskIfNeeded(0f);
            }
        }

        public void ApplyVisualParams()
        {
            if (_runtimeMaterial == null) return;
            _runtimeMaterial.SetFloat(BaseVeilAlphaId, baseVeilAlpha);
            _runtimeMaterial.SetFloat(CloudOpacityId, cloudOpacity);
            _runtimeMaterial.SetFloat(MaxOpacityId, maxOpacity);
        }

        private void Update()
        {
            UploadMaskIfNeeded(Time.deltaTime);
        }

        private void UploadMaskIfNeeded(float deltaTime)
        {
            if (_maskBuilder == null || _maskTexture == null) return;
            if (!_maskBuilder.Tick(deltaTime, disperseDurationSeconds)) return;

            _maskTexture.LoadRawTextureData(_maskBuilder.RawBytes);
            _maskTexture.Apply(updateMipmaps: false, makeNoLongerReadable: false);
        }

        private void EnsureFogQuad(WorldMapCoord coord)
        {
            if (_quadRenderer == null)
            {
                _quadRenderer = WorldMapQuadMesh.CreateQuadObject("WispyFogLayer_SinglePass", transform);
            }

            _quadRenderer.sharedMaterial = _runtimeMaterial;
            _quadRenderer.enabled = true;
            _quadRenderer.transform.localPosition = new Vector3(coord.WorldWidth * 0.5f, coord.WorldHeight * 0.5f, fogZOffset);
            _quadRenderer.transform.localScale = new Vector3(coord.WorldWidth, coord.WorldHeight, 1f);
        }

        private void OnDestroy()
        {
            DisposeRuntimeAssets();
        }

        internal void DisposeRuntimeAssets()
        {
            _maskBuilder = null;
            if (_quadRenderer != null) _quadRenderer.enabled = false;
            if (_maskTexture != null)
            {
                WorldMapStreamRenderer.DestroyRuntimeAsset(_maskTexture);
                _maskTexture = null;
            }
            if (_runtimeMaterial != null)
            {
                WorldMapStreamRenderer.DestroyRuntimeAsset(_runtimeMaterial);
                _runtimeMaterial = null;
            }
        }
    }
}
