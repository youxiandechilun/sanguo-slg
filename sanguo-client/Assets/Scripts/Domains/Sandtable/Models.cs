using System;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Sandtable
{
    public sealed class SandtableResult
    {
        [JsonProperty("phase")] public string Phase { get; private set; }
        [JsonProperty("window")] public SandtableWindow Window { get; private set; }
        [JsonProperty("map_id")] public string MapId { get; private set; }
        [JsonProperty("registered")] public bool Registered { get; private set; }
        [JsonProperty("shard")] public int Shard { get; private set; }
        [JsonProperty("seat")] public int Seat { get; private set; }
        [JsonProperty("revision")] public long Revision { get; private set; }
        [JsonProperty("cancelled")] public bool Cancelled { get; private set; }
        [JsonProperty("player")] public SandPlayer Player { get; private set; }
        [JsonProperty("nodes", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SandNode> Nodes { get; private set; } = EmptyList<SandNode>.Value;
        [JsonProperty("forecast", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<WeatherWindow> Forecast { get; private set; } = EmptyList<WeatherWindow>.Value;
        [JsonProperty("evacuation_at")] public DateTimeOffset? EvacuationAt { get; private set; }
        [JsonProperty("standings", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SandStanding> Standings { get; private set; } = EmptyList<SandStanding>.Value;
        [JsonProperty("route", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(NodeSequenceConverter))]
        public ReadOnlyCollection<byte> Route { get; private set; } = EmptyList<byte>.Value;
        [JsonProperty("travel_seconds")] public int TravelSeconds { get; private set; }
        [JsonProperty("grain_cost")] public long GrainCost { get; private set; }
        [JsonProperty("report")] public SandReport Report { get; private set; }
        [JsonProperty("reports")] public SandReportPage Reports { get; private set; }
    }

    public sealed class SandtableWindow
    {
        [JsonProperty("registration_opens_at")] public DateTimeOffset RegistrationOpensAt { get; private set; }
        [JsonProperty("registration_closes_at")] public DateTimeOffset RegistrationClosesAt { get; private set; }
        [JsonProperty("starts_at")] public DateTimeOffset StartsAt { get; private set; }
        [JsonProperty("ends_at")] public DateTimeOffset EndsAt { get; private set; }
        [JsonProperty("week")] public int Week { get; private set; }
    }

    public enum SandNodeKind
    {
        Spawn = 1, Supply, Forest, Dam, Town, Pass, Capital, Fort, Throne
    }

    public sealed class SandNode
    {
        [JsonProperty("id")] public int Id { get; private set; }
        [JsonProperty("kind")] public SandNodeKind Kind { get; private set; }
        [JsonProperty("ring")] public string Ring { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("x")] public int X { get; private set; }
        [JsonProperty("y")] public int Y { get; private set; }
        [JsonProperty("owner")] public int Owner { get; private set; }
        [JsonProperty("bandit")] public int Bandit { get; private set; }
        [JsonProperty("abandoned")] public bool Abandoned { get; private set; }
        [JsonProperty("camp")] public bool Camp { get; private set; }
        [JsonProperty("fire_until")] public long FireUntil { get; private set; }
        [JsonProperty("flood_until")] public long FloodUntil { get; private set; }
        [JsonProperty("scouted_troops", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<string> ScoutedTroops { get; private set; } = EmptyList<string>.Value;
        [JsonProperty("exile_camps", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(NodeSequenceConverter))]
        public ReadOnlyCollection<byte> ExileCamps { get; private set; } = EmptyList<byte>.Value;
    }

    public sealed class WeatherWindow
    {
        [JsonProperty("from")] public DateTimeOffset From { get; private set; }
        [JsonProperty("until")] public DateTimeOffset Until { get; private set; }
        [JsonProperty("weather")] public string Weather { get; private set; }
    }

    public readonly struct WeatherQueueView
    {
        private readonly ReadOnlyCollection<WeatherWindow> windows;
        private readonly int start;

        internal WeatherQueueView(ReadOnlyCollection<WeatherWindow> windows, int start, int count)
        {
            this.windows = windows;
            this.start = start;
            Count = count;
        }

        public int Count { get; }
        public WeatherWindow this[int index] => (uint)index < (uint)Count
            ? windows[start + index] : throw new ArgumentOutOfRangeException(nameof(index));
    }

    public readonly struct SandArmyTimers
    {
        internal SandArmyTimers(long arrival, long defenseBreak, long resupply)
        {
            ArrivalSeconds = arrival;
            DefenseBreakSeconds = defenseBreak;
            ResupplyCooldownSeconds = resupply;
        }

        public long ArrivalSeconds { get; }
        public long DefenseBreakSeconds { get; }
        public long ResupplyCooldownSeconds { get; }
    }
}
