using System;
using System.Net.WebSockets;
using System.Text;
using System.Threading;
using System.Threading.Tasks;

namespace Sanguo.Network
{
    public interface IGameStreamTransport
    {
        Task RunAsync(Uri uri, string accessToken, Action connected, Action<string> message, CancellationToken token);
    }

    public sealed class ClientWebSocketTransport : IGameStreamTransport
    {
        private const int MaxFrameBytes = 64 * 1024;
        private static readonly UTF8Encoding Utf8 = new UTF8Encoding(false, true);

        public async Task RunAsync(Uri uri, string accessToken, Action connected, Action<string> message,
            CancellationToken token)
        {
            using var socket = new ClientWebSocket();
            socket.Options.SetRequestHeader("Authorization", "Bearer " + accessToken);
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(token);
            timeout.CancelAfter(TimeSpan.FromSeconds(15));
            await socket.ConnectAsync(uri, timeout.Token);
            connected();

            var buffer = new byte[MaxFrameBytes];
            while (socket.State == WebSocketState.Open)
            {
                int length = 0;
                WebSocketReceiveResult frame;
                do
                {
                    if (length == buffer.Length)
                        throw new GameTransportException("推送文本帧超过接收上限。");
                    frame = await socket.ReceiveAsync(new ArraySegment<byte>(buffer, length, buffer.Length - length), token);
                    if (frame.MessageType == WebSocketMessageType.Close)
                    {
                        await socket.CloseOutputAsync(WebSocketCloseStatus.NormalClosure, string.Empty, token);
                        return;
                    }
                    length += frame.Count;
                } while (!frame.EndOfMessage);
                if (frame.MessageType == WebSocketMessageType.Text && length > 0)
                    message(Utf8.GetString(buffer, 0, length));
            }
        }
    }
}
