using System;
using System.IO;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.U2D;

namespace Sanguo.Editor.WorldMap
{
    /// <summary>
    /// 为不透明地形应用 Android ETC2 RGB、iOS ASTC 6×6，并为城池与特效保留透明通道。
    /// 关闭 CPU 读取副本和地块的 mipmap，并将 16 种城池精灵打进一张图集。
    /// </summary>
    public sealed class WorldMapAssetImportOptimizer : AssetPostprocessor
    {
        private const string MapRoot = "Assets/GameRes/Map/Resources/CampaignMap/";
        private const string ChunksPrefix = MapRoot + "WorldChunks/";
        private const string CastlesFolder = MapRoot + "Castles";
        private const string CastlesPrefix = CastlesFolder + "/";
        private const string VfxPrefix = MapRoot + "VFX/";
        private const string OverviewAssetPath = MapRoot + "world_overview_lod.png";
        private const string OverviewHighAssetPath = MapRoot + "world_overview_lod_high.png";
        private const string WispyFogAssetPath = VfxPrefix + "war_fog_wispy_seamless.png";
        private const string CastleAtlasPath = CastlesPrefix + "WorldCastlesAtlas.spriteatlas";

        private void OnPreprocessTexture()
        {
            if (string.IsNullOrEmpty(assetPath) || !assetPath.StartsWith(MapRoot, StringComparison.OrdinalIgnoreCase))
            {
                return;
            }

            var importer = (TextureImporter)assetImporter;
            ApplyRuleForPath(importer, assetPath);
        }

        [MenuItem("Sanguo/地图优化/1. 一键应用移动端贴图压缩并生成城池图集")]
        public static void OptimizeAllWorldMapTexturesAndAtlas()
        {
            string[] guids = AssetDatabase.FindAssets("t:Texture2D", new[] { "Assets/GameRes/Map" });
            int updated = 0;

            AssetDatabase.StartAssetEditing();
            try
            {
                foreach (string guid in guids)
                {
                    string path = AssetDatabase.GUIDToAssetPath(guid);
                    var importer = AssetImporter.GetAtPath(path) as TextureImporter;
                    if (importer == null) continue;

                    ApplyRuleForPath(importer, path);
                    importer.SaveAndReimport();
                    updated++;
                }
            }
            finally
            {
                AssetDatabase.StopAssetEditing();
            }

            EnsureCastleSpriteAtlas();
            EnsureMaterials();
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
            Debug.Log($"[WorldMapOptimizer] 已完成 {updated} 张大世界贴图的移动端压缩优化，并同步城池图集与预设材质：{CastleAtlasPath}");
        }

        [MenuItem("Sanguo/地图优化/2. 创建大世界渲染预设材质（长条迷雾 + 合批火焰）")]
        public static void CreateDefaultWorldMapMaterials()
        {
            EnsureMaterials();
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
        }

        public static void ApplyRuleForPath(TextureImporter importer, string path)
        {
            if (path.StartsWith(ChunksPrefix, StringComparison.OrdinalIgnoreCase))
            {
                // 地块单独加载，无 alpha 或 mip。完整 1024² 地块在 Android 约 0.50 MiB、iOS 约 0.45 MiB。
                importer.textureType = TextureImporterType.Default;
                importer.alphaSource = TextureImporterAlphaSource.None;
                importer.alphaIsTransparency = false;
                importer.isReadable = false;
                importer.mipmapEnabled = false;
                importer.wrapMode = TextureWrapMode.Clamp;
                importer.filterMode = FilterMode.Bilinear;
                importer.anisoLevel = 1;
                importer.npotScale = TextureImporterNPOTScale.None;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = 1024;
                ApplyMobilePlatformOverrides(importer, 1024, TextureImporterFormat.ETC2_RGB4);
                return;
            }

            bool highOverview = path.Equals(OverviewHighAssetPath, StringComparison.OrdinalIgnoreCase);
            if (highOverview || path.Equals(OverviewAssetPath, StringComparison.OrdinalIgnoreCase))
            {
                // 视设备和像素密度选择一张概览。保留长宽比例与 mip 层，缩远后仍可平滑采样。
                int maxSize = highOverview ? 4096 : 2048;
                importer.textureType = TextureImporterType.Default;
                importer.alphaSource = TextureImporterAlphaSource.None;
                importer.alphaIsTransparency = false;
                importer.isReadable = false;
                importer.mipmapEnabled = true;
                importer.wrapMode = TextureWrapMode.Clamp;
                importer.filterMode = highOverview ? FilterMode.Trilinear : FilterMode.Bilinear;
                importer.anisoLevel = 1;
                importer.npotScale = TextureImporterNPOTScale.None;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = maxSize;
                ApplyMobilePlatformOverrides(importer, maxSize, TextureImporterFormat.ETC2_RGB4);
                return;
            }

            if (path.StartsWith(CastlesPrefix, StringComparison.OrdinalIgnoreCase))
            {
                // 16 transparent castle sprites packed into one SpriteAtlas -> 1 DrawCall for all visible castles.
                bool isGrandCastle = path.IndexOf("imperial", StringComparison.OrdinalIgnoreCase) >= 0 ||
                                     path.IndexOf("war_palace", StringComparison.OrdinalIgnoreCase) >= 0;
                int maxSize = isGrandCastle ? 512 : 256;

                importer.textureType = TextureImporterType.Sprite;
                importer.spriteImportMode = SpriteImportMode.Single;
                importer.spritePixelsPerUnit = 100f;
                importer.alphaSource = TextureImporterAlphaSource.FromInput;
                importer.alphaIsTransparency = true;
                importer.isReadable = false;
                importer.mipmapEnabled = false;
                importer.wrapMode = TextureWrapMode.Clamp;
                importer.filterMode = FilterMode.Bilinear;
                importer.anisoLevel = 1;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = maxSize;
                ApplyMobilePlatformOverrides(importer, maxSize, TextureImporterFormat.ASTC_6x6);
                return;
            }

            if (path.Equals(WispyFogAssetPath, StringComparison.OrdinalIgnoreCase))
            {
                // Seamless repeating elongated mist noise texture (512px ASTC 6x6 -> ~60 KB).
                importer.textureType = TextureImporterType.Default;
                importer.sRGBTexture = false; // Linear noise channels R/G/B
                importer.alphaSource = TextureImporterAlphaSource.FromInput;
                importer.alphaIsTransparency = false;
                importer.isReadable = false;
                importer.mipmapEnabled = true;
                importer.wrapMode = TextureWrapMode.Repeat;
                importer.filterMode = FilterMode.Bilinear;
                importer.anisoLevel = 1;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = 512;
                ApplyMobilePlatformOverrides(importer, 512, TextureImporterFormat.ASTC_6x6);
                return;
            }

            if (path.StartsWith(VfxPrefix, StringComparison.OrdinalIgnoreCase))
            {
                importer.textureType = TextureImporterType.Sprite;
                importer.spriteImportMode = SpriteImportMode.Single;
                importer.spritePixelsPerUnit = 100f;
                importer.alphaSource = TextureImporterAlphaSource.FromInput;
                importer.alphaIsTransparency = true;
                importer.isReadable = false;
                importer.mipmapEnabled = false;
                importer.wrapMode = TextureWrapMode.Clamp;
                importer.filterMode = FilterMode.Bilinear;
                importer.anisoLevel = 1;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = 256;
                ApplyMobilePlatformOverrides(importer, 256, TextureImporterFormat.ASTC_6x6);
            }
        }

        private static void ApplyMobilePlatformOverrides(TextureImporter importer, int maxSize, TextureImporterFormat androidFormat)
        {
            ApplyPlatform(importer, "Android", maxSize, androidFormat);
            ApplyPlatform(importer, "iPhone", maxSize, TextureImporterFormat.ASTC_6x6);
        }

        private static void ApplyPlatform(TextureImporter importer, string platformName, int maxSize, TextureImporterFormat format)
        {
            var settings = importer.GetPlatformTextureSettings(platformName);
            settings.name = platformName;
            settings.overridden = true;
            settings.maxTextureSize = maxSize;
            settings.format = format;
            settings.compressionQuality = 50;
            settings.allowsAlphaSplitting = false;
            importer.SetPlatformTextureSettings(settings);
        }

        public static void EnsureCastleSpriteAtlas()
        {
            var atlas = AssetDatabase.LoadAssetAtPath<SpriteAtlas>(CastleAtlasPath);
            if (atlas == null)
            {
                atlas = new SpriteAtlas();
                AssetDatabase.CreateAsset(atlas, CastleAtlasPath);
            }

            var packing = new SpriteAtlasPackingSettings
            {
                blockOffset = 1,
                enableRotation = false,
                enableTightPacking = false,
                padding = 4
            };
            atlas.SetPackingSettings(packing);

            var textureSettings = new SpriteAtlasTextureSettings
            {
                readable = false,
                generateMipMaps = false,
                sRGB = true,
                filterMode = FilterMode.Bilinear
            };
            atlas.SetTextureSettings(textureSettings);

            atlas.SetPlatformSettings(new TextureImporterPlatformSettings
            {
                name = "Android",
                overridden = true,
                maxTextureSize = 2048,
                format = TextureImporterFormat.ASTC_6x6,
                compressionQuality = 50
            });
            atlas.SetPlatformSettings(new TextureImporterPlatformSettings
            {
                name = "iPhone",
                overridden = true,
                maxTextureSize = 2048,
                format = TextureImporterFormat.ASTC_6x6,
                compressionQuality = 50
            });

            var castlesFolder = AssetDatabase.LoadAssetAtPath<UnityEngine.Object>(CastlesFolder);
            if (castlesFolder != null)
            {
                var existing = atlas.GetPackables();
                if (existing != null && existing.Length > 0)
                {
                    atlas.Remove(existing);
                }
                atlas.Add(new[] { castlesFolder });
            }

            EditorUtility.SetDirty(atlas);
        }

        public static void EnsureMaterials()
        {
            const string materialsDir = "Assets/GameRes/Map/Materials";
            if (!Directory.Exists(materialsDir))
            {
                Directory.CreateDirectory(materialsDir);
            }

            CreateOrUpdateMaterial(
                "Assets/GameRes/Map/Materials/WorldWispyFog.mat",
                "Sanguo/WorldMap/WispyFog",
                mat =>
                {
                    var noiseTex = AssetDatabase.LoadAssetAtPath<Texture2D>(WispyFogAssetPath);
                    if (noiseTex != null) mat.SetTexture("_NoiseTex", noiseTex);
                });

            CreateOrUpdateMaterial(
                "Assets/GameRes/Map/Materials/WorldCastleBurn.mat",
                "Sanguo/WorldMap/CastleBurn",
                mat =>
                {
                    mat.enableInstancing = true;
                });
        }

        private static void CreateOrUpdateMaterial(string assetPath, string shaderName, Action<Material> configure)
        {
            var shader = Shader.Find(shaderName);
            if (shader == null)
            {
                Debug.LogWarning($"[WorldMapOptimizer] 未找到 Shader: {shaderName}");
                return;
            }

            var mat = AssetDatabase.LoadAssetAtPath<Material>(assetPath);
            if (mat == null)
            {
                mat = new Material(shader);
                AssetDatabase.CreateAsset(mat, assetPath);
            }
            else if (mat.shader != shader)
            {
                mat.shader = shader;
            }

            configure?.Invoke(mat);
            EditorUtility.SetDirty(mat);
        }
    }
}
