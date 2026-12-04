using System;
using System.IO;
using System.Linq;
using Sanguo.Core;
using UnityEditor;
using UnityEditor.Build;
using UnityEditor.Build.Reporting;
using UnityEngine;

namespace Sanguo.Editor.Build
{
    /// <summary>
    /// 跨平台一键构建管线：
    /// 同一套 UI Toolkit (1920x1080 自适应) + 统一 C# 业务逻辑，支持一键产出 Android APK 与 Windows 桌面端 (.exe)。
    /// </summary>
    public static class SanguoBuildPipeline
    {
        private static string[] EnabledScenes =>
            EditorBuildSettings.scenes.Where(s => s.enabled).Select(s => s.path).ToArray();

        [MenuItem("Sanguo/Build/Build Android APK (Release)")]
        public static void BuildAndroidApk()
        {
            string outDir = Path.GetFullPath(Path.Combine(Application.dataPath, "..", "Builds", "Android"));
            Directory.CreateDirectory(outDir);
            string apkPath = Path.Combine(outDir, "SanguoBaye.apk");

            PlayerSettings.defaultInterfaceOrientation = UIOrientation.AutoRotation;
            PlayerSettings.allowedAutorotateToLandscapeLeft = true;
            PlayerSettings.allowedAutorotateToLandscapeRight = true;
            PlayerSettings.allowedAutorotateToPortrait = false;
            PlayerSettings.allowedAutorotateToPortraitUpsideDown = false;

            // Android 使用 IL2CPP + HybridCLR 工业级全量热更新
            SanguoHotfixBuilder.InstallAndGenerateHybridClrForAndroid();

            var options = new BuildPlayerOptions
            {
                scenes = EnabledScenes,
                locationPathName = apkPath,
                target = BuildTarget.Android,
                options = BuildOptions.None
            };
            RunBuild(options, "Android APK");
        }

        [MenuItem("Sanguo/Build/Build Windows Desktop x64 (.exe)")]
        public static void BuildWindowsDesktop()
        {
            string outDir = Path.GetFullPath(Path.Combine(Application.dataPath, "..", "Builds", "Windows"));
            Directory.CreateDirectory(outDir);
            string exePath = Path.Combine(outDir, "SanguoBaye.exe");

            PlayerSettings.fullScreenMode = FullScreenMode.FullScreenWindow;
            PlayerSettings.defaultScreenWidth = 1920;
            PlayerSettings.defaultScreenHeight = 1080;
            PlayerSettings.resizableWindow = true;
            PlayerSettings.runInBackground = true;

            // Windows 桌面端使用 Mono 原生支持 Assembly.Load + AssetBundle 热更新，构建期间暂关闭 HybridCLR IL2CPP 钩子
            PlayerSettings.SetScriptingBackend(NamedBuildTarget.Standalone, ScriptingImplementation.Mono2x);
            bool prevHybridClr = SanguoHotfixBuilder.SetHybridClrEnabled(false);
            try
            {
                var options = new BuildPlayerOptions
                {
                    scenes = EnabledScenes,
                    locationPathName = exePath,
                    target = BuildTarget.StandaloneWindows64,
                    options = BuildOptions.None
                };
                RunBuild(options, "Windows Desktop x64");
            }
            finally
            {
                SanguoHotfixBuilder.SetHybridClrEnabled(prevHybridClr);
            }
        }

        [MenuItem("Sanguo/Build/Build Windows Desktop x64 (Dev)")]
        public static void BuildWindowsDesktopDev()
        {
            string customDir = Environment.GetEnvironmentVariable("SANGUO_BUILD_OUTPUT_DIR");
            string outDir = string.IsNullOrWhiteSpace(customDir)
                ? Path.GetFullPath(Path.Combine(Application.dataPath, "..", "Builds", "WindowsDev"))
                : Path.GetFullPath(customDir.Trim());
            Directory.CreateDirectory(outDir);
            string exePath = Path.Combine(outDir, "SanguoBaye.exe");

            PlayerSettings.fullScreenMode = FullScreenMode.Windowed;
            PlayerSettings.defaultScreenWidth = 1600;
            PlayerSettings.defaultScreenHeight = 900;
            PlayerSettings.resizableWindow = true;
            PlayerSettings.runInBackground = true;

            PlayerSettings.SetScriptingBackend(NamedBuildTarget.Standalone, ScriptingImplementation.Mono2x);
            bool prevHybridClr = SanguoHotfixBuilder.SetHybridClrEnabled(false);
            try
            {
                var options = new BuildPlayerOptions
                {
                    scenes = EnabledScenes,
                    locationPathName = exePath,
                    target = BuildTarget.StandaloneWindows64,
                    options = BuildOptions.Development
                };
                RunBuild(options, "Windows Desktop x64 (Dev)");
            }
            finally
            {
                SanguoHotfixBuilder.SetHybridClrEnabled(prevHybridClr);
            }
        }

        private static void RunBuild(BuildPlayerOptions options, string label)
        {
            if (options.scenes == null || options.scenes.Length == 0)
            {
                throw new InvalidOperationException("EditorBuildSettings 中没有启用任何场景");
            }
            const string resourceFolder = "Assets/Resources";
            const string endpointPath = resourceFolder + "/" + GameEnvironment.BuildEndpointResource + ".txt";
            string address = Environment.GetEnvironmentVariable("SANGUO_BUILD_API_BASE_URL");
            BuildReport report;
            if (string.IsNullOrWhiteSpace(address))
            {
                report = BuildPipeline.BuildPlayer(options);
            }
            else
            {
                var environment = GameEnvironment.Production(address.Trim());
                string absolutePath = Path.Combine(Application.dataPath, "Resources", GameEnvironment.BuildEndpointResource + ".txt");
                if (File.Exists(absolutePath) || File.Exists(absolutePath + ".meta"))
                    throw new InvalidOperationException($"构建入口资源路径已被占用，请检查 {absolutePath}");
                bool folderExists = AssetDatabase.IsValidFolder(resourceFolder);
                if (!folderExists) AssetDatabase.CreateFolder("Assets", "Resources");
                try
                {
                    File.WriteAllText(absolutePath, environment.HttpBase.AbsoluteUri);
                    AssetDatabase.ImportAsset(endpointPath, ImportAssetOptions.ForceSynchronousImport);
                    report = BuildPipeline.BuildPlayer(options);
                }
                finally
                {
                    AssetDatabase.DeleteAsset(endpointPath);
                    if (!folderExists && !Directory.EnumerateFileSystemEntries(Path.GetDirectoryName(absolutePath)).Any())
                        AssetDatabase.DeleteAsset(resourceFolder);
                }
            }
            if (report.summary.result != BuildResult.Succeeded)
            {
                throw new InvalidOperationException($"[{label}] 构建失败: {report.summary.result}");
            }
            Debug.Log($"[SanguoBuildPipeline] {label} 构建成功 -> {options.locationPathName} ({report.summary.totalSize / (1024 * 1024)} MB)");
        }
    }
}
