using System;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Sheji
{
    public sealed class ShejiResult
    {
        [JsonProperty("week")] public int Week { get; private set; }
        [JsonProperty("cities", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<ShejiCity> Cities { get; private set; } = EmptyList<ShejiCity>.Value;
        [JsonProperty("rankings", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<ShejiStanding> Rankings { get; private set; } = EmptyList<ShejiStanding>.Value;
        [JsonProperty("mine")] public ShejiStanding Mine { get; private set; }
        [JsonProperty("city")] public ShejiCity City { get; private set; }
        [JsonProperty("orders")] public ShejiOrders Orders { get; private set; }
        [JsonProperty("order_cap")] public long OrderCap { get; private set; }
        [JsonProperty("orders_spent")] public long OrdersSpent { get; private set; }
        [JsonProperty("outcome")] public string Outcome { get; private set; }
        [JsonProperty("rewards", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetDelta> Rewards { get; private set; } = EmptyList<AssetDelta>.Value;
        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
    }

    public sealed class ShejiCity
    {
        [JsonProperty("city_id")] public int Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("tier")] public string Tier { get; private set; }
        [JsonProperty("owner")] public PublicRole Owner { get; private set; }
        [JsonProperty("version"), JsonConverter(typeof(Int64StringConverter))]
        public long Version { get; private set; }
        [JsonProperty("shield_until")] public DateTimeOffset? ShieldUntil { get; private set; }
        [JsonProperty("fatigue_at")] public DateTimeOffset? FatigueAt { get; private set; }
        [JsonProperty("defense_power")] public long DefensePower { get; private set; }
        [JsonProperty("fatigue_stacks")] public long FatigueStacks { get; private set; }
        [JsonProperty("copper_per_hour")] public long CopperPerHour { get; private set; }
        [JsonProperty("material_each_per_hour")] public long MaterialEachPerHour { get; private set; }
        [JsonProperty("score_per_hour")] public long ScorePerHour { get; private set; }
        [JsonProperty("rare_per_cycle", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetDelta> RarePerCycle { get; private set; } = EmptyList<AssetDelta>.Value;
    }

    public sealed class ShejiStanding
    {
        [JsonProperty("role")] public PublicRole Role { get; private set; }
        [JsonProperty("rank")] public int Rank { get; private set; }
        [JsonProperty("score")] public long Score { get; private set; }
        [JsonProperty("reached_seconds")] public long ReachedSeconds { get; private set; }
    }

    public sealed class ShejiOrders
    {
        [JsonProperty("quantity")] public long Quantity { get; private set; }
        [JsonProperty("resume_at_seconds")] public long ResumeAtSeconds { get; private set; }
        [JsonProperty("free_normal_used")] public bool FreeNormalUsed { get; private set; }
        [JsonProperty("tutorial_finished")] public bool TutorialFinished { get; private set; }
    }

    public readonly struct ShejiTimers
    {
        public ShejiTimers(long shieldSeconds, long fatigueSeconds, long fatigueStacks, long rareCycleSeconds)
        {
            ShieldSeconds = shieldSeconds;
            FatigueSeconds = fatigueSeconds;
            FatigueStacks = fatigueStacks;
            RareCycleSeconds = rareCycleSeconds;
        }

        public long ShieldSeconds { get; }
        public long FatigueSeconds { get; }
        public long FatigueStacks { get; }
        public long RareCycleSeconds { get; }
    }

    public readonly struct ShejiProductionPreview
    {
        public ShejiProductionPreview(long hours, long copper, long materialEach, long score,
            long cityCoins, ReadOnlyCollection<AssetDelta> rareItems)
        {
            Hours = hours;
            Copper = copper;
            MaterialEach = materialEach;
            Score = score;
            CityCoins = cityCoins;
            RareItems = rareItems;
        }

        public long Hours { get; }
        public long Copper { get; }
        public long MaterialEach { get; }
        public long Score { get; }
        public long CityCoins { get; }
        public ReadOnlyCollection<AssetDelta> RareItems { get; }
    }
}
