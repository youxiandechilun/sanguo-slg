using Newtonsoft.Json;
using Sanguo.Network;

namespace Sanguo.Domains.Sheji
{
    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class ShejiCommand
    {
        public ShejiCommand(string action, string requestId = null, int? cityId = null, long? version = null, int? week = null)
        {
            Action = action;
            RequestId = requestId;
            CityId = cityId;
            Version = version;
            Week = week;
        }

        [JsonProperty("action")] public string Action { get; }
        [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)] public string RequestId { get; }
        [JsonProperty("city_id", NullValueHandling = NullValueHandling.Ignore)] public int? CityId { get; }
        [JsonProperty("version", NullValueHandling = NullValueHandling.Ignore), JsonConverter(typeof(Int64StringConverter))]
        public long? Version { get; }
        [JsonProperty("week", NullValueHandling = NullValueHandling.Ignore)] public int? Week { get; }
    }
}
