using System;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.Domains.Imperial
{
    public sealed class ImperialReply<T>
    {
        [JsonProperty("presentation")] public BattlePresentation Presentation { get; private set; }
        [JsonProperty("data")] public T Data { get; private set; }
        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
    }

    public sealed class Legion
    {
        [JsonProperty("legion_id"), JsonConverter(typeof(Int64StringConverter))]
        public long Id { get; private set; }
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("leader_id"), JsonConverter(typeof(Int64StringConverter))]
        public long LeaderId { get; private set; }
        [JsonProperty("capacity")] public int Capacity { get; private set; }
        [JsonProperty("power")] public long Power { get; private set; }
    }

    public sealed class LegionMember : PublicRole
    {
        [JsonProperty("nickname")] public string Nickname { get; private set; }
        [JsonProperty("office")] public int Office { get; private set; }
        [JsonProperty("level")] public int Level { get; private set; }
        [JsonProperty("power")] public long Power { get; private set; }
        [JsonProperty("joined")] public DateTimeOffset Joined { get; private set; }
        [JsonProperty("last_login_at")] public DateTimeOffset LastLoginAt { get; private set; }
    }

    public sealed class LegionInfo
    {
        [JsonProperty("free_join")] public bool FreeJoin { get; private set; }
        [JsonProperty("announcement")] public string Announcement { get; private set; } = "";
    }

    public sealed class LegionStatus
    {
        [JsonProperty("legion_id")] private long EmptyLegionId { get; set; }
        [JsonProperty("legion")] public Legion Legion { get; private set; }
        [JsonProperty("members", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<LegionMember> Members { get; private set; } = EmptyList<LegionMember>.Value;
        [JsonProperty("info")] public LegionInfo Info { get; private set; }
        [JsonProperty("self")] public LegionSelf Self { get; private set; }
        [JsonProperty("daily")] public LegionDailyStatus Daily { get; private set; }

        [JsonIgnore] public long LegionId => Legion?.Id ?? EmptyLegionId;
    }

    public sealed class LegionSelf
    {
        [JsonProperty("office")] public int Office { get; private set; }
        [JsonProperty("application_legion_id"), JsonConverter(typeof(Int64StringConverter))]
        public long ApplicationLegionId { get; private set; }
        [JsonProperty("join_after")] public long JoinAfter { get; private set; }

        [JsonIgnore] public bool CanReviewApplications => Office >= 2;
    }

    public sealed class LegionApplicant
    {
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("origin_server_id")] public long OriginServerId { get; private set; }
        [JsonProperty("role_id"), JsonConverter(typeof(Int64StringConverter))]
        public long RoleId { get; private set; }
        [JsonProperty("nickname")] public string Nickname { get; private set; }
        [JsonProperty("level")] public int Level { get; private set; }
        [JsonProperty("power")] public long Power { get; private set; }
    }

    public sealed class LegionApplicationsPage
    {
        [JsonProperty("applications", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<LegionApplicant> Applications { get; private set; } = EmptyList<LegionApplicant>.Value;
        [JsonProperty("next_after_id"), JsonConverter(typeof(Int64StringConverter))]
        public long NextAfterId { get; private set; }
    }

    public sealed class JoinApplication
    {
        [JsonProperty("application")] public long Application { get; private set; }
        [JsonProperty("join_after")] public long JoinAfter { get; private set; }
        [JsonProperty("check_day")] public int CheckDay { get; private set; }
        [JsonProperty("check_legion")] public long CheckLegion { get; private set; }
        [JsonProperty("donation_day")] public int DonationDay { get; private set; }
        [JsonProperty("donated")] public long Donated { get; private set; }
    }

    [JsonConverter(typeof(ApplyResultConverter))]
    public sealed class LegionApplyResult
    {
        internal LegionApplyResult(Legion legion, JoinApplication application)
        {
            Legion = legion;
            Application = application;
        }

        public Legion Legion { get; }
        public JoinApplication Application { get; }
    }

    public sealed class ResearchResult
    {
        [JsonProperty("Level")] public int Level { get; private set; }
        [JsonProperty("Extra")] public long Extra { get; private set; }
    }

    public sealed class LegionBossResult
    {
        [JsonProperty("remaining_hp")] public long RemainingHp { get; private set; }
        [JsonProperty("damage")] public long Damage { get; private set; }
        [JsonProperty("remaining_attempts")] public int RemainingAttempts { get; private set; }
    }

    public sealed class PredictionResult
    {
        [JsonProperty("remaining_tickets")] public long RemainingTickets { get; private set; }
        [JsonProperty("odds_bp", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<long, long> OddsBasisPoints { get; private set; } = EmptyMap<long, long>.Value;
    }
}
