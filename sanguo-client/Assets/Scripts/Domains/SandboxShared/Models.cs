using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Newtonsoft.Json;

namespace Sanguo.Domains.SandboxShared
{
    public class PublicRole
    {
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("origin_server_id")] public long OriginServerId { get; private set; }
        [JsonProperty("role_id")] public long RoleId { get; private set; }
    }

    public sealed class AssetDelta
    {
        [JsonProperty("item_id")] public string ItemId { get; private set; }
        [JsonProperty("quantity")] public long Quantity { get; private set; }
    }

    internal static class EmptyList<T>
    {
        public static readonly ReadOnlyCollection<T> Value = Array.AsReadOnly(Array.Empty<T>());
    }

    internal static class EmptyMap<TKey, TValue>
    {
        public static readonly ReadOnlyDictionary<TKey, TValue> Value =
            new ReadOnlyDictionary<TKey, TValue>(new Dictionary<TKey, TValue>());
    }

    internal static class Countdown
    {
        public static long ToSeconds(long nowMilliseconds, long untilSeconds)
        {
            if (untilSeconds <= 0)
                return 0;

            var remaining = untilSeconds * 1000 - nowMilliseconds;
            return remaining <= 0 ? 0 : (remaining + 999) / 1000;
        }

        public static long ToSeconds(long nowMilliseconds, DateTimeOffset? until)
        {
            if (!until.HasValue)
                return 0;

            var remaining = until.Value.ToUnixTimeMilliseconds() - nowMilliseconds;
            return remaining <= 0 ? 0 : (remaining + 999) / 1000;
        }
    }
}
