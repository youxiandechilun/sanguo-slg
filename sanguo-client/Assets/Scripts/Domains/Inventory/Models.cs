using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Inventory
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class OverflowParcel : AssetAmount
    {
        [JsonProperty("parcel_id")]
        [JsonConverter(typeof(Int64StringConverter))]
        public long ParcelId { get; private set; }

        [JsonProperty("expires_at")]
        public DateTimeOffset ExpiresAt { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class EquipmentSalvageReceipt
    {
        private IReadOnlyList<AssetAmount> _baseRewards = Array.Empty<AssetAmount>();
        private IReadOnlyList<AssetAmount> _refundedMaterials = Array.Empty<AssetAmount>();

        [JsonProperty("request_id")] public string RequestId { get; private set; }
        [JsonProperty("instance_id")] public string InstanceId { get; private set; }
        [JsonProperty("item_id")] public string ItemId { get; private set; }

        [JsonProperty("base_rewards")]
        public IReadOnlyList<AssetAmount> BaseRewards
        {
            get => _baseRewards;
            private set => _baseRewards = DomainCollections.FreezeList(value);
        }

        [JsonProperty("refunded_materials")]
        public IReadOnlyList<AssetAmount> RefundedMaterials
        {
            get => _refundedMaterials;
            private set => _refundedMaterials = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class InventoryPage
    {
        private IReadOnlyList<AssetAmount> _balances = Array.Empty<AssetAmount>();

        [JsonProperty("balances")]
        public IReadOnlyList<AssetAmount> Balances
        {
            get => _balances;
            private set => _balances = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<OverflowParcel> _overflowMail = Array.Empty<OverflowParcel>();

        [JsonProperty("overflow_mail")]
        public IReadOnlyList<OverflowParcel> OverflowMail
        {
            get => _overflowMail;
            private set => _overflowMail = DomainCollections.FreezeList(value);
        }

        [JsonProperty("next_overflow")]
        [JsonConverter(typeof(Int64StringConverter))]
        public long NextOverflow { get; private set; }
    }
}
