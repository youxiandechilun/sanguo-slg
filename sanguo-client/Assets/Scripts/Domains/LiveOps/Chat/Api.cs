using System;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Chat
{
    internal static class ChatApi
    {
        private const string Route = "liveops.chat";

        internal static Task<ChatHistoryPage> HistoryAsync(RoleOperationGate.Scope scope, ChatThread thread, long? before) =>
            scope.PostAsync<ChatHistoryPage>(Route, new Request
            {
                Action = "history", Channel = ChannelKey(thread.Channel), PeerRoleId = thread.PeerRoleId, Before = before
            });

        internal static Task<ChatSent> SendAsync(RoleOperationGate.Scope scope, ChatThread thread, string text, string id) =>
            scope.PostAsync<ChatSent>(Route, new Request
            {
                Action = "send", RequestId = id, Channel = ChannelKey(thread.Channel), PeerRoleId = thread.PeerRoleId, Text = text
            });

        internal static Task<ChatContacts> ContactsAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<ChatContacts>(Route, new Request { Action = "contacts" });

        internal static Task<ChatContacts> ContactAsync(RoleOperationGate.Scope scope, ContactAction action, long peer, string id) =>
            scope.PostAsync<ChatContacts>(Route, new Request
            {
                Action = action switch
                {
                    ContactAction.Invite => "invite",
                    ContactAction.Accept => "accept",
                    ContactAction.Block => "block",
                    ContactAction.Unblock => "unblock",
                    ContactAction.Remove => "remove",
                    _ => throw new ArgumentOutOfRangeException(nameof(action))
                },
                RequestId = id, PeerRoleId = peer
            });

        internal static Task<ChatAppeal> AppealAsync(RoleOperationGate.Scope scope, long message, string id) =>
            scope.PostAsync<ChatAppeal>(Route, new Request { Action = "appeal", RequestId = id, MessageId = message });

        private static string ChannelKey(ChatChannel channel) => channel switch
        {
            ChatChannel.World => "world",
            ChatChannel.Legion => "legion",
            ChatChannel.Whisper => "whisper",
            ChatChannel.System => "system",
            _ => throw new ArgumentOutOfRangeException(nameof(channel))
        };

        private sealed class Request
        {
            [JsonProperty("action")] public string Action { get; set; }
            [JsonProperty("request_id")] public string RequestId { get; set; }
            [JsonProperty("channel")] public string Channel { get; set; }
            [JsonProperty("text")] public string Text { get; set; }
            [JsonProperty("peer_role_id"), JsonConverter(typeof(Int64StringConverter))] public long? PeerRoleId { get; set; }
            [JsonProperty("message_id"), JsonConverter(typeof(Int64StringConverter))] public long? MessageId { get; set; }
            [JsonProperty("before"), JsonConverter(typeof(Int64StringConverter))] public long? Before { get; set; }
        }
    }
}
