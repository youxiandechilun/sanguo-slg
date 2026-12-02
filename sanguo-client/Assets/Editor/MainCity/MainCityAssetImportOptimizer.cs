using System;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.U2D;

namespace Sanguo.Editor.MainCity
{
    /// <summary>
    /// 主城资源移动端内存与合批优化器：
    /// 1. 单张主城纯净底图（2048x1152 不透明）：关闭 Read/Write 与 Mipmap，Android ETC2 RGB4、iOS ASTC 6x6（显存约 1.0~1.1 MiB）。
    /// 2. 8 栋独立可替换建筑 + 牌匾底条 + 立体红点：全部关闭 Read/Write 与 Mipmap，统一打入单张 MainCityAtlas（ASTC 6x6），大幅减少 DrawCall。
    /// </summary>
    public sealed class MainCityAssetImportOptimizer : AssetPostprocessor
    {
        public const string MainCityRoot = "Assets/GameRes/MainCity/Resources/MainCity/";
        public const string BaseMapAssetPath = MainCityRoot + "main_city_base.png";
        public const string BuildingsFolder = MainCityRoot + "Buildings";
        public const string BuildingsPrefix = BuildingsFolder + "/";
        public const string UiFolder = MainCityRoot + "UI";
        public const string UiPrefix = UiFolder + "/";
        public const string AtlasAssetPath = MainCityRoot + "MainCityAtlas.spriteatlas";

        private void OnPreprocessTexture()
        {
            if (string.IsNullOrEmpty(assetPath) || !assetPath.StartsWith(MainCityRoot, StringComparison.OrdinalIgnoreCase))
            {
                return;
            }

            ApplyRuleForPath((TextureImporter)assetImporter, assetPath);
        }

        [MenuItem("Sanguo/主城优化/1. 一键应用主城贴图压缩并生成合批图集")]
        public static void OptimizeAllMainCityTexturesAndAtlas()
        {
            string[] guids = AssetDatabase.FindAssets("t:Texture2D", new[] { "Assets/GameRes/MainCity" });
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

            EnsureMainCitySpriteAtlas();
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
            Debug.Log($"[MainCityOptimizer] 已优化 {updated} 张主城贴图并生成合批图集：{AtlasAssetPath}");
        }

        public static void ApplyRuleForPath(TextureImporter importer, string path)
        {
            if (path.Equals(BaseMapAssetPath, StringComparison.OrdinalIgnoreCase))
            {
                // 单张不透明底图：不缩放，关 mipmap 省 33% 显存，关 Read/Write 省 50% 内存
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
                importer.maxTextureSize = 2048;
                ApplyPlatform(importer, "Android", 2048, TextureImporterFormat.ETC2_RGB4);
                ApplyPlatform(importer, "iPhone", 2048, TextureImporterFormat.ASTC_6x6);
                return;
            }

            if (path.StartsWith(BuildingsPrefix, StringComparison.OrdinalIgnoreCase))
            {
                // 独立透明建筑贴图：按 PPU=100 原比例入图集，替换单张 PNG 即可无缝热更外观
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
                importer.npotScale = TextureImporterNPOTScale.None;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = 1024;
                ApplyPlatform(importer, "Android", 1024, TextureImporterFormat.ASTC_6x6);
                ApplyPlatform(importer, "iPhone", 1024, TextureImporterFormat.ASTC_6x6);
                return;
            }

            if (path.StartsWith(UiPrefix, StringComparison.OrdinalIgnoreCase))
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
                importer.npotScale = TextureImporterNPOTScale.None;
                importer.textureCompression = TextureImporterCompression.Compressed;
                importer.maxTextureSize = 512;
                ApplyPlatform(importer, "Android", 512, TextureImporterFormat.ASTC_6x6);
                ApplyPlatform(importer, "iPhone", 512, TextureImporterFormat.ASTC_6x6);
            }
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

        public static void EnsureMainCitySpriteAtlas()
        {
            var atlas = AssetDatabase.LoadAssetAtPath<SpriteAtlas>(AtlasAssetPath);
            if (atlas == null)
            {
                atlas = new SpriteAtlas();
                AssetDatabase.CreateAsset(atlas, AtlasAssetPath);
            }

            atlas.SetPackingSettings(new SpriteAtlasPackingSettings
            {
                blockOffset = 1,
                enableRotation = false,
                enableTightPacking = false,
                padding = 4
            });

            atlas.SetTextureSettings(new SpriteAtlasTextureSettings
            {
                readable = false,
                generateMipMaps = false,
                sRGB = true,
                filterMode = FilterMode.Bilinear
            });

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

            var existing = atlas.GetPackables();
            if (existing != null && existing.Length > 0)
            {
                atlas.Remove(existing);
            }

            var buildingsObj = AssetDatabase.LoadAssetAtPath<UnityEngine.Object>(BuildingsFolder);
            var uiObj = AssetDatabase.LoadAssetAtPath<UnityEngine.Object>(UiFolder);
            if (buildingsObj != null && uiObj != null)
            {
                atlas.Add(new[] { buildingsObj, uiObj });
            }
            else if (buildingsObj != null)
            {
                atlas.Add(new[] { buildingsObj });
            }

            EditorUtility.SetDirty(atlas);
        }
    }
}
