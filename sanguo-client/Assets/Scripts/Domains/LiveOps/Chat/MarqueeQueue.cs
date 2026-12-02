using System;
using System.Collections.Generic;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Chat
{
    public sealed class MarqueeQueue
    {
        private readonly Queue<GameStreamMessage> _waiting;
        private readonly RecentNotice[] _recent;
        private readonly int _defaultSeconds;
        private readonly int _collapseSeconds;
        private readonly int _capacity;
        private int _nextRecent;
        private double _elapsed;
        private double _remaining;

        public MarqueeQueue(int capacity = 5, int defaultSeconds = 5, int collapseSeconds = 30)
        {
            if (capacity < 1 || defaultSeconds < 1 || collapseSeconds < 0)
                throw new ArgumentOutOfRangeException(nameof(capacity));
            _capacity = capacity;
            _waiting = new Queue<GameStreamMessage>(capacity);
            _recent = new RecentNotice[capacity * 4];
            _defaultSeconds = defaultSeconds;
            _collapseSeconds = collapseSeconds;
        }

        public GameStreamMessage Current { get; private set; }
        public double RemainingSeconds => _remaining;
        public event Action<GameStreamMessage> Changed;

        public void Enqueue(GameStreamMessage message)
        {
            var notice = message?.Notice;
            if (notice == null) return;
            if (!string.IsNullOrEmpty(notice.Subject))
            {
                foreach (var item in _recent)
                {
                    if (item.Until > _elapsed && item.Subject == notice.Subject && item.Kind == notice.Kind)
                        return;
                }
                _recent[_nextRecent] = new RecentNotice(notice.Subject, notice.Kind, _elapsed + _collapseSeconds);
                _nextRecent = (_nextRecent + 1) % _recent.Length;
            }
            if (_waiting.Count == _capacity)
                _waiting.Dequeue();
            _waiting.Enqueue(message);
        }

        public void Tick(double deltaSeconds)
        {
            if (deltaSeconds < 0 || double.IsNaN(deltaSeconds) || double.IsInfinity(deltaSeconds))
                return;
            _elapsed += deltaSeconds;
            if (Current != null)
            {
                _remaining = Math.Max(0, _remaining - deltaSeconds);
                if (_remaining > 0) return;
            }

            if (_waiting.Count > 0)
            {
                Current = _waiting.Dequeue();
                _remaining = Current.Notice.DisplaySeconds > 0 ? Current.Notice.DisplaySeconds : _defaultSeconds;
                Changed?.Invoke(Current);
            }
            else if (Current != null)
            {
                Current = null;
                Changed?.Invoke(null);
            }
        }

        public void Reset()
        {
            _waiting.Clear();
            Array.Clear(_recent, 0, _recent.Length);
            _nextRecent = 0;
            _elapsed = 0;
            _remaining = 0;
            if (Current == null) return;
            Current = null;
            Changed?.Invoke(null);
        }

        private readonly struct RecentNotice
        {
            public RecentNotice(string subject, string kind, double until)
            {
                Subject = subject;
                Kind = kind;
                Until = until;
            }

            public string Subject { get; }
            public string Kind { get; }
            public double Until { get; }
        }
    }
}
