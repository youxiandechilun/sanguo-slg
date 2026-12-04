using System;
using System.Collections.Generic;
using Newtonsoft.Json;

namespace Sanguo.BattlePlayer
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattleReplayEnvelope
    {
        [JsonProperty("code")] public int Code { get; private set; }
        [JsonProperty("msg")] public string Message { get; private set; }
        [JsonProperty("server_time")] public long ServerTime { get; private set; }
        [JsonProperty("data")] public BattleReplay Data { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattleReplay
    {
        private IReadOnlyList<ReplayEvent> _events = Array.Empty<ReplayEvent>();
        private IReadOnlyList<BattleUnitResult> _finalUnits = Array.Empty<BattleUnitResult>();

        [JsonProperty("seed")] public long Seed { get; private set; }
        [JsonProperty("tick_rate_hz")] public int TickRateHz { get; private set; }
        [JsonProperty("winner_side")] public int WinnerSide { get; private set; }
        [JsonProperty("total_ticks")] public int TotalTicks { get; private set; }
        [JsonProperty("result_reason")] public string ResultReason { get; private set; }
        [JsonProperty("source")] public string Source { get; private set; }
        [JsonProperty("config_version")] public string ConfigVersion { get; private set; }
        [JsonProperty("scene_type")] public string SceneType { get; private set; }

        [JsonProperty("events")]
        public IReadOnlyList<ReplayEvent> Events
        {
            get => _events;
            private set => _events = Freeze(value);
        }

        [JsonProperty("final_units")]
        public IReadOnlyList<BattleUnitResult> FinalUnits
        {
            get => _finalUnits;
            private set => _finalUnits = Freeze(value);
        }

        public BattleReplay WithSceneFallback(string sceneType)
        {
            if (!string.IsNullOrEmpty(SceneType) || string.IsNullOrEmpty(sceneType))
                return this;
            var replay = (BattleReplay)MemberwiseClone();
            replay.SceneType = sceneType;
            return replay;
        }

        internal static IReadOnlyList<T> Freeze<T>(IReadOnlyList<T> values)
        {
            if (values == null || values.Count == 0)
                return Array.Empty<T>();

            var copy = new T[values.Count];
            for (int i = 0; i < copy.Length; i++)
                copy[i] = values[i];
            return Array.AsReadOnly(copy);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattleUnitResult
    {
        [JsonProperty("unit_id")] public string UnitId { get; private set; }
        [JsonProperty("side")] public int Side { get; private set; }
        [JsonProperty("hp")] public long Hp { get; private set; }
        [JsonProperty("rage")] public double Rage { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ReplayEvent
    {
        [JsonProperty("tick")] public int Tick { get; private set; }
        [JsonProperty("type")] public string Type { get; private set; }
        [JsonProperty("actor_id")] public string ActorId { get; private set; }
        [JsonProperty("target_id")] public string TargetId { get; private set; }
        [JsonProperty("damage")] public long Damage { get; private set; }
        [JsonProperty("heal")] public long Heal { get; private set; }
        [JsonProperty("x")] public double X { get; private set; }
        [JsonProperty("y")] public double Y { get; private set; }
        [JsonProperty("rage")] public double Rage { get; private set; }
        [JsonProperty("crit")] public bool Crit { get; private set; }
        [JsonProperty("dodged")] public bool Dodged { get; private set; }
        [JsonProperty("blocked")] public bool Blocked { get; private set; }
        [JsonProperty("remain_hp")] public long RemainingHp { get; private set; }
        [JsonProperty("skill_label")] public string SkillLabel { get; private set; }
    }
}
