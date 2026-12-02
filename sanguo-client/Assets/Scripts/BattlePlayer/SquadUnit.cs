using System;
using System.Collections.Generic;
using Newtonsoft.Json;

namespace Sanguo.BattlePlayer
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattleCarryState
    {
        [JsonProperty("hp")] public long Hp { get; private set; }
        [JsonProperty("rage")] public double Rage { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class SquadUnit
    {
        private IReadOnlyList<double> _stats = Array.Empty<double>();

        [JsonProperty("unit_id")] public string UnitId { get; private set; }
        [JsonProperty("general_id")] public int GeneralId { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("side")] public int Side { get; private set; }
        [JsonProperty("row")] public int Row { get; private set; }
        [JsonProperty("col")] public int Column { get; private set; }
        [JsonProperty("level")] public int Level { get; private set; }
        [JsonProperty("troop")] public string Troop { get; private set; }
        [JsonProperty("soldier_count")] public long SoldierCount { get; private set; }
        [JsonProperty("stratagem_id")] public int StratagemId { get; private set; }
        [JsonProperty("passive_level")] public int PassiveLevel { get; private set; }
        [JsonProperty("ult_level")] public int UltimateLevel { get; private set; }
        [JsonProperty("stratagem_level")] public int StratagemLevel { get; private set; }
        [JsonProperty("weapon_rank")] public int WeaponRank { get; private set; }
        [JsonProperty("is_commander")] public bool IsCommander { get; private set; }
        [JsonProperty("carry")] public BattleCarryState Carry { get; private set; }

        [JsonProperty("stats")]
        public IReadOnlyList<double> Stats
        {
            get => _stats;
            private set => _stats = BattleReplay.Freeze(value);
        }
    }
}
