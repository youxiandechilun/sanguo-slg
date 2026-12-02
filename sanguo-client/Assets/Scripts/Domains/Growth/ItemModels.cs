using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Growth
{
    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthItem
    {
        [JsonProperty("id")]
        public string Id { get; private set; }

        [JsonProperty("kind")]
        public string Kind { get; private set; }

        [JsonProperty("item_id")]
        public string ItemId { get; private set; }

        [JsonProperty("slot")]
        public string Slot { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("bound_general_id")]
        public int BoundGeneralId { get; private set; }

        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("rank")]
        public int Rank { get; private set; }

        [JsonProperty("piece")]
        public GrowthEquipment Piece { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthEquipment
    {
        [JsonProperty("instance_id")]
        public string InstanceId { get; private set; }

        [JsonProperty("quality")]
        public string Quality { get; private set; }

        [JsonProperty("enhance")]
        public int Enhance { get; private set; }

        [JsonProperty("refine")]
        public int Refine { get; private set; }

        private IReadOnlyList<GrowthAffix> _affixes = Array.Empty<GrowthAffix>();

        [JsonProperty("affixes")]
        public IReadOnlyList<GrowthAffix> Affixes
        {
            get => _affixes;
            private set => _affixes = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GrowthAffix
    {
        [JsonProperty("stat")]
        public string Stat { get; private set; }

        [JsonProperty("tier")]
        public int Tier { get; private set; }

        [JsonProperty("roll")]
        public int Roll { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class GemSlot
    {
        [JsonProperty("slot")]
        public int Slot { get; private set; }

        [JsonProperty("instance_id")]
        public string InstanceId { get; private set; }

        [JsonProperty("item_id")]
        public string ItemId { get; private set; }
    }
}
