using System;
using System.Diagnostics;

namespace Sanguo.Core
{
    public sealed class ServerClock
    {
        private static readonly TimeSpan ShanghaiOffset = TimeSpan.FromHours(8);
        private readonly Func<long> _monotonic;
        private readonly object _gate = new object();
        private long _anchorServerTime;
        private long _anchorMonotonic;
        private long _lastSample;
        private bool _calibrated;

        public ServerClock() : this(
            () => DateTimeOffset.UtcNow.ToUnixTimeMilliseconds(),
            () => (long)(Stopwatch.GetTimestamp() * (1000.0 / Stopwatch.Frequency)))
        {
        }

        public ServerClock(Func<long> unixMilliseconds, Func<long> monotonicMilliseconds)
        {
            _monotonic = monotonicMilliseconds ?? throw new ArgumentNullException(nameof(monotonicMilliseconds));
            _anchorServerTime = (unixMilliseconds ?? throw new ArgumentNullException(nameof(unixMilliseconds)))();
            _anchorMonotonic = _monotonic();
        }

        public long MonotonicMilliseconds => _monotonic();
        public bool IsCalibrated { get { lock (_gate) return _calibrated; } }

        public long UnixTimeMilliseconds
        {
            get
            {
                lock (_gate)
                    return _anchorServerTime + Math.Max(0, _monotonic() - _anchorMonotonic);
            }
        }

        public void Calibrate(long serverTimeMilliseconds, long roundTripMilliseconds = 0)
        {
            if (serverTimeMilliseconds <= 0 || serverTimeMilliseconds > 253402300799999)
                return;
            lock (_gate)
            {
                if (_calibrated && serverTimeMilliseconds < _lastSample)
                    return;
                _anchorServerTime = serverTimeMilliseconds + Math.Min(10000, Math.Max(0, roundTripMilliseconds / 2));
                _anchorMonotonic = _monotonic();
                _lastSample = serverTimeMilliseconds;
                _calibrated = true;
            }
        }

        public DateTimeOffset ShanghaiNow =>
            DateTimeOffset.FromUnixTimeMilliseconds(UnixTimeMilliseconds).ToOffset(ShanghaiOffset);

        public int BusinessDay
        {
            get
            {
                var now = ShanghaiNow;
                return now.Year * 10000 + now.Month * 100 + now.Day;
            }
        }

        public TimeSpan UntilDailyReset()
        {
            var now = ShanghaiNow;
            return new DateTimeOffset(now.Date.AddDays(1), ShanghaiOffset) - now;
        }

        public TimeSpan UntilWeeklyReset()
        {
            var now = ShanghaiNow;
            int days = (1 - (int)now.DayOfWeek + 7) % 7;
            return new DateTimeOffset(now.Date.AddDays(days == 0 ? 7 : days), ShanghaiOffset) - now;
        }

        public long RemainingMilliseconds(long deadline) => Math.Max(0, deadline - UnixTimeMilliseconds);
    }
}
