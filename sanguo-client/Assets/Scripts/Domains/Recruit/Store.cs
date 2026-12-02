using System;
using System.Collections.Generic;

namespace Sanguo.Domains.Recruit
{
    public sealed class RecruitSnapshot
    {
        internal RecruitSnapshot(DrawReceipt normal = null, DrawReceipt advanced = null, SynthesisReceipt synthesis = null)
        {
            Normal = normal;
            Advanced = advanced;
            LastSynthesis = synthesis;
        }

        public DrawReceipt Normal { get; }
        public DrawReceipt Advanced { get; }
        public SynthesisReceipt LastSynthesis { get; }
    }

    public sealed class RecruitStore
    {
        private const int ReceiptCapacity = 64;
        private readonly Queue<string> _recent = new Queue<string>(ReceiptCapacity);
        private readonly HashSet<string> _seen = new HashSet<string>(StringComparer.Ordinal);

        public RecruitSnapshot Snapshot { get; private set; } = new RecruitSnapshot();
        public event Action<RecruitSnapshot> Changed;

        internal void SetDraw(RecruitHall hall, DrawReceipt receipt)
        {
            if (!Remember(receipt.RequestId)) return;
            var snapshot = Snapshot;
            Set(hall == RecruitHall.Normal
                ? new RecruitSnapshot(receipt, snapshot.Advanced, snapshot.LastSynthesis)
                : new RecruitSnapshot(snapshot.Normal, receipt, snapshot.LastSynthesis));
        }

        internal void SetSynthesis(SynthesisReceipt receipt)
        {
            if (!Remember(receipt.RequestId)) return;
            Set(new RecruitSnapshot(Snapshot.Normal, Snapshot.Advanced, receipt));
        }

        internal void Reset()
        {
            _recent.Clear();
            _seen.Clear();
            Set(new RecruitSnapshot());
        }

        private bool Remember(string requestId)
        {
            if (string.IsNullOrEmpty(requestId)) return true;
            if (!_seen.Add(requestId)) return false;
            if (_recent.Count >= ReceiptCapacity) _seen.Remove(_recent.Dequeue());
            _recent.Enqueue(requestId);
            return true;
        }

        private void Set(RecruitSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
