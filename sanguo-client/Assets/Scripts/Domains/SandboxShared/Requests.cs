using System;
using System.Runtime.CompilerServices;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Network;

[assembly: InternalsVisibleTo("Sanguo.Sheji")]
[assembly: InternalsVisibleTo("Sanguo.Sandtable")]
[assembly: InternalsVisibleTo("Sanguo.Imperial")]

namespace Sanguo.Domains.SandboxShared
{
    internal sealed class DomainRequests
    {
        private readonly GameHttpClient http;
        private readonly string route;
        private readonly SemaphoreSlim gate = new SemaphoreSlim(1, 1);
        private readonly object sessionLock = new object();
        private int sessionVersion;

        public DomainRequests(GameHttpClient http, string route)
        {
            this.http = http ?? throw new ArgumentNullException(nameof(http));
            this.route = route;
        }

        public string RequestId(string value)
        {
            if (value == null)
                return http.NewRequestId();
            RequireRequestId(value);
            return value;
        }

        public static void RequireRequestId(string value)
        {
            if (string.IsNullOrEmpty(value) || value.Length > 64)
                throw new ArgumentException("请求号必须包含 1 至 64 个有效字符。", nameof(value));

            foreach (var character in value)
            {
                if (!(character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' ||
                    character >= '0' && character <= '9' || character == ':' || character == '_' ||
                    character == '.' || character == '-'))
                    throw new ArgumentException("请求号包含协议不允许的字符。", nameof(value));
            }
        }

        public async Task<T> SendAsync<T>(object request, Action<T> update, CancellationToken cancellationToken)
        {
            int capturedSession;
            lock (sessionLock)
                capturedSession = sessionVersion;

            await gate.WaitAsync(cancellationToken);
            try
            {
                Task<T> pending;
                lock (sessionLock)
                {
                    EnsureSession(capturedSession);
                    pending = http.PostAsync<T>(route, request, cancellationToken);
                }

                var response = await pending;
                lock (sessionLock)
                {
                    EnsureSession(capturedSession);
                    cancellationToken.ThrowIfCancellationRequested();
                    update?.Invoke(response);
                }
                return response;
            }
            finally
            {
                gate.Release();
            }
        }

        public void Reset(Action clear)
        {
            lock (sessionLock)
            {
                sessionVersion++;
                clear();
            }
        }

        private void EnsureSession(int capturedSession)
        {
            if (sessionVersion != capturedSession)
                throw new OperationCanceledException("角色会话已切换。");
        }
    }
}
