using System;
using System.Collections.Generic;

namespace Sanguo.Pve
{
    public sealed class PveSnapshot
    {
        internal PveSnapshot(PveStore store)
        {
            CampaignStages = store.CampaignStages;
            ActiveCampaignAttempt = store.ActiveCampaignAttempt;
            LatestCampaignBattle = store.LatestCampaignBattle;
            Afk = store.Afk;
            LatestAfkClaim = store.LatestAfkClaim;
            EliteBosses = store.EliteBosses;
            DailyDungeons = store.DailyDungeons;
            Tower = store.Tower;
            TowerPreview = store.TowerPreview;
            Demon = store.Demon;
            DemonLeaderboard = store.DemonLeaderboard;
            Maze = store.Maze;
        }

        public IReadOnlyList<CampaignStage> CampaignStages { get; }
        public CampaignAttempt ActiveCampaignAttempt { get; }
        public CampaignBattle LatestCampaignBattle { get; }
        public AfkStatus Afk { get; }
        public AfkClaim LatestAfkClaim { get; }
        public IReadOnlyList<EliteBoss> EliteBosses { get; }
        public IReadOnlyList<DailyDungeon> DailyDungeons { get; }
        public TowerStatus Tower { get; }
        public TowerStatus TowerPreview { get; }
        public DemonStatus Demon { get; }
        public IReadOnlyList<DemonRank> DemonLeaderboard { get; }
        public MazeStatus Maze { get; }
    }

    public sealed class PveStore
    {
        internal PveStore() => Current = new PveSnapshot(this);

        public PveSnapshot Current { get; private set; }
        public event Action<PveSnapshot> Changed;

        internal IReadOnlyList<CampaignStage> CampaignStages = Array.Empty<CampaignStage>();
        internal CampaignAttempt ActiveCampaignAttempt;
        internal CampaignBattle LatestCampaignBattle;
        internal AfkStatus Afk;
        internal AfkClaim LatestAfkClaim;
        internal IReadOnlyList<EliteBoss> EliteBosses = Array.Empty<EliteBoss>();
        internal IReadOnlyList<DailyDungeon> DailyDungeons = Array.Empty<DailyDungeon>();
        internal TowerStatus Tower;
        internal TowerStatus TowerPreview;
        internal DemonStatus Demon;
        internal IReadOnlyList<DemonRank> DemonLeaderboard = Array.Empty<DemonRank>();
        internal MazeStatus Maze;

        internal void SetCampaign(IReadOnlyList<CampaignStage> stages, bool replace) =>
            CampaignStages = replace ? stages : Merge(CampaignStages, stages, value => value.Id);

        internal void SetCampaignBattle(CampaignBattle value, bool fight)
        {
            LatestCampaignBattle = value;
            if (!fight || !value.Stage.HasValue)
                return;

            int stage = value.Stage.Value;
            if (ActiveCampaignAttempt?.Stage == stage)
                ActiveCampaignAttempt = null;
            if (CampaignStages.Count == 0)
                return;

            CampaignStage[] updated = null;
            for (int i = 0; i < CampaignStages.Count; i++)
            {
                CampaignStage row = CampaignStages[i];
                bool wonHere = row.Id == stage && value.BestStars.HasValue;
                bool unlocked = value.FirstClear && row.Id == stage + 1;
                if (!wonHere && !unlocked)
                    continue;

                if (updated == null)
                {
                    updated = new CampaignStage[CampaignStages.Count];
                    for (int j = 0; j < updated.Length; j++)
                        updated[j] = CampaignStages[j];
                }
                updated[i] = row.WithProgress(wonHere ? value.BestStars.Value : row.Stars, unlocked || row.CanEnter);
            }
            if (updated != null)
                CampaignStages = Array.AsReadOnly(updated);
        }

        internal void SetElite(IReadOnlyList<EliteBoss> bosses, bool replace) =>
            EliteBosses = replace ? bosses : Merge(EliteBosses, bosses, value => value.Id);

        internal void SetDaily(IReadOnlyList<DailyDungeon> dungeons, bool replace, int? newlyCleared = null)
        {
            if (replace)
                DailyDungeons = dungeons;
            else
                DailyDungeons = Merge(DailyDungeons, dungeons, value => value.Id,
                    (value, previous) => value.WithCachedTiers(previous, newlyCleared));
        }

        internal void SetTower(TowerStatus value, bool preview)
        {
            if (preview)
            {
                TowerPreview = value;
                return;
            }
            Tower = value;
            TowerPreview = null;
        }

        internal void SetDemon(DemonStatus status)
        {
            if (Demon != null && Demon.Date != status.Date)
                DemonLeaderboard = Array.Empty<DemonRank>();
            Demon = status;
        }

        internal void Publish()
        {
            Current = new PveSnapshot(this);
            Changed?.Invoke(Current);
        }

        internal void Reset()
        {
            CampaignStages = Array.Empty<CampaignStage>();
            ActiveCampaignAttempt = null;
            LatestCampaignBattle = null;
            Afk = null;
            LatestAfkClaim = null;
            EliteBosses = Array.Empty<EliteBoss>();
            DailyDungeons = Array.Empty<DailyDungeon>();
            Tower = null;
            TowerPreview = null;
            Demon = null;
            DemonLeaderboard = Array.Empty<DemonRank>();
            Maze = null;
            Publish();
        }

        private static IReadOnlyList<T> Merge<T, TKey>(IReadOnlyList<T> previous, IReadOnlyList<T> updates,
            Func<T, TKey> key, Func<T, T, T> merge = null)
        {
            if (updates.Count == 0)
                return previous;

            var output = new List<T>(previous);
            var keys = new Dictionary<TKey, int>(previous.Count);
            for (int i = 0; i < previous.Count; i++)
                keys[key(previous[i])] = i;
            for (int i = 0; i < updates.Count; i++)
            {
                T value = updates[i];
                TKey id = key(value);
                if (keys.TryGetValue(id, out int index))
                {
                    output[index] = merge == null ? value : merge(value, output[index]);
                }
                else
                {
                    keys.Add(id, output.Count);
                    output.Add(value);
                }
            }
            return output.AsReadOnly();
        }
    }
}
