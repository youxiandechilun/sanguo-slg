using System;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Chat
{
    public sealed class ChatService
    {
        private readonly GameHttpClient _http;
        private readonly RoleOperationGate _gate;
        private long _roleId;

        public ChatService(GameHttpClient http)
        {
            _http = http ?? throw new ArgumentNullException(nameof(http));
            _gate = new RoleOperationGate(http);
        }

        public ChatStore Store { get; } = new ChatStore();
        public string NewRequestId() => _http.NewRequestId();

        public Task<ChatHistoryPage> HistoryAsync(ChatThread thread, long? before = null, CancellationToken token = default)
        {
            if (before <= 0) throw new ArgumentOutOfRangeException(nameof(before));
            return _gate.RunAsync(async scope =>
            {
                var result = await ChatApi.HistoryAsync(scope, thread, before);
                scope.Commit(() => Store.Merge(thread, result.Messages, result));
                return result;
            }, token);
        }

        public Task<GameStreamMessage> SendAsync(ChatThread thread, string text, string requestId, CancellationToken token = default)
        {
            if (thread.Channel == ChatChannel.System) throw new ArgumentOutOfRangeException(nameof(thread));
            RequireRequestId(requestId);
            string normalized = text?.Trim();
            if (string.IsNullOrEmpty(normalized) || CountCharacters(normalized) > 160)
                throw new ArgumentException("聊天内容须为 1 至 160 个字符。", nameof(text));

            return _gate.RunAsync(async scope =>
            {
                var result = await ChatApi.SendAsync(scope, thread, normalized, requestId);
                if (result.Message != null)
                    scope.Commit(() => Store.Merge(thread, new[] { result.Message }));
                return result.Message;
            }, token);
        }

        public Task<ChatContacts> ContactsAsync(CancellationToken token = default) =>
            _gate.RunAsync(async scope =>
            {
                var result = await ChatApi.ContactsAsync(scope);
                scope.Commit(() => Store.ApplyContacts(result.Contacts, true));
                return result;
            }, token);

        public Task<ChatContacts> EditContactAsync(ContactAction action, long peerRoleId, string requestId,
            CancellationToken token = default)
        {
            if (peerRoleId <= 0) throw new ArgumentOutOfRangeException(nameof(peerRoleId));
            RequireRequestId(requestId);
            return _gate.RunAsync(async scope =>
            {
                var result = await ChatApi.ContactAsync(scope, action, peerRoleId, requestId);
                scope.Commit(() => Store.ApplyContacts(result.Contacts, false, action == ContactAction.Remove ? peerRoleId : null));
                return result;
            }, token);
        }

        public Task<ChatAppeal> AppealAsync(long messageId, string requestId, CancellationToken token = default)
        {
            if (messageId <= 0) throw new ArgumentOutOfRangeException(nameof(messageId));
            RequireRequestId(requestId);
            return _gate.RunAsync(scope => ChatApi.AppealAsync(scope, messageId, requestId), token);
        }

        internal void Receive(GameStreamMessage message)
        {
            if (_roleId <= 0 || message == null) return;
            ChatThread thread;
            switch (message.Channel)
            {
                case "world":
                    thread = new ChatThread(ChatChannel.World);
                    break;
                case "legion":
                    thread = new ChatThread(ChatChannel.Legion);
                    break;
                case "system":
                    thread = new ChatThread(ChatChannel.System);
                    break;
                case "whisper":
                    long? peer = message.SenderRoleId == _roleId ? message.PeerRoleId : message.SenderRoleId;
                    if (!(peer > 0)) return;
                    thread = new ChatThread(ChatChannel.Whisper, peer);
                    break;
                default:
                    return;
            }
            Store.Merge(thread, new[] { message });
        }

        public void Reset(long roleId = 0) => _gate.Reset(() =>
        {
            _roleId = roleId;
            Store.Reset();
        });

        public void BindStream(GameStreamClient stream)
        {
            if (stream == null) throw new ArgumentNullException(nameof(stream));
            UnbindStream(stream);
            stream.ChatReceived += Receive;
            stream.NoticeReceived += Receive;
        }

        public void UnbindStream(GameStreamClient stream)
        {
            if (stream == null) return;
            stream.ChatReceived -= Receive;
            stream.NoticeReceived -= Receive;
        }

        private static void RequireRequestId(string id)
        {
            if (string.IsNullOrEmpty(id)) throw new ArgumentException("需要请求号。", nameof(id));
        }

        private static int CountCharacters(string text)
        {
            int length = 0;
            for (int i = 0; i < text.Length; i++)
            {
                if (i + 1 < text.Length && char.IsSurrogatePair(text, i)) i++;
                length++;
            }
            return length;
        }
    }
}
