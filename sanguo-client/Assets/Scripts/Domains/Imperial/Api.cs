using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Sanguo.Network;

namespace Sanguo.Domains.Imperial
{
    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class ImperialCommand
    {
        public ImperialCommand(string action, string requestId = null, long? legion = null, long? target = null,
            long? amount = null, int? index = null, string key = null, string name = null, string message = null,
            bool? open = null, bool? buyout = null, IReadOnlyList<long> members = null)
        {
            Action = action;
            RequestId = requestId;
            Legion = legion;
            Target = target;
            Amount = amount;
            Index = index;
            Key = key;
            Name = name;
            Message = message;
            Open = open;
            Buyout = buyout;
            Members = members;
        }

        [JsonProperty("action")] public string Action { get; }
        [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)] public string RequestId { get; }
        [JsonProperty("legion_id", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(Int64StringConverter))]
        public long? Legion { get; }
        [JsonProperty("target_role_id", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(Int64StringConverter))]
        public long? Target { get; }
        [JsonProperty("amount", NullValueHandling = NullValueHandling.Ignore)] public long? Amount { get; }
        [JsonProperty("index", NullValueHandling = NullValueHandling.Ignore)] public int? Index { get; }
        [JsonProperty("key", NullValueHandling = NullValueHandling.Ignore)] public string Key { get; }
        [JsonProperty("name", NullValueHandling = NullValueHandling.Ignore)] public string Name { get; }
        [JsonProperty("text", NullValueHandling = NullValueHandling.Ignore)] public string Message { get; }
        [JsonProperty("open", NullValueHandling = NullValueHandling.Ignore)] public bool? Open { get; }
        [JsonProperty("buyout", NullValueHandling = NullValueHandling.Ignore)] public bool? Buyout { get; }
        [JsonProperty("members", NullValueHandling = NullValueHandling.Ignore)] public IReadOnlyList<long> Members { get; }
    }

    internal sealed class ApplyResultConverter : JsonConverter<LegionApplyResult>
    {
        public override bool CanWrite => false;

        public override LegionApplyResult ReadJson(JsonReader reader, Type objectType, LegionApplyResult existingValue,
            bool hasExistingValue, JsonSerializer serializer)
        {
            var value = JObject.Load(reader);
            if (value.TryGetValue("legion_id", out _))
                return new LegionApplyResult(value.ToObject<Legion>(serializer), null);
            if (value.TryGetValue("application", out _))
                return new LegionApplyResult(null, value.ToObject<JoinApplication>(serializer));
            throw new JsonSerializationException("军团申请响应缺少军团或申请信息。");
        }

        public override void WriteJson(JsonWriter writer, LegionApplyResult value, JsonSerializer serializer) =>
            throw new NotSupportedException();
    }
}
