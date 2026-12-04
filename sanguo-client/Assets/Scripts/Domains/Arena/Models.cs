using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;
using Sanguo.Pve;

namespace Sanguo.Arena
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ArenaSeat
    {
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("origin_server_id")] public long OriginServerId { get; private set; }
        [JsonProperty("role_id")] public long RoleId { get; private set; }
        [JsonProperty("rank")] public int Rank { get; private set; }
        [JsonProperty("best_rank")] public int BestRank { get; private set; }
        [JsonProperty("revision"), JsonConverter(typeof(Int64StringConverter))]
        public long Revision { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ArenaResult
    {
        private IReadOnlyList<ArenaSeat> _candidates = Array.Empty<ArenaSeat>();

        [JsonProperty("seat")] public ArenaSeat Seat { get; private set; }
        [JsonProperty("remaining_attempts")] public int RemainingAttempts { get; private set; }
        [JsonProperty("next_refresh_at")] public DateTimeOffset? NextRefreshAt { get; private set; }
        [JsonProperty("history_gold")] public long HistoryGold { get; private set; }
        [JsonProperty("practice")] public bool Practice { get; private set; }
        [JsonProperty("spar_request_id")] public string SparRequestId { get; private set; }
        [JsonProperty("stale")] public bool Stale { get; private set; }
        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
        [JsonProperty("presentation")] public BattlePresentation Presentation { get; private set; }

        [JsonProperty("candidates")]
        public IReadOnlyList<ArenaSeat> Candidates
        {
            get => _candidates;
            private set => _candidates = DomainCollections.FreezeList(value);
        }
    }
}
