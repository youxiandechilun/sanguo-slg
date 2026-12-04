using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Growth
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class InheritancePreview
    {
        [JsonProperty("version")] public long Version { get; private set; }
        [JsonProperty("source")] public HeroGrowth Source { get; private set; }
        [JsonProperty("target")] public HeroGrowth Target { get; private set; }
        [JsonProperty("can_submit")] public bool CanSubmit { get; private set; }
        [JsonProperty("reason")] public string Reason { get; private set; }
        [JsonProperty("source_after")] public HeroGrowth SourceAfter { get; private set; }
        [JsonProperty("target_after")] public HeroGrowth TargetAfter { get; private set; }

        private IReadOnlyList<string> _transferred = Array.Empty<string>();

        [JsonProperty("transferred_stratagem_instances")]
        public IReadOnlyList<string> TransferredStratagemInstances
        {
            get => _transferred;
            private set => _transferred = DomainCollections.FreezeList(value);
        }
    }
}
