using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Tasks
{
    public sealed class TasksService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;

        public TasksService(GameHttpClient http)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _gate = new RoleOperationGate(http);
        }

        public TasksStore Store { get; } = new TasksStore();
        public RedPointStore RedPoints { get; } = new RedPointStore();
        public string NewRequestId() => _http.NewRequestId();

        public Task<TasksStatus> RefreshAsync(CancellationToken token = default) =>
            _gate.RunAsync(RefreshWithinScopeAsync, token);

        public Task<RedPointStatus> RefreshRedPointsAsync(CancellationToken token = default) =>
            _gate.RunAsync(async scope =>
            {
                var result = await TasksApi.ReadRedPointsAsync(scope);
                scope.Commit(() => RedPoints.Apply(result));
                return result;
            }, token);

        public Task<TaskClaim> ClaimAsync(TaskRewardScope type, string key, string requestId, int? businessDay = null,
            CancellationToken token = default)
        {
            if (string.IsNullOrEmpty(requestId)) throw new ArgumentException("需要领奖请求号。", nameof(requestId));
            return _gate.RunAsync(async scope =>
            {
                var result = await TasksApi.ClaimAsync(scope, type, key, requestId, businessDay);
                scope.Commit(() => Store.Publish(Store.Snapshot.Status, result, true));
                try
                {
                    await RefreshWithinScopeAsync(scope);
                }
                catch (Exception error) when (error is GameApiException || error is GameTransportException)
                {
                    scope.Check();
                }
                return result;
            }, token);
        }

        private async Task<TasksStatus> RefreshWithinScopeAsync(RoleOperationGate.Scope scope)
        {
            var result = await TasksApi.ReadAsync(scope);
            scope.Commit(() =>
            {
                RedPoints.Apply(result.RedPoints);
                Store.Publish(result, Store.Snapshot.LastClaim, false);
            });
            return result;
        }

        public void Reset() => _gate.Reset(() =>
        {
            Store.Publish(null, null, false);
            RedPoints.Reset();
        });
    }
}
