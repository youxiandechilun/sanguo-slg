using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Formation
{
    public enum FormationMode { Pve, Arena, Sheji, Sandtable, Imperial }

    [JsonObject(MemberSerialization.OptIn)]
    public readonly struct FormationSlot
    {
        [JsonConstructor]
        public FormationSlot(int row, int col, [JsonProperty("general_instance_id")] long generalInstanceId,
            [JsonProperty("stratagem_instance_id")] long stratagemInstanceId = 0)
        {
            Row = row;
            Col = col;
            GeneralInstanceId = generalInstanceId;
            StratagemInstanceId = stratagemInstanceId;
        }

        [JsonProperty("row", DefaultValueHandling = DefaultValueHandling.Include)]
        public int Row { get; }

        [JsonProperty("col", DefaultValueHandling = DefaultValueHandling.Include)]
        public int Col { get; }

        [JsonProperty("general_instance_id")]
        public long GeneralInstanceId { get; }

        [JsonProperty("stratagem_instance_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public long StratagemInstanceId { get; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class FormationSquad
    {
        private IReadOnlyList<FormationSlot> _slots = Array.Empty<FormationSlot>();

        [JsonConstructor]
        private FormationSquad() { }

        public FormationSquad(IEnumerable<FormationSlot> slots, int formationId = 0, long commanderInstanceId = 0,
            long vanguardInstanceId = 0, string treasureId = null, int mountTrait = 0)
        {
            Slots = DomainCollections.FreezeList(slots);
            FormationId = formationId;
            CommanderInstanceId = commanderInstanceId;
            VanguardInstanceId = vanguardInstanceId;
            TreasureId = string.IsNullOrEmpty(treasureId) ? null : treasureId;
            MountTrait = mountTrait;
        }

        [JsonProperty("slots")]
        public IReadOnlyList<FormationSlot> Slots
        {
            get => _slots;
            private set => _slots = DomainCollections.FreezeList(value);
        }

        [JsonProperty("formation_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public int FormationId { get; private set; }

        [JsonProperty("commander_instance_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public long CommanderInstanceId { get; private set; }

        [JsonProperty("vanguard_instance_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public long VanguardInstanceId { get; private set; }

        [JsonProperty("treasure_id", NullValueHandling = NullValueHandling.Ignore)]
        public string TreasureId { get; private set; }

        [JsonProperty("mount_trait", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public int MountTrait { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class FormationDraft
    {
        private IReadOnlyList<FormationSquad> _squads = Array.Empty<FormationSquad>();

        [JsonConstructor]
        private FormationDraft() { }
        public FormationDraft(IEnumerable<FormationSquad> squads) => Squads = DomainCollections.FreezeList(squads);

        [JsonProperty("squads")]
        public IReadOnlyList<FormationSquad> Squads
        {
            get => _squads;
            private set => _squads = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class FormationPreset
    {
        [JsonConstructor]
        private FormationPreset() { }

        internal FormationPreset(string mode, long version, FormationDraft draft)
        {
            Mode = mode;
            Version = version;
            Draft = draft;
        }

        [JsonProperty("mode")]
        public string Mode { get; private set; }

        [JsonProperty("version")]
        public long Version { get; private set; }

        [JsonProperty("draft")]
        public FormationDraft Draft { get; private set; } = new FormationDraft(null);
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class OwnedGeneral
    {
        [JsonProperty("general_instance_id")]
        public long GeneralInstanceId { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("stars")]
        public int Stars { get; private set; }
    }
}
