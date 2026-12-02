using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Preview
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PreviewGeneral
    {
        [JsonProperty("id")] public int Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("faction")] public string Faction { get; private set; }
        [JsonProperty("quality")] public string Quality { get; private set; }
        [JsonProperty("quality_label")] public string QualityLabel { get; private set; }
        [JsonProperty("aptitude")] public int Aptitude { get; private set; }
        [JsonProperty("prefix")] public string Prefix { get; private set; }
        [JsonProperty("is_special_name")] public bool IsSpecialName { get; private set; }
        [JsonProperty("can_upgrade_quality")] public bool CanUpgradeQuality { get; private set; }
        [JsonProperty("obtain_channel")] public string ObtainChannel { get; private set; }
        [JsonProperty("troop")] public string Troop { get; private set; }
        [JsonProperty("max_level")] public int MaxLevel { get; private set; }
        [JsonProperty("max_cultivation")] public int MaxCultivation { get; private set; }
        [JsonProperty("base_quality_mul")] public double BaseQualityMultiplier { get; private set; }
        [JsonProperty("max_cultivation_mul")] public double MaxCultivationMultiplier { get; private set; }
        [JsonProperty("base_hp")] public double BaseHp { get; private set; }
        [JsonProperty("base_atk")] public double BaseAttack { get; private set; }
        [JsonProperty("base_def")] public double BaseDefense { get; private set; }
        [JsonProperty("base_spd")] public double BaseSpeed { get; private set; }
        [JsonProperty("passive_name")] public string PassiveName { get; private set; }
        [JsonProperty("ult_name")] public string UltimateName { get; private set; }
        [JsonProperty("ult_ratio_lv1")] public double UltimateRatioLevelOne { get; private set; }
        [JsonProperty("ult_ratio_max")] public double UltimateRatioMax { get; private set; }
        [JsonProperty("weapon_name")] public string WeaponName { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ShejiCitiesConfig
    {
        private IReadOnlyList<ShejiCityTierConfig> _tiers = Array.Empty<ShejiCityTierConfig>();

        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("max_city_per_uid")] public int MaxCitiesPerRole { get; private set; }
        [JsonProperty("shield_minutes")] public int ShieldMinutes { get; private set; }
        [JsonProperty("fatigue_hours")] public int FatigueHours { get; private set; }

        [JsonProperty("tiers")]
        public IReadOnlyList<ShejiCityTierConfig> Tiers
        {
            get => _tiers;
            private set => _tiers = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ShejiCityTierConfig
    {
        [JsonProperty("tier")] public string Tier { get; private set; }
        [JsonProperty("count")] public int Count { get; private set; }
        [JsonProperty("id_start")] public int FirstCityId { get; private set; }
        [JsonProperty("id_end")] public int LastCityId { get; private set; }
        [JsonProperty("npc_power_ratio")] public double NpcPowerRatio { get; private set; }
        [JsonProperty("resource_per_hour")] public long ResourcesPerHour { get; private set; }
        [JsonProperty("score_per_hour")] public long ScorePerHour { get; private set; }
        [JsonProperty("shield_minutes")] public int ShieldMinutes { get; private set; }
        [JsonProperty("fatigue_enabled")] public bool FatigueEnabled { get; private set; }
        [JsonProperty("fatigue_start_hours")] public int FatigueStartHours { get; private set; }
        [JsonProperty("fatigue_def_drop_per_hour")] public double FatigueDefenseDropPerHour { get; private set; }
        [JsonProperty("fatigue_def_drop_cap")] public double FatigueDefenseDropCap { get; private set; }
    }
}
