using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Recruit
{
    [JsonObject(MemberSerialization.OptIn)]
    public class RecruitPity
    {
        [JsonProperty("blue")]
        public int Blue { get; private set; }

        [JsonProperty("purple")]
        public int Purple { get; private set; }

        [JsonProperty("red")]
        public int Red { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class RecruitCost
    {
        [JsonProperty("asset")]
        public string Asset { get; private set; }

        [JsonProperty("amount")]
        public long Amount { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class RecruitResult
    {
        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("quality")]
        public string Quality { get; private set; }

        [JsonProperty("new")]
        public bool New { get; private set; }

        [JsonProperty("star")]
        public int Star { get; private set; }

        [JsonProperty("shards")]
        public long Shards { get; private set; }


        public bool IsDuplicate => !New && Shards > 0;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class DrawReceipt
    {
        [JsonProperty("request_id")]
        public string RequestId { get; private set; }

        [JsonProperty("hall_id")]
        public string HallId { get; private set; }

        [JsonProperty("tutorial_trigger")]
        public string TutorialTrigger { get; private set; }

        [JsonProperty("cost")]
        public RecruitCost Cost { get; private set; }

        [JsonProperty("pity")]
        public RecruitPity Pity { get; private set; }

        private IReadOnlyList<RecruitResult> _results = Array.Empty<RecruitResult>();

        [JsonProperty("results")]
        public IReadOnlyList<RecruitResult> Results
        {
            get => _results;
            private set => _results = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class SynthesisReceipt
    {
        [JsonProperty("request_id")]
        public string RequestId { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("star")]
        public int Star { get; private set; }

        [JsonProperty("shards")]
        public long Shards { get; private set; }
    }

    public enum RecruitHall { Normal, Advanced }
    public enum RecruitPayment { Token, Copper, Gold, Free }
    public enum RecruitTutorial { None, FreeFirstSingle, FirstGuidedTen }
}
