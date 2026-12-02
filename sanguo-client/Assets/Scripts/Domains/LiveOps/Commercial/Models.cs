using System;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.LiveOps.Commercial
{
    internal static class Empty<T>
    {
        internal static readonly ReadOnlyCollection<T> List = Array.AsReadOnly(Array.Empty<T>());
    }

    public sealed class CommercialProduct
    {
        [JsonProperty("sku_id")] public string SkuId { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("price_fen")] public long PriceFen { get; private set; }
        [JsonProperty("purchase_period")] public string PurchasePeriod { get; private set; }
        [JsonProperty("purchase_limit")] public long PurchaseLimit { get; private set; }
        [JsonProperty("server_day")] public int ServerDay { get; private set; }
        [JsonProperty("days")] public int Days { get; private set; }
        [JsonProperty("track")] public string Track { get; private set; }
        [JsonProperty("prerequisite_sku")] public string PrerequisiteSku { get; private set; }
        [JsonProperty("active_effect")] public CommercialProductEffect ActiveEffect { get; private set; }

        [JsonProperty("excludes_same_day_skus", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<string> ExcludedSameDaySkus { get; private set; } = Empty<string>.List;

        [JsonProperty("grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;

        [JsonProperty("on_purchase", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> OnPurchase { get; private set; } = Empty<AssetAmount>.List;

        [JsonProperty("daily", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Daily { get; private set; } = Empty<AssetAmount>.List;

        [JsonProperty("milestones", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<FundMilestone> Milestones { get; private set; } = Empty<FundMilestone>.List;
    }

    public sealed class CommercialProductEffect
    {
        [JsonProperty("city_resources_bp")] public long CityResourcesBasisPoints { get; private set; }
    }

    public sealed class FundMilestone
    {
        [JsonProperty("account_level")] public int AccountLevel { get; private set; }

        [JsonProperty("Grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;
    }

    public sealed class CommercialShop
    {
        [JsonProperty("shop_id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("min_vip")] public int MinimumVip { get; private set; }

        [JsonProperty("offers", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<CommercialShopOffer> Offers { get; private set; } = Empty<CommercialShopOffer>.List;
    }

    public sealed class CommercialShopOffer
    {
        [JsonProperty("offer_id")] public string Id { get; private set; }
        [JsonProperty("period")] public string Period { get; private set; }
        [JsonProperty("limit")] public long Limit { get; private set; }
        [JsonProperty("min_server_day")] public int MinimumServerDay { get; private set; }
        [JsonProperty("min_vip")] public int MinimumVip { get; private set; }
        [JsonProperty("remaining")] public long Remaining { get; private set; }
        [JsonProperty("available")] public bool Available { get; private set; }

        [JsonProperty("price", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Price { get; private set; } = Empty<AssetAmount>.List;

        [JsonProperty("grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;
    }

    public sealed class CommercialRanking
    {
        [JsonProperty("board")] public string Board { get; private set; }
        [JsonProperty("period")] public string Period { get; private set; }
        [JsonProperty("starts_at")] public DateTimeOffset StartsAt { get; private set; }
        [JsonProperty("ends_at")] public DateTimeOffset EndsAt { get; private set; }
        [JsonProperty("settles_after")] public DateTimeOffset SettlesAfter { get; private set; }
        [JsonProperty("metric")] public string Metric { get; private set; }

        [JsonProperty("featured", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<int> FeaturedGeneralIds { get; private set; } = Empty<int>.List;

        [JsonProperty("leaders", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<CommercialRankingEntry> Leaders { get; private set; } = Empty<CommercialRankingEntry>.List;
    }

    public sealed class CommercialRankingEntry
    {
        [JsonProperty("role")] public CommercialRankingRole Role { get; private set; }
        [JsonProperty("score")] public long Score { get; private set; }
        [JsonProperty("reached_micros")] public long ReachedMicroseconds { get; private set; }
        [JsonProperty("rank")] public int? Rank { get; private set; }
    }

    public sealed class CommercialRankingRole
    {
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("origin_server_id")] public long OriginServerId { get; private set; }
        [JsonProperty("role_id")] public long RoleId { get; private set; }
    }

    public sealed class CommercialShopPurchase
    {
        [JsonProperty("remaining")] public long Remaining { get; private set; }

        [JsonProperty("grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;
    }
}
