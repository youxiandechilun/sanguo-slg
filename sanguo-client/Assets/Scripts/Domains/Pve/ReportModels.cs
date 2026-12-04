using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Pve
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PveReportList
    {
        private IReadOnlyList<PveReportSummary> _reports = Array.Empty<PveReportSummary>();

        [JsonProperty("reports")]
        public IReadOnlyList<PveReportSummary> Reports
        {
            get => _reports;
            private set => _reports = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PveReportSummary
    {
        [JsonProperty("report_id"), JsonConverter(typeof(Int64StringConverter))]
        public long ReportId { get; private set; }
        [JsonProperty("mode")] public string Mode { get; private set; }
        [JsonProperty("played_at")] public DateTimeOffset PlayedAt { get; private set; }
        [JsonProperty("winner_side")] public int WinnerSide { get; private set; }
        [JsonProperty("viewer_side")] public int ViewerSide { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PveReportPlayback
    {
        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
        [JsonProperty("presentation")] public BattlePresentation Presentation { get; private set; }
        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }
    }

    internal readonly struct PveReportRequest
    {
        public PveReportRequest(long reportId) => ReportId = reportId;

        [JsonProperty("report_id"), JsonConverter(typeof(Int64StringConverter))]
        public long ReportId { get; }
    }
}
