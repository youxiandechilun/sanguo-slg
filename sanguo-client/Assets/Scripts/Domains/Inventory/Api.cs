using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Inventory
{
    internal static class InventoryApi
    {
        public static Task<InventoryPage> ListAsync(RoleOperationGate.Scope scope, long after) =>
            scope.PostAsync<InventoryPage>("inventory.list", after == 0 ? (object)new { } : new OverflowCursor(after));

        public static Task<object> OpenAsync(RoleOperationGate.Scope scope, string requestId, string itemId, long quantity,
            string choice)
        {
            object body = string.IsNullOrEmpty(choice)
                ? (object)new { request_id = requestId, item_id = itemId, quantity }
                : new { request_id = requestId, item_id = itemId, quantity, choice };
            return scope.PostAsync<object>("inventory.open", body);
        }

        public static Task<object> ExchangeAsync(RoleOperationGate.Scope scope, string requestId, string from,
            string to, long quantity) =>
            scope.PostAsync<object>("inventory.exchange", new { request_id = requestId, from, to, quantity });

        public static Task<object> SalvageAsync(RoleOperationGate.Scope scope, string requestId, string itemId, long quantity) =>
            scope.PostAsync<object>("inventory.salvage", new SalvageRequest(requestId, itemId, quantity));

        public static Task<EquipmentSalvageReceipt> SalvageInstanceAsync(RoleOperationGate.Scope scope, string requestId,
            string instanceId) =>
            scope.PostAsync<EquipmentSalvageReceipt>("inventory.salvage", new EquipmentSalvageRequest(requestId, instanceId));

        private readonly struct EquipmentSalvageRequest
        {
            public EquipmentSalvageRequest(string requestId, string instanceId)
            {
                RequestId = requestId;
                InstanceId = instanceId;
            }

            [JsonProperty("request_id")] public string RequestId { get; }
            [JsonProperty("instance_id")] public string InstanceId { get; }
        }

        private readonly struct SalvageRequest
        {
            public SalvageRequest(string requestId, string itemId, long quantity)
            {
                RequestId = requestId;
                ItemId = itemId;
                Quantity = quantity;
            }

            [JsonProperty("request_id")] public string RequestId { get; }
            [JsonProperty("item_id")] public string ItemId { get; }
            [JsonProperty("quantity")] public long Quantity { get; }
        }

        public static Task<object> ClaimOverflowAsync(RoleOperationGate.Scope scope, string requestId, long parcelId) =>
            scope.PostAsync<object>("inventory.claim_overflow", new ClaimOverflowRequest(requestId, parcelId));

        private sealed class OverflowCursor
        {
            public OverflowCursor(long after) => After = after;

            [JsonProperty("overflow_after_id"), JsonConverter(typeof(Int64StringConverter))]
            public long After { get; }
        }

        private sealed class ClaimOverflowRequest
        {
            public ClaimOverflowRequest(string requestId, long parcelId)
            {
                RequestId = requestId;
                ParcelId = parcelId;
            }

            [JsonProperty("request_id")]
            public string RequestId { get; }

            [JsonProperty("parcel_id"), JsonConverter(typeof(Int64StringConverter))]
            public long ParcelId { get; }
        }
    }
}
