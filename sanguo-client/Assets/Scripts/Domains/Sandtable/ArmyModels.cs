using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Sandtable
{
    public sealed class SandPlayer
    {
        [JsonProperty("role")] public PublicRole Role { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("power")] public long Power { get; private set; }
        [JsonProperty("grain")] public long Grain { get; private set; }
        [JsonProperty("tactic_tokens")] public long TacticTokens { get; private set; }
        [JsonProperty("score")] public long Score { get; private set; }
        [JsonProperty("throne_seconds")] public long ThroneSeconds { get; private set; }
        [JsonProperty("base")] public int Base { get; private set; }
        [JsonProperty("ai_tier")] public int AiTier { get; private set; }
        [JsonProperty("exiles_used")] public int ExilesUsed { get; private set; }
        [JsonProperty("bandit_day")] public int BanditDay { get; private set; }
        [JsonProperty("rewarded_bandits")] public int RewardedBandits { get; private set; }
        [JsonProperty("defeat_day")] public int DefeatDay { get; private set; }
        [JsonProperty("scouted_node")] public int ScoutedNode { get; private set; }
        [JsonProperty("virtual_base")] public bool VirtualBase { get; private set; }
        [JsonProperty("eliminated")] public bool Eliminated { get; private set; }
        [JsonProperty("shield_until")] public long ShieldUntil { get; private set; }
        [JsonProperty("last_grain_at")] public long LastGrainAt { get; private set; }
        [JsonProperty("reached_at")] public long ReachedAt { get; private set; }
        [JsonProperty("scouted_until")] public long ScoutedUntil { get; private set; }
        [JsonProperty("scout_after")] public long ScoutAfter { get; private set; }
        [JsonProperty("teams", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SandArmy> Teams { get; private set; } = EmptyList<SandArmy>.Value;
        [JsonProperty("first_captures", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<ulong> FirstCaptures { get; private set; } = EmptyList<ulong>.Value;
    }

    public sealed class SandArmy
    {
        [JsonProperty("position")] public int Position { get; private set; }
        [JsonProperty("last_safe")] public int LastSafe { get; private set; }
        [JsonProperty("path_index")] public int PathIndex { get; private set; }
        [JsonProperty("sequence")] public long Sequence { get; private set; }
        [JsonProperty("edge_grain")] public long EdgeGrain { get; private set; }
        [JsonProperty("target_seat")] public int TargetSeat { get; private set; }
        [JsonProperty("entered_at")] public long EnteredAt { get; private set; }
        [JsonProperty("arrival_at")] public long ArrivalAt { get; private set; }
        [JsonProperty("cut_until")] public long CutUntil { get; private set; }
        [JsonProperty("restore_after")] public long RestoreAfter { get; private set; }
        [JsonProperty("connected")] public bool Connected { get; private set; }
        [JsonProperty("occupying")] public bool Occupying { get; private set; }
        [JsonProperty("building_camp")] public bool BuildingCamp { get; private set; }
        [JsonProperty("units", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SandFighter> Units { get; private set; } = EmptyList<SandFighter>.Value;
        [JsonProperty("path", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(NodeSequenceConverter))]
        public ReadOnlyCollection<byte> Path { get; private set; } = EmptyList<byte>.Value;
    }

    public sealed class SandFighter
    {
        [JsonProperty("unit")] public SquadUnit Unit { get; private set; }
        [JsonProperty("modifiers", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, double> Modifiers { get; private set; } = EmptyMap<string, double>.Value;
        [JsonProperty("hp")] public long Hp { get; private set; }
        [JsonProperty("rage")] public double Rage { get; private set; }
    }
}
