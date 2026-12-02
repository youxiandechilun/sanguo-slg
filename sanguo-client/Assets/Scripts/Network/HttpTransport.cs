using System;
using System.Threading;
using System.Threading.Tasks;
using UnityEngine.Networking;

namespace Sanguo.Network
{
    public readonly struct GameHttpRequest
    {
        public GameHttpRequest(Uri uri, ReadOnlyMemory<byte> body, string accessToken)
        {
            Uri = uri;
            Body = body;
            AccessToken = accessToken;
        }

        public Uri Uri { get; }
        public ReadOnlyMemory<byte> Body { get; }
        public string AccessToken { get; }
    }

    public readonly struct GameHttpResponse
    {
        public GameHttpResponse(long statusCode, string body)
        {
            StatusCode = statusCode;
            Body = body;
        }

        public long StatusCode { get; }
        public string Body { get; }
    }

    public interface IGameHttpTransport
    {
        Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken);
    }

    public sealed class GameTransportException : Exception
    {
        public GameTransportException(string message, Exception inner = null) : base(message, inner) {}
    }

    public sealed class UnityWebRequestTransport : IGameHttpTransport
    {
        private readonly int _timeout;

        public UnityWebRequestTransport(int timeoutSeconds = 15)
        {
            if (timeoutSeconds < 1) throw new ArgumentOutOfRangeException(nameof(timeoutSeconds));
            _timeout = timeoutSeconds;
        }

        public async Task<GameHttpResponse> SendAsync(GameHttpRequest request, CancellationToken cancellationToken)
        {
            cancellationToken.ThrowIfCancellationRequested();
            using var webRequest = new UnityWebRequest(request.Uri, UnityWebRequest.kHttpVerbPOST)
            {
                uploadHandler = new UploadHandlerRaw(request.Body.ToArray()),
                downloadHandler = new DownloadHandlerBuffer(),
                timeout = _timeout,
                redirectLimit = 0
            };
            webRequest.SetRequestHeader("Content-Type", "application/json");
            if (!string.IsNullOrEmpty(request.AccessToken))
                webRequest.SetRequestHeader("Authorization", "Bearer " + request.AccessToken);

            var completion = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var operation = webRequest.SendWebRequest();
            operation.completed += _ => completion.TrySetResult(true);
            if (operation.isDone) completion.TrySetResult(true);
            using var registration = cancellationToken.Register(webRequest.Abort);
            await completion.Task;
            cancellationToken.ThrowIfCancellationRequested();
            if (webRequest.result == UnityWebRequest.Result.ConnectionError ||
                webRequest.result == UnityWebRequest.Result.DataProcessingError)
                throw new GameTransportException("游戏服务连接或响应读取失败。");
            return new GameHttpResponse(webRequest.responseCode, webRequest.downloadHandler.text);
        }
    }
}
