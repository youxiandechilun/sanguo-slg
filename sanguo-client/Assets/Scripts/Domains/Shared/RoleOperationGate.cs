using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Network;

namespace Sanguo.Domains.Shared
{
    public sealed class RoleOperationGate
    {
        private readonly GameHttpClient _http;
        private readonly SemaphoreSlim _queue = new SemaphoreSlim(1, 1);
        private readonly object _stateLock = new object();
        private CancellationTokenSource _roleLifetime = new CancellationTokenSource();
        private long _generation;

        public RoleOperationGate(GameHttpClient http) =>
            _http = http ?? throw new ArgumentNullException(nameof(http));

        public async Task<T> RunAsync<T>(Func<Scope, Task<T>> run, CancellationToken cancellationToken)
        {
            Scope scope;
            CancellationTokenSource operationLifetime;
            lock (_stateLock)
            {
                operationLifetime = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken, _roleLifetime.Token);
                scope = new Scope(this, _generation, _http.AccessToken, operationLifetime.Token);
            }

            using (operationLifetime)
            {
                await _queue.WaitAsync(operationLifetime.Token);
                try
                {
                    lock (_stateLock) scope.Check();
                    return await run(scope);
                }
                finally
                {
                    _queue.Release();
                }
            }
        }

        public void Reset(Action reset)
        {
            CancellationTokenSource expired = null;
            try
            {
                lock (_stateLock)
                {
                    _generation++;
                    expired = _roleLifetime;
                    _roleLifetime = new CancellationTokenSource();
                    reset();
                }
            }
            finally
            {
                if (expired != null)
                {
                    using (expired) expired.Cancel();
                }
            }
        }

        public sealed class Scope
        {
            private readonly RoleOperationGate _owner;
            private readonly long _generation;
            private readonly string _token;
            private readonly CancellationToken _cancellationToken;

            internal Scope(RoleOperationGate owner, long generation, string token, CancellationToken cancellationToken)
            {
                _owner = owner;
                _generation = generation;
                _token = token;
                _cancellationToken = cancellationToken;
            }

            public void Check()
            {
                _cancellationToken.ThrowIfCancellationRequested();
                if (_generation != _owner._generation ||
                    !string.Equals(_token, _owner._http.AccessToken, StringComparison.Ordinal))
                    throw new OperationCanceledException("角色会话已变更。");
            }

            public void Commit(Action update)
            {
                lock (_owner._stateLock)
                {
                    Check();
                    update();
                }
            }

            public async Task<T> PostAsync<T>(string route, object request)
            {
                Task<T> pending;
                lock (_owner._stateLock)
                {
                    Check();
                    pending = _owner._http.PostAsync<T>(route, request, _cancellationToken);
                }
                var result = await pending;
                lock (_owner._stateLock) Check();
                return result;
            }
        }
    }
}
