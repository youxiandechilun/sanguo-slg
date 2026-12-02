using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Inventory
{
    public sealed class InventorySnapshot
    {
        internal InventorySnapshot(IReadOnlyDictionary<string, long> quantities, IReadOnlyList<OverflowParcel> overflow,
            long nextOverflow, bool requiresRefresh)
        {
            Quantities = quantities;
            OverflowMail = overflow;
            NextOverflow = nextOverflow;
            RequiresRefresh = requiresRefresh;
        }

        public IReadOnlyDictionary<string, long> Quantities { get; }
        public IReadOnlyList<OverflowParcel> OverflowMail { get; }
        public long NextOverflow { get; }
        public bool RequiresRefresh { get; }

        public long QuantityOf(string itemId) => Quantities.TryGetValue(itemId, out var quantity) ? quantity : 0;
    }

    public sealed class InventoryStore
    {
        private static readonly InventorySnapshot Empty =
            new InventorySnapshot(DomainCollections.EmptyMap<long>(), Array.Empty<OverflowParcel>(), 0, true);

        public InventorySnapshot Snapshot { get; private set; } = Empty;
        public event Action<InventorySnapshot> Changed;

        internal void SetPage(InventoryPage page, bool append)
        {
            var quantities = new Dictionary<string, long>(page.Balances.Count, StringComparer.Ordinal);
            foreach (var balance in page.Balances) quantities[balance.ItemId] = balance.Quantity;

            IReadOnlyList<OverflowParcel> parcels = page.OverflowMail;
            if (append)
            {
                var byId = new SortedDictionary<long, OverflowParcel>();
                foreach (var parcel in Snapshot.OverflowMail) byId[parcel.ParcelId] = parcel;
                foreach (var parcel in page.OverflowMail) byId[parcel.ParcelId] = parcel;
                parcels = DomainCollections.FreezeList(byId.Values);
            }

            Set(new InventorySnapshot(DomainCollections.FreezeMap(quantities), parcels, page.NextOverflow, false));
        }

        internal void Invalidate()
        {
            var previous = Snapshot;
            if (!previous.RequiresRefresh)
                Set(new InventorySnapshot(previous.Quantities, previous.OverflowMail, previous.NextOverflow, true));
        }

        internal void Reset() => Set(Empty);

        private void Set(InventorySnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }
    }
}
