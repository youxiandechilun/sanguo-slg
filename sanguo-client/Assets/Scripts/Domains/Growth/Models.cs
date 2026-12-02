using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Growth
{
    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthStatus
    {
        [JsonProperty("version")]
        public long Version { get; private set; }

        [JsonProperty("growth")]
        public GrowthState Growth { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthState
    {
        [JsonProperty("account")]
        public AccountGrowth Account { get; private set; }

        [JsonProperty("hero")]
        public HeroGrowth Hero { get; private set; }

        [JsonProperty("target_hero")]
        public HeroGrowth TargetHero { get; private set; }

        private IReadOnlyDictionary<string, int> _ranks = DomainCollections.EmptyMap<int>();

        [JsonProperty("ranks")]
        public IReadOnlyDictionary<string, int> Ranks
        {
            get => _ranks;
            private set => _ranks = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, long> _numbers = DomainCollections.EmptyMap<long>();

        [JsonProperty("numbers")]
        public IReadOnlyDictionary<string, long> Numbers
        {
            get => _numbers;
            private set => _numbers = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, AcademyProject> _academyProjects = DomainCollections.EmptyMap<AcademyProject>();

        [JsonProperty("academy_projects")]
        public IReadOnlyDictionary<string, AcademyProject> AcademyProjects
        {
            get => _academyProjects;
            private set => _academyProjects = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, GrowthItem> _items = DomainCollections.EmptyMap<GrowthItem>();

        [JsonProperty("items")]
        public IReadOnlyDictionary<string, GrowthItem> Items
        {
            get => _items;
            private set => _items = DomainCollections.FreezeMap(value);
        }

        [JsonProperty("residence")]
        public ResidenceProgress Residence { get; private set; }


        private IReadOnlyDictionary<string, IReadOnlyList<GrowthAffix>> _pendingAffixes =
            DomainCollections.EmptyMap<IReadOnlyList<GrowthAffix>>();

        [JsonProperty("pending_affixes")]
        private Dictionary<string, List<GrowthAffix>> PendingAffixesData
        {
            set
            {
                var frozen = new Dictionary<string, IReadOnlyList<GrowthAffix>>(StringComparer.Ordinal);
                if (value != null)
                    foreach (var entry in value) frozen.Add(entry.Key, DomainCollections.FreezeList(entry.Value));
                _pendingAffixes = DomainCollections.FreezeMap(frozen);
            }
        }

        public IReadOnlyDictionary<string, IReadOnlyList<GrowthAffix>> PendingAffixes =>
            _pendingAffixes;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthItemPage
    {
        private IReadOnlyList<GrowthItem> _items = Array.Empty<GrowthItem>();

        [JsonProperty("items")]
        public IReadOnlyList<GrowthItem> Items
        {
            get => _items;
            private set => _items = DomainCollections.FreezeList(value);
        }

        [JsonProperty("next_after_id")]
        [JsonConverter(typeof(Int64StringConverter))]
        public long NextAfterId { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthReceipt
    {
        [JsonProperty("request_id")]
        public string RequestId { get; private set; }

        [JsonProperty("version")]
        public long Version { get; private set; }

        private IReadOnlyList<AssetAmount> _changes = Array.Empty<AssetAmount>();

        [JsonProperty("changes")]
        public IReadOnlyList<AssetAmount> Changes
        {
            get => _changes;
            private set => _changes = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _detachedInstances = Array.Empty<string>();

        [JsonProperty("detached_instances")]
        public IReadOnlyList<string> DetachedInstances
        {
            get => _detachedInstances;
            private set => _detachedInstances = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _newInstances = Array.Empty<string>();

        [JsonProperty("new_instances")]
        public IReadOnlyList<string> NewInstances
        {
            get => _newInstances;
            private set => _newInstances = DomainCollections.FreezeList(value);
        }

        [JsonProperty("quote")]
        public string Quote { get; private set; }

        [JsonProperty("hero")]
        public HeroGrowth Hero { get; private set; }

        [JsonProperty("target_hero")]
        public HeroGrowth TargetHero { get; private set; }

        [JsonProperty("account")]
        public AccountGrowth Account { get; private set; }

        [JsonProperty("residence")]
        public ResidenceProgress Residence { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class RebirthPreview
    {
        [JsonProperty("version")]
        public long Version { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        private IReadOnlyList<AssetAmount> _refunds = Array.Empty<AssetAmount>();

        [JsonProperty("refunds")]
        public IReadOnlyList<AssetAmount> Refunds
        {
            get => _refunds;
            private set => _refunds = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _detachedInstances = Array.Empty<string>();

        [JsonProperty("detached_instances")]
        public IReadOnlyList<string> DetachedInstances
        {
            get => _detachedInstances;
            private set => _detachedInstances = DomainCollections.FreezeList(value);
        }
    }
}
