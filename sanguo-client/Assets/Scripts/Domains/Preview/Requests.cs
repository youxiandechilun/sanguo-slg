using System;
using System.Collections.Generic;
using System.Text;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Preview
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattlePreviewRequest
    {
        public BattlePreviewRequest(IReadOnlyList<BattlePreviewUnit> attackers,
            IReadOnlyList<BattlePreviewUnit> defenders, long? seed = null, string sceneType = null,
            string terrain = null, string weather = null, int? ambushSide = null, int? supplyCutSide = null)
        {
            ValidateCount(attackers, nameof(attackers));
            ValidateCount(defenders, nameof(defenders));
            ValidateSide(ambushSide, nameof(ambushSide));
            ValidateSide(supplyCutSide, nameof(supplyCutSide));

            Attackers = DomainCollections.FreezeList(attackers);
            Defenders = DomainCollections.FreezeList(defenders);
            Seed = seed;
            SceneType = string.IsNullOrEmpty(sceneType) ? null : sceneType;
            Terrain = string.IsNullOrEmpty(terrain) ? null : terrain;
            Weather = string.IsNullOrEmpty(weather) ? null : weather;
            AmbushSide = ambushSide;
            SupplyCutSide = supplyCutSide;

            var initial = new BattleInitialUnit[Attackers.Count + Defenders.Count];
            var unitIds = new HashSet<string>(StringComparer.Ordinal);
            BuildInitialUnits(Attackers, 0, 0, initial, unitIds);
            BuildInitialUnits(Defenders, 1, Attackers.Count, initial, unitIds);
            InitialUnits = Array.AsReadOnly(initial);
        }

        [JsonProperty("source")] public string Source => "preview";
        [JsonProperty("seed")] public long? Seed { get; }
        [JsonProperty("scene_type")] public string SceneType { get; }
        [JsonProperty("terrain")] public string Terrain { get; }
        [JsonProperty("weather")] public string Weather { get; }
        [JsonProperty("ambush_side")] public int? AmbushSide { get; }
        [JsonProperty("supply_cut_side")] public int? SupplyCutSide { get; }
        [JsonProperty("attackers")] public IReadOnlyList<BattlePreviewUnit> Attackers { get; }
        [JsonProperty("defenders")] public IReadOnlyList<BattlePreviewUnit> Defenders { get; }

        public IReadOnlyList<BattleInitialUnit> InitialUnits { get; }

        private void BuildInitialUnits(IReadOnlyList<BattlePreviewUnit> units, int side, int offset,
            BattleInitialUnit[] initial, HashSet<string> unitIds)
        {
            var generalIds = new HashSet<int>();
            int slots = 0;
            bool hasCommander = false;
            for (int i = 0; i < units.Count; i++)
            {
                BattlePreviewUnit unit = units[i];
                if (unit == null || !unitIds.Add(unit.UnitId) || !generalIds.Add(unit.GeneralId))
                    throw new ArgumentException("试算方阵 ID 必须全场唯一，同侧武将 ID 必须唯一。");

                int slot = 1 << (unit.Row * LandscapeGridMapper.ColumnCount + unit.Column);
                if ((slots & slot) != 0)
                    throw new ArgumentException("试算同侧方阵不能共用同一阵位。");
                slots |= slot;

                if (unit.IsCommander == true)
                {
                    if (hasCommander)
                        throw new ArgumentException("试算同侧最多设置一名主将。");
                    hasCommander = true;
                }
                if (unit.Carry.HasValue && SceneType != "sandtable")
                    throw new ArgumentException("兵力和怒气继承仅用于九州沙盘试算。");

                initial[offset + i] = new BattleInitialUnit(unit.UnitId, side, unit.Row, unit.Column);
            }
        }

        private static void ValidateCount(IReadOnlyList<BattlePreviewUnit> units, string name)
        {
            if (units == null || units.Count < 1 || units.Count > 6)
                throw new ArgumentException("试算双方均需提供 1 至 6 个方阵。", name);
        }

        private static void ValidateSide(int? side, string name)
        {
            if (side.HasValue && (uint)side.Value > 1)
                throw new ArgumentOutOfRangeException(name, "战术阵营须为 0 或 1。");
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattlePreviewUnit
    {
        public BattlePreviewUnit(string unitId, int generalId, int row, int column, int? level = null,
            int? stratagemId = null, int? stratagemLevel = null, int? passiveLevel = null,
            int? ultimateLevel = null, int? weaponRank = null, bool commander = false, BattlePreviewCarry? carry = null)
        {
            if (string.IsNullOrEmpty(unitId) || Encoding.UTF8.GetByteCount(unitId) > 128)
                throw new ArgumentException("试算方阵 ID 必须为 1 至 128 字节。", nameof(unitId));
            if (generalId <= 0)
                throw new ArgumentOutOfRangeException(nameof(generalId));
            if ((uint)row >= LandscapeGridMapper.RowCount)
                throw new ArgumentOutOfRangeException(nameof(row));
            if ((uint)column >= LandscapeGridMapper.ColumnCount)
                throw new ArgumentOutOfRangeException(nameof(column));
            if (level < 0 || level > 200)
                throw new ArgumentOutOfRangeException(nameof(level));
            if (stratagemId < 0 || stratagemLevel < 0 || passiveLevel < 0 || ultimateLevel < 0 || weaponRank < 0)
                throw new ArgumentOutOfRangeException(nameof(stratagemLevel), "试算等级和锦囊编号须为非负整数。");

            UnitId = unitId;
            GeneralId = generalId;
            Row = row;
            Column = column;
            Level = OmitZero(level);
            StratagemId = OmitZero(stratagemId);
            StratagemLevel = OmitZero(stratagemLevel);
            PassiveLevel = OmitZero(passiveLevel);
            UltimateLevel = OmitZero(ultimateLevel);
            WeaponRank = OmitZero(weaponRank);
            IsCommander = commander ? true : null;
            Carry = carry;
        }

        [JsonProperty("unit_id")] public string UnitId { get; }
        [JsonProperty("general_id")] public int GeneralId { get; }
        [JsonProperty("row")] public int Row { get; }
        [JsonProperty("col")] public int Column { get; }
        [JsonProperty("level")] public int? Level { get; }
        [JsonProperty("stratagem_id")] public int? StratagemId { get; }
        [JsonProperty("stratagem_level")] public int? StratagemLevel { get; }
        [JsonProperty("passive_level")] public int? PassiveLevel { get; }
        [JsonProperty("ult_level")] public int? UltimateLevel { get; }
        [JsonProperty("weapon_rank")] public int? WeaponRank { get; }
        [JsonProperty("is_commander")] public bool? IsCommander { get; }
        [JsonProperty("carry")] public BattlePreviewCarry? Carry { get; }

        private static int? OmitZero(int? value) => value == 0 ? null : value;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public readonly struct BattlePreviewCarry
    {
        public BattlePreviewCarry(long hp, double rage)
        {
            if (hp < 0)
                throw new ArgumentOutOfRangeException(nameof(hp));
            if (rage < 0 || rage > 1000 || double.IsNaN(rage))
                throw new ArgumentOutOfRangeException(nameof(rage));

            Hp = hp;
            Rage = rage;
        }

        [JsonProperty("hp")] public long Hp { get; }
        [JsonProperty("rage")] public double Rage { get; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class SavedBattlePreviewRequest
    {
        public SavedBattlePreviewRequest(long defenderPlayerId, long? seed, string sceneType)
        {
            if (defenderPlayerId <= 0)
                throw new ArgumentOutOfRangeException(nameof(defenderPlayerId));

            DefenderPlayerId = defenderPlayerId;
            Seed = seed;
            SceneType = string.IsNullOrEmpty(sceneType) ? null : sceneType;
        }

        [JsonProperty("source")] public string Source => "saved";
        [JsonProperty("defender_player_id")] public long DefenderPlayerId { get; }
        [JsonProperty("seed")] public long? Seed { get; }
        [JsonProperty("scene_type")] public string SceneType { get; }
    }
}
