using System;

namespace Sanguo.Domains.Growth
{
    /// <summary>
    /// v3.6 武将自带装备/灵玉/神器/将印随升级与进阶演进的外观视觉阶位。
    /// 与服务端 configs/growth_details.json、gem_catalog.json、hero_growth.json 严格一致。
    /// </summary>
    public readonly struct InnateAppearanceTier
    {
        public InnateAppearanceTier(int tier, string name, string iconSuffix, string frameStyle, int vfxTier)
        {
            Tier = tier;
            Name = name ?? string.Empty;
            IconSuffix = iconSuffix ?? string.Empty;
            FrameStyle = frameStyle ?? string.Empty;
            VfxTier = vfxTier;
        }

        public int Tier { get; }
        public string Name { get; }
        public string IconSuffix { get; }
        public string FrameStyle { get; }
        public int VfxTier { get; }
    }

    public static class InnateAppearanceResolver
    {
        public static InnateAppearanceTier ResolveEquipment(string quality) => quality switch
        {
            "green"  => new InnateAppearanceTier(2, "精钢军备", "t2_green",  "jade",    0),
            "blue"   => new InnateAppearanceTier(3, "玄铁虎贲", "t3_blue",   "azure",   1),
            "purple" => new InnateAppearanceTier(4, "紫金流云", "t4_purple", "violet",  1),
            "orange" => new InnateAppearanceTier(5, "炎阳龙鳞", "t5_orange", "amber",   2),
            "red"    => new InnateAppearanceTier(6, "赤霄无双", "t6_red",    "crimson", 3),
            "mythic" => new InnateAppearanceTier(7, "乾坤神话", "t7_mythic", "mythic",  4),
            _        => new InnateAppearanceTier(1, "凡铁素装", "t1_white",  "iron",    0)
        };

        public static InnateAppearanceTier ResolveGem(int level)
        {
            if (level >= 26) return new InnateAppearanceTier(6, "仙魄帝玉", "jade_t6", "mythic", 5);
            if (level >= 21) return new InnateAppearanceTier(5, "天曜圣玉", "jade_t5", "crimson", 4);
            if (level >= 16) return new InnateAppearanceTier(4, "玄纹神玉", "jade_t4", "amber", 3);
            if (level >= 11) return new InnateAppearanceTier(3, "华彩宝玉", "jade_t3", "violet", 2);
            if (level >= 6)  return new InnateAppearanceTier(2, "琢光灵玉", "jade_t2", "azure", 1);
            return new InnateAppearanceTier(1, "璞玉原石", "jade_t1", "iron", 0);
        }

        public static InnateAppearanceTier ResolveWeapon(int rank)
        {
            if (rank >= 16) return new InnateAppearanceTier(5, "九霄神威", "wp_t5", "mythic", 4);
            if (rank >= 11) return new InnateAppearanceTier(4, "赤霄圣器", "wp_t4", "crimson", 3);
            if (rank >= 6)  return new InnateAppearanceTier(3, "流霜灵兵", "wp_t3", "violet", 2);
            if (rank >= 1)  return new InnateAppearanceTier(2, "百炼玄锋", "wp_t2", "azure", 1);
            return new InnateAppearanceTier(1, "初铸胚刃", "wp_t1", "iron", 0);
        }

        public static InnateAppearanceTier ResolveSeal(int rank) => Math.Max(1, rank) switch
        {
            2 => new InnateAppearanceTier(2, "青铜虎符", "seal_t2", "azure", 1),
            3 => new InnateAppearanceTier(3, "鎏银将印", "seal_t3", "violet", 2),
            4 => new InnateAppearanceTier(4, "赤金帅印", "seal_t4", "amber", 3),
            >= 5 => new InnateAppearanceTier(5, "传国龙玺", "seal_t5", "mythic", 4),
            _ => new InnateAppearanceTier(1, "玄铁兵符", "seal_t1", "iron", 0)
        };
    }
}
