using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Mail
{
    [JsonObject(MemberSerialization.OptIn)]
    public class MailLetter
    {
        [JsonProperty("mail_id")]
        [JsonConverter(typeof(Int64StringConverter))]
        public long MailId { get; private set; }

        [JsonProperty("subject")]
        public string Subject { get; private set; }

        private IReadOnlyList<AssetAmount> _grants = Array.Empty<AssetAmount>();

        [JsonProperty("grants")]
        public IReadOnlyList<AssetAmount> Grants
        {
            get => _grants;
            private set => _grants = DomainCollections.FreezeList(value);
        }

        [JsonProperty("created_at")]
        public DateTimeOffset CreatedAt { get; private set; }

        [JsonProperty("claimed_at")]
        public DateTimeOffset? ClaimedAt { get; private set; }

        [JsonProperty("ranked")]
        public bool Ranked { get; private set; }

        [JsonProperty("category")]
        public string Category { get; private set; }

        [JsonProperty("expires_at")]
        public DateTimeOffset? ExpiresAt { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class MailPage
    {
        private IReadOnlyList<MailLetter> _letters = Array.Empty<MailLetter>();

        [JsonProperty("letters")]
        public IReadOnlyList<MailLetter> Letters
        {
            get => _letters;
            private set => _letters = DomainCollections.FreezeList(value);
        }

        [JsonProperty("next")]
        [JsonConverter(typeof(Int64StringConverter))]
        public long Next { get; private set; }
    }
}
