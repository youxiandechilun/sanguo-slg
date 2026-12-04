using System;
using System.Collections.ObjectModel;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Imperial
{
    public enum LegionResearchBranch
    {
        Attack, Defense, Siege
    }

    public enum LegionBossReward
    {
        Participation, Clear
    }

    public sealed class LegionDailyStatus
    {
        [JsonProperty("day")] public int Day { get; private set; }
        [JsonProperty("checkin")] public LegionCheckInStatus CheckIn { get; private set; }
        [JsonProperty("research")] public LegionResearchStatus Research { get; private set; }
        [JsonProperty("boss")] public LegionBossStatus Boss { get; private set; }
    }

    public sealed class LegionCheckInStatus
    {
        [JsonProperty("legion_id"), JsonConverter(typeof(Int64StringConverter))]
        public long LegionId { get; private set; }
        [JsonProperty("signed")] public bool Signed { get; private set; }
        [JsonProperty("progress")] public long Progress { get; private set; }
        [JsonProperty("chests", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<LegionCheckInChest> Chests { get; private set; } = EmptyList<LegionCheckInChest>.Value;
    }

    public sealed class LegionCheckInChest
    {
        [JsonProperty("index")] public int Index { get; private set; }
        [JsonProperty("required_progress")] public long RequiredProgress { get; private set; }
        [JsonProperty("claimed")] public bool Claimed { get; private set; }
        [JsonProperty("claimable")] public bool Claimable { get; private set; }
    }

    public sealed class LegionResearchStatus
    {
        [JsonProperty("donated")] public long Donated { get; private set; }
        [JsonProperty("daily_limit")] public long DailyLimit { get; private set; }
        [JsonProperty("remaining")] public long Remaining { get; private set; }
        [JsonProperty("branches", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, ResearchResult> Branches { get; private set; } = EmptyMap<string, ResearchResult>.Value;
    }

    public sealed class LegionBossStatus
    {
        [JsonProperty("open")] public bool Open { get; private set; }
        [JsonProperty("attempts_used")] public int AttemptsUsed { get; private set; }
        [JsonProperty("attempts_limit")] public int AttemptsLimit { get; private set; }
        [JsonProperty("remaining_attempts")] public int RemainingAttempts { get; private set; }
        [JsonProperty("hits")] public int Hits { get; private set; }
        [JsonProperty("damage")] public long Damage { get; private set; }
        [JsonProperty("max_hp")] public long MaxHp { get; private set; }
        [JsonProperty("remaining_hp")] public long RemainingHp { get; private set; }
        [JsonProperty("participation_claimed")] public bool ParticipationClaimed { get; private set; }
        [JsonProperty("clear_claimed")] public bool ClearClaimed { get; private set; }
        [JsonProperty("participation_claimable")] public bool ParticipationClaimable { get; private set; }
        [JsonProperty("clear_claimable")] public bool ClearClaimable { get; private set; }
    }

    public sealed partial class ImperialService
    {
        public Task<long> CheckInAsync(int tier, string requestId = null, CancellationToken cancellationToken = default)
        {
            if (tier < 1 || tier > 2)
                throw new ArgumentOutOfRangeException(nameof(tier));
            return Send<long>(new ImperialCommand("checkin", requests.RequestId(requestId), index: tier),
                result => Store.Update(next =>
                {
                    next.CheckInProgress = result;
                    next.RequiresDailyRefresh = true;
                }), cancellationToken);
        }

        public Task<ReadOnlyCollection<AssetDelta>> ClaimCheckInAsync(int chest, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (chest < 1 || chest > 3)
                throw new ArgumentOutOfRangeException(nameof(chest));
            return SendRewards(new ImperialCommand("claim_checkin", requests.RequestId(requestId), index: chest), cancellationToken);
        }

        public Task<ResearchResult> ResearchAsync(LegionResearchBranch branch, long amount, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(amount, nameof(amount));
            var key = branch switch
            {
                LegionResearchBranch.Attack => "attack",
                LegionResearchBranch.Defense => "defense",
                LegionResearchBranch.Siege => "siege",
                _ => throw new ArgumentOutOfRangeException(nameof(branch))
            };
            return Send<ResearchResult>(new ImperialCommand("research", requests.RequestId(requestId), amount: amount, key: key),
                result => Store.SetResearch(key, result), cancellationToken);
        }

        public Task<ImperialReply<LegionBossResult>> BossAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            requests.SendAsync<ImperialReply<LegionBossResult>>(new ImperialCommand("boss", requests.RequestId(requestId)),
                result => Store.Update(next =>
                {
                    next.Boss = result.Data;
                    next.BossReplay = result.Replay;
                    next.RequiresDailyRefresh = true;
                }), cancellationToken);

        public Task<ReadOnlyCollection<AssetDelta>> ClaimBossAsync(LegionBossReward reward, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            var key = reward switch
            {
                LegionBossReward.Participation => "participation",
                LegionBossReward.Clear => "clear",
                _ => throw new ArgumentOutOfRangeException(nameof(reward))
            };
            return SendRewards(new ImperialCommand("boss_claim", requests.RequestId(requestId), key: key), cancellationToken);
        }

        private Task<ReadOnlyCollection<AssetDelta>> SendRewards(ImperialCommand command, CancellationToken ct) =>
            Send<ReadOnlyCollection<AssetDelta>>(command, result => Store.Update(next =>
            {
                next.LastRewards = result;
                next.RequiresDailyRefresh = true;
            }), ct, EmptyList<AssetDelta>.Value);
    }
}
