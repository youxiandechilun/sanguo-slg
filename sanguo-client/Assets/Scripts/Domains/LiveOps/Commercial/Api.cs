using System;
using System.Text;
using Newtonsoft.Json;

namespace Sanguo.Domains.LiveOps.Commercial
{
    public enum CommercialClaimKind
    {
        Vip, FirstRecharge, FirstRechargeDay, MonthlyCard, GrowthFund, SeasonPass, Consecutive
    }

    public enum CommercialCard { Silver, Supreme }
    public enum CommercialPassTrack { Free, Premium, Plus }
    public enum CommercialConsecutiveReward { Yuxi, Chitu }

    [JsonObject(MemberSerialization.OptIn)]
    internal sealed class CommercialCommand
    {
        internal CommercialCommand(string action, string key = null, string requestId = null,
            string kind = null, int? tier = null, int? day = null, long? count = null)
        {
            Action = action;
            Key = key;
            RequestId = requestId;
            Kind = kind;
            Tier = tier;
            Day = day;
            Count = count;
        }

        [JsonProperty("action")] public string Action { get; }
        [JsonProperty("key", NullValueHandling = NullValueHandling.Ignore)] public string Key { get; }
        [JsonProperty("request_id", NullValueHandling = NullValueHandling.Ignore)] public string RequestId { get; }
        [JsonProperty("kind", NullValueHandling = NullValueHandling.Ignore)] public string Kind { get; }
        [JsonProperty("tier", NullValueHandling = NullValueHandling.Ignore)] public int? Tier { get; }
        [JsonProperty("day", NullValueHandling = NullValueHandling.Ignore)] public int? Day { get; }
        [JsonProperty("count", NullValueHandling = NullValueHandling.Ignore)] public long? Count { get; }

        public static string ClaimKey(CommercialClaimKind kind) => kind switch
        {
            CommercialClaimKind.Vip => "vip",
            CommercialClaimKind.FirstRecharge => "first",
            CommercialClaimKind.FirstRechargeDay => "first_day",
            CommercialClaimKind.MonthlyCard => "card",
            CommercialClaimKind.GrowthFund => "fund",
            CommercialClaimKind.SeasonPass => "pass",
            CommercialClaimKind.Consecutive => "consecutive",
            _ => throw new ArgumentOutOfRangeException(nameof(kind))
        };

        public static string CardKey(CommercialCard card) => card switch
        {
            CommercialCard.Silver => "silver_card",
            CommercialCard.Supreme => "supreme_card",
            _ => throw new ArgumentOutOfRangeException(nameof(card))
        };

        public static string PassTrackKey(CommercialPassTrack track) => track switch
        {
            CommercialPassTrack.Free => "free",
            CommercialPassTrack.Premium => "premium",
            CommercialPassTrack.Plus => "plus",
            _ => throw new ArgumentOutOfRangeException(nameof(track))
        };

        public static string ConsecutiveKey(CommercialConsecutiveReward reward) => reward switch
        {
            CommercialConsecutiveReward.Yuxi => "treasure_yuxi",
            CommercialConsecutiveReward.Chitu => "mount_chitu",
            _ => throw new ArgumentOutOfRangeException(nameof(reward))
        };

        internal static string ValidateKey(string key, string parameter, bool optional)
        {
            if (string.IsNullOrEmpty(key))
            {
                if (optional)
                    return null;
                throw new ArgumentException("必须指定商业化编号。", parameter);
            }
            if (Encoding.UTF8.GetByteCount(key) > 128)
                throw new ArgumentException("商业化编号不能超过 128 字节。", parameter);
            return key;
        }

        internal static void ValidateRequestId(string requestId)
        {
            if (string.IsNullOrEmpty(requestId) || requestId.Length > 64)
                throw new ArgumentException("请求号必须包含 1 至 64 个有效字符。", nameof(requestId));
            foreach (var character in requestId)
            {
                if (!(character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' ||
                    character >= '0' && character <= '9' || character == ':' || character == '_' ||
                    character == '.' || character == '-'))
                    throw new ArgumentException("请求号包含协议不允许的字符。", nameof(requestId));
            }
        }
    }
}
