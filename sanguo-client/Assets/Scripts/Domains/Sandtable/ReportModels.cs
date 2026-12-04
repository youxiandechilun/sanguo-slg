using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.Domains.Sandtable
{
    public sealed class SandStanding
    {
        [JsonProperty("role_id"), JsonConverter(typeof(Int64StringConverter))]
        public long RoleId { get; private set; }
        [JsonProperty("rank")] public int Rank { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("score")] public long Score { get; private set; }
        [JsonProperty("throne_seconds")] public long ThroneSeconds { get; private set; }
        [JsonProperty("first_reached_at")] public long FirstReachedAt { get; private set; }
    }

    public class SandReportReference
    {
        [JsonProperty("id"), JsonConverter(typeof(Int64StringConverter))]
        public long Id { get; private set; }
        [JsonProperty("resolved_at")] public long ResolvedAt { get; private set; }
        [JsonProperty("node")] public int Node { get; private set; }
        [JsonProperty("attacker")] public int Attacker { get; private set; }
        [JsonProperty("defender")] public int Defender { get; private set; }
        [JsonProperty("bandit")] public int Bandit { get; private set; }
        [JsonProperty("score")] public long Score { get; private set; }
    }

    public sealed class SandReport : SandReportReference
    {
        [JsonProperty("sandtable_merit")] public long Merit { get; private set; }
        [JsonProperty("grain_reward")] public long GrainReward { get; private set; }
        [JsonProperty("tactic_tokens")] public long TacticTokens { get; private set; }
        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
        [JsonProperty("presentation")] public BattlePresentation Presentation { get; private set; }
    }

    public sealed class SandReportSummary : SandReportReference
    {
        [JsonProperty("winner_side")] public int WinnerSide { get; private set; }
    }

    public sealed class SandReportPage
    {
        [JsonProperty("entries", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<SandReportSummary> Entries { get; private set; } = EmptyList<SandReportSummary>.Value;
        [JsonProperty("next_before"), JsonConverter(typeof(Int64StringConverter))]
        public long NextBefore { get; private set; }
    }
}
