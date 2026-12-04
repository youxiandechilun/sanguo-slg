using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.SandboxShared;

namespace Sanguo.Domains.Imperial
{
    public enum SiegeEquipment
    {
        Ram, Catapult, SiegeTower, CrossbowCart
    }

    public sealed partial class ImperialService
    {
        public Task<WarRegistration> RegisterAsync(IReadOnlyList<long> members, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (members == null || members.Count < minimumRoster || members.Count > maximumRoster)
                throw new ArgumentException("参赛名单人数不符合配置要求。", nameof(members));
            var roster = new long[members.Count];
            var unique = new HashSet<long>();
            for (var index = 0; index < members.Count; index++)
            {
                var roleId = members[index];
                if (roleId <= 0 || !unique.Add(roleId))
                    throw new ArgumentException("参赛成员须使用不重复的有效角色编号。", nameof(members));
                roster[index] = roleId;
            }

            return Send<WarRegistration>(new ImperialCommand("register", requests.RequestId(requestId), members: roster),
                result => Store.Update(next => next.Registration = result), cancellationToken);
        }

        public Task<ReadOnlyDictionary<long, string>> CampAsync(int index, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (index < 1 || index > 8)
                throw new ArgumentOutOfRangeException(nameof(index));
            return Send<ReadOnlyDictionary<long, string>>(new ImperialCommand("camp", requests.RequestId(requestId), index: index),
                result => Store.Update(next => next.Camps = result), cancellationToken, EmptyMap<long, string>.Value);
        }

        public Task<WarTeam> DeployAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            SendTeam("deploy", null, requestId, cancellationToken);

        public Task<WarTeam> MarchAsync(string node, string requestId = null, CancellationToken cancellationToken = default) =>
            SendTeam("march", ValidateNode(node), requestId, cancellationToken);

        public Task<WarTeam> PlaceAsync(string node, string requestId = null, CancellationToken cancellationToken = default) =>
            SendTeam("place", ValidateNode(node), requestId, cancellationToken);

        public Task<WarTeam> HitGateAsync(string gate, string requestId = null, CancellationToken cancellationToken = default)
        {
            ValidateNode(gate);
            if (Map.Nodes[gate].Kind != "gate")
                throw new ArgumentOutOfRangeException(nameof(gate));
            return SendTeam("hit_gate", gate, requestId, cancellationToken);
        }

        public Task<WarTeam> RepairAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            SendTeam("repair", null, requestId, cancellationToken);

        public Task<WarTeam> AccelerateAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            SendTeam("accelerate", null, requestId, cancellationToken);

        public Task<WarTeam> EquipAsync(SiegeEquipment equipment, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            var key = equipment switch
            {
                SiegeEquipment.Ram => "ram",
                SiegeEquipment.Catapult => "catapult",
                SiegeEquipment.SiegeTower => "siege_tower",
                SiegeEquipment.CrossbowCart => "crossbow_cart",
                _ => throw new ArgumentOutOfRangeException(nameof(equipment))
            };
            return SendTeam("equip", key, requestId, cancellationToken);
        }

        public Task<PredictionResult> PredictAsync(long legionId, long tickets, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(legionId, nameof(legionId));
            RequirePositive(tickets, nameof(tickets));
            return Send<PredictionResult>(new ImperialCommand("prediction", requests.RequestId(requestId), legion: legionId,
                amount: tickets), Store.ApplyPrediction, cancellationToken);
        }

        public Task<AuctionLot> BidAsync(int index, long amount, long legionId = 0, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(amount, nameof(amount));
            return SendBid(index, amount, legionId, false, requestId, cancellationToken);
        }

        public Task<AuctionLot> BuyoutAsync(int index, long legionId = 0, string requestId = null,
            CancellationToken cancellationToken = default) => SendBid(index, null, legionId, true, requestId, cancellationToken);

        public ImperialTeamTimers GetTeamTimers(long roleId)
        {
            if (!Store.Snapshot.Teams.TryGetValue(roleId, out var team))
                return default;

            var now = clock.UnixTimeMilliseconds;
            return new ImperialTeamTimers(Countdown.ToSeconds(now, team.Arrival), Countdown.ToSeconds(now, team.RespawnAt),
                Countdown.ToSeconds(now, team.RepairAt), Countdown.ToSeconds(now, team.NextHit), Countdown.ToSeconds(now, team.GateAt));
        }

        public AuctionLotState GetAuctionLotState(int index, long roleId) =>
            auction.GetLotState(Store.Snapshot.Auction, index, roleId, clock.UnixTimeMilliseconds);

        // The server exposes other buyers' changes through imperial.command/event.
        public async Task PollEventAsync(TimeSpan interval, CancellationToken cancellationToken)
        {
            if (interval <= TimeSpan.Zero)
                throw new ArgumentOutOfRangeException(nameof(interval));
            if (!cancellationToken.CanBeCanceled)
                throw new ArgumentException("订阅赛况需要可取消的令牌。", nameof(cancellationToken));

            while (true)
            {
                await EventAsync(cancellationToken);
                await Task.Delay(interval, cancellationToken);
            }
        }

        private Task<WarTeam> SendTeam(string action, string key, string requestId, CancellationToken ct) =>
            Send<WarTeam>(new ImperialCommand(action, requests.RequestId(requestId), key: key), Store.ApplyTeam, ct);

        private Task<AuctionLot> SendBid(int index, long? amount, long legionId, bool buyout, string requestId, CancellationToken ct)
        {
            RequirePositive(index, nameof(index));
            if (legionId < 0)
                throw new ArgumentOutOfRangeException(nameof(legionId));
            var command = new ImperialCommand("bid", requests.RequestId(requestId), legion: OptionalId(legionId),
                amount: amount, index: index, buyout: buyout ? true : (bool?)null);
            return Send<AuctionLot>(command, lot => Store.ApplyBid(legionId, index, lot), ct);
        }

        private string ValidateNode(string node)
        {
            if (node == null || !Map.Nodes.ContainsKey(node))
                throw new ArgumentOutOfRangeException(nameof(node));
            return node;
        }
    }
}
