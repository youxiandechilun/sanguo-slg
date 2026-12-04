using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.App
{
    public enum PlayerLeaderboard { Sheji, Sandtable, Power, Legion }

    public sealed class LeaderboardService
    {
        private readonly RoleOperationGate _operations;

        public LeaderboardService(GameHttpClient http) => _operations = new RoleOperationGate(http);

        public Task<PlayerLeaderboardSnapshot> ListAsync(PlayerLeaderboard kind, int? week = null, CancellationToken cancellationToken = default)
        {
            string board = kind switch
            {
                PlayerLeaderboard.Sheji => "sheji", PlayerLeaderboard.Sandtable => "sandtable", PlayerLeaderboard.Power => "power",
                PlayerLeaderboard.Legion => "legion", _ => throw new ArgumentOutOfRangeException(nameof(kind))
            };
            if (week.HasValue && kind is not (PlayerLeaderboard.Sheji or PlayerLeaderboard.Sandtable))
                throw new ArgumentException("当前榜单按实时数据读取。", nameof(week));
            object request = week.HasValue ? new { board, week = week.Value } : new { board };
            return _operations.RunAsync(async operation =>
            {
                var response = await operation.PostAsync<PlayerLeaderboardSnapshot>("leaderboard.list", request);
                if (response?.Board != board) throw new GameApiException(200, 0, "榜单响应与当前页不匹配。", "leaderboard.list", null);
                return response;
            }, cancellationToken);
        }

        internal void Reset() => _operations.Reset(() => { });
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PlayerLeaderboardSnapshot
    {
        [JsonProperty("board")] public string Board { get; private set; }
        [JsonProperty("server_id")] public long ServerId { get; private set; }
        [JsonProperty("week")] public int Week { get; private set; }
        [JsonProperty("shard")] public int Shard { get; private set; }
        [JsonProperty("frozen")] public bool Frozen { get; private set; }
        [JsonProperty("updated_at")] public DateTimeOffset? UpdatedAt { get; private set; }
        [JsonProperty("starts_at")] public DateTimeOffset? StartsAt { get; private set; }
        [JsonProperty("ends_at")] public DateTimeOffset? EndsAt { get; private set; }
        [JsonProperty("locked_reason")] public string LockedReason { get; private set; }
        [JsonProperty("mine")] public PlayerLeaderboardEntry Mine { get; private set; }

        private IReadOnlyList<PlayerLeaderboardEntry> _entries = Array.Empty<PlayerLeaderboardEntry>();

        [JsonProperty("entries")]
        public IReadOnlyList<PlayerLeaderboardEntry> Entries
        {
            get => _entries;
            private set => _entries = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PlayerLeaderboardEntry
    {
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("rank")] public int Rank { get; private set; }
        [JsonProperty("score"), JsonConverter(typeof(Int64StringConverter))] public long Score { get; private set; }
        [JsonProperty("origin_server_id")] public long OriginServerId { get; private set; }
    }
}
