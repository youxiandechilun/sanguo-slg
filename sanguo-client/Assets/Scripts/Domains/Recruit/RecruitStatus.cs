using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Recruit
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class RecruitStatus
    {
        private IReadOnlyList<RecruitHallStatus> _halls = Array.Empty<RecruitHallStatus>();

        [JsonProperty("business_day")] public int BusinessDay { get; private set; }
        [JsonProperty("normal_copper")] public CopperDrawStatus NormalCopper { get; private set; }
        [JsonProperty("tutorials")] public RecruitTutorialStatus Tutorials { get; private set; }

        [JsonProperty("halls")]
        public IReadOnlyList<RecruitHallStatus> Halls
        {
            get => _halls;
            private set => _halls = DomainCollections.FreezeList(value);
        }

        public RecruitPity PityFor(RecruitHall hall)
        {
            string id = hall == RecruitHall.Normal ? "normal_recruit" : "advanced_recruit";
            foreach (var entry in Halls)
                if (entry.HallId == id) return entry.Pity;
            return null;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class RecruitHallStatus
    {
        [JsonProperty("hall_id")] public string HallId { get; private set; }
        [JsonProperty("pity")] public RecruitPity Pity { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CopperDrawStatus
    {
        [JsonProperty("daily_limit")] public int DailyLimit { get; private set; }
        [JsonProperty("remaining")] public int Remaining { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class RecruitTutorialStatus
    {
        [JsonProperty("free_first_single")] public bool FreeFirstSingle { get; private set; }
        [JsonProperty("first_guided_ten")] public bool FirstGuidedTen { get; private set; }
    }
}
