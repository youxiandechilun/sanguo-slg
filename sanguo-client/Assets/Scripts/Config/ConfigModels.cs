using System;
using System.Collections.Generic;
using Newtonsoft.Json.Linq;

namespace Sanguo.Config
{
    public sealed class GeneralConfig
    {
        internal GeneralConfig(JToken row)
        {
            Id = (int)row["id"];
            Name = (string)row["name"];
            Faction = (string)row["faction"];
            Quality = (string)row["quality"];
            QualityLabel = (string)row["quality_label"];
            Troop = (string)row["troop"];
            MaxLevel = (int)row["max_level"];
            MaxCultivation = (int)row["max_cultivation"];
            Aptitude = (int)row["aptitude"];
            ObtainChannel = (string)row["obtain_channel"];
            if ((bool)row["can_upgrade_quality"])
                throw new FormatException("配置包含可跨永久品阶升级的武将。");
        }

        public int Id { get; }
        public string Name { get; }
        public string Faction { get; }
        public string Quality { get; }
        public string QualityLabel { get; }
        public string Troop { get; }
        public int MaxLevel { get; }
        public int MaxCultivation { get; }
        public int Aptitude { get; }
        public string ObtainChannel { get; }
        public bool CanUpgradeQuality => false;
        public int EffectiveMaxHeroLevel(int accountLevel) => Math.Min(MaxLevel, Math.Max(1, accountLevel));
    }

    public sealed class ItemConfig
    {
        internal ItemConfig(JToken row)
        {
            Id = (string)row["item_id"];
            Name = (string)row["name"];
            Kind = (string)row["kind"];
        }

        public string Id { get; }
        public string Name { get; }
        public string Kind { get; }
    }

    public sealed class StratagemConfig
    {
        internal StratagemConfig(JToken row)
        {
            Id = (int)row["id"];
            Name = (string)row["name"];
            Quality = (string)row["quality"];
            Category = (string)row["category"];
            MaxLevel = (int)row["max_level"];
        }

        public int Id { get; }
        public string Name { get; }
        public string Quality { get; }
        public string Category { get; }
        public int MaxLevel { get; }
    }

    public sealed class GrowthModuleConfig
    {
        internal GrowthModuleConfig(JToken row)
        {
            Id = (int)row["id"];
            Name = (string)row["name"];
            UnlockDay = (int)row["unlock_day"];
            Catalog = (string)row["catalog_ref"];
        }

        public int Id { get; }
        public string Name { get; }
        public int UnlockDay { get; }
        public string Catalog { get; }
    }

    public sealed class StageConfig
    {
        internal StageConfig(JToken row)
        {
            Id = (int)row["id"];
            Name = (string)row["name"];
            Chapter = (int)row["chapter_id"];
            EncounterId = (string)row["encounter_id"];
            RecommendedPower = (long)row["rec_power"];
            UnlockStage = (int?)row["unlock_stage"];
        }

        public int Id { get; }
        public string Name { get; }
        public int Chapter { get; }
        public string EncounterId { get; }
        public long RecommendedPower { get; }
        public int? UnlockStage { get; }
    }

    public sealed class ShejiCityConfig
    {
        internal ShejiCityConfig(int id, string name, JToken row)
        {
            Id = id;
            Name = name;
            Tier = (string)row["tier"];
            ResourcePerHour = (long)row["resource_per_hour"];
            MaterialPerHour = (long)row["grain_wood_iron_each_per_hour"];
            ScorePerHour = (long)row["score_per_hour"];
            ShieldMinutes = (int)row["shield_minutes"];
            FatigueStartHours = (bool)row["fatigue_enabled"] ? (int?)row["fatigue_start_hours"] : null;
        }

        public int Id { get; }
        public string Name { get; }
        public string Tier { get; }
        public long ResourcePerHour { get; }
        public long MaterialPerHour { get; }
        public long ScorePerHour { get; }
        public int ShieldMinutes { get; }
        public int? FatigueStartHours { get; }
    }

    public sealed class SandtableNode
    {
        internal SandtableNode(JToken row, List<int> neighbors)
        {
            Id = (int)row["id"];
            Name = (string)row["name"];
            Ring = (string)row["ring"];
            Kind = (string)row["kind"];
            X = (double)row["x"];
            Y = (double)row["y"];
            neighbors.Sort();
            Neighbors = neighbors.AsReadOnly();
        }

        public int Id { get; }
        public string Name { get; }
        public string Ring { get; }
        public string Kind { get; }
        public double X { get; }
        public double Y { get; }
        public IReadOnlyList<int> Neighbors { get; }
    }

    public sealed class ConfigDigest
    {
        internal ConfigDigest(string name, string version, string sha256)
        {
            FileName = name;
            Version = version;
            Sha256 = sha256;
        }

        public string FileName { get; }
        public string Version { get; }
        public string Sha256 { get; }
    }
}
