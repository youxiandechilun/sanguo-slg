using System;

namespace Sanguo.Domains.Growth
{
    /// <summary>
    /// v3.7 武将自带装备/灵玉/神器/将印随 36 阶 × 10 级（共 360 级）演进的外观视觉阶位。
    /// 与服务端 configs/growth_details.json、gem_catalog.json、hero_growth.json 严格一致。
    /// </summary>
    public readonly struct InnateAppearanceTier
    {
        public InnateAppearanceTier(int stage, int subLevel, string name, string iconSuffix, string frameStyle, int vfxTier)
        {
            Tier = stage;
            Stage = stage;
            SubLevel = subLevel;
            Name = name ?? string.Empty;
            IconSuffix = iconSuffix ?? string.Empty;
            FrameStyle = frameStyle ?? string.Empty;
            VfxTier = vfxTier;
        }

        public int Tier { get; }
        public int Stage { get; }
        public int SubLevel { get; }
        public string Name { get; }
        public string IconSuffix { get; }
        public string FrameStyle { get; }
        public int VfxTier { get; }

        public string StageLevelLabel => $"{Stage}阶 {SubLevel}级";
    }

    public static class InnateAppearanceResolver
    {
        public const int MaxStage = 36;
        public const int LevelsPerStage = 10;
        public const int MaxLevel = MaxStage * LevelsPerStage; // 360

        /// <summary>
        /// 将 0..360 总等级换算为 (1..36 阶, 阶内 0..10 级)。
        /// 0 => (1, 0)；1..10 => (1, 1..10)；11..20 => (2, 1..10)；...；351..360 => (36, 1..10)。
        /// </summary>
        public static (int Stage, int SubLevel) ToStageAndSubLevel(int totalLevel)
        {
            if (totalLevel <= 0) return (1, 0);
            int clamped = Math.Min(totalLevel, MaxLevel);
            int stage = (clamped - 1) / LevelsPerStage + 1;
            int sub = (clamped - 1) % LevelsPerStage + 1;
            return (stage, sub);
        }

        public static string FormatStageLevel(int totalLevel)
        {
            var (stage, sub) = ToStageAndSubLevel(totalLevel);
            return $"{stage}阶 {sub}级";
        }

        public static InnateAppearanceTier ResolveEquipment(int totalLevel) => BuildTier("equip", "战装", totalLevel);
        public static InnateAppearanceTier ResolveGem(int totalLevel) => BuildTier("jade", "灵玉", Math.Max(1, totalLevel));
        public static InnateAppearanceTier ResolveWeapon(int totalLevel) => BuildTier("wp", "神兵", totalLevel);
        public static InnateAppearanceTier ResolveSeal(int totalLevel) => BuildTier("seal", "将印", totalLevel);

        private static InnateAppearanceTier BuildTier(string prefix, string noun, int totalLevel)
        {
            var (stage, sub) = ToStageAndSubLevel(totalLevel);
            var (frame, vfx, realm) = stage switch
            {
                <= 5  => ("iron",    0, "凡铁"),
                <= 10 => ("jade",    1, "精钢"),
                <= 15 => ("azure",   2, "玄铁"),
                <= 20 => ("violet",  3, "紫金"),
                <= 26 => ("amber",   4, "炎阳"),
                <= 31 => ("crimson", 5, "赤霄"),
                _     => ("mythic",  6, "乾坤")
            };
            return new InnateAppearanceTier(
                stage,
                sub,
                $"{stage}阶·{realm}{noun}",
                $"{prefix}_s{stage:D2}",
                frame,
                vfx);
        }
    }
}
