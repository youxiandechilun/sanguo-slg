using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Activity
{
    internal static class ActivityApi
    {
        private const string Route = "activity.command";

        public static async Task<ActivityList> ListAsync(RoleOperationGate.Scope scope)
        {
            var wire = await scope.PostAsync<ListWire>(Route, new { action = "list" });
            if (wire == null) throw new JsonSerializationException("活动列表响应缺少数据。");

            var entries = new List<ActivityEntry>(wire.Activities.Count);
            foreach (var item in wire.Activities)
            {
                var template = item.Template switch
                {
                    "task_ladder" => ActivityTemplate.TaskLadder,
                    "online_reward" => ActivityTemplate.OnlineReward,
                    "wheel" => ActivityTemplate.Wheel,
                    "exchange_shop" => ActivityTemplate.ExchangeShop,
                    _ => throw new JsonSerializationException($"未知活动模板 {item.Template}。")
                };

                ActivityDetails details = template switch
                {
                    ActivityTemplate.TaskLadder => ParseData<TaskLadderDetails>(item.Data),
                    ActivityTemplate.OnlineReward => ParseData<OnlineRewardDetails>(item.Data),
                    ActivityTemplate.Wheel => ParseData<WheelDetails>(item.Data),
                    ActivityTemplate.ExchangeShop => ParseData<ExchangeShopDetails>(item.Data),
                    _ => throw new ArgumentOutOfRangeException(nameof(template))
                };

                entries.Add(new ActivityEntry(item.Id, item.Name, template, item.Window, item.Gate, item.ClaimableCount, details));
            }

            return new ActivityList(DomainCollections.FreezeList(entries), wire.ClaimableCount);
        }

        public static async Task<ActivityReceipt<T>> WriteAsync<T>(RoleOperationGate.Scope scope, ActivityAction action,
            string activityId, string requestId, string key = null, long? quantity = null) where T : ActivityReceiptData
        {
            var body = new ActionRequest(ActionName(action), activityId, requestId, key, quantity);
            var receipt = await scope.PostAsync<ReceiptWire>(Route, body);
            if (receipt == null || receipt.Action != body.Action ||
                receipt.ActivityId != activityId || receipt.RequestId != requestId)
                throw new JsonSerializationException("活动回执与请求不匹配。");

            return receipt.Decode<T>(action);
        }

        public static async Task<ActivityReceipt> GetReceiptAsync(RoleOperationGate.Scope scope, string requestId)
        {
            var receipt = await scope.PostAsync<ReceiptWire>(Route, new { action = "receipt", request_id = requestId });
            if (receipt == null || receipt.RequestId != requestId)
                throw new JsonSerializationException("活动回执与查询编号不匹配。");

            return receipt.Action switch
            {
                "claim" => receipt.Decode<ActivityClaim>(ActivityAction.Claim),
                "check_in" => receipt.Decode<ActivityCheckIn>(ActivityAction.CheckIn),
                "heartbeat" => receipt.Decode<ActivityHeartbeat>(ActivityAction.Heartbeat),
                "draw" => receipt.Decode<ActivityDraw>(ActivityAction.Draw),
                "exchange" => receipt.Decode<ActivityExchange>(ActivityAction.Exchange),
                _ => throw new JsonSerializationException($"未知活动回执动作 {receipt.Action}。")
            };
        }

        private static T ParseData<T>(JToken data) where T : class =>
            JsonProtocol.ConvertData<T>(data) ?? throw new JsonSerializationException("活动响应缺少模板数据。");

        private static string ActionName(ActivityAction action) => action switch
        {
            ActivityAction.Claim => "claim",
            ActivityAction.CheckIn => "check_in",
            ActivityAction.Heartbeat => "heartbeat",
            ActivityAction.Draw => "draw",
            ActivityAction.Exchange => "exchange",
            _ => throw new ArgumentOutOfRangeException(nameof(action))
        };

        private sealed class ListWire
        {
            [JsonProperty("activities")]
            public List<EntryWire> Activities { get; private set; } = new List<EntryWire>();
            [JsonProperty("claimable_count")]
            public int ClaimableCount { get; private set; }
        }

        private sealed class EntryWire
        {
            [JsonProperty("id")]
            public string Id { get; private set; }
            [JsonProperty("name")]
            public string Name { get; private set; }
            [JsonProperty("template")]
            public string Template { get; private set; }
            [JsonProperty("window")]
            public ActivityWindow Window { get; private set; }
            [JsonProperty("activity_gate")]
            public ActivityCondition Gate { get; private set; }
            [JsonProperty("claimable_count")]
            public int ClaimableCount { get; private set; }
            [JsonProperty("data")]
            public JToken Data { get; private set; }
        }

        private sealed class ReceiptWire
        {
            [JsonProperty("request_id")]
            public string RequestId { get; private set; }
            [JsonProperty("activity_id")]
            public string ActivityId { get; private set; }
            [JsonProperty("cycle_key")]
            public string CycleKey { get; private set; }
            [JsonProperty("action")]
            public string Action { get; private set; }
            [JsonProperty("data")]
            public JToken Data { get; private set; }

            public ActivityReceipt<T> Decode<T>(ActivityAction action) where T : ActivityReceiptData =>
                new ActivityReceipt<T>(RequestId, ActivityId, action, CycleKey, ParseData<T>(Data));
        }

        [JsonObject(MemberSerialization.OptIn)]
        private sealed class ActionRequest
        {
            public ActionRequest(string action, string activityId, string requestId, string key, long? quantity)
            {
                Action = action;
                ActivityId = activityId;
                RequestId = requestId;
                Key = key;
                Quantity = quantity;
            }

            [JsonProperty("action")]
            public string Action { get; }
            [JsonProperty("activity_id")]
            public string ActivityId { get; }
            [JsonProperty("request_id")]
            public string RequestId { get; }
            [JsonProperty("key", NullValueHandling = NullValueHandling.Ignore)]
            public string Key { get; }
            [JsonProperty("quantity", NullValueHandling = NullValueHandling.Ignore)]
            public long? Quantity { get; }
        }
    }

    internal sealed class ActivityList
    {
        public ActivityList(IReadOnlyList<ActivityEntry> activities, int claimableCount)
        {
            Activities = activities;
            ClaimableCount = claimableCount;
        }

        public IReadOnlyList<ActivityEntry> Activities { get; }
        public int ClaimableCount { get; }
    }
}
