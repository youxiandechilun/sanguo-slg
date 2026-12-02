using System;
using System.Collections.ObjectModel;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.SandboxShared;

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

    public sealed partial class ImperialService
    {
        public Task<long> CheckInAsync(int tier, string requestId = null, CancellationToken cancellationToken = default)
        {
            if (tier < 1 || tier > 2)
                throw new ArgumentOutOfRangeException(nameof(tier));
            return Send<long>(new ImperialCommand("checkin", requests.RequestId(requestId), index: tier),
                result => Store.Update(next => next.CheckInProgress = result), cancellationToken);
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
            Send<ReadOnlyCollection<AssetDelta>>(command, result => Store.Update(next => next.LastRewards = result),
                ct, EmptyList<AssetDelta>.Value);
    }
}
