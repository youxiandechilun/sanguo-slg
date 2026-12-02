using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Config;
using Sanguo.Core;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Activity
{
    public sealed class ActivityService
    {
        private readonly GameHttpClient _http;
        private readonly ServerClock _clock;
        private readonly RoleOperationGate _gate;
        private readonly ActivityHeartbeatSchedule _schedule;

        public ActivityService(GameHttpClient http, ServerClock clock, ConfigRepository config)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _clock = clock ?? throw new ArgumentNullException(nameof(clock));
            if (config == null) throw new ArgumentNullException(nameof(config));

            _gate = new RoleOperationGate(http);
            var intervals = new Dictionary<string, long>(StringComparer.Ordinal);
            foreach (var row in config.GetTable("activities")["activities"])
            {
                if ((string)row["template"] == "online_reward")
                {
                    var maxStepSeconds = (long)row["options"]["max_step_seconds"];
                    if (maxStepSeconds <= 0) throw new ArgumentException("在线活动心跳上限须为正数。", nameof(config));
                    intervals.Add((string)row["id"], Math.Min(30L, maxStepSeconds) * 1000);
                }
            }
            _schedule = new ActivityHeartbeatSchedule(this, http, clock, intervals);
        }

        public ActivityStore Store { get; } = new ActivityStore();
        public bool IsForeground => _schedule.IsForeground;

        public event Action<Exception> HeartbeatFailed
        {
            add => _schedule.Failed += value;
            remove => _schedule.Failed -= value;
        }

        public void SetForeground(bool foreground) => _schedule.SetForeground(foreground);

        public void Tick() => _schedule.Tick(Store.Snapshot);

        public void Reset()
        {
            _schedule.Reset();
            _gate.Reset(Store.Reset);
        }

        public Task<ActivitySnapshot> RefreshAsync(CancellationToken cancellationToken = default) =>
            _gate.RunAsync(RefreshStatusAsync, cancellationToken);

        public Task<ActivityReceipt<ActivityClaim>> ClaimAsync(string activityId, string key, string requestId = null,
            CancellationToken cancellationToken = default) =>
            WriteAsync<ActivityClaim>(ActivityAction.Claim, activityId, requestId, ValidateId(key, nameof(key)), null, cancellationToken);

        public Task<ActivityReceipt<ActivityCheckIn>> CheckInAsync(string activityId, string requestId = null,
            CancellationToken cancellationToken = default) =>
            WriteAsync<ActivityCheckIn>(ActivityAction.CheckIn, activityId, requestId, null, null, cancellationToken);

        public Task<ActivityReceipt<ActivityHeartbeat>> HeartbeatAsync(string activityId, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            ValidateId(activityId, nameof(activityId));
            var id = requestId == null ? _http.NewRequestId() : ValidateId(requestId, nameof(requestId));
            return _gate.RunAsync(async scope =>
            {
                var receipt = await ActivityApi.WriteAsync<ActivityHeartbeat>(scope, ActivityAction.Heartbeat, activityId, id);
                scope.Commit(() => Store.SetHeartbeat(receipt, _clock.BusinessDay));
                return receipt;
            }, cancellationToken);
        }

        public Task<ActivityReceipt<ActivityDraw>> DrawAsync(string activityId, long? quantity = null, string requestId = null,
            CancellationToken cancellationToken = default)
        {
            if (quantity.HasValue && quantity != 1 && quantity != 10) throw new ArgumentOutOfRangeException(nameof(quantity));
            return WriteAsync<ActivityDraw>(ActivityAction.Draw, activityId, requestId, null, quantity, cancellationToken);
        }

        public Task<ActivityReceipt<ActivityExchange>> ExchangeAsync(string activityId, string key, long? quantity = null,
            string requestId = null, CancellationToken cancellationToken = default)
        {
            if (quantity.HasValue && quantity <= 0) throw new ArgumentOutOfRangeException(nameof(quantity));
            return WriteAsync<ActivityExchange>(ActivityAction.Exchange, activityId, requestId,
                ValidateId(key, nameof(key)), quantity, cancellationToken);
        }

        public Task<ActivityReceipt> GetReceiptAsync(string requestId, CancellationToken cancellationToken = default)
        {
            ValidateId(requestId, nameof(requestId));
            return _gate.RunAsync(scope => ActivityApi.GetReceiptAsync(scope, requestId), cancellationToken);
        }

        private Task<ActivityReceipt<T>> WriteAsync<T>(ActivityAction action, string activityId, string requestId,
            string key, long? quantity, CancellationToken cancellationToken) where T : ActivityReceiptData
        {
            ValidateId(activityId, nameof(activityId));
            var id = requestId == null ? _http.NewRequestId() : ValidateId(requestId, nameof(requestId));
            return _gate.RunAsync(async scope =>
            {
                var receipt = await ActivityApi.WriteAsync<T>(scope, action, activityId, id, key, quantity);
                scope.Commit(() => Store.SetWriteReceipt(receipt));
                return receipt;
            }, cancellationToken);
        }

        private async Task<ActivitySnapshot> RefreshStatusAsync(RoleOperationGate.Scope scope)
        {
            var list = await ActivityApi.ListAsync(scope);
            scope.Commit(() => Store.SetList(list, _clock.BusinessDay));
            return Store.Snapshot;
        }

        private static string ValidateId(string value, string parameterName)
        {
            if (string.IsNullOrEmpty(value) || value.Length > 64)
                throw new ArgumentException("活动标识长度须为 1 至 64 字节。", parameterName);
            foreach (var c in value)
            {
                if (!(c is >= 'a' and <= 'z' or >= 'A' and <= 'Z' or >= '0' and <= '9' or '_' or '-' or ':' or '.'))
                    throw new ArgumentException("活动标识含不支持的字符。", parameterName);
            }

            return value;
        }
    }
}
