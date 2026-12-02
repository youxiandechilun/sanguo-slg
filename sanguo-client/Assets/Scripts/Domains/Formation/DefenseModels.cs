using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Formation
{
    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseSnapshot
    {
        [JsonProperty("snapshot_id")]
        public long SnapshotId { get; private set; }

        [JsonProperty("preset_version")]
        public long PresetVersion { get; private set; }

        [JsonProperty("role")]
        public DefenseRole Role { get; private set; }

        [JsonProperty("mode")]
        public string Mode { get; private set; }

        [JsonProperty("source")]
        public DefenseSource Source { get; private set; }

        private IReadOnlyList<DefenseSquad> _squads = Array.Empty<DefenseSquad>();

        [JsonProperty("squads")]
        public IReadOnlyList<DefenseSquad> Squads
        {
            get => _squads;
            private set => _squads = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<long> _squadPower = Array.Empty<long>();

        [JsonProperty("squad_power")]
        public IReadOnlyList<long> SquadPower
        {
            get => _squadPower;
            private set => _squadPower = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseRole
    {
        [JsonProperty("server_id")]
        public long ServerId { get; private set; }

        [JsonProperty("origin_server_id")]
        public long OriginServerId { get; private set; }

        [JsonProperty("role_id")]
        public long RoleId { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseSource
    {
        [JsonProperty("growth_revision")]
        public long GrowthRevision { get; private set; }

        [JsonProperty("catalog_version")]
        public string CatalogVersion { get; private set; }

        [JsonProperty("server_day")]
        public int ServerDay { get; private set; }

        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("vip_level")]
        public int VipLevel { get; private set; }

        [JsonProperty("main_clears")]
        public int MainClears { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseSquad
    {
        private IReadOnlyList<DefenseUnit> _units = Array.Empty<DefenseUnit>();

        [JsonProperty("units")]
        public IReadOnlyList<DefenseUnit> Units
        {
            get => _units;
            private set => _units = DomainCollections.FreezeList(value);
        }


        private IReadOnlyDictionary<string, IReadOnlyDictionary<string, double>> _conditional =
            DomainCollections.EmptyMap<IReadOnlyDictionary<string, double>>();

        [JsonProperty("conditional")]
        private Dictionary<string, Dictionary<string, double>> ConditionalData
        {
            set
            {
                var frozen = new Dictionary<string, IReadOnlyDictionary<string, double>>(StringComparer.Ordinal);
                if (value != null)
                    foreach (var entry in value) frozen.Add(entry.Key, DomainCollections.FreezeMap(entry.Value));
                _conditional = DomainCollections.FreezeMap(frozen);
            }
        }

        public IReadOnlyDictionary<string, IReadOnlyDictionary<string, double>> Conditional => _conditional;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseUnit
    {
        [JsonProperty("unit_id")]
        public string UnitId { get; private set; }

        [JsonProperty("name")]
        public string Name { get; private set; }

        [JsonProperty("troop")]
        public string Troop { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("side")]
        public int Side { get; private set; }

        [JsonProperty("row")]
        public int Row { get; private set; }

        [JsonProperty("col")]
        public int Col { get; private set; }

        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("soldier_count")]
        public int SoldierCount { get; private set; }

        [JsonProperty("stratagem_id")]
        public int StratagemId { get; private set; }

        [JsonProperty("passive_level")]
        public int PassiveLevel { get; private set; }

        [JsonProperty("ult_level")]
        public int UltLevel { get; private set; }

        [JsonProperty("stratagem_level")]
        public int StratagemLevel { get; private set; }

        [JsonProperty("weapon_rank")]
        public int WeaponRank { get; private set; }

        [JsonProperty("is_commander")]
        public bool IsCommander { get; private set; }

        private IReadOnlyList<double> _stats = Array.Empty<double>();

        [JsonProperty("stats")]
        public IReadOnlyList<double> Stats
        {
            get => _stats;
            private set => _stats = DomainCollections.FreezeList(value);
        }

        [JsonProperty("carry")]
        public DefenseCarry Carry { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DefenseCarry
    {
        [JsonProperty("hp")]
        public long Hp { get; private set; }

        [JsonProperty("rage")]
        public double Rage { get; private set; }
    }
}
