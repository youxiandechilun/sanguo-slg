using System;
using System.Collections.Generic;
using System.IO;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.App.HotUpdate
{
    /// <summary>
    /// 客户端热更新资源路由层：
    /// 所有精修 UI 样式 (StyleSheet)、立绘与图标占位图 (Texture2D)、UXML 模板 (VisualTreeAsset)
    /// 及配置文本 (TextAsset) 均优先从已挂载的本地热更 AssetBundle 加载，未命中时无缝回退至底包 Resources。
    /// </summary>
    public static class HotUpdateAssetProvider
    {
        private sealed class MountedBundle
        {
            public string FilePath;
            public AssetBundle Bundle;
            public Dictionary<string, string> ShortNameToAssetPath;
        }

        private static readonly List<MountedBundle> MountedBundles = new List<MountedBundle>();
        private static readonly Dictionary<string, UnityEngine.Object> CachedAssets =
            new Dictionary<string, UnityEngine.Object>(StringComparer.OrdinalIgnoreCase);

        public static int LoadedBundleCount => MountedBundles.Count;

        public static string ActiveHotfixTag { get; set; } = string.Empty;

        public static IReadOnlyList<string> GetMountedBundlePaths()
        {
            var result = new List<string>(MountedBundles.Count);
            for (int i = 0; i < MountedBundles.Count; i++)
            {
                result.Add(MountedBundles[i].FilePath);
            }

            return result;
        }

        /// <summary>
        /// 挂载（或覆盖重载）本地热更 AssetBundle 文件。
        /// </summary>
        public static bool MountBundleFile(string bundlePath)
        {
            if (string.IsNullOrWhiteSpace(bundlePath) || !File.Exists(bundlePath))
            {
                return false;
            }

            string fullPath = Path.GetFullPath(bundlePath);

            // 若同一路径的旧 Bundle 已挂载，先卸载以允许实时热更覆盖
            for (int i = MountedBundles.Count - 1; i >= 0; i--)
            {
                if (string.Equals(MountedBundles[i].FilePath, fullPath, StringComparison.OrdinalIgnoreCase))
                {
                    if (MountedBundles[i].Bundle != null)
                    {
                        MountedBundles[i].Bundle.Unload(false);
                    }

                    MountedBundles.RemoveAt(i);
                }
            }

            AssetBundle bundle;
            try
            {
                bundle = AssetBundle.LoadFromFile(fullPath);
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[HotUpdateAssetProvider] 加载 AssetBundle 异常 ({fullPath}): {ex.Message}");
                return false;
            }

            if (bundle == null)
            {
                Debug.LogWarning($"[HotUpdateAssetProvider] AssetBundle.LoadFromFile 返回 null: {fullPath}");
                return false;
            }

            var index = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
            string[] assetNames = bundle.GetAllAssetNames();
            if (assetNames != null)
            {
                for (int i = 0; i < assetNames.Length; i++)
                {
                    string assetPath = assetNames[i];
                    if (string.IsNullOrWhiteSpace(assetPath))
                    {
                        continue;
                    }

                    index[assetPath] = assetPath;

                    string fileName = Path.GetFileName(assetPath);
                    if (!string.IsNullOrWhiteSpace(fileName))
                    {
                        index[fileName] = assetPath;
                    }

                    string fileStem = Path.GetFileNameWithoutExtension(assetPath);
                    if (!string.IsNullOrWhiteSpace(fileStem))
                    {
                        index[fileStem] = assetPath;
                    }

                    // 兼容 "Resources/..." 之后的相对子路径（无扩展名），例如 "Configs/generals" 或 "Portraits/xxx"
                    const string resourcesToken = "/resources/";
                    int resIdx = assetPath.IndexOf(resourcesToken, StringComparison.OrdinalIgnoreCase);
                    if (resIdx >= 0)
                    {
                        string afterRes = assetPath.Substring(resIdx + resourcesToken.Length);
                        string relNoExt = StripExtension(afterRes);
                        if (!string.IsNullOrWhiteSpace(relNoExt))
                        {
                            index[relNoExt] = assetPath;
                        }
                    }
                }
            }

            MountedBundles.Add(new MountedBundle
            {
                FilePath = fullPath,
                Bundle = bundle,
                ShortNameToAssetPath = index
            });

            // 挂载新补丁后清空查找缓存，确保新资源立即可见
            CachedAssets.Clear();
            Debug.Log($"[HotUpdateAssetProvider] 已挂载热更资源包: {Path.GetFileName(fullPath)} (含 {assetNames?.Length ?? 0} 个资源)");
            return true;
        }

        /// <summary>
        /// 卸载所有已挂载的热更 AssetBundle（用于重置或单元测试清理）。
        /// </summary>
        public static void UnloadAll()
        {
            for (int i = 0; i < MountedBundles.Count; i++)
            {
                if (MountedBundles[i].Bundle != null)
                {
                    MountedBundles[i].Bundle.Unload(false);
                }
            }

            MountedBundles.Clear();
            CachedAssets.Clear();
        }

        public static StyleSheet LoadStyleSheet(string resourcePath) => LoadAsset<StyleSheet>(resourcePath);

        public static Texture2D LoadTexture(string resourcePath) => LoadAsset<Texture2D>(resourcePath);

        public static TextAsset LoadTextAsset(string resourcePath) => LoadAsset<TextAsset>(resourcePath);

        public static VisualTreeAsset LoadVisualTreeAsset(string resourcePath) => LoadAsset<VisualTreeAsset>(resourcePath);

        public static T LoadAsset<T>(string resourcePath) where T : UnityEngine.Object
        {
            if (string.IsNullOrWhiteSpace(resourcePath))
            {
                return null;
            }

            string normalized = resourcePath.Replace('\\', '/').Trim().TrimStart('/');
            string cacheKey = $"{typeof(T).FullName}::{normalized}";

            if (MountedBundles.Count > 0)
            {
                if (CachedAssets.TryGetValue(cacheKey, out UnityEngine.Object cached) && cached is T typedCached && typedCached != null)
                {
                    return typedCached;
                }

                string fileStem = Path.GetFileNameWithoutExtension(normalized);

                // 从最新挂载的补丁包倒序查找，后下发的补丁自动覆盖旧补丁
                for (int i = MountedBundles.Count - 1; i >= 0; i--)
                {
                    MountedBundle entry = MountedBundles[i];
                    if (entry.Bundle == null)
                    {
                        continue;
                    }

                    string resolvedPath = null;
                    if (!entry.ShortNameToAssetPath.TryGetValue(normalized, out resolvedPath) &&
                        !string.IsNullOrWhiteSpace(fileStem))
                    {
                        entry.ShortNameToAssetPath.TryGetValue(fileStem, out resolvedPath);
                    }

                    if (string.IsNullOrWhiteSpace(resolvedPath))
                    {
                        continue;
                    }

                    T asset = entry.Bundle.LoadAsset<T>(resolvedPath);
                    if (asset != null)
                    {
                        CachedAssets[cacheKey] = asset;
                        return asset;
                    }
                }
            }

            return Resources.Load<T>(normalized);
        }

        private static string StripExtension(string path)
        {
            if (string.IsNullOrWhiteSpace(path))
            {
                return string.Empty;
            }

            int slash = path.LastIndexOf('/');
            int dot = path.LastIndexOf('.');
            return dot > slash ? path.Substring(0, dot) : path;
        }
    }
}
