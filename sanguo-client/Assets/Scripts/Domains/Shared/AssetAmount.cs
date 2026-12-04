using Newtonsoft.Json;

namespace Sanguo.Domains.Shared
{
    [JsonObject(MemberSerialization.OptIn)]
    public class AssetAmount
    {
        public AssetAmount() { }

        public AssetAmount(string itemId, long quantity)
        {
            ItemId = itemId;
            Quantity = quantity;
        }

        [JsonProperty("item_id")]
        public string ItemId { get; private set; }

        [JsonProperty("quantity")]
        public long Quantity { get; private set; }
    }
}
