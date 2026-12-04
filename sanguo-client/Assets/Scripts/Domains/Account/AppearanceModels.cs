using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Account
{
    [JsonObject(MemberSerialization.OptIn)]
    public class ProfileAppearanceSelection
    {
        [JsonProperty("frame_id")] public string FrameId { get; private set; }
        [JsonProperty("title_id")] public string TitleId { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ProfileAppearance : ProfileAppearanceSelection
    {
        private IReadOnlyList<ProfileAppearanceOption> _frames = Array.Empty<ProfileAppearanceOption>();
        private IReadOnlyList<ProfileAppearanceOption> _titles = Array.Empty<ProfileAppearanceOption>();

        [JsonProperty("frames")]
        public IReadOnlyList<ProfileAppearanceOption> Frames
        {
            get => _frames;
            private set => _frames = DomainCollections.FreezeList(value);
        }

        [JsonProperty("titles")]
        public IReadOnlyList<ProfileAppearanceOption> Titles
        {
            get => _titles;
            private set => _titles = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class ProfileAppearanceOption
    {
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("condition")] public string Condition { get; private set; }
        [JsonProperty("unlocked")] public bool Unlocked { get; private set; }
    }
}
