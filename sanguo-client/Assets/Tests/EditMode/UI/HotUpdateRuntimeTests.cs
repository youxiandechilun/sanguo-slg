using System;
using System.IO;
using NUnit.Framework;
using Sanguo.App.HotUpdate;
using UnityEngine;

namespace Sanguo.Tests.UI
{
    public sealed class HotUpdateRuntimeTests
    {
        [TearDown]
        public void TearDown()
        {
            HotUpdateAssetProvider.UnloadAll();
        }

        [Test]
        public void LoadStyleSheet_FallsBackToResources_ForAllRefinedPanels()
        {
            HotUpdateAssetProvider.UnloadAll();
            Assert.AreEqual(0, HotUpdateAssetProvider.LoadedBundleCount);

            string[] requiredSheets =
            {
                "SanguoLordGrowth",
                "SanguoMailPanel",
                "SanguoRecruitPanel",
                "SanguoCommercialPanel",
                "SanguoFormationPanel",
                "SanguoInventoryPanel",
                "SanguoTaskPanel",
                "SanguoLeaderboardPanel"
            };

            foreach (string sheetName in requiredSheets)
            {
                var sheet = HotUpdateAssetProvider.LoadStyleSheet(sheetName);
                Assert.IsNotNull(sheet, $"热更路由回退加载样式表失败: {sheetName}");
            }
        }

        [Test]
        public void ApplyLocalPatches_HandlesMissingAndEmptyDirectorySafely()
        {
            string missingDir = Path.Combine(Path.GetTempPath(), "sanguo_hotfix_missing_" + Guid.NewGuid().ToString("N"));
            HotUpdateApplyReport missingReport = HotUpdateRuntimeLoader.ApplyLocalPatches(missingDir, "3.7.0.100");
            Assert.IsNotNull(missingReport);
            Assert.AreEqual(0, missingReport.HotfixAssembliesLoadedCount);
            Assert.AreEqual(0, missingReport.AssetBundlesMountedCount);
            Assert.IsFalse(missingReport.EntryInvoked);

            string emptyDir = Path.Combine(Path.GetTempPath(), "sanguo_hotfix_empty_" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(emptyDir);
            try
            {
                HotUpdateApplyReport emptyReport = HotUpdateRuntimeLoader.ApplyLocalPatches(emptyDir, "3.7.0.100");
                Assert.IsNotNull(emptyReport);
                Assert.AreEqual(0, emptyReport.HotfixAssembliesLoadedCount);
                Assert.AreEqual(0, emptyReport.AssetBundlesMountedCount);
                Assert.IsFalse(emptyReport.EntryInvoked);
            }
            finally
            {
                if (Directory.Exists(emptyDir))
                {
                    Directory.Delete(emptyDir, true);
                }
            }
        }

        [Test]
        public void ApplyLocalPatches_LoadsHotfixDllBytes_AndInvokesRuntimeEntry()
        {
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
            string builtHotfixDll = Path.Combine(projectRoot, "Library", "ScriptAssemblies", "Sanguo.Hotfix.dll");
            Assert.IsTrue(File.Exists(builtHotfixDll), $"未找到独立热更程序集: {builtHotfixDll}");

            string tempDir = Path.Combine(Path.GetTempPath(), "sanguo_hotfix_dll_" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(tempDir);
            try
            {
                string bytesPath = Path.Combine(tempDir, "Sanguo.Hotfix.dll.bytes");
                File.Copy(builtHotfixDll, bytesPath, true);

                HotUpdateAssetProvider.ActiveHotfixTag = string.Empty;
                HotUpdateApplyReport report = HotUpdateRuntimeLoader.ApplyLocalPatches(tempDir, "3.7.0.101");

                Assert.AreEqual(1, report.HotfixAssembliesLoadedCount, "应成功动态加载 Sanguo.Hotfix.dll.bytes");
                Assert.IsTrue(report.EntryInvoked, "应自动反射调用 Sanguo.Hotfix.HotfixRuntimeEntry.Apply");
                StringAssert.Contains("3.7.0.101", report.EntryVersionTag);
                StringAssert.Contains("3.7.0.101", HotUpdateAssetProvider.ActiveHotfixTag);
            }
            finally
            {
                if (Directory.Exists(tempDir))
                {
                    Directory.Delete(tempDir, true);
                }
            }
        }
    }
}
