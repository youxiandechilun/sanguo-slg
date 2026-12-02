using System;
using System.Collections.Generic;
using System.Text;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Pve
{
    public sealed class PveOperation<T>
    {
        internal PveOperation(PveMode mode, PveRequest request, Action<PveStore, T> apply,
            Func<T, T> normalize = null)
        {
            Mode = mode;
            Request = request;
            Apply = apply;
            Normalize = normalize ?? RequireData;
        }

        public PveMode Mode { get; }
        public string Action => Request.Action;
        public string RequestId => Request.RequestId;
        internal PveRequest Request { get; }
        internal Action<PveStore, T> Apply { get; }
        internal Func<T, T> Normalize { get; }

        private static T RequireData(T value)
        {
            if (value is null)
                throw new JsonSerializationException("副本成功响应缺少玩法数据。");
            return value;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class PveRequest
    {
        public PveRequest(string mode, string action, string requestId = null, string key = null,
            string reference = null, int? stage = null, int? difficulty = null, int? count = null,
            int? choice = null, int? generalId = null, IReadOnlyList<int> generalIds = null)
        {
            if (requestId != null)
                ValidateRequestId(requestId, nameof(requestId));
            if (key != null && Encoding.UTF8.GetByteCount(key) > 80)
                throw new ArgumentException("副本 key 不得超过 80 字节。", nameof(key));
            if (reference != null && Encoding.UTF8.GetByteCount(reference) > 80)
                throw new ArgumentException("副本 reference 不得超过 80 字节。", nameof(reference));
            if (generalIds != null && generalIds.Count > 6)
                throw new ArgumentException("替补编队最多 6 位武将。", nameof(generalIds));

            Mode = mode;
            Action = action;
            RequestId = requestId;
            Key = string.IsNullOrEmpty(key) ? null : key;
            Reference = string.IsNullOrEmpty(reference) ? null : reference;
            Stage = stage.GetValueOrDefault() == 0 ? null : stage;
            Difficulty = difficulty;
            Count = count;
            Choice = choice.GetValueOrDefault() == 0 ? null : choice;
            GeneralId = generalId.GetValueOrDefault() == 0 ? null : generalId;
            GeneralIds = generalIds == null || generalIds.Count == 0 ? null : DomainCollections.FreezeList(generalIds);
        }

        [JsonProperty("mode")] public string Mode { get; }
        [JsonProperty("action")] public string Action { get; }
        [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)] public string RequestId { get; }
        [JsonProperty("key", NullValueHandling = NullValueHandling.Ignore)] public string Key { get; }
        [JsonProperty("reference", NullValueHandling = NullValueHandling.Ignore)] public string Reference { get; }
        [JsonProperty("stage", NullValueHandling = NullValueHandling.Ignore)] public int? Stage { get; }
        [JsonProperty("difficulty", NullValueHandling = NullValueHandling.Ignore)] public int? Difficulty { get; }
        [JsonProperty("count", NullValueHandling = NullValueHandling.Ignore)] public int? Count { get; }
        [JsonProperty("choice", NullValueHandling = NullValueHandling.Ignore)] public int? Choice { get; }
        [JsonProperty("general_id", NullValueHandling = NullValueHandling.Ignore)] public int? GeneralId { get; }
        [JsonProperty("general_ids", NullValueHandling = NullValueHandling.Ignore)] public IReadOnlyList<int> GeneralIds { get; }

        internal static void ValidateRequestId(string value, string parameterName)
        {
            if (string.IsNullOrEmpty(value) || value.Length > 64)
                throw new ArgumentException("副本请求号须为 1 至 64 字符。", parameterName);
            for (int i = 0; i < value.Length; i++)
            {
                char c = value[i];
                if (!(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
                      c == ':' || c == '_' || c == '.' || c == '-'))
                    throw new ArgumentException("副本请求号含服务端不接受的字符。", parameterName);
            }
        }
    }

    internal static class PveApi
    {
        public static async Task<PveResult<T>> ExecuteAsync<T>(RoleOperationGate.Scope scope,
            PveOperation<T> operation, bool receipt)
        {
            PveRequest request = receipt
                ? new PveRequest(operation.Request.Mode, "receipt", reference: operation.RequestId)
                : operation.Request;
            PveResult<T> result = await scope.PostAsync<PveResult<T>>("pve.command", request);
            if (result == null)
                throw new JsonSerializationException("副本成功响应缺少玩法信封。");
            result.NormalizeData(operation.Normalize);
            return result;
        }
    }

    [JsonConverter(typeof(DailyChallengeDataConverter))]
    public sealed class DailyChallengeData
    {
        internal DailyChallengeData(IReadOnlyList<DailyDungeon> dungeons, bool won)
        {
            Dungeons = DomainCollections.FreezeList(dungeons);
            Won = won;
        }

        public IReadOnlyList<DailyDungeon> Dungeons { get; }
        public bool Won { get; }

        internal static DailyChallengeData Require(DailyChallengeData value) =>
            value ?? new DailyChallengeData(null, false);
    }

    internal sealed class DailyChallengeDataConverter : JsonConverter<DailyChallengeData>
    {
        public override bool CanWrite => false;

        public override DailyChallengeData ReadJson(JsonReader reader, Type objectType,
            DailyChallengeData existingValue, bool hasExistingValue, JsonSerializer serializer)
        {
            if (reader.TokenType == JsonToken.StartArray)
                return new DailyChallengeData(serializer.Deserialize<DailyDungeon[]>(reader), true);
            if (reader.TokenType == JsonToken.StartObject)
                return new DailyChallengeData(new[] { serializer.Deserialize<DailyDungeon>(reader) }, false);
            if (reader.TokenType == JsonToken.Null)
                return DailyChallengeData.Require(null);

            throw new JsonSerializationException("日常挑战数据必须为副本对象或数组。");
        }

        public override void WriteJson(JsonWriter writer, DailyChallengeData value, JsonSerializer serializer) =>
            throw new NotSupportedException();
    }
}
