using System;
using System.Collections.ObjectModel;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.LiveOps.Commercial
{
    public sealed class CommercialSnapshot
    {
        internal static readonly CommercialSnapshot Empty = new CommercialSnapshot();

        public ReadOnlyCollection<CommercialProduct> Products { get; internal set; } = Empty<CommercialProduct>.List;
        public CommercialStatus Status { get; internal set; }
        public bool StatusNeedsRefresh { get; internal set; }
        public ReadOnlyCollection<CommercialShop> Shops { get; internal set; } = Empty<CommercialShop>.List;
        public string ShopFilter { get; internal set; }
        public bool ShopsNeedRefresh { get; internal set; }
        public ReadOnlyCollection<CommercialRanking> Rankings { get; internal set; } = Empty<CommercialRanking>.List;
        public string RankingFilter { get; internal set; }
        public CommercialClaimReceipt LastClaim { get; internal set; }
        public CommercialPurchaseReceipt LastPurchase { get; internal set; }

        internal CommercialSnapshot Copy() => (CommercialSnapshot)MemberwiseClone();
    }

    public sealed class CommercialClaimReceipt
    {
        internal CommercialClaimReceipt(CommercialClaimKind kind, CommercialCommand command, ReadOnlyCollection<AssetAmount> grants)
        {
            Kind = kind;
            RequestId = command.RequestId;
            Key = command.Key;
            Tier = command.Tier;
            Day = command.Day;
            Grants = grants;
        }

        public CommercialClaimKind Kind { get; }
        public string RequestId { get; }
        public string Key { get; }
        public int? Tier { get; }
        public int? Day { get; }
        public ReadOnlyCollection<AssetAmount> Grants { get; }
    }

    public sealed class CommercialPurchaseReceipt
    {
        internal CommercialPurchaseReceipt(string offerId, long count, string requestId, CommercialShopPurchase result)
        {
            OfferId = offerId;
            Count = count;
            RequestId = requestId;
            Result = result;
        }

        public string OfferId { get; }
        public long Count { get; }
        public string RequestId { get; }
        public CommercialShopPurchase Result { get; }
    }

    public sealed class CommercialStore
    {
        public CommercialSnapshot Snapshot { get; private set; } = CommercialSnapshot.Empty;
        public event Action<CommercialSnapshot> Changed;

        internal void Update(Action<CommercialSnapshot> change)
        {
            var next = Snapshot.Copy();
            change(next);
            Snapshot = next;
            Changed?.Invoke(next);
        }

        internal void Clear()
        {
            Snapshot = CommercialSnapshot.Empty;
            Changed?.Invoke(Snapshot);
        }
    }
}
