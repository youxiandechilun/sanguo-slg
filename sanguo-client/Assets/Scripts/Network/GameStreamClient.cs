using System;
using System.Collections.Generic;
using System.Net.WebSockets;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Core;

namespace Sanguo.Network
{
    public sealed class GameStreamClient : IDisposable
    {
        private readonly GameEnvironment _environment;
        private readonly IGameStreamTransport _transport;
        private readonly Queue<long> _messageOrder;
        private readonly HashSet<long> _seen;
        private readonly int _capacity;
        private CancellationTokenSource _connection;
        private string _roleToken;
        private bool _notices;
        private bool _disposed;

        public GameStreamClient(GameEnvironment environment, IGameStreamTransport transport = null, int dedupCapacity = 512)
        {
            _environment = environment ?? throw new ArgumentNullException(nameof(environment));
            _transport = transport ?? new ClientWebSocketTransport();
            if (dedupCapacity < 1) throw new ArgumentOutOfRangeException(nameof(dedupCapacity));
            _capacity = dedupCapacity;
            _messageOrder = new Queue<long>(_capacity);
            _seen = new HashSet<long>();
        }

        public bool IsConnected { get; private set; }
        public event Action<bool> ConnectionChanged;
        public event Action<GameStreamMessage> ChatReceived;
        public event Action<GameStreamMessage> NoticeReceived;
        public event Action<Exception> ConnectionFailed;

        public void Start(string accessToken, bool notices = true)
        {
            if (_disposed) throw new ObjectDisposedException(nameof(GameStreamClient));
            if (string.IsNullOrWhiteSpace(accessToken)) throw new ArgumentException("缺少角色令牌。", nameof(accessToken));
            bool sameRole = string.Equals(_roleToken, accessToken, StringComparison.Ordinal);
            if (sameRole && _connection != null && notices == _notices)
                return;

            Stop();
            if (!sameRole)
            {
                _seen.Clear();
                _messageOrder.Clear();
            }
            _roleToken = accessToken;
            _notices = notices;
            _connection = new CancellationTokenSource();
            string route = GameHttpClient.ApiPrefix + "liveops.stream" + (notices ? "" : "?notices=0");
            _ = RunAsync(new Uri(_environment.WebSocketBase, route), accessToken, _connection.Token);
        }

        public void Stop()
        {
            var connection = _connection;
            _connection = null;
            connection?.Cancel();
            connection?.Dispose();
            ChangeConnection(false);
        }

        public void Reset()
        {
            Stop();
            _roleToken = null;
            _seen.Clear();
            _messageOrder.Clear();
        }

        private async Task RunAsync(Uri uri, string accessToken, CancellationToken token)
        {
            int failures = 0;
            while (!token.IsCancellationRequested)
            {
                try
                {
                    await _transport.RunAsync(uri, accessToken,
                        () => { if (!token.IsCancellationRequested) ChangeConnection(true); },
                        frame =>
                        {
                            if (token.IsCancellationRequested) return;
                            failures = 0;
                            Dispatch(frame);
                        }, token);
                }
                catch (OperationCanceledException) when (token.IsCancellationRequested)
                {
                    return;
                }
                catch (Exception error) when (error is WebSocketException || error is GameTransportException ||
                    error is OperationCanceledException || error is DecoderFallbackException)
                {
                    if (!token.IsCancellationRequested)
                        ConnectionFailed?.Invoke(error);
                }
                if (token.IsCancellationRequested) return;
                ChangeConnection(false);
                int delay = 250 << Math.Min(failures, 7);
                failures = Math.Min(failures + 1, 7);
                try
                {
                    await Task.Delay(delay, token);
                }
                catch (OperationCanceledException) when (token.IsCancellationRequested)
                {
                    return;
                }
            }
        }

        private void Dispatch(string json)
        {
            GameStreamMessage message;
            try
            {
                message = JsonConvert.DeserializeObject<GameStreamMessage>(json, JsonProtocol.Settings);
            }
            catch (JsonException)
            {
                return;
            }

            if (message == null || message.MessageId <= 0 || !_seen.Add(message.MessageId))
                return;
            if (_messageOrder.Count == _capacity)
                _seen.Remove(_messageOrder.Dequeue());
            _messageOrder.Enqueue(message.MessageId);

            if (message.Channel == "system" && message.Notice != null)
            {
                if (_notices) NoticeReceived?.Invoke(message);
            }
            else
            {
                ChatReceived?.Invoke(message);
            }
        }

        private void ChangeConnection(bool connected)
        {
            if (IsConnected == connected) return;
            IsConnected = connected;
            ConnectionChanged?.Invoke(connected);
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            Reset();
        }
    }
}
