using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using Newtonsoft.Json;
using Sanguo.BattlePlayer;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Pve
{
    public enum PveMode
    {
        Campaign,
        Afk,
        Elite,
        Daily,
        Tower,
        DemonBoss,
        BaguaMaze
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class PveResult<T>
    {
        private IReadOnlyList<AssetAmount> _rewards = Array.Empty<AssetAmount>();

        [JsonProperty("data")] public T Data { get; private set; }
        [JsonProperty("replay")] public BattleReplay Replay { get; private set; }
        [JsonProperty("presentation")] public BattlePresentation Presentation { get; private set; }

        [JsonProperty("rewards")]
        public IReadOnlyList<AssetAmount> Rewards
        {
            get => _rewards;
            private set => _rewards = DomainCollections.FreezeList(value);
        }

        internal void NormalizeData(Func<T, T> normalize) => Data = normalize(Data);
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattlePresentation
    {
        private IReadOnlyList<BattlePresentationUnit> _initialUnits = Array.Empty<BattlePresentationUnit>();

        [JsonProperty("scene_type")] public string SceneType { get; private set; }
        [JsonProperty("terrain")] public string Terrain { get; private set; }
        [JsonProperty("config_version")] public string ConfigVersion { get; private set; }

        [JsonProperty("initial_units")]
        public IReadOnlyList<BattlePresentationUnit> InitialUnits
        {
            get => _initialUnits;
            private set => _initialUnits = DomainCollections.FreezeList(value);
        }

        public IReadOnlyList<BattleInitialUnit> CreateInitialUnits(BattleReplay replay = null)
        {
            var units = new BattleInitialUnit[_initialUnits.Count];
            for (var i = 0; i < units.Length; i++)
            {
                var source = _initialUnits[i];
                int side = source.Side;
                // Early special-PVE reports serialized a defender's default side in this presentation.
                if (replay != null)
                {
                    foreach (var final in replay.FinalUnits)
                    {
                        if (final == null || final.UnitId != source.UnitId) continue;
                        side = final.Side;
                        break;
                    }
                }
                units[i] = new BattleInitialUnit(source.UnitId, side, source.Row, source.Column);
            }
            return units;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class BattlePresentationUnit
    {
        [JsonProperty("unit_id")] public string UnitId { get; private set; }
        [JsonProperty("general_id")] public int GeneralId { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("side")] public int Side { get; private set; }
        [JsonProperty("row")] public int Row { get; private set; }
        [JsonProperty("col")] public int Column { get; private set; }
        [JsonProperty("troop")] public string Troop { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CampaignStage
    {
        [JsonProperty("id")] public int Id { get; private set; }
        [JsonProperty("chapter_id")] public int ChapterId { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("terrain")] public string Terrain { get; private set; }
        [JsonProperty("mechanic")] public string Mechanic { get; private set; }
        [JsonProperty("recommended_power")] public long RecommendedPower { get; private set; }
        [JsonProperty("stars")] public int Stars { get; private set; }
        [JsonProperty("can_enter")] public bool CanEnter { get; private set; }

        internal CampaignStage WithProgress(int stars, bool canEnter)
        {
            var copy = (CampaignStage)MemberwiseClone();
            copy.Stars = stars;
            copy.CanEnter = canEnter;
            return copy;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CampaignAttempt
    {
        [JsonProperty("reference")] public string Reference { get; private set; }
        [JsonProperty("stage")] public int Stage { get; private set; }
        [JsonProperty("loan")] public bool Loan { get; private set; }
        [JsonProperty("ignited")] public bool Ignited { get; private set; }
        [JsonProperty("active")] public bool Active { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CampaignBattle
    {
        [JsonProperty("outcome")] public string Outcome { get; private set; }
        [JsonProperty("stage")] public int? Stage { get; private set; }
        [JsonProperty("stars")] public int? Stars { get; private set; }
        [JsonProperty("best_stars")] public int? BestStars { get; private set; }
        [JsonProperty("stamina")] public long? Stamina { get; private set; }
        [JsonProperty("account_exp")] public long? AccountExperience { get; private set; }
        [JsonProperty("first_clear")] public bool FirstClear { get; private set; }
        [JsonProperty("trial")] public bool Trial { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class AfkStatus
    {
        [JsonProperty("stage")] public int Stage { get; private set; }
        [JsonProperty("seconds")] public long Seconds { get; private set; }
        [JsonProperty("seconds_limit")] public long SecondsLimit { get; private set; }
        [JsonProperty("account_exp")] public long AccountExperience { get; private set; }
        [JsonProperty("next_gold")] public long NextGold { get; private set; }
        [JsonProperty("quick_seconds")] public long QuickSeconds { get; private set; }
        [JsonProperty("quick_used")] public int QuickUsed { get; private set; }
        [JsonProperty("quick_limit")] public int QuickLimit { get; private set; }

        private IReadOnlyList<AssetAmount> _available = Array.Empty<AssetAmount>();

        [JsonProperty("available")]
        public IReadOnlyList<AssetAmount> Available
        {
            get => _available;
            private set => _available = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class AfkClaim
    {
        [JsonProperty("account_exp")] public long AccountExperience { get; private set; }
        [JsonProperty("seconds")] public long Seconds { get; private set; }
        [JsonProperty("gold_spent")] public long GoldSpent { get; private set; }
        [JsonProperty("quick")] public bool Quick { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class EliteBoss
    {
        [JsonProperty("boss")] public int Id { get; private set; }
        [JsonProperty("chapter")] public int Chapter { get; private set; }
        [JsonProperty("unlock_stage")] public int UnlockStage { get; private set; }
        [JsonProperty("target_general_id")] public int TargetGeneralId { get; private set; }
        [JsonProperty("stars")] public int Stars { get; private set; }
        [JsonProperty("remaining_attempts")] public int RemainingAttempts { get; private set; }
        [JsonProperty("paid_resets")] public int PaidResets { get; private set; }
        [JsonProperty("vip_free_resets_remaining")] public int VipFreeResetsRemaining { get; private set; }
        [JsonProperty("challenge_count")] public int? ChallengeCount { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("unlocked")] public bool Unlocked { get; private set; }
        [JsonProperty("won")] public bool Won { get; private set; }
        [JsonProperty("recommended_power")] public long RecommendedPower { get; private set; }
        [JsonProperty("account_exp_granted")] public long? AccountExperienceGranted { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DailyDungeon
    {
        [JsonProperty("dungeon")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("unlock_level")] public int UnlockLevel { get; private set; }
        [JsonProperty("unlock_day")] public int UnlockDay { get; private set; }
        [JsonProperty("remaining_attempts")] public int RemainingAttempts { get; private set; }
        [JsonProperty("bought_attempts")] public int BoughtAttempts { get; private set; }
        [JsonProperty("purchases_remaining")] public int PurchasesRemaining { get; private set; }
        [JsonProperty("highest_cleared_tier")] public int? HighestClearedTier { get; private set; }
        [JsonProperty("completed")] public int? Completed { get; private set; }
        [JsonProperty("completed_tier")] public int? CompletedTier { get; private set; }
        [JsonProperty("unlocked")] public bool Unlocked { get; private set; }
        [JsonProperty("next_price")] public long? NextPrice { get; private set; }

        private IReadOnlyList<DailyTier> _tiers = Array.Empty<DailyTier>();

        [JsonProperty("tiers")]
        public IReadOnlyList<DailyTier> Tiers
        {
            get => _tiers;
            private set => _tiers = DomainCollections.FreezeList(value);
        }

        internal DailyDungeon WithCachedTiers(DailyDungeon previous, int? newlyCleared)
        {
            if (Tiers.Count > 0 || previous == null || previous.Tiers.Count == 0)
                return this;

            var copy = (DailyDungeon)MemberwiseClone();
            copy._tiers = previous.Tiers;
            if (newlyCleared.HasValue)
            {
                var tiers = new DailyTier[copy._tiers.Count];
                for (int i = 0; i < tiers.Length; i++)
                {
                    DailyTier tier = copy._tiers[i];
                    tiers[i] = tier.Tier == newlyCleared.Value ? tier.MarkCleared() : tier;
                }
                copy._tiers = Array.AsReadOnly(tiers);
            }
            return copy;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DailyTier
    {
        [JsonProperty("tier")] public int Tier { get; private set; }
        [JsonProperty("unlock_level")] public int UnlockLevel { get; private set; }
        [JsonProperty("recommended_power")] public long RecommendedPower { get; private set; }
        [JsonProperty("unlocked")] public bool Unlocked { get; private set; }
        [JsonProperty("cleared")] public bool Cleared { get; private set; }

        private IReadOnlyList<AssetAmount> _drops = Array.Empty<AssetAmount>();

        [JsonProperty("drops")]
        public IReadOnlyList<AssetAmount> Drops
        {
            get => _drops;
            private set => _drops = DomainCollections.FreezeList(value);
        }

        internal DailyTier MarkCleared()
        {
            var copy = (DailyTier)MemberwiseClone();
            copy.Cleared = true;
            return copy;
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class TowerStatus
    {
        [JsonProperty("highest_floor")] public int HighestFloor { get; private set; }
        [JsonProperty("sweep_target")] public int SweepTarget { get; private set; }
        [JsonProperty("sweep_remaining")] public int SweepRemaining { get; private set; }
        [JsonProperty("next_floor")] public int? NextFloor { get; private set; }
        [JsonProperty("preview_floor")] public int? PreviewFloor { get; private set; }
        [JsonProperty("next_recommended_power")] public long? NextRecommendedPower { get; private set; }
        [JsonProperty("preview_power")] public long? PreviewPower { get; private set; }
        [JsonProperty("unlocked")] public bool Unlocked { get; private set; }
        [JsonProperty("preview_boss")] public bool PreviewBoss { get; private set; }
        [JsonProperty("won")] public bool Won { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DemonStatus
    {
        [JsonProperty("date")] public int Date { get; private set; }
        [JsonProperty("attempts_used")] public int AttemptsUsed { get; private set; }
        [JsonProperty("attempts_bought")] public int AttemptsBought { get; private set; }
        [JsonProperty("attempts_remaining")] public int AttemptsRemaining { get; private set; }
        [JsonProperty("claimed_mask")] public uint ClaimedMask { get; private set; }
        [JsonProperty("total_damage")] public long TotalDamage { get; private set; }
        [JsonProperty("best_damage")] public long BestDamage { get; private set; }
        [JsonProperty("next_buy_gold")] public long? NextBuyGold { get; private set; }
        [JsonProperty("settles_at")] public DateTimeOffset SettlesAt { get; private set; }
        [JsonProperty("boss")] public DemonBoss Boss { get; private set; }

        private IReadOnlyList<DemonMilestone> _milestones = Array.Empty<DemonMilestone>();

        [JsonProperty("milestones")]
        public IReadOnlyList<DemonMilestone> Milestones
        {
            get => _milestones;
            private set => _milestones = DomainCollections.FreezeList(value);
        }

        public bool IsClaimed(int tier) =>
            tier >= 1 && tier <= 32 && (ClaimedMask & (1u << (tier - 1))) != 0;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DemonBoss
    {
        [JsonProperty("boss_id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("troop")] public string Troop { get; private set; }
        [JsonProperty("encounter_id")] public string EncounterId { get; private set; }
        [JsonProperty("trait")] public string Trait { get; private set; }

        private IReadOnlyList<int> _weekdays = Array.Empty<int>();

        [JsonProperty("weekdays")]
        public IReadOnlyList<int> Weekdays
        {
            get => _weekdays;
            private set => _weekdays = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DemonMilestone
    {
        [JsonProperty("tier")] public int Tier { get; private set; }
        [JsonProperty("min_damage")] public long MinimumDamage { get; private set; }

        private IReadOnlyList<AssetAmount> _grants = Array.Empty<AssetAmount>();

        [JsonProperty("grants")]
        public IReadOnlyList<AssetAmount> Grants
        {
            get => _grants;
            private set => _grants = DomainCollections.FreezeList(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class DemonRank
    {
        [JsonProperty("role_id")] [JsonConverter(typeof(Int64StringConverter))] public long RoleId { get; private set; }
        [JsonProperty("position")] public int Position { get; private set; }
        [JsonProperty("damage")] public long Damage { get; private set; }
        [JsonProperty("first_reached_at")] public DateTimeOffset FirstReachedAt { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MazeStatus
    {
        [JsonProperty("week")] public int Week { get; private set; }
        [JsonProperty("floor")] public int Floor { get; private set; }
        [JsonProperty("selected_node")] public int? SelectedNode { get; private set; }
        [JsonProperty("weekly_free_revive_used")] public int WeeklyFreeReviveUsed { get; private set; }
        [JsonProperty("weekly_paid_revive_used")] public int WeeklyPaidReviveUsed { get; private set; }
        [JsonProperty("free_revive_limit")] public int FreeReviveLimit { get; private set; }
        [JsonProperty("paid_revive_limit")] public int PaidReviveLimit { get; private set; }
        [JsonProperty("power_snapshot")] public long PowerSnapshot { get; private set; }
        [JsonProperty("paid_revive_gold")] public long PaidReviveGold { get; private set; }
        [JsonProperty("snapshot_version")] public string SnapshotVersion { get; private set; }
        [JsonProperty("merchant_offer")] public string MerchantOffer { get; private set; }

        private IReadOnlyList<string> _relics = Array.Empty<string>();

        [JsonProperty("relics")]
        public IReadOnlyList<string> Relics
        {
            get => _relics;
            private set => _relics = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _pendingRelics = Array.Empty<string>();

        [JsonProperty("pending_relics")]
        public IReadOnlyList<string> PendingRelics
        {
            get => _pendingRelics;
            private set => _pendingRelics = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<MazeChoice> _choices = Array.Empty<MazeChoice>();

        [JsonProperty("choices")]
        public IReadOnlyList<MazeChoice> Choices
        {
            get => _choices;
            private set => _choices = DomainCollections.FreezeList(value);
        }
        [JsonProperty("offer")] public MazeOffer Offer { get; private set; }

        private IReadOnlyList<MazeRelic> _relicChoices = Array.Empty<MazeRelic>();

        [JsonProperty("relic_choices")]
        public IReadOnlyList<MazeRelic> RelicChoices
        {
            get => _relicChoices;
            private set => _relicChoices = DomainCollections.FreezeList(value);
        }
        [JsonProperty("resets_at")] public DateTimeOffset ResetsAt { get; private set; }

        private static readonly IReadOnlyDictionary<int, MazeHealth> EmptyHealth =
            new ReadOnlyDictionary<int, MazeHealth>(new Dictionary<int, MazeHealth>());
        private IReadOnlyDictionary<int, MazeHealth> _health = EmptyHealth;

        [JsonProperty("health")]
        public IReadOnlyDictionary<int, MazeHealth> Health
        {
            get => _health;
            private set => _health = value == null || value.Count == 0
                ? EmptyHealth
                : new ReadOnlyDictionary<int, MazeHealth>(new Dictionary<int, MazeHealth>(value));
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MazeHealth
    {
        [JsonProperty("hp")] public long Hp { get; private set; }
        [JsonProperty("max_hp")] public long MaxHp { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MazeChoice
    {
        [JsonProperty("index")] public int Index { get; private set; }
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("power")] public long? Power { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MazeOffer
    {
        [JsonProperty("offer_id")] public string Id { get; private set; }

        private IReadOnlyList<AssetAmount> _price = Array.Empty<AssetAmount>();

        [JsonProperty("price")]
        public IReadOnlyList<AssetAmount> Price
        {
            get => _price;
            private set => _price = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<AssetAmount> _grants = Array.Empty<AssetAmount>();

        [JsonProperty("grants")]
        public IReadOnlyList<AssetAmount> Grants
        {
            get => _grants;
            private set => _grants = DomainCollections.FreezeList(value);
        }
        [JsonProperty("min_server_day")] public int? MinServerDay { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MazeRelic
    {
        [JsonProperty("id")] public string Id { get; private set; }
        [JsonProperty("name")] public string Name { get; private set; }
        [JsonProperty("quality")] public string Quality { get; private set; }
        [JsonProperty("effect")] public string Effect { get; private set; }
    }

}
