using System;
using System.Collections.Generic;
using System.Globalization;
using System.Numerics;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Growth
{
    [JsonObject(MemberSerialization.OptIn)]
    public class AccountGrowth
    {
        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("vip")]
        public int Vip { get; private set; }

        [JsonProperty("server_day")]
        public int ServerDay { get; private set; }

        [JsonProperty("cleared_stage")]
        public int ClearedStage { get; private set; }

        [JsonProperty("mount_rank")]
        public int MountRank { get; private set; }

        [JsonProperty("treasure_rank")]
        public int TreasureRank { get; private set; }

        [JsonProperty("nobility_rank")]
        public int NobilityRank { get; private set; }

        [JsonProperty("advisor_id")]
        public int AdvisorId { get; private set; }

        [JsonProperty("advisor_rank")]
        public int AdvisorRank { get; private set; }

        [JsonProperty("banner_stars")]
        public int BannerStars { get; private set; }

        [JsonProperty("soul_level")]
        public int SoulLevel { get; private set; }

        private IReadOnlyList<string> _titles = Array.Empty<string>();

        [JsonProperty("titles")]
        public IReadOnlyList<string> Titles
        {
            get => _titles;
            private set => _titles = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<int> _mounts = Array.Empty<int>();

        [JsonProperty("mounts")]
        public IReadOnlyList<int> Mounts
        {
            get => _mounts;
            private set => _mounts = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _treasures = Array.Empty<string>();

        [JsonProperty("treasures")]
        public IReadOnlyList<string> Treasures
        {
            get => _treasures;
            private set => _treasures = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<string> _honors = Array.Empty<string>();

        [JsonProperty("honors")]
        public IReadOnlyList<string> Honors
        {
            get => _honors;
            private set => _honors = DomainCollections.FreezeList(value);
        }

        private IReadOnlyDictionary<string, int> _barracks = DomainCollections.EmptyMap<int>();

        [JsonProperty("barracks")]
        public IReadOnlyDictionary<string, int> Barracks
        {
            get => _barracks;
            private set => _barracks = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _eliteRanks = DomainCollections.EmptyMap<int>();

        [JsonProperty("elite_ranks")]
        public IReadOnlyDictionary<string, int> EliteRanks
        {
            get => _eliteRanks;
            private set => _eliteRanks = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _siege = DomainCollections.EmptyMap<int>();

        [JsonProperty("siege")]
        public IReadOnlyDictionary<string, int> Siege
        {
            get => _siege;
            private set => _siege = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _formations = DomainCollections.EmptyMap<int>();

        [JsonProperty("formations")]
        public IReadOnlyDictionary<string, int> Formations
        {
            get => _formations;
            private set => _formations = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _ownedStars = DomainCollections.EmptyMap<int>();

        [JsonProperty("owned_stars")]
        public IReadOnlyDictionary<string, int> OwnedStars
        {
            get => _ownedStars;
            private set => _ownedStars = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _peakAwakening = DomainCollections.EmptyMap<int>();

        [JsonProperty("peak_awakening")]
        public IReadOnlyDictionary<string, int> PeakAwakening
        {
            get => _peakAwakening;
            private set => _peakAwakening = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _residence = DomainCollections.EmptyMap<int>();

        [JsonProperty("residence")]
        public IReadOnlyDictionary<string, int> Residence
        {
            get => _residence;
            private set => _residence = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _artifacts = DomainCollections.EmptyMap<int>();

        [JsonProperty("artifacts")]
        public IReadOnlyDictionary<string, int> Artifacts
        {
            get => _artifacts;
            private set => _artifacts = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _antiques = DomainCollections.EmptyMap<int>();

        [JsonProperty("antiques")]
        public IReadOnlyDictionary<string, int> Antiques
        {
            get => _antiques;
            private set => _antiques = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, int> _mountTack = DomainCollections.EmptyMap<int>();

        [JsonProperty("mount_tack")]
        public IReadOnlyDictionary<string, int> MountTack
        {
            get => _mountTack;
            private set => _mountTack = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, LordEquipment> _lordEquipment = DomainCollections.EmptyMap<LordEquipment>();

        [JsonProperty("lord_equipment")]
        public IReadOnlyDictionary<string, LordEquipment> LordEquipment
        {
            get => _lordEquipment;
            private set => _lordEquipment = DomainCollections.FreezeMap(value);
        }


        private IReadOnlyDictionary<string, BigInteger> _technology = DomainCollections.EmptyMap<BigInteger>();

        [JsonProperty("technology", ItemConverterType = typeof(AcademyDecimalConverter))]
        public IReadOnlyDictionary<string, BigInteger> Technology
        {
            get => _technology;
            private set => _technology = DomainCollections.FreezeMap(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class HeroGrowth
    {
        [JsonProperty("unit_id")]
        public string UnitId { get; private set; }

        [JsonProperty("weapon_instance_id")]
        public string WeaponInstanceId { get; private set; }

        [JsonProperty("seal_instance_id")]
        public string SealInstanceId { get; private set; }

        [JsonProperty("stratagem_instance_id")]
        public string StratagemInstanceId { get; private set; }

        [JsonProperty("weapon_form")]
        public string WeaponForm { get; private set; }

        [JsonProperty("seal_id")]
        public string SealId { get; private set; }

        [JsonProperty("elite_troop")]
        public string EliteTroop { get; private set; }

        [JsonProperty("general_id")]
        public int GeneralId { get; private set; }

        [JsonProperty("level")]
        public int Level { get; private set; }

        [JsonProperty("stars")]
        public int Stars { get; private set; }

        [JsonProperty("slot")]
        public int Slot { get; private set; }

        [JsonProperty("potential")]
        public int Potential { get; private set; }

        [JsonProperty("divine")]
        public int Divine { get; private set; }

        [JsonProperty("awakening")]
        public int Awakening { get; private set; }

        [JsonProperty("passive_level")]
        public int PassiveLevel { get; private set; }

        [JsonProperty("ultimate_level")]
        public int UltimateLevel { get; private set; }

        [JsonProperty("stratagem_id")]
        public int StratagemId { get; private set; }

        [JsonProperty("stratagem_level")]
        public int StratagemLevel { get; private set; }

        [JsonProperty("weapon_rank")]
        public int WeaponRank { get; private set; }

        [JsonProperty("legacy_gem_floor")]
        public int LegacyGemFloor { get; private set; }

        [JsonProperty("seal_rank")]
        public int SealRank { get; private set; }

        [JsonProperty("elite_rank")]
        public int EliteRank { get; private set; }

        private IReadOnlyList<string> _gems = Array.Empty<string>();

        [JsonProperty("gems")]
        public IReadOnlyList<string> Gems
        {
            get => _gems;
            private set => _gems = DomainCollections.FreezeList(value);
        }

        private IReadOnlyList<GemSlot> _gemSlots = Array.Empty<GemSlot>();

        [JsonProperty("gem_slots")]
        public IReadOnlyList<GemSlot> GemSlots
        {
            get => _gemSlots;
            private set => _gemSlots = DomainCollections.FreezeList(value);
        }

        private IReadOnlyDictionary<string, GrowthEquipment> _equipment = DomainCollections.EmptyMap<GrowthEquipment>();

        [JsonProperty("equipment")]
        public IReadOnlyDictionary<string, GrowthEquipment> Equipment
        {
            get => _equipment;
            private set => _equipment = DomainCollections.FreezeMap(value);
        }


        private IReadOnlyDictionary<string, IReadOnlyList<int>> _talents =
            DomainCollections.EmptyMap<IReadOnlyList<int>>();

        [JsonProperty("talents")]
        private Dictionary<string, List<int>> TalentsData
        {
            set
            {
                var frozen = new Dictionary<string, IReadOnlyList<int>>(StringComparer.Ordinal);
                if (value != null)
                    foreach (var entry in value) frozen.Add(entry.Key, DomainCollections.FreezeList(entry.Value));
                _talents = DomainCollections.FreezeMap(frozen);
            }
        }

        public IReadOnlyDictionary<string, IReadOnlyList<int>> Talents =>
            _talents;
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class LordEquipment
    {
        [JsonProperty("enhance")]
        public int Enhance { get; private set; }

        [JsonProperty("refine")]
        public int Refine { get; private set; }

        [JsonProperty("gem_level")]
        public int GemLevel { get; private set; }

        [JsonProperty("inscription_level")]
        public int InscriptionLevel { get; private set; }

        [JsonProperty("gem_id")]
        public string GemId { get; private set; }

        [JsonProperty("inscription_id")]
        public string InscriptionId { get; private set; }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class AcademyProject
    {
        [JsonProperty("target")]
        public string Target { get; private set; }


        private IReadOnlyDictionary<string, BigInteger> _quoted = DomainCollections.EmptyMap<BigInteger>();

        [JsonProperty("quoted", ItemConverterType = typeof(AcademyDecimalConverter))]
        public IReadOnlyDictionary<string, BigInteger> Quoted
        {
            get => _quoted;
            private set => _quoted = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, BigInteger> _paid = DomainCollections.EmptyMap<BigInteger>();

        [JsonProperty("paid", ItemConverterType = typeof(AcademyDecimalConverter))]
        public IReadOnlyDictionary<string, BigInteger> Paid
        {
            get => _paid;
            private set => _paid = DomainCollections.FreezeMap(value);
        }
    }

    internal sealed class AcademyDecimalConverter : JsonConverter<BigInteger>
    {
        public override BigInteger ReadJson(JsonReader reader, Type objectType, BigInteger existingValue,
            bool hasExistingValue, JsonSerializer serializer)
        {
            if (reader.TokenType == JsonToken.String && reader.Value is string text &&
                BigInteger.TryParse(text, NumberStyles.None, CultureInfo.InvariantCulture, out BigInteger value) &&
                value.ToString(CultureInfo.InvariantCulture) == text)
                return value;

            throw new JsonSerializationException($"太学院字段 {reader.Path} 须为非负十进制整数字符串。");
        }

        public override void WriteJson(JsonWriter writer, BigInteger value, JsonSerializer serializer)
        {
            if (value.Sign < 0)
                throw new JsonSerializationException($"太学院字段 {writer.Path} 须为非负整数。");

            writer.WriteValue(value.ToString(CultureInfo.InvariantCulture));
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ResidenceProgress
    {
        [JsonProperty("day")]
        public long Day { get; private set; }

        [JsonProperty("visits_used")]
        public int VisitsUsed { get; private set; }

        [JsonProperty("bonus_visits_claimed")]
        public int BonusVisitsClaimed { get; private set; }

        [JsonProperty("commissions_started")]
        public int CommissionsStarted { get; private set; }

        [JsonProperty("commission_completed_today")]
        public bool CommissionCompletedToday { get; private set; }

        private IReadOnlyDictionary<string, ResidenceCommission> _commissions = DomainCollections.EmptyMap<ResidenceCommission>();

        [JsonProperty("commissions")]
        public IReadOnlyDictionary<string, ResidenceCommission> Commissions
        {
            get => _commissions;
            private set => _commissions = DomainCollections.FreezeMap(value);
        }

        private IReadOnlyDictionary<string, long> _rewardRemainders = DomainCollections.EmptyMap<long>();

        [JsonProperty("reward_remainders")]
        public IReadOnlyDictionary<string, long> RewardRemainders
        {
            get => _rewardRemainders;
            private set => _rewardRemainders = DomainCollections.FreezeMap(value);
        }
    }

    [JsonObject(MemberSerialization.OptIn)]
    public class ResidenceCommission
    {
        [JsonProperty("character_id")]
        public int CharacterId { get; private set; }

        [JsonProperty("affinity")]
        public int Affinity { get; private set; }

        [JsonProperty("project_id")]
        public string ProjectId { get; private set; }

        [JsonProperty("rules_version")]
        public string RulesVersion { get; private set; }

        [JsonProperty("started_at")]
        public long StartedAt { get; private set; }

        [JsonProperty("completes_at")]
        public long CompletesAt { get; private set; }

        [JsonProperty("reward_remainder")]
        public long RewardRemainder { get; private set; }

        [JsonProperty("reward")]
        public AssetAmount Reward { get; private set; }

        [JsonProperty("specialty_reward")]
        public bool SpecialtyReward { get; private set; }
    }
}
