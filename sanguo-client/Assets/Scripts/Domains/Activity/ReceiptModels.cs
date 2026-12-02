using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Activity
{
    public abstract class ActivityReceiptData { }

    public abstract class ActivityReceipt
    {
        protected ActivityReceipt(string requestId, string activityId, ActivityAction action, string cycleKey)
        {
            RequestId = requestId;
            ActivityId = activityId;
            Action = action;
            CycleKey = cycleKey;
        }

        public string RequestId { get; }
        public string ActivityId { get; }
        public ActivityAction Action { get; }
        public string CycleKey { get; }
        public abstract ActivityReceiptData Result { get; }
    }

    public sealed class ActivityReceipt<T> : ActivityReceipt where T : ActivityReceiptData
    {
        internal ActivityReceipt(string requestId, string activityId, ActivityAction action, string cycleKey, T data)
            : base(requestId, activityId, action, cycleKey) => Data = data;

        public T Data { get; }
        public override ActivityReceiptData Result => Data;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ActivityClaim : ActivityReceiptData
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ActivityCheckIn : ActivityReceiptData
    {
        [JsonProperty("signed_today")]
        public bool SignedToday { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ActivityHeartbeat : ActivityReceiptData
    {
        [JsonProperty("seconds")]
        public long Seconds { get; private set; }

        [JsonProperty("credited_seconds")]
        public long CreditedSeconds { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ActivityDraw : ActivityReceiptData
    {
        [JsonProperty("draws")]
        public long Draws { get; private set; }

        [JsonProperty("free_remaining")]
        public long FreeRemaining { get; private set; }

        private IReadOnlyList<ActivityDrawOutcome> _outcomes = Array.Empty<ActivityDrawOutcome>();

        [JsonProperty("outcomes")]
        public IReadOnlyList<ActivityDrawOutcome> Outcomes
        {
            get => _outcomes;
            private set => _outcomes = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ActivityDrawOutcome
    {
        [JsonProperty("draw")]
        public long Draw { get; private set; }

        [JsonProperty("pity")]
        public bool Pity { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ActivityExchange : ActivityReceiptData
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("quantity")]
        public long Quantity { get; private set; }

        [JsonProperty("remaining")]
        public long Remaining { get; private set; }

        private IReadOnlyList<AssetAmount> _costs = Array.Empty<AssetAmount>();

        [JsonProperty("costs")]
        public IReadOnlyList<AssetAmount> Costs
        {
            get => _costs;
            private set => _costs = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }
    }
}
