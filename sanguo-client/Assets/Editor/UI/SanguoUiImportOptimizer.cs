using System;
using UnityEditor;
using UnityEditor.U2D;
using UnityEngine;
using UnityEngine.U2D;

namespace Sanguo.Editor.UI
{
    /// <summary>
    /// 原创三国 UI 图标移动端压缩与单图集合批优化器：
    /// 全部 23 枚透明 UI 图标关闭 Read/Write 与 Mipmap，Android/iOS 均采用 ASTC 6x6，
    /// 并打包至单张 1024x1024 MainCityHudAtlas.spriteatlas（整套常驻显存仅约 0.45 MiB）。
    /// </summary>
    public sealed class SanguoUiImportOptimizer : AssetPostprocessor
    {
        public const string HudIconsFolder = "Assets/GameRes/UI/HudIcons";
        public const string HudIconsPrefix = HudIconsFolder + "/";
        public const string PanelsFolder = "Assets/GameRes/UI/Panels";
        public const string PanelsPrefix = PanelsFolder + "/";
        public const string HudAtlasPath = "Assets/GameRes/UI/MainCityHudAtlas.spriteatlas";

        private void OnPreprocessTexture()
        {
            if (string.IsNullOrEmpty(assetPath))
            {
                return;
            }

            if (assetPath.StartsWith(HudIconsPrefix, StringComparison.OrdinalIgnoreCase))
            {
                ApplyIconRule((TextureImporter)assetImporter);
            }
            else if (assetPath.StartsWith(PanelsPrefix, StringComparison.OrdinalIgnoreCase))
            {
                ApplyPanelBgRule((TextureImporter)assetImporter);
            }
        }

        public static void OptimizeAllHudIconsAndAtlas()
        {
            string[] guids = AssetDatabase.FindAssets("t:Texture2D", new[] { HudIconsFolder });
            string[] panelGuids = AssetDatabase.IsValidFolder(PanelsFolder)
                ? AssetDatabase.FindAssets("t:Texture2D", new[] { PanelsFolder })
                : Array.Empty<string>();

            AssetDatabase.StartAssetEditing();
            try
            {
                foreach (string guid in guids)
                {
                    string path = AssetDatabase.GUIDToAssetPath(guid);
                    var importer = AssetImporter.GetAtPath(path) as TextureImporter;
                    if (importer == null) continue;
                    ApplyIconRule(importer);
                    importer.SaveAndReimport();
                }

                foreach (string guid in panelGuids)
                {
                    string path = AssetDatabase.GUIDToAssetPath(guid);
                    var importer = AssetImporter.GetAtPath(path) as TextureImporter;
                    if (importer == null) continue;
                    ApplyPanelBgRule(importer);
                    importer.SaveAndReimport();
                }
            }
            finally
            {
                AssetDatabase.StopAssetEditing();
            }

            EnsureHudAtlas();
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
        }

        public static void ApplyPanelBgRule(TextureImporter importer)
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
            importer.maxTextureSize = 1024;

            ApplyPlatform(importer, "Android", 1024, TextureImporterFormat.ASTC_6x6);
            ApplyPlatform(importer, "iPhone", 1024, TextureImporterFormat.ASTC_6x6);
        }

        public static void ApplyIconRule(TextureImporter importer)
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
            importer.maxTextureSize = 256;

            ApplyPlatform(importer, "Android", 256, TextureImporterFormat.ASTC_6x6);
            ApplyPlatform(importer, "iPhone", 256, TextureImporterFormat.ASTC_6x6);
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

        public static void EnsureHudAtlas()
        {
            var atlas = AssetDatabase.LoadAssetAtPath<SpriteAtlas>(HudAtlasPath);
            if (atlas == null)
            {
                atlas = new SpriteAtlas();
                AssetDatabase.CreateAsset(atlas, HudAtlasPath);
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
                maxTextureSize = 1024,
                format = TextureImporterFormat.ASTC_6x6,
                compressionQuality = 50
            });
            atlas.SetPlatformSettings(new TextureImporterPlatformSettings
            {
                name = "iPhone",
                overridden = true,
                maxTextureSize = 1024,
                format = TextureImporterFormat.ASTC_6x6,
                compressionQuality = 50
            });

            var existing = atlas.GetPackables();
            if (existing != null && existing.Length > 0)
            {
                atlas.Remove(existing);
            }
            var folderObj = AssetDatabase.LoadAssetAtPath<UnityEngine.Object>(HudIconsFolder);
            if (folderObj != null)
            {
                atlas.Add(new[] { folderObj });
            }

            EditorUtility.SetDirty(atlas);
        }
    }
}
