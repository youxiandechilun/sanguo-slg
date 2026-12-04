using System;
using System.Collections.Generic;

namespace Sanguo.BattlePlayer
{
    public sealed class BattleUnitStatistics
    {
        internal BattleUnitStatistics(string unitId, int side)
        {
            UnitId = unitId;
            Side = side;
        }

        public string UnitId { get; }
        public int Side { get; }
        public decimal DamageDealt { get; internal set; }
        public decimal DamageTaken { get; internal set; }
        public decimal Healing { get; internal set; }
    }

    public static class BattleReplayStatistics
    {
        public static IReadOnlyList<BattleUnitStatistics> Summarize(BattleReplay replay)
        {
            if (replay == null || replay.Events.Count == 0 || replay.FinalUnits.Count == 0)
                return Array.Empty<BattleUnitStatistics>();

            var rows = new List<BattleUnitStatistics>(replay.FinalUnits.Count);
            var units = new Dictionary<string, BattleUnitStatistics>(replay.FinalUnits.Count, StringComparer.Ordinal);
            foreach (var unit in replay.FinalUnits)
            {
                if (unit == null || string.IsNullOrEmpty(unit.UnitId) || unit.Side is not (0 or 1))
                    continue;
                var row = new BattleUnitStatistics(unit.UnitId, unit.Side);
                if (units.TryAdd(row.UnitId, row))
                    rows.Add(row);
            }

            bool hasQuantities = false;
            foreach (var entry in replay.Events)
            {
                if (entry == null)
                    continue;

                if ((entry.Type is "hit" or "skill" or "tactic") && entry.Damage > 0)
                {
                    if (entry.ActorId != null && units.TryGetValue(entry.ActorId, out var actor))
                    {
                        actor.DamageDealt += entry.Damage;
                        hasQuantities = true;
                    }
                    if (entry.TargetId != null && units.TryGetValue(entry.TargetId, out var target))
                    {
                        target.DamageTaken += entry.Damage;
                        hasQuantities = true;
                    }
                }
                else if (entry.Type == "heal" && entry.Heal > 0 && entry.ActorId != null &&
                         units.TryGetValue(entry.ActorId, out var healer))
                {
                    healer.Healing += entry.Heal;
                    hasQuantities = true;
                }
            }

            return hasQuantities ? rows.AsReadOnly() : Array.Empty<BattleUnitStatistics>();
        }
    }
}
