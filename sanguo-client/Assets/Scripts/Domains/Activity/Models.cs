using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Activity
{
    public enum ActivityTemplate { TaskLadder, OnlineReward, Wheel, ExchangeShop }
    public enum ActivityConditionOperator { All, Any, Sum, Count, Max, DistinctDays, State }
    public enum ActivityAction { Claim, CheckIn, Heartbeat, Draw, Exchange }

    public abstract class ActivityDetails { }

    [JsonObject(MemberSerialization.OptIn)]
    public class ActivityWindow
    {
        [JsonProperty("key")]
        public string Key { get; private set; }

        [JsonProperty("start_at")]
        public DateTimeOffset StartAt { get; private set; }

        [JsonProperty("end_at")]
        public DateTimeOffset EndAt { get; private set; }


        public bool Contains(long unixMilliseconds) =>
            unixMilliseconds >= StartAt.ToUnixTimeMilliseconds() && unixMilliseconds < EndAt.ToUnixTimeMilliseconds();
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ActivityCondition
    {
        [JsonProperty("metric")]
        public string Metric { get; private set; }

        [JsonProperty("subject")]
        public string Subject { get; private set; }

        [JsonProperty("value")]
        public long Value { get; private set; }

        [JsonProperty("target")]
        public long Target { get; private set; }

        [JsonProperty("met")]
        public bool Met { get; private set; }

        [JsonProperty("operator")]
        public string WireOperator { get; private set; }

        private IReadOnlyList<ActivityCondition> _all = Array.Empty<ActivityCondition>();

        [JsonProperty("all")]
        public IReadOnlyList<ActivityCondition> All
        {
            get => _all;
            private set => _all = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<ActivityCondition> _any = Array.Empty<ActivityCondition>();

        [JsonProperty("any")]
        public IReadOnlyList<ActivityCondition> Any
        {
            get => _any;
            private set => _any = DomainCollections.FreezeList(value);
        }


        public ActivityConditionOperator Operator
        {
            get
            {
                if (All.Count > 0) return ActivityConditionOperator.All;
                if (Any.Count > 0) return ActivityConditionOperator.Any;
                return WireOperator switch
                {
                    "sum" => ActivityConditionOperator.Sum,
                    "count" => ActivityConditionOperator.Count,
                    "max" => ActivityConditionOperator.Max,
                    "distinct_days" => ActivityConditionOperator.DistinctDays,
                    "state" => ActivityConditionOperator.State,
                    _ => throw new JsonSerializationException($"未知活动条件运算符 {WireOperator}。")
                };
            }
        }
    }

    public sealed class ActivityEntry
    {
        internal ActivityEntry(string id, string name, ActivityTemplate template, ActivityWindow window,
            ActivityCondition gate, int claimableCount, ActivityDetails details)
        {
            Id = id;
            Name = name;
            Template = template;
            Window = window;
            Gate = gate;
            ClaimableCount = claimableCount;
            Details = details;
        }

        public string Id { get; }
        public string Name { get; }
        public ActivityTemplate Template { get; }
        public ActivityWindow Window { get; }
        public ActivityCondition Gate { get; }
        public int ClaimableCount { get; }
        public ActivityDetails Details { get; }

        internal ActivityEntry WithOnlineProgress(long seconds)
        {
            if (Details is not OnlineRewardDetails online || online.Seconds == seconds) return this;

            var updated = online.WithSeconds(seconds, out var count);
            return new ActivityEntry(Id, Name, Template, Window, Gate, Gate?.Met == false ? 0 : count, updated);
        }
    }
}
