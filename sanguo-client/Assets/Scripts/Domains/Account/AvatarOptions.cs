using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Account
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class AvatarOptions
    {
        private IReadOnlyList<AvatarChoice> _options = Array.Empty<AvatarChoice>();

        [JsonProperty("avatar")]
        public string Avatar { get; private set; }

        [JsonProperty("options")]
        public IReadOnlyList<AvatarChoice> Options
        {
            get => _options;
            private set => _options = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class AvatarChoice
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("general_id")]
        public int? GeneralId { get; private set; }
    }
}
