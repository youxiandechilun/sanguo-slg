using System;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Core;
using Sanguo.Network;

namespace Sanguo.Arena
{
    public sealed class ArenaService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _operations;
        private readonly ServerClock _clock;

        public ArenaService(GameHttpClient http, ServerClock clock)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _clock = clock ?? throw new ArgumentNullException(nameof(clock));
            _operations = new RoleOperationGate(http);
        }

        public ArenaStore Store { get; } = new ArenaStore();
        public event Action<BattleReplay> ReplayReady;

        public long RefreshRemainingMilliseconds
        {
            get
            {
                DateTimeOffset? refreshAt = Store.Current.NextRefreshAt;
                return refreshAt.HasValue
                    ? Math.Max(0, refreshAt.Value.ToUnixTimeMilliseconds() - _clock.UnixTimeMilliseconds)
                    : 0;
            }
        }

        public string NewRequestId() => _http.NewRequestId();

        public Task<ArenaResult> StatusAsync(CancellationToken cancellationToken = default) =>
            RunAsync(ArenaAction.Status, null, 0, cancellationToken);

        public Task<ArenaResult> EnterAsync(string requestId, CancellationToken cancellationToken = default) =>
            RunAsync(ArenaAction.Enter, requestId, 0, cancellationToken);

        public Task<ArenaResult> RefreshAsync(string requestId, CancellationToken cancellationToken = default) =>
            RunAsync(ArenaAction.Refresh, requestId, 0, cancellationToken);

        public Task<ArenaResult> ChallengeAsync(string requestId, long targetRoleId,
            CancellationToken cancellationToken = default) =>
            RunAsync(ArenaAction.Challenge, requestId, targetRoleId, cancellationToken);

        public Task<ArenaResult> PracticeAsync(string requestId, long? targetRoleId = null,
            CancellationToken cancellationToken = default) =>
            RunAsync(ArenaAction.Practice, requestId, targetRoleId.GetValueOrDefault(), cancellationToken);

        public Task<ArenaResult> SparFriendAsync(string requestId, long targetRoleId,
            CancellationToken cancellationToken = default) =>
            _operations.RunAsync(async scope =>
            {
                var result = await ArenaApi.ExecuteAsync(scope, ArenaAction.Spar, requestId, targetRoleId);
                if (result?.Replay == null || result.SparRequestId != requestId)
                    throw new JsonSerializationException("好友切磋响应缺少与请求匹配的战报。");
                return result;
            }, cancellationToken);

        public void Reset() => _operations.Reset(Store.Reset);

        private Task<ArenaResult> RunAsync(ArenaAction action, string requestId, long targetRoleId,
            CancellationToken cancellationToken) =>
            _operations.RunAsync(async scope =>
            {
                ArenaResult result = await ArenaApi.ExecuteAsync(scope, action, requestId, targetRoleId);
                if (result == null)
                    throw new JsonSerializationException("校场成功响应缺少玩法数据。");

                scope.Commit(() =>
                {
                    Store.Apply(action, result);
                    scope.Check();
                    if (result.Replay != null)
                        ReplayReady?.Invoke(result.Replay);
                });
                return result;
            }, cancellationToken);
    }
}
