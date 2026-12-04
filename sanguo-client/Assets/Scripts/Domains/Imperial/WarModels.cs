using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Imperial
{
    public sealed class ImperialEvent
    {
        [JsonProperty("week")] public int Week { get; private set; }
        [JsonProperty("registration")] public WarRegistration Registration { get; private set; }
        [JsonProperty("room")] public WarRoom Room { get; private set; }
        [JsonProperty("final_room")] public ImperialFinalRoomStatus FinalRoom { get; private set; }
        [JsonProperty("auction")] public AuctionHouse Auction { get; private set; }
        [JsonProperty("ranking", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<long> Ranking { get; private set; } = EmptyList<long>.Value;
        [JsonProperty("regent"), JsonConverter(typeof(Int64StringConverter))]
        public long Regent { get; private set; }
        [JsonProperty("odds_bp", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, long> OddsBasisPoints { get; private set; } = EmptyMap<long, long>.Value;
        [JsonProperty("remaining_prediction_tickets")] public long RemainingPredictionTickets { get; private set; }
    }

    public sealed class ImperialFinalRoomStatus
    {
        [JsonProperty("index")] public int Index { get; private set; }
        [JsonProperty("start_rank")] public int StartRank { get; private set; }
        [JsonProperty("legion_count")] public int LegionCount { get; private set; }
        [JsonProperty("personal_contribution")] public long? PersonalContribution { get; private set; }
        [JsonProperty("contribution_threshold")] public long ContributionThreshold { get; private set; }
        [JsonProperty("settled_rank")] public int? SettledRank { get; private set; }
        [JsonProperty("auction_eligible")] public bool? AuctionEligible { get; private set; }
    }

    public sealed class WarRegistration
    {
        [JsonProperty("Legion")] public long LegionId { get; private set; }
        [JsonProperty("Signed")] public long SignedAtMicroseconds { get; private set; }
        [JsonProperty("Seed")] public int Seed { get; private set; }
        [JsonProperty("Roster", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<PublicRole> Roster { get; private set; } = EmptyList<PublicRole>.Value;
        [JsonProperty("Excluded", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, bool> Excluded { get; private set; } = EmptyMap<long, bool>.Value;
    }

    public sealed class WarRoom
    {
        [JsonProperty("Index")] public int Index { get; private set; }
        [JsonProperty("StartRank")] public int StartRank { get; private set; }
        [JsonProperty("Phase")] public string Phase { get; private set; }
        [JsonProperty("Start")] public long Start { get; private set; }
        [JsonProperty("End")] public long End { get; private set; }
        [JsonProperty("PickedAt")] public long PickedAt { get; private set; }
        [JsonProperty("Winner")] public long Winner { get; private set; }
        [JsonProperty("Frozen")] public bool Frozen { get; private set; }
        [JsonProperty("Members", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<long> Members { get; private set; } = EmptyList<long>.Value;
        [JsonProperty("Camp", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, string> Camps { get; private set; } = EmptyMap<long, string>.Value;
        [JsonProperty("Teams", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, WarTeam> Teams { get; private set; } = EmptyMap<long, WarTeam>.Value;
        [JsonProperty("Nodes", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, WarHolding> Nodes { get; private set; } = EmptyMap<string, WarHolding>.Value;
        [JsonProperty("Scores", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, WarScore> Scores { get; private set; } = EmptyMap<long, WarScore>.Value;
        [JsonProperty("Gates", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, long> Gates { get; private set; } = EmptyMap<string, long>.Value;
        [JsonProperty("Tokens", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, int> Tokens { get; private set; } = EmptyMap<long, int>.Value;
        [JsonProperty("Contributions", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, WarContribution> Contributions { get; private set; } = EmptyMap<long, WarContribution>.Value;
        [JsonProperty("First", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, bool> First { get; private set; } = EmptyMap<string, bool>.Value;
        [JsonProperty("Cooldowns", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, long> Cooldowns { get; private set; } = EmptyMap<string, long>.Value;
    }

    public sealed class WarTeam
    {
        [JsonProperty("Role")] public PublicRole Role { get; private set; }
        [JsonProperty("Legion")] public long LegionId { get; private set; }
        [JsonProperty("Units", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SquadUnit> Units { get; private set; } = EmptyList<SquadUnit>.Value;
        [JsonProperty("Conditions", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<ReadOnlyDictionary<string, double>> Conditions { get; private set; } =
            EmptyList<ReadOnlyDictionary<string, double>>.Value;
        [JsonProperty("Version")] public string Version { get; private set; }
        [JsonProperty("At")] public string At { get; private set; }
        [JsonProperty("Moving")] public string Moving { get; private set; }
        [JsonProperty("Equipment")] public string Equipment { get; private set; }
        [JsonProperty("GateTarget")] public string GateTarget { get; private set; }
        [JsonProperty("Arrival")] public long Arrival { get; private set; }
        [JsonProperty("RespawnAt")] public long RespawnAt { get; private set; }
        [JsonProperty("Died")] public long Died { get; private set; }
        [JsonProperty("RepairAt")] public long RepairAt { get; private set; }
        [JsonProperty("NextHit")] public long NextHit { get; private set; }
        [JsonProperty("GateAt")] public long GateAt { get; private set; }
        [JsonProperty("Accelerated")] public int Accelerated { get; private set; }
        [JsonProperty("EquipRank")] public int EquipRank { get; private set; }
        [JsonProperty("Durability")] public int Durability { get; private set; }
        [JsonProperty("Uses")] public int Uses { get; private set; }
        [JsonProperty("GateBonus")] public long GateBonus { get; private set; }
    }

    public sealed class WarHolding
    {
        [JsonProperty("Legion")] public long LegionId { get; private set; }
        [JsonProperty("Since")] public long Since { get; private set; }
        [JsonProperty("Counted")] public long Counted { get; private set; }
    }

    public sealed class WarScore
    {
        [JsonProperty("Points")] public long Points { get; private set; }
        [JsonProperty("GateDamage")] public long GateDamage { get; private set; }
        [JsonProperty("Different")] public int Different { get; private set; }
        [JsonProperty("HallSeconds")] public long HallSeconds { get; private set; }
    }

    public sealed class WarContribution
    {
        [JsonProperty("Role")] public PublicRole Role { get; private set; }
        [JsonProperty("Points")] public long Points { get; private set; }
        [JsonProperty("Reached")] public long Reached { get; private set; }
        [JsonProperty("Hall")] public long Hall { get; private set; }
        [JsonProperty("GateDamage")] public long GateDamage { get; private set; }
    }

    public sealed class AuctionLot
    {
        [JsonProperty("ID")] public string Id { get; private set; }
        [JsonProperty("Buyer")] public PublicRole Buyer { get; private set; }
        [JsonProperty("Price")] public long Price { get; private set; }
        [JsonProperty("Done")] public bool Done { get; private set; }
    }

    public sealed class AuctionHouse
    {
        public AuctionHouse() { }

        internal AuctionHouse(long legionId, ReadOnlyCollection<WarContribution> eligible, ReadOnlyCollection<AuctionLot> lots)
        {
            LegionId = legionId;
            Eligible = eligible;
            Lots = lots;
        }

        [JsonProperty("Legion")] public long LegionId { get; private set; }
        [JsonProperty("Eligible", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<WarContribution> Eligible { get; private set; } = EmptyList<WarContribution>.Value;
        [JsonProperty("Lots", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AuctionLot> Lots { get; private set; } = EmptyList<AuctionLot>.Value;
    }
}
