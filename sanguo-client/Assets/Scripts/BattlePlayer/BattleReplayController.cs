using System;
using System.Collections.Generic;

namespace Sanguo.BattlePlayer
{
    public sealed class BattleReplayController
    {
        private readonly LandscapeGridMapper _mapper;
        private IBattleStageListener[] _listeners = Array.Empty<IBattleStageListener>();
        private BattleTimeline _timeline;
        private BattleUnitFrame[] _frames = Array.Empty<BattleUnitFrame>();
        private int _nextEvent;
        private double _currentTick;
        private int _playbackGeneration;
        private int _observedEvent = int.MaxValue;
        private readonly Queue<PlaybackControl> _pendingControls = new Queue<PlaybackControl>(4);
        private int _notificationDepth;
        private bool _drainingControls;

        public BattleReplayController(LandscapeGridMapper mapper = null) =>
            _mapper = mapper ?? new LandscapeGridMapper();

        public BattleReplay Replay { get; private set; }
        public BattlePlaybackState State { get; private set; }
        public BattlePlaybackSpeed Speed { get; private set; } = BattlePlaybackSpeed.Normal;
        public int UnitCount => _frames.Length;
        public double ElapsedSeconds => Replay == null ? 0 : _currentTick / Replay.TickRateHz;
        public double DurationSeconds => Replay == null ? 0 : (double)Replay.TotalTicks / Replay.TickRateHz;

        public event Action<BattlePlaybackState> StateChanged;
        public event Action<BattleStageEvent> EventPlayed;
        public event Action<BattlePlaybackResult> BattleEnded;

        public BattleUnitFrame GetUnitFrame(int index) => _observedEvent == int.MaxValue
            ? _frames[index]
            : _timeline.Units[index].Sample(_currentTick, false, _observedEvent);

        public void AddListener(IBattleStageListener listener)
        {
            if (listener == null)
                throw new ArgumentNullException(nameof(listener));
            if (Array.IndexOf(_listeners, listener) >= 0)
                return;

            var listeners = new IBattleStageListener[_listeners.Length + 1];
            Array.Copy(_listeners, listeners, _listeners.Length);
            listeners[listeners.Length - 1] = listener;
            _listeners = listeners;
        }

        public void RemoveListener(IBattleStageListener listener)
        {
            int index = Array.IndexOf(_listeners, listener);
            if (index < 0)
                return;

            var listeners = new IBattleStageListener[_listeners.Length - 1];
            Array.Copy(_listeners, 0, listeners, 0, index);
            Array.Copy(_listeners, index + 1, listeners, index, listeners.Length - index);
            _listeners = listeners;
        }

        public void Load(BattleReplay replay, IReadOnlyList<BattleInitialUnit> initialUnits = null)
        {
            if (replay == null)
                throw new ArgumentNullException(nameof(replay));

            var timeline = new BattleTimeline(replay, _mapper, initialUnits);
            if (DeferControl(ControlKind.Load, replay, timeline))
                return;
            SetPlayback(replay, timeline);
        }

        private void SetPlayback(BattleReplay replay, BattleTimeline timeline)
        {
            Replay = replay;
            _timeline = timeline;
            _frames = new BattleUnitFrame[timeline.Units.Length];
            Rewind();
            SetState(BattlePlaybackState.Ready);
        }

        public void Reset()
        {
            if (DeferControl(ControlKind.Reset))
                return;

            _playbackGeneration++;
            Replay = null;
            _timeline = null;
            _frames = Array.Empty<BattleUnitFrame>();
            _currentTick = 0;
            _nextEvent = 0;
            SetState(BattlePlaybackState.Empty);
        }

        public void Play()
        {
            if (DeferControl(ControlKind.Play))
                return;
            if (State != BattlePlaybackState.Ready && State != BattlePlaybackState.Paused)
                return;

            int generation = _playbackGeneration;
            SetState(BattlePlaybackState.Playing);
            if (generation == _playbackGeneration)
                Tick(0);
        }

        public void Pause()
        {
            if (DeferControl(ControlKind.Pause))
                return;
            if (State == BattlePlaybackState.Playing)
                SetState(BattlePlaybackState.Paused);
        }

        public void SetSpeed(BattlePlaybackSpeed speed)
        {
            if (speed < BattlePlaybackSpeed.Normal || speed > BattlePlaybackSpeed.Triple)
                throw new ArgumentOutOfRangeException(nameof(speed));
            Speed = speed;
        }

        public void Restart()
        {
            if (DeferControl(ControlKind.Restart))
                return;
            if (Replay == null)
                return;

            Rewind();
            int generation = _playbackGeneration;
            SetState(BattlePlaybackState.Ready);
            if (generation == _playbackGeneration)
                Play();
        }

        public void Tick(double deltaSeconds)
        {
            if (State != BattlePlaybackState.Playing || _notificationDepth != 0)
                return;
            if (deltaSeconds < 0 || double.IsNaN(deltaSeconds) || double.IsInfinity(deltaSeconds))
                throw new ArgumentOutOfRangeException(nameof(deltaSeconds));

            // 非整数倍的帧时长会累积舍入误差，在逻辑帧边界处对齐。
            double target = Math.Min(Replay.TotalTicks, _currentTick + deltaSeconds * Replay.TickRateHz * (int)Speed);
            double nearestTick = Math.Round(target);
            if (Math.Abs(target - nearestTick) < 1e-9)
                target = nearestTick;

            int generation = _playbackGeneration;
            TimelineEvent[] events = _timeline.Events;
            while (_nextEvent < events.Length && events[_nextEvent].Stage.Data.Tick <= target)
            {
                int sequence = _nextEvent++;
                ref readonly TimelineEvent item = ref events[sequence];
                _currentTick = item.Stage.Data.Tick;
                Apply(in item, sequence);
                if (generation != _playbackGeneration || State != BattlePlaybackState.Playing)
                    return;
            }

            _currentTick = target;
            if (_currentTick >= Replay.TotalTicks)
                End(false);
            else
                SampleFrames(false);
        }

        public void Skip()
        {
            if (DeferControl(ControlKind.Skip))
                return;
            if (State != BattlePlaybackState.Empty && State != BattlePlaybackState.Finished)
                End(true);
        }

        private void Rewind()
        {
            _playbackGeneration++;
            _currentTick = 0;
            _nextEvent = 0;
            UnitTimeline[] units = _timeline.Units;
            for (int i = 0; i < units.Length; i++)
                units[i].Reset();
            SampleFrames(false, -1);
        }

        private void Apply(in TimelineEvent item, int sequence)
        {
            BattleStageEvent stage = item.Stage;
            UnitTimeline[] units = _timeline.Units;
            switch (item.Kind)
            {
                case BattleEventKind.Spawn:
                    SetVisible(units, stage.ActorIndex, true);
                    break;
                case BattleEventKind.Summon:
                    SetVisible(units, stage.TargetIndex, true);
                    break;
                case BattleEventKind.Revive:
                    SetVisible(units, stage.TargetIndex >= 0 ? stage.TargetIndex : stage.ActorIndex, true);
                    break;
                case BattleEventKind.Die:
                case BattleEventKind.Despawn:
                    SetVisible(units, stage.TargetIndex, false);
                    break;
            }

            if (stage.ActorIndex >= 0)
                _frames[stage.ActorIndex] = units[stage.ActorIndex].Sample(_currentTick, false, sequence);
            if (stage.TargetIndex >= 0 && stage.TargetIndex != stage.ActorIndex)
                _frames[stage.TargetIndex] = units[stage.TargetIndex].Sample(_currentTick, false, sequence);

            IBattleStageListener[] listeners = _listeners;
            _observedEvent = sequence;
            _notificationDepth++;
            try
            {
                for (int i = 0; i < listeners.Length; i++)
                    Notify(listeners[i], in item);
                EventPlayed?.Invoke(stage);
            }
            finally
            {
                _observedEvent = int.MaxValue;
                FinishNotification();
            }
        }

        private static void Notify(IBattleStageListener listener, in TimelineEvent item)
        {
            switch (item.Kind)
            {
                case BattleEventKind.Spawn:
                case BattleEventKind.Summon:
                    listener.OnUnitSpawn(in item.Stage);
                    break;
                case BattleEventKind.Move:
                    listener.OnUnitMove(in item.Stage);
                    break;
                case BattleEventKind.Hit:
                    listener.OnHit(in item.Stage);
                    break;
                case BattleEventKind.Cast:
                    listener.OnSkillCast(in item.Stage);
                    break;
                case BattleEventKind.FallbackSkill:
                    listener.OnSkillCast(in item.Stage);
                    listener.OnHit(in item.Stage);
                    break;
                case BattleEventKind.Heal:
                    listener.OnHeal(in item.Stage);
                    break;
                case BattleEventKind.Terrain:
                    listener.OnTerrainEffect(in item.Stage);
                    break;
                case BattleEventKind.Die:
                    listener.OnUnitDie(in item.Stage);
                    break;
                case BattleEventKind.Status:
                case BattleEventKind.Rage:
                case BattleEventKind.Revive:
                case BattleEventKind.Despawn:
                    listener.OnStatusChange(in item.Stage);
                    break;
            }

            if (item.Stage.Data.Damage > 0 && item.Kind != BattleEventKind.Hit &&
                item.Kind != BattleEventKind.FallbackSkill &&
                item.Stage.Data.Type != "shield")
                listener.OnHit(in item.Stage);
            if (item.Stage.Data.Heal > 0 && item.Kind != BattleEventKind.Heal)
                listener.OnHeal(in item.Stage);
        }

        private static void SetVisible(UnitTimeline[] units, int index, bool visible)
        {
            if (index >= 0)
                units[index].Visible = visible;
        }

        private void SampleFrames(bool settled, int throughEvent = int.MaxValue)
        {
            UnitTimeline[] units = _timeline.Units;
            for (int i = 0; i < units.Length; i++)
                _frames[i] = units[i].Sample(_currentTick, settled, throughEvent);
        }

        private void End(bool skipped)
        {
            _playbackGeneration++;
            var result = new BattlePlaybackResult(Replay, skipped);
            _currentTick = Replay.TotalTicks;
            SampleFrames(true);

            IBattleStageListener[] listeners = _listeners;
            _notificationDepth++;
            try
            {
                SetState(BattlePlaybackState.Finished);
                for (int i = 0; i < listeners.Length; i++)
                    listeners[i].OnBattleEnd(in result);
                BattleEnded?.Invoke(result);
            }
            finally
            {
                FinishNotification();
            }
        }

        private void SetState(BattlePlaybackState value)
        {
            if (State == value)
                return;
            State = value;
            _notificationDepth++;
            try
            {
                StateChanged?.Invoke(value);
            }
            finally
            {
                FinishNotification();
            }
        }

        private bool DeferControl(ControlKind kind, BattleReplay replay = null, BattleTimeline timeline = null)
        {
            if (_notificationDepth == 0)
                return false;

            _pendingControls.Enqueue(new PlaybackControl(kind, replay, timeline));
            return true;
        }

        private void FinishNotification()
        {
            _notificationDepth--;
            if (_notificationDepth != 0 || _drainingControls || _pendingControls.Count == 0)
                return;

            _drainingControls = true;
            try
            {
                while (_pendingControls.Count > 0)
                {
                    PlaybackControl control = _pendingControls.Dequeue();
                    switch (control.Kind)
                    {
                        case ControlKind.Load: SetPlayback(control.Replay, control.Timeline); break;
                        case ControlKind.Reset: Reset(); break;
                        case ControlKind.Play: Play(); break;
                        case ControlKind.Pause: Pause(); break;
                        case ControlKind.Restart: Restart(); break;
                        case ControlKind.Skip: Skip(); break;
                    }
                }
            }
            finally
            {
                _drainingControls = false;
            }
        }

        private enum ControlKind { Load, Reset, Play, Pause, Restart, Skip }

        private readonly struct PlaybackControl
        {
            public PlaybackControl(ControlKind kind, BattleReplay replay, BattleTimeline timeline)
            {
                Kind = kind;
                Replay = replay;
                Timeline = timeline;
            }

            public ControlKind Kind { get; }
            public BattleReplay Replay { get; }
            public BattleTimeline Timeline { get; }
        }
    }
}
