using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Activity
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class TaskLadderDetails : ActivityDetails
    {
        [JsonProperty("sign_in")]
        public bool SignIn { get; private set; }

        [JsonProperty("signed_today")]
        public bool SignedToday { get; private set; }

        private IReadOnlyList<ActivityTask> _tasks = Array.Empty<ActivityTask>();

        [JsonProperty("tasks")]
        public IReadOnlyList<ActivityTask> Tasks
        {
            get => _tasks;
            private set => _tasks = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ActivityTask
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("condition")]
        public ActivityCondition Condition { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }

        [JsonProperty("claimed")]
        public bool Claimed { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class OnlineRewardDetails : ActivityDetails
    {
        [JsonProperty("seconds")]
        public long Seconds { get; private set; }

        [JsonProperty("max_step_seconds")]
        public long MaxStepSeconds { get; private set; }

        private IReadOnlyList<OnlineTier> _tiers = Array.Empty<OnlineTier>();

        [JsonProperty("tiers")]
        public IReadOnlyList<OnlineTier> Tiers
        {
            get => _tiers;
            private set => _tiers = DomainCollections.FreezeList(value);
        }


        internal OnlineRewardDetails WithSeconds(long seconds, out int claimableCount)
        {
            var tiers = new OnlineTier[Tiers.Count];
            claimableCount = 0;
            for (var i = 0; i < Tiers.Count; i++)
            {
                var tier = Tiers[i];
                tiers[i] = tier.AtTotal(seconds);
                if (tiers[i].Claimable) claimableCount++;
            }

            return new OnlineRewardDetails { Seconds = seconds, MaxStepSeconds = MaxStepSeconds, Tiers = tiers };
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class OnlineTier
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("seconds")]
        public long Seconds { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }

        [JsonProperty("claimed")]
        public bool Claimed { get; private set; }

        [JsonProperty("claimable")]
        public bool Claimable { get; private set; }


        internal OnlineTier AtTotal(long seconds)
        {
            var claimable = !Claimed && seconds >= Seconds;
            if (Claimable == claimable) return this;
            return new OnlineTier { Id = Id, Seconds = Seconds, Rewards = Rewards, Claimed = Claimed, Claimable = claimable };
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class WheelDetails : ActivityDetails
    {
        [JsonProperty("draws")]
        public long Draws { get; private set; }

        [JsonProperty("free_remaining")]
        public long FreeRemaining { get; private set; }

        [JsonProperty("pity_in")]
        public long? PityIn { get; private set; }

        [JsonProperty("cost")]
        public AssetAmount Cost { get; private set; }

        private IReadOnlyList<WheelPrize> _pool = Array.Empty<WheelPrize>();

        [JsonProperty("pool")]
        public IReadOnlyList<WheelPrize> Pool
        {
            get => _pool;
            private set => _pool = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<WheelPrize> _pityPool = Array.Empty<WheelPrize>();

        [JsonProperty("pity_pool")]
        public IReadOnlyList<WheelPrize> PityPool
        {
            get => _pityPool;
            private set => _pityPool = DomainCollections.FreezeList(value);
        }

        [JsonProperty("unlock_gate")]
        public ActivityCondition UnlockGate { get; private set; }

        private IReadOnlyList<WheelMilestone> _milestones = Array.Empty<WheelMilestone>();

        [JsonProperty("milestones")]
        public IReadOnlyList<WheelMilestone> Milestones
        {
            get => _milestones;
            private set => _milestones = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class WheelPrize
    {
        [JsonProperty("weight")]
        public long Weight { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class WheelMilestone
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("draws")]
        public long Draws { get; private set; }

        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }

        [JsonProperty("claimed")]
        public bool Claimed { get; private set; }

        [JsonProperty("claimable")]
        public bool Claimable { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ExchangeShopDetails : ActivityDetails
    {
        private IReadOnlyList<ExchangeOffer> _offers = Array.Empty<ExchangeOffer>();

        [JsonProperty("offers")]
        public IReadOnlyList<ExchangeOffer> Offers
        {
            get => _offers;
            private set => _offers = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ExchangeOffer
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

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

        [JsonProperty("limit")]
        public long Limit { get; private set; }

        [JsonProperty("remaining")]
        public long Remaining { get; private set; }

        [JsonProperty("require")]
        public ActivityCondition Require { get; private set; }

        [JsonProperty("available")]
        public bool Available { get; private set; }
    }
}
