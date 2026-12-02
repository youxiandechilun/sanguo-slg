using System;
using Newtonsoft.Json;

namespace Sanguo.Network
{
    public sealed class GameStreamNotice
    {
        [JsonProperty("kind")] public string Kind { get; private set; }
        [JsonProperty("subject")] public string Subject { get; private set; }
        [JsonProperty("entry")] public string Entry { get; private set; }
        [JsonProperty("display_seconds")] public int DisplaySeconds { get; private set; }
    }

    public sealed class GameStreamMessage
    {
        [JsonProperty("message_id", Required = Required.Always)]
        [JsonConverter(typeof(Int64StringConverter))]
        public long MessageId { get; private set; }

        [JsonProperty("sender_role_id"), JsonConverter(typeof(Int64StringConverter))]
        public long? SenderRoleId { get; private set; }

        [JsonProperty("peer_role_id"), JsonConverter(typeof(Int64StringConverter))]
        public long? PeerRoleId { get; private set; }

        [JsonProperty("channel", Required = Required.Always)] public string Channel { get; private set; }
        [JsonProperty("nickname")] public string Nickname { get; private set; }
        [JsonProperty("text")] public string Text { get; private set; }
        [JsonProperty("sent_at")] public DateTimeOffset SentAt { get; private set; }
        [JsonProperty("notice")] public GameStreamNotice Notice { get; private set; }
    }
}
