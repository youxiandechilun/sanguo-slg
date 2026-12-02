using System;
using System.Collections.Generic;
using System.Runtime.Serialization;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.LiveOps.Chat
{
    public enum ChatChannel { World, Legion, Whisper, System }
    public enum ContactAction { Invite, Accept, Block, Unblock, Remove }

    public readonly struct ChatThread : IEquatable<ChatThread>
    {
        public ChatThread(ChatChannel channel, long? peerRoleId = null)
        {
            if (channel == ChatChannel.Whisper ? !(peerRoleId > 0) : peerRoleId.HasValue)
                throw new ArgumentException("只有私聊使用正数对方角色 ID。", nameof(peerRoleId));
            Channel = channel;
            PeerRoleId = peerRoleId;
        }

        public ChatChannel Channel { get; }
        public long? PeerRoleId { get; }
        public bool Equals(ChatThread other) => Channel == other.Channel && PeerRoleId == other.PeerRoleId;
        public override bool Equals(object obj) => obj is ChatThread thread && Equals(thread);
        public override int GetHashCode() => HashCode.Combine(Channel, PeerRoleId);
    }

    public sealed class ChatHistoryPage
    {
        [JsonProperty("messages")] public IReadOnlyList<GameStreamMessage> Messages { get; private set; } = Array.Empty<GameStreamMessage>();
        [JsonProperty("next"), JsonConverter(typeof(Int64StringConverter))] public long? Next { get; private set; }

        [OnDeserialized]
        private void Freeze(StreamingContext _) => Messages = DomainCollections.FreezeList(Messages);
    }

    public sealed class ChatContact
    {
        [JsonProperty("peer_role_id"), JsonConverter(typeof(Int64StringConverter))] public long PeerRoleId { get; private set; }
        [JsonProperty("friend")] public bool IsFriend { get; private set; }
        [JsonProperty("incoming")] public bool Incoming { get; private set; }
        [JsonProperty("outgoing")] public bool Outgoing { get; private set; }
        [JsonProperty("blocked")] public bool Blocked { get; private set; }
    }

    public sealed class ChatContacts
    {
        [JsonProperty("contacts")] public IReadOnlyList<ChatContact> Contacts { get; private set; } = Array.Empty<ChatContact>();

        [OnDeserialized]
        private void Freeze(StreamingContext _) => Contacts = DomainCollections.FreezeList(Contacts);
    }

    public sealed class ChatAppeal
    {
        [JsonProperty("status")] public string Status { get; private set; }
    }

    internal sealed class ChatSent
    {
        [JsonProperty("message")] public GameStreamMessage Message { get; private set; }
    }
}
