using System;
using System.Collections.Generic;
using UnityEngine;

namespace Sanguo.MainCity
{
    public interface IMainCityAssetProvider
    {
        Texture2D LoadBaseTexture(string assetPath);
        void ReleaseBaseTexture(string assetPath, Texture2D texture);
        Sprite LoadSprite(string assetPath);
    }

    /// <summary>
    /// 主城资源加载器：
    /// - 建筑与牌匾精灵统一走 Resources + MainCityAtlas 自动合批，单次常驻显存极低；
    /// - 单张主城底图采用引用计数管理，主城销毁切场时自动调用 Resources.UnloadAsset 立即回收显存。
    /// </summary>
    public sealed class DefaultMainCityAssetProvider : IMainCityAssetProvider
    {
        private const string LegacyPrefix = "Assets/GameRes/MainCity/";
        private const string ResourcePrefix = "MainCity/";

        private static readonly Dictionary<string, int> BaseTextureRefs =
            new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);

        public Texture2D LoadBaseTexture(string assetPath)
        {
            string key = ToResourceKey(assetPath);
            if (string.IsNullOrEmpty(key)) return null;

            BaseTextureRefs.TryGetValue(key, out int count);
            BaseTextureRefs[key] = count + 1;
            var texture = Resources.Load<Texture2D>(key);
            if (texture == null) ReleaseBaseTexture(assetPath, null);
            return texture;
        }

        public void ReleaseBaseTexture(string assetPath, Texture2D texture)
        {
            string key = ToResourceKey(assetPath);
            if (string.IsNullOrEmpty(key) || !BaseTextureRefs.TryGetValue(key, out int count)) return;
            if (count > 1)
            {
                BaseTextureRefs[key] = count - 1;
                return;
            }

            BaseTextureRefs.Remove(key);
            if (texture != null && Application.isPlaying)
            {
                Resources.UnloadAsset(texture);
            }
        }

        public Sprite LoadSprite(string assetPath)
        {
            string key = ToResourceKey(assetPath);
            return string.IsNullOrEmpty(key) ? null : Resources.Load<Sprite>(key);
        }

        public static string ToResourceKey(string assetPath)
        {
            if (string.IsNullOrEmpty(assetPath)) return null;
            const string marker = "Resources/";
            int idx = assetPath.IndexOf(marker, StringComparison.OrdinalIgnoreCase);
            string key = assetPath;
            if (idx >= 0)
            {
                key = assetPath.Substring(idx + marker.Length);
            }
            else if (assetPath.StartsWith(LegacyPrefix, StringComparison.OrdinalIgnoreCase))
            {
                key = ResourcePrefix + assetPath.Substring(LegacyPrefix.Length);
            }

            int dot = key.LastIndexOf('.');
            return dot > key.LastIndexOf('/') ? key.Substring(0, dot) : key;
        }
    }
}
