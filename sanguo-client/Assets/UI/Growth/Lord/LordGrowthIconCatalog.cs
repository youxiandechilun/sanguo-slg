using System;
using System.Collections.Generic;

namespace Sanguo.UI.Growth.Lord
{
    /// <summary>
    /// 主公养成（全 17 板块）统一分组元数据与占位图标映射表。
    /// 说明：所有模块圆标、子项图标、消耗道具图标均通过本表映射到 SanguoLordGrowth.uss 的
    /// 「统一占位图标资源区（PLACEHOLDER ICONS）」，后期美术出正式资源后只需按表替换对应贴图即可全局生效。
    /// </summary>
    internal static class LordGrowthIconCatalog
    {
        public readonly struct ModuleGroupMeta
        {
            public string Key { get; }
            public string Title { get; }
            public int[] ModuleIds { get; }

            public ModuleGroupMeta(string key, string title, params int[] moduleIds)
            {
                Key = key;
                Title = title;
                ModuleIds = moduleIds;
            }
        }

        /// <summary>主公全部 16 个养成模块的四大体系分组（红颜已独立至「后宫佳丽」界面）。</summary>
        public static readonly ModuleGroupMeta[] Groups =
        {
            new ModuleGroupMeta("relic", "一、神物军威（核心养成）", 18, 17, 28, 29),
            new ModuleGroupMeta("army", "二、军政武备（全军强化）", 13, 14, 15, 16, 24),
            new ModuleGroupMeta("hero", "三、名士图鉴（幕僚列传）", 19, 21, 22),
            new ModuleGroupMeta("vault", "四、官爵藏宝（尊荣收藏）", 23, 30, 31, 32)
        };

        /// <summary>按预览页核心高频顺序排列的推荐显示优先级（共 16 项主公养成）。</summary>
        public static readonly int[] PreferredOrder =
        {
            18, 17, 28, 29,
            13, 14, 15, 16,
            19, 21, 22,
            23, 24, 30, 31, 32
        };

        /// <summary>各模块对应的统一占位图标 USS 类名（所有贴图均指向项目占位图，后期可集中替换）。</summary>
        public static string GetModuleIconClass(int moduleId) => moduleId switch
        {
            13 => "lord-ic-barracks",
            14 => "lord-ic-elite",
            15 => "lord-ic-siege",
            16 => "lord-ic-formation",
            17 => "lord-ic-mount",
            18 => "lord-ic-treasure",
            19 => "lord-ic-advisor",
            20 => "lord-ic-residence",
            21 => "lord-ic-codex",
            22 => "lord-ic-biography",
            23 => "lord-ic-nobility",
            24 => "lord-ic-academy",
            28 => "lord-ic-equipment",
            29 => "lord-ic-banner",
            30 => "lord-ic-soul",
            31 => "lord-ic-artifact",
            32 => "lord-ic-antique",
            _ => "lord-ic-barracks"
        };

        /// <summary>子项条目占位图标 USS 类名（四兵营、十二件装备部位等细分占位映射）。</summary>
        public static string GetOptionIconClass(int moduleId, string optionKey)
        {
            if (string.IsNullOrEmpty(optionKey))
                return GetModuleIconClass(moduleId);

            if (moduleId == 13)
            {
                return optionKey switch
                {
                    "spear" => "lord-ic-spear",
                    "cav" => "lord-ic-cav",
                    "archer" => "lord-ic-archer",
                    "shield" => "lord-ic-shield",
                    _ => "lord-ic-barracks"
                };
            }

            if (moduleId == 28)
            {
                if (optionKey.IndexOf("crown", StringComparison.OrdinalIgnoreCase) >= 0
                    || optionKey.IndexOf("face", StringComparison.OrdinalIgnoreCase) >= 0)
                    return "lord-ic-eq-helm";
                if (optionKey.IndexOf("boot", StringComparison.OrdinalIgnoreCase) >= 0
                    || optionKey.IndexOf("greave", StringComparison.OrdinalIgnoreCase) >= 0)
                    return "lord-ic-eq-boots";
                if (optionKey.IndexOf("bracer", StringComparison.OrdinalIgnoreCase) >= 0
                    || optionKey.IndexOf("gauntlet", StringComparison.OrdinalIgnoreCase) >= 0)
                    return "lord-ic-eq-weapon";
                return "lord-ic-eq-armor";
            }

            return GetModuleIconClass(moduleId);
        }

        /// <summary>消耗道具占位图标 USS 类名（按道具名称关键词归类到统一占位贴图）。</summary>
        public static string GetCostIconClass(string itemName)
        {
            if (string.IsNullOrWhiteSpace(itemName))
                return "lord-cost-ic-default";
            if (itemName.IndexOf("铜钱", StringComparison.Ordinal) >= 0 || itemName.IndexOf("银", StringComparison.Ordinal) >= 0)
                return "lord-cost-ic-coin";
            if (itemName.IndexOf("元宝", StringComparison.Ordinal) >= 0 || itemName.IndexOf("金", StringComparison.Ordinal) >= 0)
                return "lord-cost-ic-ingot";
            if (itemName.IndexOf("令", StringComparison.Ordinal) >= 0 || itemName.IndexOf("符", StringComparison.Ordinal) >= 0)
                return "lord-cost-ic-token";
            if (itemName.IndexOf("书", StringComparison.Ordinal) >= 0 || itemName.IndexOf("卷", StringComparison.Ordinal) >= 0 || itemName.IndexOf("简", StringComparison.Ordinal) >= 0)
                return "lord-cost-ic-book";
            return "lord-cost-ic-default";
        }

        /// <summary>根据模块类型决定主面板顶部条目区的呈现布局风格。</summary>
        public static string GetModuleLayoutKind(int moduleId) => moduleId switch
        {
            28 => "equip",        // 12 部位主公装备紧凑格槽
            31 or 32 => "vault",  // 神器 / 古物收藏典藏卡片网格
            22 => "bonds",        // 名将列传共鸣列表风格
            18 or 17 or 29 or 23 => "evo", // 珍宝 / 坐骑 / 军旗 / 官爵演化链（带绿色/灰色大箭头与「技」角标）
            _ => "multi"          // 四兵营 / 特种兵 / 攻城军械 / 军阵 / 军师 / 红颜 / 太学院 / 炼魂
        };

        /// <summary>将模块列表按分组查表时的快捷辅助索引。</summary>
        public static Dictionary<int, int> BuildOrderMap()
        {
            var map = new Dictionary<int, int>(PreferredOrder.Length);
            for (int i = 0; i < PreferredOrder.Length; i++)
                map[PreferredOrder[i]] = i;
            return map;
        }
    }
}
