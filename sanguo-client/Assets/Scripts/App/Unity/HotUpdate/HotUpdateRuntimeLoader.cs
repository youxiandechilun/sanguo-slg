using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Security.Cryptography;
using System.Text;
using UnityEngine;

namespace Sanguo.App.HotUpdate
{
    public sealed class HotUpdateApplyReport
    {
        public string ResVersion = string.Empty;
        public string HotfixDirectory = string.Empty;
        public int AotMetadataLoadedCount;
        public int HotfixAssembliesLoadedCount;
        public int AssetBundlesMountedCount;
        public bool EntryInvoked;
        public string EntryVersionTag = string.Empty;
        public DateTime AppliedAtUtc = DateTime.UtcNow;
        public readonly List<string> Warnings = new List<string>();

        public string BuildSummary()
        {
            return $"AOT元数据:{AotMetadataLoadedCount}, 热更代码:{HotfixAssembliesLoadedCount}, 资源包:{AssetBundlesMountedCount}" +
                   (EntryInvoked && !string.IsNullOrWhiteSpace(EntryVersionTag) ? $" ({EntryVersionTag})" : string.Empty);
        }
    }

    /// <summary>
    /// 全平台工业级热更新装载器（支持 HybridCLR IL2CPP + Windows Mono + AssetBundle）：
    /// 1. 优先为 IL2CPP/HybridCLR 补充 AOT 泛型元数据 (*.aot.dll.bytes)；
    /// 2. 动态装载热更 C# 程序集 (Sanguo.Hotfix.dll.bytes / *.hotfix.dll.bytes) 并调用入口 HotfixRuntimeEntry.Apply；
    /// 3. 挂载本地热更 AssetBundle (*.bundle) 至 HotUpdateAssetProvider，实现 UI/贴图/配置免重装秒更。
    /// </summary>
    public static class HotUpdateRuntimeLoader
    {
        private const string HotfixEntryTypeName = "Sanguo.Hotfix.HotfixRuntimeEntry";
        private static readonly HashSet<string> LoadedAotHashes = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        private static readonly Dictionary<string, Assembly> LoadedHotfixAssembliesByHash =
            new Dictionary<string, Assembly>(StringComparer.OrdinalIgnoreCase);

        public static HotUpdateApplyReport LastReport { get; private set; } = new HotUpdateApplyReport();

        /// <summary>
        /// 扫描并装载指定本地热更目录下的全部 AOT 元数据、热更 DLL 与 AssetBundle。
        /// </summary>
        public static HotUpdateApplyReport ApplyLocalPatches(string hotfixDir, string resVersion)
        {
            var report = new HotUpdateApplyReport
            {
                ResVersion = resVersion ?? string.Empty,
                HotfixDirectory = hotfixDir ?? string.Empty,
                AppliedAtUtc = DateTime.UtcNow
            };

            if (string.IsNullOrWhiteSpace(hotfixDir) || !Directory.Exists(hotfixDir))
            {
                LastReport = report;
                return report;
            }

            // 1. 装载 AOT 补充元数据（IL2CPP + HybridCLR 平台生效，Mono/EditMode 安全跳过）
            List<string> aotFiles = CollectFiles(hotfixDir, "*.aot.dll.bytes");
            string aotSubDir = Path.Combine(hotfixDir, "aot");
            if (Directory.Exists(aotSubDir))
            {
                aotFiles.AddRange(CollectFiles(aotSubDir, "*.dll.bytes"));
            }

            if (aotFiles.Count > 0)
            {
                LoadAotMetadataFiles(aotFiles, report);
            }

            // 2. 装载热更 C# 程序集 DLL
            List<string> dllFiles = CollectFiles(hotfixDir, "*.hotfix.dll.bytes");
            string primaryHotfixDll = Path.Combine(hotfixDir, "Sanguo.Hotfix.dll.bytes");
            if (File.Exists(primaryHotfixDll) &&
                !dllFiles.Any(p => string.Equals(p, primaryHotfixDll, StringComparison.OrdinalIgnoreCase)))
            {
                dllFiles.Insert(0, primaryHotfixDll);
            }

            for (int i = 0; i < dllFiles.Count; i++)
            {
                LoadHotfixAssemblyFile(dllFiles[i], hotfixDir, resVersion, report);
            }

            // 3. 挂载热更 AssetBundle（USS / Texture2D / UXML / Config）
            List<string> bundleFiles = CollectFiles(hotfixDir, "*.bundle");
            for (int i = 0; i < bundleFiles.Count; i++)
            {
                if (HotUpdateAssetProvider.MountBundleFile(bundleFiles[i]))
                {
                    report.AssetBundlesMountedCount++;
                }
                else
                {
                    report.Warnings.Add($"挂载资源包失败: {Path.GetFileName(bundleFiles[i])}");
                }
            }

            LastReport = report;
            Debug.Log($"[HotUpdateRuntimeLoader] 热更新装载完成 (res={report.ResVersion}) -> {report.BuildSummary()}");
            return report;
        }

        private static List<string> CollectFiles(string dir, string pattern)
        {
            try
            {
                return Directory.GetFiles(dir, pattern, SearchOption.TopDirectoryOnly)
                    .OrderBy(p => p, StringComparer.OrdinalIgnoreCase)
                    .ToList();
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[HotUpdateRuntimeLoader] 枚举目录失败 ({dir}/{pattern}): {ex.Message}");
                return new List<string>();
            }
        }

        private static void LoadAotMetadataFiles(List<string> aotFiles, HotUpdateApplyReport report)
        {
            MethodInfo loadAotMethod = FindHybridClrLoadMetadataMethod(out Type modeEnumType);
            if (loadAotMethod == null || modeEnumType == null)
            {
                // 当前处于非 HybridCLR 运行时（例如 EditMode 或 Mono），安全跳过
                return;
            }

            object superSetMode = Enum.ToObject(modeEnumType, 1); // HomologousImageMode.SuperSet = 1

            for (int i = 0; i < aotFiles.Count; i++)
            {
                string file = aotFiles[i];
                try
                {
                    byte[] dllBytes = File.ReadAllBytes(file);
                    if (dllBytes == null || dllBytes.Length == 0)
                    {
                        continue;
                    }

                    string hash = ComputeSha256(dllBytes);
                    if (LoadedAotHashes.Contains(hash))
                    {
                        report.AotMetadataLoadedCount++;
                        continue;
                    }

                    object err = loadAotMethod.Invoke(null, new[] { (object)dllBytes, superSetMode });
                    LoadedAotHashes.Add(hash);
                    report.AotMetadataLoadedCount++;
                    Debug.Log($"[HotUpdateRuntimeLoader] 已加载 AOT 元数据: {Path.GetFileName(file)} -> {err}");
                }
                catch (Exception ex)
                {
                    string msg = $"加载 AOT 元数据异常 ({Path.GetFileName(file)}): {ex.InnerException?.Message ?? ex.Message}";
                    report.Warnings.Add(msg);
                    Debug.LogWarning($"[HotUpdateRuntimeLoader] {msg}");
                }
            }
        }

        private static MethodInfo FindHybridClrLoadMetadataMethod(out Type modeEnumType)
        {
            modeEnumType = null;
            try
            {
                Type runtimeApiType = null;
                Assembly[] assemblies = AppDomain.CurrentDomain.GetAssemblies();
                for (int i = 0; i < assemblies.Length; i++)
                {
                    runtimeApiType = assemblies[i].GetType("HybridCLR.RuntimeApi", false);
                    if (runtimeApiType != null)
                    {
                        break;
                    }
                }

                if (runtimeApiType == null)
                {
                    return null;
                }

                MethodInfo[] methods = runtimeApiType.GetMethods(BindingFlags.Public | BindingFlags.Static);
                for (int i = 0; i < methods.Length; i++)
                {
                    MethodInfo m = methods[i];
                    if (!string.Equals(m.Name, "LoadMetadataForAOTAssembly", StringComparison.Ordinal))
                    {
                        continue;
                    }

                    ParameterInfo[] parameters = m.GetParameters();
                    if (parameters.Length == 2 && parameters[0].ParameterType == typeof(byte[]) && parameters[1].ParameterType.IsEnum)
                    {
                        modeEnumType = parameters[1].ParameterType;
                        return m;
                    }
                }
            }
            catch
            {
                // 反射探测失败时静默返回 null
            }

            return null;
        }

        private static void LoadHotfixAssemblyFile(string filePath, string hotfixDir, string resVersion, HotUpdateApplyReport report)
        {
            try
            {
                byte[] dllBytes = File.ReadAllBytes(filePath);
                if (dllBytes == null || dllBytes.Length < 64)
                {
                    report.Warnings.Add($"跳过无效热更程序集（体积过小）: {Path.GetFileName(filePath)}");
                    return;
                }

                string hash = ComputeSha256(dllBytes);
                if (!LoadedHotfixAssembliesByHash.TryGetValue(hash, out Assembly asm) || asm == null)
                {
                    asm = Assembly.Load(dllBytes);
                    if (asm == null)
                    {
                        report.Warnings.Add($"Assembly.Load 返回 null: {Path.GetFileName(filePath)}");
                        return;
                    }

                    LoadedHotfixAssembliesByHash[hash] = asm;
                }

                report.HotfixAssembliesLoadedCount++;
                InvokeHotfixEntryIfPresent(asm, hotfixDir, resVersion, report);
            }
            catch (Exception ex)
            {
                string msg = $"加载热更 DLL 异常 ({Path.GetFileName(filePath)}): {ex.InnerException?.Message ?? ex.Message}";
                report.Warnings.Add(msg);
                Debug.LogWarning($"[HotUpdateRuntimeLoader] {msg}");
            }
        }

        private static void InvokeHotfixEntryIfPresent(Assembly asm, string hotfixDir, string resVersion, HotUpdateApplyReport report)
        {
            Type entryType = asm.GetType(HotfixEntryTypeName, false);
            if (entryType == null)
            {
                return;
            }

            MethodInfo applyTwoArgs = entryType.GetMethod(
                "Apply",
                BindingFlags.Public | BindingFlags.Static,
                null,
                new[] { typeof(string), typeof(string) },
                null);

            if (applyTwoArgs != null)
            {
                object ret = applyTwoArgs.Invoke(null, new object[] { hotfixDir, resVersion ?? string.Empty });
                report.EntryInvoked = true;
                report.EntryVersionTag = ret as string ?? resVersion ?? string.Empty;
                return;
            }

            MethodInfo applyNoArgs = entryType.GetMethod(
                "Apply",
                BindingFlags.Public | BindingFlags.Static,
                null,
                Type.EmptyTypes,
                null);

            if (applyNoArgs != null)
            {
                object ret = applyNoArgs.Invoke(null, null);
                report.EntryInvoked = true;
                report.EntryVersionTag = ret as string ?? resVersion ?? string.Empty;
            }
        }

        private static string ComputeSha256(byte[] data)
        {
            using var sha = SHA256.Create();
            byte[] hash = sha.ComputeHash(data ?? Array.Empty<byte>());
            var sb = new StringBuilder(hash.Length * 2);
            for (int i = 0; i < hash.Length; i++)
            {
                sb.Append(hash[i].ToString("x2"));
            }

            return sb.ToString();
        }
    }
}
