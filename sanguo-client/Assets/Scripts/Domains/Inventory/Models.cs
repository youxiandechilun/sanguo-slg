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
