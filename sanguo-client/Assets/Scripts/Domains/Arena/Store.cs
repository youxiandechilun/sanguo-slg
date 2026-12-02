using System;
using System.Collections.Generic;

namespace Sanguo.Arena
{
    public sealed class ArenaSnapshot
    {
        internal ArenaSnapshot(ArenaSeat seat, IReadOnlyList<ArenaSeat> candidates, int remainingAttempts,
            DateTimeOffset? nextRefreshAt, ArenaResult lastBattle)
        {
            Seat = seat;
            Candidates = candidates;
            RemainingAttempts = remainingAttempts;
            NextRefreshAt = nextRefreshAt;
            LastBattle = lastBattle;
        }

        public ArenaSeat Seat { get; }
        public IReadOnlyList<ArenaSeat> Candidates { get; }
        public int RemainingAttempts { get; }
        public DateTimeOffset? NextRefreshAt { get; }
        public ArenaResult LastBattle { get; }
    }

    public sealed class ArenaStore
    {
        private static readonly ArenaSnapshot Empty =
            new ArenaSnapshot(null, Array.Empty<ArenaSeat>(), 0, null, null);

        public ArenaSnapshot Current { get; private set; } = Empty;
        public event Action<ArenaSnapshot> Changed;

        internal void Apply(ArenaAction action, ArenaResult result)
        {
            if (action == ArenaAction.Practice)
            {
                SetCurrent(new ArenaSnapshot(Current.Seat, Current.Candidates, Current.RemainingAttempts,
                    Current.NextRefreshAt, result));
                return;
            }

            IReadOnlyList<ArenaSeat> candidates = Current.Candidates;
            if (result.Seat == null)
                candidates = Array.Empty<ArenaSeat>();
            else if (action == ArenaAction.Refresh)
                candidates = result.Candidates;

            ArenaResult lastBattle = action == ArenaAction.Challenge ? result : Current.LastBattle;
            SetCurrent(new ArenaSnapshot(result.Seat, candidates, result.RemainingAttempts,
                result.NextRefreshAt, lastBattle));
        }

        internal void Reset() => SetCurrent(Empty);

        private void SetCurrent(ArenaSnapshot value)
        {
            Current = value;
            Changed?.Invoke(value);
        }
    }
}
