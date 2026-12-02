using System;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.Network;

namespace Sanguo.Domains.Sandtable
{
    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class SandtableCommand
    {
        public SandtableCommand(string action, string requestId = null, int? team = null, int? node = null,
            int? targetSeat = null, string tactic = null, long? reportId = null)
        {
            Action = action;
            RequestId = requestId;
            Team = team;
            Node = node;
            TargetSeat = targetSeat;
            Tactic = tactic;
            ReportId = reportId;
        }

        [JsonProperty("action")] public string Action { get; }
        [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)] public string RequestId { get; }
        [JsonProperty("team", NullValueHandling = NullValueHandling.Ignore)] public int? Team { get; }
        [JsonProperty("node", NullValueHandling = NullValueHandling.Ignore)] public int? Node { get; }
        [JsonProperty("target_seat", NullValueHandling = NullValueHandling.Ignore)] public int? TargetSeat { get; }
        [JsonProperty("tactic", NullValueHandling = NullValueHandling.Ignore)] public string Tactic { get; }
        [JsonProperty("report_id", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(Int64StringConverter))]
        public long? ReportId { get; }
    }

    internal sealed class NodeSequenceConverter : JsonConverter<ReadOnlyCollection<byte>>
    {
        public override ReadOnlyCollection<byte> ReadJson(JsonReader reader, Type objectType,
            ReadOnlyCollection<byte> existingValue, bool hasExistingValue, JsonSerializer serializer)
        {
            if (reader.TokenType != JsonToken.String)
                throw new JsonSerializationException("节点序列必须是 Base64 字符串。");
            try
            {
                return Array.AsReadOnly(Convert.FromBase64String((string)reader.Value));
            }
            catch (FormatException exception)
            {
                throw new JsonSerializationException("节点序列包含无效 Base64 字符。", exception);
            }
        }

        public override void WriteJson(JsonWriter writer, ReadOnlyCollection<byte> value, JsonSerializer serializer)
        {
            if (value == null)
            {
                writer.WriteNull();
                return;
            }

            var buffer = new byte[value.Count];
            value.CopyTo(buffer, 0);
            writer.WriteValue(Convert.ToBase64String(buffer));
        }
    }
}
