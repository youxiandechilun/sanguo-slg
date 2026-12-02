using System;
using System.Collections.Generic;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Formation
{
    public sealed class FormationSnapshot
    {
        internal FormationSnapshot(IReadOnlyDictionary<string, FormationPreset> presets, IReadOnlyList<OwnedGeneral> owned,
            DefenseSnapshot defense, long publishedSnapshotId)
        {
            Presets = presets;
            Owned = owned;
            Defense = defense;
            PublishedSnapshotId = publishedSnapshotId;
        }

        public IReadOnlyDictionary<string, FormationPreset> Presets { get; }
        public IReadOnlyList<OwnedGeneral> Owned { get; }
        public DefenseSnapshot Defense { get; }
        public long PublishedSnapshotId { get; }

        public FormationPreset PresetFor(FormationMode mode) => Presets[FormationApi.Name(mode)];
    }

    public sealed class FormationStore
    {
        private static readonly FormationSnapshot Empty = new FormationSnapshot(
            CreatePresets(null), Array.Empty<OwnedGeneral>(), null, 0);

        public FormationSnapshot Snapshot { get; private set; } = Empty;
        public event Action<FormationSnapshot> Changed;

        internal void SetPresets(FormationPreset[] presets) => Set(new FormationSnapshot(
            CreatePresets(presets), Snapshot.Owned, Snapshot.Defense, Snapshot.PublishedSnapshotId));

        internal void SetOwned(OwnedGeneral[] owned) => Set(new FormationSnapshot(
            Snapshot.Presets, DomainCollections.FreezeList(owned), Snapshot.Defense, Snapshot.PublishedSnapshotId));

        internal void UpsertPreset(string mode, long version, FormationDraft draft)
        {
            var previous = Snapshot;
            if (previous.Presets[mode].Version > version) return;

            var presets = new Dictionary<string, FormationPreset>(previous.Presets.Count, StringComparer.Ordinal);
            foreach (var pair in previous.Presets) presets.Add(pair.Key, pair.Value);
            presets[mode] = new FormationPreset(mode, version, draft);
            Set(new FormationSnapshot(DomainCollections.FreezeMap(presets), previous.Owned,
                previous.Defense, previous.PublishedSnapshotId));
        }

        internal void SetPublished(long snapshotId)
        {
            if (snapshotId <= Snapshot.PublishedSnapshotId) return;
            Set(new FormationSnapshot(Snapshot.Presets, Snapshot.Owned, null, snapshotId));
        }

        internal void SetDefense(DefenseSnapshot defense) => Set(new FormationSnapshot(
            Snapshot.Presets, Snapshot.Owned, defense, defense.SnapshotId));

        internal void Reset() => Set(Empty);

        private void Set(FormationSnapshot snapshot)
        {
            Snapshot = snapshot;
            Changed?.Invoke(snapshot);
        }

        private static IReadOnlyDictionary<string, FormationPreset> CreatePresets(FormationPreset[] presets)
        {
            var byMode = new Dictionary<string, FormationPreset>(5, StringComparer.Ordinal);
            for (var value = (int)FormationMode.Pve; value <= (int)FormationMode.Imperial; value++)
            {
                var mode = FormationApi.Name((FormationMode)value);
                byMode.Add(mode, new FormationPreset(mode, 0, new FormationDraft(null)));
            }
            if (presets != null)
                foreach (var preset in presets)
                    if (preset != null && byMode.ContainsKey(preset.Mode)) byMode[preset.Mode] = preset;
            return DomainCollections.FreezeMap(byMode);
        }
    }
}
