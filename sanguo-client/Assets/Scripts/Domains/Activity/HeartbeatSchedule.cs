using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Core;
using Sanguo.Network;

namespace Sanguo.Domains.Activity
{
    internal sealed class ActivityHeartbeatSchedule
    {
        private const long ListPollMilliseconds = 30000;
        private const long DefaultIntervalMilliseconds = 30000;
        private readonly ActivityService _service;
        private readonly GameHttpClient _http;
        private readonly ServerClock _clock;
        private readonly IReadOnlyDictionary<string, long> _intervals;
        private readonly Dictionary<string, Deadline> _due = new Dictionary<string, Deadline>(StringComparer.Ordinal);
        private CancellationTokenSource _foreground = new CancellationTokenSource();
        private Task _operation = Task.CompletedTask;
        private long _nextListPoll;

        public ActivityHeartbeatSchedule(ActivityService service, GameHttpClient http, ServerClock clock,
            IReadOnlyDictionary<string, long> intervals)
        {
            _service = service;
            _http = http;
            _clock = clock;
            _intervals = intervals;
        }

        public bool IsForeground => _foreground != null;
        public event Action<Exception> Failed;

        public void SetForeground(bool foreground)
        {
            if (foreground == IsForeground) return;
            if (foreground)
            {
                _foreground = new CancellationTokenSource();
                Reset();
                return;
            }

            var lifetime = _foreground;
            _foreground = null;
            using (lifetime) lifetime.Cancel();
        }

        public void Reset()
        {
            _due.Clear();
            _nextListPoll = 0;
        }

        public void Tick(ActivitySnapshot snapshot)
        {
            if (!IsForeground || !_operation.IsCompleted || string.IsNullOrEmpty(_http.AccessToken)) return;

            var clockMilliseconds = _clock.UnixTimeMilliseconds;
            var monotonicMilliseconds = _clock.MonotonicMilliseconds;
            var hasOnline = false;
            ActivityEntry due = null;
            for (var i = 0; i < snapshot.Activities.Count; i++)
            {
                var entry = snapshot.Activities[i];
                if (entry.Template != ActivityTemplate.OnlineReward || entry.Gate?.Met == false ||
                    !entry.Window.Contains(clockMilliseconds))
                    continue;

                hasOnline = true;
                if (!_due.TryGetValue(entry.Id, out var deadline) || deadline.Cycle != entry.Window.Key ||
                    monotonicMilliseconds >= deadline.MonotonicMilliseconds)
                {
                    due = entry;
                    break;
                }
            }

            if (monotonicMilliseconds >= _nextListPoll &&
                (snapshot.RequiresRefresh || !hasOnline || snapshot.BusinessDay != _clock.BusinessDay))
            {
                _nextListPoll = monotonicMilliseconds + ListPollMilliseconds;
                _operation = RunAsync(null, _foreground.Token);
            }
            else if (due != null)
            {
                _due[due.Id] = new Deadline(due.Window.Key, monotonicMilliseconds + IntervalMilliseconds(due));
                _operation = RunAsync(due.Id, _foreground.Token);
            }
        }

        private long IntervalMilliseconds(ActivityEntry entry)
        {
            if (entry.Details is OnlineRewardDetails online && online.MaxStepSeconds > 0)
                return Math.Min(DefaultIntervalMilliseconds / 1000, online.MaxStepSeconds) * 1000;

            return _intervals.TryGetValue(entry.Id, out var configured) ? configured : DefaultIntervalMilliseconds;
        }

        private async Task RunAsync(string activityId, CancellationToken cancellationToken)
        {
            try
            {
                if (activityId == null)
                    await _service.RefreshAsync(cancellationToken);
                else
                    await _service.HeartbeatAsync(activityId, cancellationToken: cancellationToken);
            }
            catch (OperationCanceledException)
            {
            }
            catch (Exception error)
            {
                if (!cancellationToken.IsCancellationRequested) Failed?.Invoke(error);
            }
        }

        private readonly struct Deadline
        {
            public Deadline(string cycle, long monotonicMilliseconds)
            {
                Cycle = cycle;
                MonotonicMilliseconds = monotonicMilliseconds;
            }

            public string Cycle { get; }
            public long MonotonicMilliseconds { get; }
        }
    }
}
