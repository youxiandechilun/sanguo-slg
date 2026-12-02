using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Pve
{
    public sealed class PveService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _operations;

        public PveService(GameHttpClient http)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _operations = new RoleOperationGate(http);
        }

        public PveStore Store { get; } = new PveStore();
        public event Action<BattleReplay> ReplayReady;

        public string NewRequestId() => _http.NewRequestId();

        public Task<PveResult<T>> ExecuteAsync<T>(PveOperation<T> operation,
            CancellationToken cancellationToken = default) => RunAsync(operation, false, cancellationToken);

        public Task<PveResult<T>> ReadReceiptAsync<T>(PveOperation<T> originalOperation,
            CancellationToken cancellationToken = default)
        {
            if (originalOperation == null)
                throw new ArgumentNullException(nameof(originalOperation));
            if (originalOperation.RequestId == null)
                throw new ArgumentException("只有已写入的副本操作才有回执。", nameof(originalOperation));

            return RunAsync(originalOperation, true, cancellationToken);
        }

        public void Reset() => _operations.Reset(Store.Reset);

        private Task<PveResult<T>> RunAsync<T>(PveOperation<T> operation, bool receipt,
            CancellationToken cancellationToken)
        {
            if (operation == null)
                throw new ArgumentNullException(nameof(operation));

            return _operations.RunAsync(async scope =>
            {
                PveResult<T> result = await PveApi.ExecuteAsync(scope, operation, receipt);
                scope.Commit(() =>
                {
                    if (!receipt)
                    {
                        operation.Apply(Store, result.Data);
                        Store.Publish();
                    }

                    // 历史回执仍可播放，其进度保留在回执对象中。
                    scope.Check();
                    if (result.Replay != null)
                        ReplayReady?.Invoke(result.Replay);
                });
                return result;
            }, cancellationToken);
        }
    }
}
