using System;
using Sanguo.App.HotUpdate;
using UnityEngine;

namespace Sanguo.Hotfix
{
    /// <summary>
    /// 全平台独立热更新 C# 入口（HybridCLR + Mono 通用）。
    /// 以后修改热更逻辑、活动规则或线上紧急修复时，只需更新本程序集并重新运行一键发补丁工具，
    /// 无需重新打包 Windows EXE 或 Android APK。
    /// </summary>
    public static class HotfixRuntimeEntry
    {
        public const string HotfixCodeVersion = "3.7.0.101";

        public static string Apply(string hotfixDir, string resVersion)
        {
            string tag = string.IsNullOrWhiteSpace(resVersion)
                ? $"hotfix-{HotfixCodeVersion}"
                : $"hotfix-{HotfixCodeVersion}@res-{resVersion}";

            HotUpdateAssetProvider.ActiveHotfixTag = tag;
            Debug.Log($"[Sanguo.Hotfix] 热更新代码入口已激活: {tag} (dir={hotfixDir})");
            return tag;
        }
    }
}
