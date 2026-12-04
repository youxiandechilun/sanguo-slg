using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Security.Cryptography;
using System.Text;
using UnityEditor;
using UnityEditor.Build;
using UnityEngine;

namespace Sanguo.Editor.Build
{
    /// <summary>
    /// 全平台一键热更新发包工具（Windows Mono + Android IL2CPP/HybridCLR 双端通用）：
    /// 1. 自动同步 HybridCLRSettings (v9.1.0)，将 Sanguo.Hotfix 注册为独立热更程序集；
    /// 2. 支持全自动命令行安装 HybridCLR (InstallerController) 与生成 Android AOT/MethodBridge；
    /// 3. 收集全部精修 UI 样式 (.uss)、字体 (.ttf/.otf) 与占位图/立绘 (.png/.jpg) 打包为 ui_patch.bundle；
    /// 4. 编译或提取 Sanguo.Hotfix.dll.bytes 及 Android AOT 补充元数据 (*.aot.dll.bytes)；
    /// 5. 自动生成带真实 SHA-256 的 manifest.json，直出到 sanguo-server/hotfix/{platform}/，服务端免重启立即生效！
    /// </summary>
    public static class SanguoHotfixBuilder
    {
        private const string HotfixAssemblyName = "Sanguo.Hotfix";
        private const string DefaultAppVersion = "3.7.0";
        private const string DefaultMinAppVersion = "3.7.0";
        private const string DefaultResVersion = "3.7.0.101";

        private static readonly string[] CoreAotMetadataDlls =
        {
            "mscorlib.dll",
            "System.dll",
            "System.Core.dll",
            "UnityEngine.CoreModule.dll"
        };

        [Serializable]
        private sealed class ManifestFileDto
        {
            public string app_version;
            public string min_app_version;
            public string res_version;
            public string package_url;
            public string[] release_notes;
            public List<ManifestBundleDto> bundles = new List<ManifestBundleDto>();
        }

        [Serializable]
        private sealed class ManifestBundleDto
        {
            public string name;
            public string kind;
            public string url;
            public string sha256;
            public long size_bytes;
        }

        [MenuItem("Sanguo/Hotfix/1. Configure HybridCLR Settings")]
        public static void ConfigureHybridClrSettings()
        {
            ConfigureHybridClrSettingsInternal(enableHybridClr: true);
        }

        [MenuItem("Sanguo/Hotfix/2. Install & Generate HybridCLR (Android IL2CPP)")]
        public static void InstallAndGenerateHybridClrForAndroid()
        {
            ConfigureHybridClrSettingsInternal(enableHybridClr: true);

            if (EditorUserBuildSettings.activeBuildTarget != BuildTarget.Android)
            {
                Debug.Log("[SanguoHotfixBuilder] 正在切换活动构建目标至 Android...");
                EditorUserBuildSettings.SwitchActiveBuildTarget(BuildTargetGroup.Android, BuildTarget.Android);
            }

            PlayerSettings.SetScriptingBackend(NamedBuildTarget.Android, ScriptingImplementation.IL2CPP);
            EditorUserBuildSettings.development = false;

            Type installerType = FindTypeInAssemblies("HybridCLR.Installer.InstallerController");
            if (installerType == null)
            {
                throw new InvalidOperationException("未找到 HybridCLR.Installer.InstallerController，请确认 com.code-philosophy.hybridclr 已正确安装。");
            }

            object installer = Activator.CreateInstance(installerType);
            MethodInfo hasInstalledMethod = installerType.GetMethod("HasInstalledHybridCLR", BindingFlags.Public | BindingFlags.Instance);
            bool hasInstalled = hasInstalledMethod != null && (bool)hasInstalledMethod.Invoke(installer, null);

            PropertyInfo pkgVerProp = installerType.GetProperty("PackageVersion", BindingFlags.Public | BindingFlags.Instance);
            PropertyInfo localVerProp = installerType.GetProperty("InstalledLibil2cppVersion", BindingFlags.Public | BindingFlags.Instance);
            string pkgVer = pkgVerProp?.GetValue(installer) as string;
            string localVer = localVerProp?.GetValue(installer) as string;

            if (!hasInstalled || !string.Equals(pkgVer, localVer, StringComparison.Ordinal))
            {
                Debug.Log($"[SanguoHotfixBuilder] 正在自动初始化 HybridCLR (Package={pkgVer}, Installed={localVer})...");
                MethodInfo installMethod = installerType.GetMethod("InstallDefaultHybridCLR", BindingFlags.Public | BindingFlags.Instance);
                if (installMethod == null)
                {
                    throw new InvalidOperationException("未找到 InstallerController.InstallDefaultHybridCLR 方法");
                }

                installMethod.Invoke(installer, null);
                Debug.Log("[SanguoHotfixBuilder] HybridCLR 本地 il2cpp_plus 安装完成！");
            }
            else
            {
                Debug.Log($"[SanguoHotfixBuilder] HybridCLR 已就绪 (v{localVer})");
            }

            Type prebuildType = FindTypeInAssemblies("HybridCLR.Commands.PrebuildCommand");
            MethodInfo genAllMethod = prebuildType?.GetMethod("GenerateAll", BindingFlags.Public | BindingFlags.Static);
            if (genAllMethod == null)
            {
                throw new InvalidOperationException("未找到 HybridCLR.Commands.PrebuildCommand.GenerateAll 方法");
            }

            Debug.Log("[SanguoHotfixBuilder] 正在执行 HybridCLR PrebuildCommand.GenerateAll() (Android IL2CPP)...");
            genAllMethod.Invoke(null, null);
            Debug.Log("[SanguoHotfixBuilder] HybridCLR GenerateAll 完成！");
        }

        [MenuItem("Sanguo/Hotfix/3. Build Windows Hotfix Patch (DLL + UI Bundle)")]
        public static void BuildWindowsHotfixPatch()
        {
            BuildHotfixForPlatform("windows", BuildTarget.StandaloneWindows64);
        }

        [MenuItem("Sanguo/Hotfix/4. Build Android Hotfix Patch (DLL + AOT + UI Bundle)")]
        public static void BuildAndroidHotfixPatch()
        {
            BuildHotfixForPlatform("android", BuildTarget.Android);
        }

        [MenuItem("Sanguo/Hotfix/5. Build All Platform Hotfix Patches (Windows + Android)")]
        public static void BuildAllHotfixPatches()
        {
            BuildWindowsHotfixPatch();
            BuildAndroidHotfixPatch();
        }

        /// <summary>
        /// 在构建管线中安全切换 HybridCLR 开关，返回切换前的状态以便恢复。
        /// </summary>
        public static bool SetHybridClrEnabled(bool enabled)
        {
            object settings = GetHybridClrSettingsInstance(out Type settingsType);
            if (settings == null || settingsType == null)
            {
                return false;
            }

            FieldInfo enableField = settingsType.GetField("enable", BindingFlags.Public | BindingFlags.Instance);
            if (enableField == null || enableField.FieldType != typeof(bool))
            {
                return false;
            }

            bool previous = (bool)enableField.GetValue(settings);
            if (previous != enabled)
            {
                enableField.SetValue(settings, enabled);
                SaveHybridClrSettings(settingsType);
                Debug.Log($"[SanguoHotfixBuilder] HybridCLRSettings.enable: {previous} -> {enabled}");
            }

            return previous;
        }

        public static void BuildHotfixForPlatform(string platformKey, BuildTarget buildTarget)
        {
            // 同步热更程序集清单，不强改当前 enable 状态
            ConfigureHybridClrSettingsInternal(enableHybridClr: null);

            string resVersion = Environment.GetEnvironmentVariable("SANGUO_HOTFIX_RES_VERSION");
            resVersion = string.IsNullOrWhiteSpace(resVersion) ? DefaultResVersion : resVersion.Trim();

            string outRoot = ResolveHotfixRootDirectory();
            string platformDir = Path.Combine(outRoot, platformKey);
            Directory.CreateDirectory(platformDir);

            // 清理旧补丁文件，保证清单与目录严格一致
            foreach (string oldFile in Directory.GetFiles(platformDir))
            {
                string ext = Path.GetExtension(oldFile);
                if (string.Equals(ext, ".bundle", StringComparison.OrdinalIgnoreCase) ||
                    oldFile.EndsWith(".dll.bytes", StringComparison.OrdinalIgnoreCase) ||
                    string.Equals(Path.GetFileName(oldFile), "manifest.json", StringComparison.OrdinalIgnoreCase))
                {
                    File.Delete(oldFile);
                }
            }

            var manifest = new ManifestFileDto
            {
                app_version = DefaultAppVersion,
                min_app_version = DefaultMinAppVersion,
                res_version = resVersion,
                package_url = string.Empty,
                release_notes = new[]
                {
                    $"[{platformKey.ToUpperInvariant()}] 资源热更包 v{resVersion}（HybridCLR C# 热更 + UI AssetBundle）",
                    "支持免重装客户端直接热更新全部精修 UI 样式、占位图贴图与热更逻辑代码",
                    "下载并完成 SHA-256 完整性校验后立即生效"
                }
            };

            // 1. 打包全量 UI 样式/字体/占位图 AssetBundle
            string uiBundlePath = BuildUiAssetBundle(platformDir, buildTarget);
            if (!string.IsNullOrEmpty(uiBundlePath) && File.Exists(uiBundlePath))
            {
                AddBundleEntry(manifest, platformKey, uiBundlePath, "bundle");
            }

            // 2. 编译或提取 Sanguo.Hotfix.dll.bytes
            TryCompileHybridClrHotfixDll(buildTarget);
            string hotfixDllSource = ResolveHotfixDllSource(buildTarget);
            if (!string.IsNullOrEmpty(hotfixDllSource) && File.Exists(hotfixDllSource))
            {
                string destHotfixPath = Path.Combine(platformDir, $"{HotfixAssemblyName}.dll.bytes");
                File.Copy(hotfixDllSource, destHotfixPath, true);
                AddBundleEntry(manifest, platformKey, destHotfixPath, "dll");
            }
            else
            {
                Debug.LogWarning($"[SanguoHotfixBuilder] 未找到 {HotfixAssemblyName}.dll（已跳过 DLL 补丁）");
            }

            // 3. 若 HybridCLR 已生成该平台的 AOT 裁剪元数据，一并打入热更清单
            string aotDir = ResolveHybridClrAotDirectory(buildTarget);
            if (!string.IsNullOrEmpty(aotDir) && Directory.Exists(aotDir))
            {
                foreach (string dllName in CoreAotMetadataDlls)
                {
                    string src = Path.Combine(aotDir, dllName);
                    if (!File.Exists(src))
                    {
                        continue;
                    }

                    string outName = Path.GetFileNameWithoutExtension(dllName) + ".aot.dll.bytes";
                    string dst = Path.Combine(platformDir, outName);
                    File.Copy(src, dst, true);
                    AddBundleEntry(manifest, platformKey, dst, "aot");
                }
            }

            string manifestJson = JsonUtility.ToJson(manifest, true);
            string manifestPath = Path.Combine(platformDir, "manifest.json");
            File.WriteAllText(manifestPath, manifestJson, new UTF8Encoding(false));

            Debug.Log($"[SanguoHotfixBuilder] [{platformKey}] 热更补丁发包成功 -> {platformDir} (共 {manifest.bundles.Count} 个文件, res={resVersion})");
        }

        private static string BuildUiAssetBundle(string platformOutDir, BuildTarget buildTarget)
        {
            List<string> assetPaths = CollectUiHotfixAssets();
            if (assetPaths.Count == 0)
            {
                Debug.LogWarning("[SanguoHotfixBuilder] 未收集到可打包的 UI 热更资源");
                return null;
            }

            string tempDir = Path.Combine(Path.GetFullPath(Path.Combine(Application.dataPath, "..", "Temp")), $"HotfixBundle_{buildTarget}");
            if (Directory.Exists(tempDir))
            {
                Directory.Delete(tempDir, true);
            }

            Directory.CreateDirectory(tempDir);

            const string bundleFileName = "ui_patch.bundle";
            var builds = new[]
            {
                new AssetBundleBuild
                {
                    assetBundleName = bundleFileName,
                    assetNames = assetPaths.ToArray()
                }
            };

            AssetBundleManifest abManifest = BuildPipeline.BuildAssetBundles(
                tempDir,
                builds,
                BuildAssetBundleOptions.ChunkBasedCompression | BuildAssetBundleOptions.ForceRebuildAssetBundle,
                buildTarget);

            if (abManifest == null)
            {
                throw new InvalidOperationException($"[SanguoHotfixBuilder] BuildAssetBundles 失败 (target={buildTarget})");
            }

            string builtBundlePath = Path.Combine(tempDir, bundleFileName);
            if (!File.Exists(builtBundlePath))
            {
                throw new FileNotFoundException($"[SanguoHotfixBuilder] 未找到生成的 AssetBundle: {builtBundlePath}");
            }

            string finalPath = Path.Combine(platformOutDir, bundleFileName);
            File.Copy(builtBundlePath, finalPath, true);
            Debug.Log($"[SanguoHotfixBuilder] 已打包 {bundleFileName} ({new FileInfo(finalPath).Length / 1024.0:F1} KB, 含 {assetPaths.Count} 个 UI 资源)");
            return finalPath;
        }

        private static List<string> CollectUiHotfixAssets()
        {
            var collected = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            string[] roots = { "Assets/UI" };
            string[] allowedExts = { ".uss", ".ttf", ".otf", ".png", ".jpg", ".jpeg" };

            foreach (string root in roots)
            {
                if (!AssetDatabase.IsValidFolder(root))
                {
                    continue;
                }

                string[] guids = AssetDatabase.FindAssets(string.Empty, new[] { root });
                foreach (string guid in guids)
                {
                    string assetPath = AssetDatabase.GUIDToAssetPath(guid);
                    if (string.IsNullOrWhiteSpace(assetPath) || AssetDatabase.IsValidFolder(assetPath))
                    {
                        continue;
                    }

                    if (assetPath.IndexOf("/Resources/", StringComparison.OrdinalIgnoreCase) < 0)
                    {
                        continue;
                    }

                    string ext = Path.GetExtension(assetPath);
                    if (allowedExts.Any(e => string.Equals(e, ext, StringComparison.OrdinalIgnoreCase)))
                    {
                        collected.Add(assetPath);
                    }
                }
            }

            return collected.OrderBy(p => p, StringComparer.OrdinalIgnoreCase).ToList();
        }

        private static bool ConfigureHybridClrSettingsInternal(bool? enableHybridClr)
        {
            try
            {
                object settings = GetHybridClrSettingsInstance(out Type settingsType);
                if (settings == null || settingsType == null)
                {
                    Debug.Log("[SanguoHotfixBuilder] 未检测到 HybridCLRSettings，跳过设置写入");
                    return false;
                }

                if (enableHybridClr.HasValue)
                {
                    FieldInfo enableField = settingsType.GetField("enable", BindingFlags.Public | BindingFlags.Instance);
                    if (enableField != null && enableField.FieldType == typeof(bool))
                    {
                        enableField.SetValue(settings, enableHybridClr.Value);
                    }
                }

                FieldInfo hotAssembliesField = settingsType.GetField("hotUpdateAssemblies", BindingFlags.Public | BindingFlags.Instance);
                if (hotAssembliesField != null && hotAssembliesField.FieldType == typeof(string[]))
                {
                    string[] current = hotAssembliesField.GetValue(settings) as string[] ?? Array.Empty<string>();
                    if (!current.Any(a => string.Equals(a, HotfixAssemblyName, StringComparison.Ordinal)))
                    {
                        var updated = current.ToList();
                        updated.Add(HotfixAssemblyName);
                        hotAssembliesField.SetValue(settings, updated.ToArray());
                    }
                }

                SaveHybridClrSettings(settingsType);
                Debug.Log($"[SanguoHotfixBuilder] 已同步 HybridCLRSettings (hotUpdateAssemblies 包含 {HotfixAssemblyName})");
                return true;
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[SanguoHotfixBuilder] 同步 HybridCLRSettings 警告: {ex.InnerException?.Message ?? ex.Message}");
                return false;
            }
        }

        private static object GetHybridClrSettingsInstance(out Type settingsType)
        {
            settingsType = FindTypeInAssemblies("HybridCLR.Settings.HybridCLRSettings")
                           ?? FindTypeInAssemblies("HybridCLR.Editor.Settings.HybridCLRSettings");
            if (settingsType == null)
            {
                return null;
            }

            PropertyInfo prop = settingsType.GetProperty("instance", BindingFlags.Public | BindingFlags.Static | BindingFlags.FlattenHierarchy)
                                ?? settingsType.GetProperty("Instance", BindingFlags.Public | BindingFlags.Static | BindingFlags.FlattenHierarchy);
            return prop?.GetValue(null);
        }

        private static void SaveHybridClrSettings(Type settingsType)
        {
            MethodInfo saveMethod = settingsType.GetMethod("Save", BindingFlags.Public | BindingFlags.Static, null, Type.EmptyTypes, null);
            saveMethod?.Invoke(null, null);
        }

        private static void TryCompileHybridClrHotfixDll(BuildTarget target)
        {
            try
            {
                Type compileCmdType = FindTypeInAssemblies("HybridCLR.Commands.CompileDllCommand")
                                      ?? FindTypeInAssemblies("HybridCLR.Editor.Commands.CompileDllCommand");
                MethodInfo compileMethod = compileCmdType?.GetMethod(
                    "CompileDll",
                    BindingFlags.Public | BindingFlags.Static,
                    null,
                    new[] { typeof(BuildTarget), typeof(bool) },
                    null);

                if (compileMethod != null)
                {
                    compileMethod.Invoke(null, new object[] { target, false });
                    Debug.Log($"[SanguoHotfixBuilder] 已调用 HybridCLR CompileDll({target}, release)");
                }
            }
            catch (Exception ex)
            {
                Debug.LogWarning($"[SanguoHotfixBuilder] HybridCLR CompileDll({target}) 回退至 ScriptAssemblies: {ex.InnerException?.Message ?? ex.Message}");
            }
        }

        private static string ResolveHotfixDllSource(BuildTarget target)
        {
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
            string[] candidates =
            {
                InvokeSettingsUtilDir("GetHotUpdateDllsOutputDirByTarget", target),
                Path.Combine(projectRoot, "Library", "HybridCLR", "HotUpdateDlls", target.ToString()),
                Path.Combine(projectRoot, "HybridCLRData", "HotUpdateDlls", target.ToString()),
                Path.Combine(projectRoot, "Library", "ScriptAssemblies")
            };

            foreach (string dir in candidates)
            {
                if (string.IsNullOrWhiteSpace(dir))
                {
                    continue;
                }

                string candidate = Path.Combine(dir, $"{HotfixAssemblyName}.dll");
                if (File.Exists(candidate))
                {
                    return candidate;
                }
            }

            return null;
        }

        private static string ResolveHybridClrAotDirectory(BuildTarget target)
        {
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
            string[] candidates =
            {
                InvokeSettingsUtilDir("GetAssembliesPostIl2CppStripDir", target),
                Path.Combine(projectRoot, "Library", "HybridCLR", "AssembliesPostIl2CppStrip", target.ToString()),
                Path.Combine(projectRoot, "HybridCLRData", "AssembliesPostIl2CppStrip", target.ToString())
            };

            foreach (string dir in candidates)
            {
                if (!string.IsNullOrWhiteSpace(dir) && Directory.Exists(dir))
                {
                    return dir;
                }
            }

            return null;
        }

        private static string InvokeSettingsUtilDir(string methodName, BuildTarget target)
        {
            try
            {
                Type utilType = FindTypeInAssemblies("HybridCLR.SettingsUtil");
                MethodInfo m = utilType?.GetMethod(
                    methodName,
                    BindingFlags.Public | BindingFlags.Static,
                    null,
                    new[] { typeof(BuildTarget) },
                    null);
                return m?.Invoke(null, new object[] { target }) as string;
            }
            catch
            {
                return null;
            }
        }

        private static string ResolveHotfixRootDirectory()
        {
            string custom = Environment.GetEnvironmentVariable("SANGUO_HOTFIX_OUT_DIR");
            if (!string.IsNullOrWhiteSpace(custom))
            {
                return Path.GetFullPath(custom.Trim());
            }

            return Path.GetFullPath(Path.Combine(Application.dataPath, "..", "..", "sanguo-server", "hotfix"));
        }

        private static void AddBundleEntry(ManifestFileDto manifest, string platformKey, string filePath, string kind)
        {
            byte[] data = File.ReadAllBytes(filePath);
            string fileName = Path.GetFileName(filePath);
            manifest.bundles.Add(new ManifestBundleDto
            {
                name = fileName,
                kind = kind,
                url = $"/api/game/v1/client.patch/{platformKey}/{fileName}",
                sha256 = ComputeSha256Hex(data),
                size_bytes = data.LongLength
            });
        }

        private static string ComputeSha256Hex(byte[] data)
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

        private static Type FindTypeInAssemblies(string fullTypeName)
        {
            Assembly[] assemblies = AppDomain.CurrentDomain.GetAssemblies();
            for (int i = 0; i < assemblies.Length; i++)
            {
                Type t = assemblies[i].GetType(fullTypeName, false);
                if (t != null)
                {
                    return t;
                }
            }

            return null;
        }
    }
}
