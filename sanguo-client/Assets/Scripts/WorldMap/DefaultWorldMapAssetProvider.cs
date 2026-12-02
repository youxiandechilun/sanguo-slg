using System;
using System.Collections.Generic;
using UnityEngine;

namespace Sanguo.WorldMap
{
    /// <summary>编辑器和移动端使用同一套随包资源，地图配置继续使用原有逻辑路径。</summary>
    public sealed class DefaultWorldMapAssetProvider : IWorldMapAssetProvider, IWorldMapAsyncAssetProvider
    {
        private const string LegacyMapPrefix = "Assets/GameRes/Map/";
        private const string ResourceMapPrefix = "CampaignMap/";

        // 同一纹理可能被正在关闭的地图与新地图同时请求。请求在发起时计数，
        // 使其中一次异步完成后的释放不会卸载另一张地图仍在使用或等待的纹理。
        private static readonly Dictionary<string, int> TerrainReferences =
            new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);

        public Texture2D LoadTexture(string assetPath)
        {
#if UNITY_EDITOR
            if (IsExternalEditorAsset(assetPath)) return UnityEditor.AssetDatabase.LoadAssetAtPath<Texture2D>(assetPath);
#endif
            string key = ToResourceKey(assetPath);
            if (string.IsNullOrEmpty(key)) return null;

            RetainTerrain(key);
            var texture = Resources.Load<Texture2D>(key);
            if (texture == null) ReleaseTerrain(key, null);
            return texture;
        }

        public void LoadTextureAsync(string assetPath, Action<Texture2D> completed)
        {
            if (completed == null) throw new ArgumentNullException(nameof(completed));
#if UNITY_EDITOR
            if (IsExternalEditorAsset(assetPath))
            {
                completed(UnityEditor.AssetDatabase.LoadAssetAtPath<Texture2D>(assetPath));
                return;
            }
#endif
            string key = ToResourceKey(assetPath);
            if (string.IsNullOrEmpty(key))
            {
                completed(null);
                return;
            }

            RetainTerrain(key);
            var request = Resources.LoadAsync<Texture2D>(key);
            request.completed += _ =>
            {
                var texture = request.asset as Texture2D;
                if (texture == null) ReleaseTerrain(key, null);
                completed(texture);
            };
        }

        public void ReleaseTexture(string assetPath, Texture2D texture)
        {
            if (texture != null) ReleaseTerrain(ToResourceKey(assetPath), texture);
        }

        public Sprite LoadSprite(string assetPath)
        {
#if UNITY_EDITOR
            if (IsExternalEditorAsset(assetPath)) return UnityEditor.AssetDatabase.LoadAssetAtPath<Sprite>(assetPath);
#endif
            string key = ToResourceKey(assetPath);
            return string.IsNullOrEmpty(key) ? null : Resources.Load<Sprite>(key);
        }

#if UNITY_EDITOR
        private static bool IsExternalEditorAsset(string path)
        {
            if (string.IsNullOrEmpty(path) || path.StartsWith(LegacyMapPrefix, StringComparison.OrdinalIgnoreCase)
                || path.IndexOf("/Resources/", StringComparison.OrdinalIgnoreCase) >= 0)
                return false;
            return path.StartsWith("Assets/", StringComparison.OrdinalIgnoreCase)
                || path.StartsWith("Packages/", StringComparison.OrdinalIgnoreCase);
        }
#endif

        private static void RetainTerrain(string key)
        {
            // 城池图集、特效和场景材质共用的雾纹理由 Unity 随场景管理。
            if (!key.StartsWith(ResourceMapPrefix + "WorldChunks/", StringComparison.OrdinalIgnoreCase)
                && !key.Equals(ResourceMapPrefix + "world_overview_lod", StringComparison.OrdinalIgnoreCase)
                && !key.Equals(ResourceMapPrefix + "world_overview_lod_high", StringComparison.OrdinalIgnoreCase))
                return;

            TerrainReferences.TryGetValue(key, out int count);
            TerrainReferences[key] = count + 1;
        }

        private static void ReleaseTerrain(string key, Texture2D texture)
        {
            if (string.IsNullOrEmpty(key) || !TerrainReferences.TryGetValue(key, out int count)) return;
            if (count > 1)
            {
                TerrainReferences[key] = count - 1;
                return;
            }

            TerrainReferences.Remove(key);
            if (texture != null && Application.isPlaying) Resources.UnloadAsset(texture);
        }

        private static string ToResourceKey(string assetPath)
        {
            if (string.IsNullOrEmpty(assetPath)) return null;
            const string marker = "Resources/";
            int index = assetPath.IndexOf(marker, StringComparison.OrdinalIgnoreCase);
            string key = assetPath;
            if (index >= 0) key = assetPath.Substring(index + marker.Length);
            else if (assetPath.StartsWith(LegacyMapPrefix, StringComparison.OrdinalIgnoreCase))
                key = ResourceMapPrefix + assetPath.Substring(LegacyMapPrefix.Length);

            int extension = key.LastIndexOf('.');
            return extension > key.LastIndexOf('/') ? key.Substring(0, extension) : key;
        }
    }
}
