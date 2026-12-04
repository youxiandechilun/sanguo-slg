using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.SandboxShared;
using Sanguo.Network;

namespace Sanguo.Domains.Imperial
{
    public sealed partial class ImperialService
    {
        private readonly DomainRequests requests;
        private readonly ServerClock clock;
        private readonly int minimumRoster;
        private readonly int maximumRoster;
        private readonly ImperialAuction auction;

        public ImperialService(GameHttpClient http, ServerClock clock, ConfigRepository configs)
        {
            requests = new DomainRequests(http, "imperial.command");
            this.clock = clock ?? throw new ArgumentNullException(nameof(clock));
            if (configs == null)
                throw new ArgumentNullException(nameof(configs));

            var config = configs.GetTable("imperial_rules");
            Map = new ImperialMap(config["final"]["map"]);
            minimumRoster = (int)config["bracket"]["min_registered_members"];
            maximumRoster = (int)configs.GetTable("legion_operations")["legion"]["post_merge_capacity"];
            auction = new ImperialAuction(config);
        }

        public ImperialStore Store { get; } = new ImperialStore();
        public ImperialMap Map { get; }

        public Task<ReadOnlyCollection<Legion>> ListAsync(long cursor = 0, CancellationToken cancellationToken = default)
        {
            if (cursor < 0)
                throw new ArgumentOutOfRangeException(nameof(cursor));
            return Send<ReadOnlyCollection<Legion>>(new ImperialCommand("list", target: OptionalId(cursor)),
                result => Store.Update(next => next.Directory = result), cancellationToken, EmptyList<Legion>.Value);
        }

        public Task<LegionStatus> StatusAsync(CancellationToken cancellationToken = default) =>
            Send<LegionStatus>(new ImperialCommand("status"), Store.ApplyStatus, cancellationToken);

        public Task<LegionApplicationsPage> ApplicationsAsync(long cursor = 0, CancellationToken cancellationToken = default)
        {
            if (cursor < 0)
                throw new ArgumentOutOfRangeException(nameof(cursor));
            return Send<LegionApplicationsPage>(new ImperialCommand("applications", target: OptionalId(cursor)),
                page => Store.Update(next => next.ApplicationPage = page), cancellationToken);
        }

        public Task<ImperialEvent> EventAsync(CancellationToken cancellationToken = default) =>
            Send<ImperialEvent>(new ImperialCommand("event"), Store.ApplyEvent, cancellationToken);

        public Task<Legion> CreateAsync(string name, bool freeJoin = false, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            ValidateName(name);
            return Send<Legion>(new ImperialCommand("create", requests.RequestId(requestId), name: name,
                open: freeJoin ? true : (bool?)null), Store.ApplyLegion, cancellationToken);
        }

        public Task<LegionApplyResult> ApplyAsync(long legionId, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            RequirePositive(legionId, nameof(legionId));
            return Send<LegionApplyResult>(new ImperialCommand("apply", requests.RequestId(requestId), legion: legionId),
                Store.SetApplication, cancellationToken);
        }

        public Task<Legion> ApproveAsync(long roleId, string requestId = null, CancellationToken cancellationToken = default) =>
            SendTarget<Legion>("approve", roleId, null, requestId, Store.ApplyLegion, cancellationToken);

        public Task<PublicRole> LeaveAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            Send<PublicRole>(new ImperialCommand("leave", requests.RequestId(requestId)), _ => Store.RemoveLegion(), cancellationToken);

        public Task<PublicRole> RemoveAsync(long roleId, string requestId = null, CancellationToken cancellationToken = default) =>
            SendTarget<PublicRole>("remove", roleId, null, requestId, Store.RemoveMember, cancellationToken);

        public Task<PublicRole> DisbandAsync(string requestId = null, CancellationToken cancellationToken = default) =>
            Send<PublicRole>(new ImperialCommand("disband", requests.RequestId(requestId)), _ => Store.RemoveLegion(), cancellationToken);

        public Task<Legion> PromoteAsync(long roleId, bool deputy, string requestId = null,
            CancellationToken cancellationToken = default) =>
            SendTarget<Legion>("promote", roleId, deputy, requestId, Store.ApplyLegion, cancellationToken);

        public Task<Legion> TransferAsync(long roleId, string requestId = null, CancellationToken cancellationToken = default) =>
            SendTarget<Legion>("transfer", roleId, null, requestId, Store.ApplyLegion, cancellationToken);

        public Task<LegionInfo> AnnounceAsync(string text, string requestId = null, CancellationToken cancellationToken = default)
        {
            if (text == null || Encoding.UTF8.GetByteCount(text) > 640)
                throw new ArgumentException("军团公告应为不超过 640 字节的 UTF-8 文本。", nameof(text));
            return Send<LegionInfo>(new ImperialCommand("announce", requests.RequestId(requestId), message: text),
                result => Store.Update(next => next.Info = result), cancellationToken);
        }

        public Task<LegionInfo> AdmissionAsync(bool freeJoin, string requestId = null,
            CancellationToken cancellationToken = default) =>
            Send<LegionInfo>(new ImperialCommand("admission", requests.RequestId(requestId), open: freeJoin),
                result => Store.Update(next => next.Info = result), cancellationToken);

        public void Reset() => requests.Reset(Store.Clear);

        private Task<T> SendTarget<T>(string action, long roleId, bool? open, string requestId,
            Action<T> update, CancellationToken ct)
        {
            RequirePositive(roleId, nameof(roleId));
            return Send(new ImperialCommand(action, requests.RequestId(requestId), target: roleId, open: open), update, ct);
        }

        private async Task<T> Send<T>(ImperialCommand command, Action<T> update, CancellationToken ct, T fallback = default)
        {
            var result = await requests.SendAsync<ImperialReply<T>>(command,
                reply => update?.Invoke(reply.Data is null ? fallback : reply.Data), ct);
            return result.Data is null ? fallback : result.Data;
        }

        private static long? OptionalId(long id) => id == 0 ? (long?)null : id;

        private static void RequirePositive(long number, string parameter)
        {
            if (number <= 0)
                throw new ArgumentOutOfRangeException(parameter);
        }

        private static void ValidateName(string name)
        {
            if (name == null || Encoding.UTF8.GetByteCount(name) > 256)
                throw new ArgumentException("军团名称应为不超过 256 字节的 UTF-8 文本。", nameof(name));

            var trimmed = name.Trim();
            var characters = 0;
            for (var index = 0; index < trimmed.Length; index++)
            {
                if (char.IsControl(trimmed[index]))
                    throw new ArgumentException("军团名称不能包含控制字符。", nameof(name));
                if (char.IsHighSurrogate(trimmed[index]) && index + 1 < trimmed.Length && char.IsLowSurrogate(trimmed[index + 1]))
                    index++;
                characters++;
            }
            if (characters < 1 || characters > 64)
                throw new ArgumentException("去除首尾空白后，军团名称须包含 1 至 64 个字符。", nameof(name));
        }
    }
}
