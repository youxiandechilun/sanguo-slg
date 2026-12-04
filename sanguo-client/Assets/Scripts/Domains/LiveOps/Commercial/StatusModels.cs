using System;
using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.Globalization;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.LiveOps.Commercial
{
    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CommercialStatus
    {
        private static readonly ReadOnlyDictionary<string, long> EmptyPass =
            new ReadOnlyDictionary<string, long>(new Dictionary<string, long>());

        [JsonProperty("net_paid_fen")] public long NetPaidFen { get; private set; }
        [JsonProperty("vip")] public CommercialVip Vip { get; private set; }
        [JsonProperty("pass_level")] public long PassLevel { get; private set; }

        [JsonProperty("claims", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<CommercialClaimStatus> Claims { get; private set; } = Empty<CommercialClaimStatus>.List;

        [JsonProperty("pass", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyDictionary<string, long> Pass { get; private set; } = EmptyPass;

        [JsonProperty("Silver", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<MonthlyCardWindow> Silver { get; private set; } = Empty<MonthlyCardWindow>.List;

        [JsonProperty("Supreme", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<MonthlyCardWindow> Supreme { get; private set; } = Empty<MonthlyCardWindow>.List;

        public long PassExperience => ReadPassBucket("experience");
        public bool HasPlusPass => ReadPassBucket("sku:season_pass_plus") > 0 || ReadPassBucket("sku:season_pass_upgrade") > 0;
        public bool HasPremiumPass => HasPlusPass || ReadPassBucket("sku:season_pass_base") > 0;

        public bool HasClaimedPassReward(CommercialPassTrack track, int tier)
        {
            if (tier < 1)
                throw new ArgumentOutOfRangeException(nameof(tier));
            var key = "pass:" + CommercialCommand.PassTrackKey(track) + ":" + tier.ToString(CultureInfo.InvariantCulture);
            return ReadPassBucket(key) > 0;
        }

        public MonthlyCardWindow GetActiveCard(CommercialCard card, long unixTimeMilliseconds)
        {
            var windows = card switch
            {
                CommercialCard.Silver => Silver,
                CommercialCard.Supreme => Supreme,
                _ => throw new ArgumentOutOfRangeException(nameof(card))
            };
            for (var index = 0; index < windows.Count; index++)
            {
                var window = windows[index];
                if (window.StartMilliseconds <= unixTimeMilliseconds && unixTimeMilliseconds < window.EndMilliseconds)
                    return window;
            }
            return null;
        }

        private long ReadPassBucket(string key) => Pass.TryGetValue(key, out var value) ? value : 0;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class CommercialClaimStatus
    {
        [JsonProperty("kind")] public string Kind { get; private set; }
        [JsonProperty("key")] public string Key { get; private set; }
        [JsonProperty("tier")] public int Tier { get; private set; }
        [JsonProperty("day")] public int Day { get; private set; }
        [JsonProperty("claimed")] public bool Claimed { get; private set; }
        [JsonProperty("claimable")] public bool Claimable { get; private set; }
        [JsonProperty("condition")] public string Condition { get; private set; }

        [JsonProperty("grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;
    }

    public sealed class CommercialVip
    {
        [JsonProperty("vip")] public int Level { get; private set; }
        [JsonProperty("rmb")] public long RequiredRmb { get; private set; }
        [JsonProperty("stamina_buys")] public int StaminaBuys { get; private set; }
        [JsonProperty("quick_afk")] public int QuickAfk { get; private set; }
        [JsonProperty("dungeon_buys")] public int DungeonBuys { get; private set; }
        [JsonProperty("afk_bonus")] public double AfkBonus { get; private set; }
        [JsonProperty("unlocks")] public CommercialVipUnlocks Unlocks { get; private set; }
        [JsonProperty("vip_offer")] public CommercialVipOffer Offer { get; private set; }

        [JsonProperty("free_once", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> FreeOnce { get; private set; } = Empty<AssetAmount>.List;
    }

    public sealed class CommercialVipOffer
    {
        [JsonProperty("Currency")] public string Currency { get; private set; }
        [JsonProperty("Price")] public long Price { get; private set; }
        [JsonProperty("Limit")] public long Limit { get; private set; }
        [JsonProperty("Period")] public string Period { get; private set; }

        [JsonProperty("Grants", NullValueHandling = NullValueHandling.Ignore)]
        public ReadOnlyCollection<AssetAmount> Grants { get; private set; } = Empty<AssetAmount>.List;
    }

    public sealed class CommercialVipUnlocks
    {
        [JsonProperty("skip_normal_draw_animation")] public bool SkipNormalDrawAnimation { get; private set; }
        [JsonProperty("playback_speed")] public int? PlaybackSpeed { get; private set; }
        [JsonProperty("equip_batch_enhance")] public bool EquipmentBatchEnhance { get; private set; }
        [JsonProperty("elite_batch_sweep")] public bool EliteBatchSweep { get; private set; }
        [JsonProperty("pvp_skip_sec")] public int? PvpSkipSeconds { get; private set; }
        [JsonProperty("dungeon_batch_sweep")] public bool DungeonBatchSweep { get; private set; }
        [JsonProperty("city_command_cap_add")] public int? CityCommandCapAdd { get; private set; }
        [JsonProperty("wash_batch")] public int? WashBatch { get; private set; }
        [JsonProperty("unlock_shop")] public string UnlockedShop { get; private set; }
        [JsonProperty("elite_free_reset")] public int? EliteFreeResets { get; private set; }
        [JsonProperty("sandtable_speed_bonus_bp")] public int? SandtableSpeedBonusBasisPoints { get; private set; }
        [JsonProperty("purple_five_star_pack")] public bool PurpleFiveStarPack { get; private set; }
        [JsonProperty("lock_two_wash_cost_discount_bp")] public int? LockTwoWashCostDiscountBasisPoints { get; private set; }
        [JsonProperty("chat_frame")] public string ChatFrame { get; private set; }
        [JsonProperty("login_banner")] public bool LoginBanner { get; private set; }
        [JsonProperty("city_resource_bonus_bp")] public int? CityResourceBonusBasisPoints { get; private set; }
        [JsonProperty("max_counter_stratagem_pack")] public bool MaximumCounterStratagemPack { get; private set; }
        [JsonProperty("red_wash_pity")] public int? RedWashPity { get; private set; }
        [JsonProperty("army_base_stat_bonus_bp")] public int? ArmyBaseStatBonusBasisPoints { get; private set; }
        [JsonProperty("priority_support")] public bool PrioritySupport { get; private set; }
        [JsonProperty("final_damage_up_and_down_bp")] public int? FinalDamageUpAndDownBasisPoints { get; private set; }
        [JsonProperty("city_skin")] public string CitySkin { get; private set; }
        [JsonProperty("title")] public string Title { get; private set; }
        [JsonProperty("server_naming_application")] public bool ServerNamingApplication { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class MonthlyCardWindow
    {
        [JsonProperty("Start")] public DateTimeOffset Start { get; private set; }
        [JsonProperty("End")] public DateTimeOffset End { get; private set; }
        [JsonProperty("BonusBP")] public long BonusBasisPoints { get; private set; }

        public long StartMilliseconds => Start.ToUnixTimeMilliseconds();
        public long EndMilliseconds => End.ToUnixTimeMilliseconds();
    }
}
