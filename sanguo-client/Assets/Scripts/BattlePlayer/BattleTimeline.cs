using System;
using System.Collections.Generic;

namespace Sanguo.BattlePlayer
{
    internal enum BattleEventKind
    {
        Unknown, Spawn, Summon, Move, Hit, Cast, FallbackSkill, Status, Heal, Terrain, Die, Revive, Despawn, Rage
    }

    internal readonly struct TimelineEvent
    {
        public TimelineEvent(BattleEventKind kind, in BattleStageEvent stage)
        {
            Kind = kind;
            Stage = stage;
        }

        public readonly BattleEventKind Kind;
        public readonly BattleStageEvent Stage;
    }

    internal sealed class BattleTimeline
    {
        public BattleTimeline(BattleReplay replay, LandscapeGridMapper mapper,
            IReadOnlyList<BattleInitialUnit> initialUnits)
        {
            if (replay.TickRateHz <= 0 || replay.TotalTicks < 0)
                throw new ArgumentException("战报帧率或总帧数无效。", nameof(replay));

            var indices = new Dictionary<string, int>(StringComparer.Ordinal);
            var units = new List<UnitTimeline>();
            if (initialUnits != null)
            {
                for (int i = 0; i < initialUnits.Count; i++)
                {
                    BattleInitialUnit initial = initialUnits[i];
                    if (string.IsNullOrEmpty(initial.UnitId) || indices.ContainsKey(initial.UnitId))
                        throw new ArgumentException("初始阵位的方阵 ID 为空或重复。", nameof(initialUnits));

                    UnitTimeline unit = units[FindOrAdd(initial.UnitId, indices, units)];
                    unit.Side = initial.Side;
                    BattlePoint point = mapper.MapSlot(initial.Side, initial.Row, initial.Column);
                    unit.X.Add(0, -1, point.X);
                    unit.Y.Add(0, -1, point.Y);
                }
            }

            for (int i = 0; i < replay.FinalUnits.Count; i++)
            {
                BattleUnitResult final = replay.FinalUnits[i];
                if (final == null || string.IsNullOrEmpty(final.UnitId) || (uint)final.Side > 1)
                    throw new ArgumentException("战报最终方阵无效。", nameof(replay));

                UnitTimeline unit = units[FindOrAdd(final.UnitId, indices, units)];
                if (unit.Final != null || (unit.Side >= 0 && unit.Side != final.Side))
                    throw new ArgumentException("战报最终方阵重复或与初始阵营不符。", nameof(replay));
                unit.Side = final.Side;
                unit.Final = final;
            }

            Events = new TimelineEvent[replay.Events.Count];
            int previousTick = 0;
            for (int i = 0; i < replay.Events.Count; i++)
            {
                ReplayEvent entry = replay.Events[i];
                if (entry == null || entry.Tick < previousTick || entry.Tick > replay.TotalTicks)
                    throw new ArgumentException("战报事件必须按合法帧号顺序排列。", nameof(replay));

                previousTick = entry.Tick;
                int actor = FindOrAdd(entry.ActorId, indices, units);
                int target = FindOrAdd(entry.TargetId, indices, units);
                BattleEventKind kind = Classify(entry);
                Events[i] = new TimelineEvent(kind, new BattleStageEvent(entry, actor, target));
                TrackSamples(kind, entry, i, GetUnit(units, actor), GetUnit(units, target), mapper);
            }

            Units = units.ToArray();
            for (int i = 0; i < Units.Length; i++)
                Units[i].SealTracks();
        }

        public UnitTimeline[] Units { get; }
        public TimelineEvent[] Events { get; }

        private static int FindOrAdd(string id, Dictionary<string, int> indices, List<UnitTimeline> units)
        {
            if (string.IsNullOrEmpty(id))
                return -1;
            if (indices.TryGetValue(id, out int index))
                return index;

            index = units.Count;
            units.Add(new UnitTimeline(id));
            indices.Add(id, index);
            return index;
        }

        private static UnitTimeline GetUnit(List<UnitTimeline> units, int index) =>
            index >= 0 ? units[index] : null;

        private static void TrackSamples(BattleEventKind kind, ReplayEvent entry, int sequence, UnitTimeline actor,
            UnitTimeline target, LandscapeGridMapper mapper)
        {
            switch (kind)
            {
                case BattleEventKind.Summon:
                    if (target != null && actor != null)
                    {
                        target.Side = actor.Side;
                        // 服务端分身与召唤者使用同一出生坐标。
                        if (actor.X.TryGetLast(out double x) && actor.Y.TryGetLast(out double y))
                        {
                            target.X.Add(entry.Tick, sequence, x);
                            target.Y.Add(entry.Tick, sequence, y);
                        }
                    }
                    break;

                case BattleEventKind.Move:
                    if (actor != null)
                    {
                        BattlePoint point = mapper.Normalize(entry.X, entry.Y);
                        actor.X.Add(entry.Tick, sequence, point.X);
                        actor.Y.Add(entry.Tick, sequence, point.Y);
                    }
                    break;

                case BattleEventKind.Spawn:
                case BattleEventKind.Rage:
                    actor?.Rage.Add(entry.Tick, sequence, entry.Rage);
                    break;
            }

            UnitTimeline recipient = kind switch
            {
                BattleEventKind.Spawn or BattleEventKind.Move or BattleEventKind.Rage => actor,
                BattleEventKind.Summon or BattleEventKind.Hit or BattleEventKind.FallbackSkill or BattleEventKind.Heal or
                    BattleEventKind.Die or BattleEventKind.Despawn or BattleEventKind.Terrain => target,
                BattleEventKind.Revive => target ?? actor,
                _ => entry.Heal > 0 || entry.Damage > 0 ? target : null
            };
            recipient?.Hp.Add(entry.Tick, sequence, entry.RemainingHp);
        }

        private static BattleEventKind Classify(ReplayEvent entry) => entry.Type switch
        {
            "charge" or "spawn" => BattleEventKind.Spawn,
            "summon" => BattleEventKind.Summon,
            "move" => BattleEventKind.Move,
            "skill" when entry.SkillLabel?.EndsWith("·无双绝技", StringComparison.Ordinal) == true =>
                BattleEventKind.FallbackSkill,
            "hit" or "skill" => BattleEventKind.Hit,
            "cast" => BattleEventKind.Cast,
            "heal" => BattleEventKind.Heal,
            "tactic" or "terrain" or "weather" => BattleEventKind.Terrain,
            "death" => BattleEventKind.Die,
            "revive" => BattleEventKind.Revive,
            "despawn" => BattleEventKind.Despawn,
            "rage" => BattleEventKind.Rage,
            "status" or "status_end" or "dispel" or "shield" or "guard" or "consume" or
                "revive_pending" => BattleEventKind.Status,
            _ => BattleEventKind.Unknown
        };
    }

    internal sealed class UnitTimeline
    {
        public UnitTimeline(string unitId) => UnitId = unitId;

        public string UnitId { get; }
        public int Side { get; set; } = -1;
        public BattleUnitResult Final { get; set; }
        public readonly SampleTrack X = new SampleTrack();
        public readonly SampleTrack Y = new SampleTrack();
        public readonly SampleTrack Hp = new SampleTrack();
        public readonly SampleTrack Rage = new SampleTrack();
        public bool Visible;

        public void Reset()
        {
            Visible = false;
            X.Reset();
            Y.Reset();
            Hp.Reset();
            Rage.Reset();
        }

        public void SealTracks()
        {
            X.Seal();
            Y.Seal();
            Hp.Seal();
            Rage.Seal();
        }

        public BattleUnitFrame Sample(double tick, bool settled, int throughEvent = int.MaxValue)
        {
            bool hasX = X.Read(tick, throughEvent, out double x);
            bool hasY = Y.Read(tick, throughEvent, out double y);
            bool hasHp = Hp.Read(tick, throughEvent, out double hp);
            bool hasRage = Rage.Read(tick, throughEvent, out double rage);
            bool visible = Visible;
            if (settled && Final != null)
            {
                hp = Final.Hp;
                rage = Final.Rage;
                visible = hp > 0;
                hasHp = hasRage = true;
            }
            else if (settled)
            {
                // 分身在最终参战方阵中没有条目。
                visible = false;
            }

            return new BattleUnitFrame(UnitId, Side, visible, new BattlePoint(x, y), hasX && hasY,
                hp, hasHp, rage, hasRage);
        }
    }

    internal sealed class SampleTrack
    {
        private struct Sample
        {
            public Sample(int tick, int sequence, double value)
            {
                Tick = tick;
                Sequence = sequence;
                Value = value;
                LastIndexAtTick = 0;
            }

            public int Tick { get; }
            public int Sequence { get; }
            public double Value { get; }
            public int LastIndexAtTick { get; set; }
        }

        private readonly List<Sample> _samples = new List<Sample>();
        private int _cursor;

        public void Add(int tick, int sequence, double value) =>
            _samples.Add(new Sample(tick, sequence, value));

        public void Seal()
        {
            int lastAtTick = _samples.Count - 1;
            for (int i = lastAtTick; i >= 0; i--)
            {
                Sample sample = _samples[i];
                if (sample.Tick != _samples[lastAtTick].Tick)
                    lastAtTick = i;
                sample.LastIndexAtTick = lastAtTick;
                _samples[i] = sample;
            }
        }

        public bool TryGetLast(out double value)
        {
            bool found = _samples.Count > 0;
            value = found ? _samples[_samples.Count - 1].Value : 0;
            return found;
        }

        public void Reset() => _cursor = 0;

        public bool Read(double tick, int throughEvent, out double value)
        {
            value = 0;
            if (_samples.Count == 0 || !HasReached(_samples[0], tick, throughEvent))
                return false;

            while (_cursor + 1 < _samples.Count && HasReached(_samples[_cursor + 1], tick, throughEvent))
                _cursor++;

            Sample current = _samples[_cursor];
            value = current.Value;
            if (throughEvent == int.MaxValue && _cursor + 1 < _samples.Count)
            {
                // 普通帧插值指向下个逻辑帧的最终样本，回调读取对应事件的样本。
                Sample next = _samples[_samples[_cursor + 1].LastIndexAtTick];
                // 帧差超过一帧代表中间没有变化，保留静止区间。
                double fraction = Math.Max(0, tick - (next.Tick - 1));
                value += (next.Value - current.Value) * fraction;
            }
            return true;
        }

        private static bool HasReached(Sample sample, double tick, int throughEvent) =>
            sample.Tick < tick || sample.Tick == tick && sample.Sequence <= throughEvent;
    }
}
