using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Growth
{
    public sealed class GrowthSnapshot
    {
        internal GrowthSnapshot(GrowthStatus status, GrowthReceipt receipt, IReadOnlyList<GrowthItem> items,
            long nextAfterId, bool requiresStatusRefresh, bool requiresItemRefresh)
        {
            Status = status;
            LastReceipt = receipt;
            Items = items;
            NextAfterId = nextAfterId;
            RequiresStatusRefresh = requiresStatusRefresh;
            RequiresItemRefresh = requiresItemRefresh;
        }

        public GrowthStatus Status { get; }
        public GrowthReceipt LastReceipt { get; }
        public IReadOnlyList<GrowthItem> Items { get; }
        public long NextAfterId { get; }
        public bool RequiresStatusRefresh { get; }
        public bool RequiresItemRefresh { get; }
        public long Version => Math.Max(Status?.Version ?? 0, LastReceipt?.Version ?? 0);
        public AccountGrowth Account => RequiresStatusRefresh
            ? LastReceipt?.Account ?? Status?.Growth?.Account : Status?.Growth?.Account;
    }

    public sealed class GrowthStore
    {
        private static readonly GrowthSnapshot Empty =
            new GrowthSnapshot(null, null, Array.Empty<GrowthItem>(), 0, true, true);

        public GrowthSnapshot Snapshot { get; private set; } = Empty;
        public event Action<GrowthSnapshot> Changed;

        internal void SetStatus(GrowthStatus status)
        {
            var previous = Snapshot;
            Set(new GrowthSnapshot(status, previous.LastReceipt, previous.Items, previous.NextAfterId,
                false, previous.RequiresItemRefresh));
        }

        internal void SetReceipt(GrowthReceipt receipt, bool changesState)
        {
            var previous = Snapshot;
            if (receipt.Version < previous.Version) return;
            Set(new GrowthSnapshot(previous.Status, receipt, previous.Items, previous.NextAfterId,
                previous.RequiresStatusRefresh || changesState, previous.RequiresItemRefresh || changesState));
        }

        internal void SetPage(GrowthItemPage page, bool append)
        {
            var previous = Snapshot;
            IReadOnlyList<GrowthItem> items = page.Items;
            if (append)
            {
                var seen = new HashSet<string>(StringComparer.Ordinal);
                var merged = new List<GrowthItem>(previous.Items.Count + items.Count);
                foreach (var item in previous.Items) if (seen.Add(item.Id)) merged.Add(item);
                foreach (var item in items) if (seen.Add(item.Id)) merged.Add(item);
                items = DomainCollections.FreezeList(merged);
            }

            Set(new GrowthSnapshot(previous.Status, previous.LastReceipt, items, page.NextAfterId,
                previous.RequiresStatusRefresh, false));
        }

        internal void Reset() => Set(Empty);

        private void Set(GrowthSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
