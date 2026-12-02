using System;
using System.Collections.Generic;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Growth
{
    public enum GrowthAction
    {
        Rebirth, Inherit, Upgrade, Exchange, Synthesize, Equip, Materialize, Unequip,
        Forge, Promote, Wash, Accept, Discard, Switch, Feed, Acquire, Tack, Consult,
        Unlock, Appoint, Visit, VisitBonus, CommissionStart, CommissionClaim, Inspect,
        Deposit, Preview, Refine
    }

    [JsonObject(MemberSerialization.OptIn)]
    public sealed class GrowthIngredient
    {
        public GrowthIngredient(string asset, long quantity, bool useReserved = false)
        {
            if (string.IsNullOrEmpty(asset)) throw new ArgumentException("材料标识不能为空。", nameof(asset));
            if (quantity <= 0) throw new ArgumentOutOfRangeException(nameof(quantity));
            Asset = asset;
            Quantity = quantity;
            UseReserved = useReserved;
        }

        [JsonProperty("asset")]
        public string Asset { get; }

        [JsonProperty("quantity")]
        public long Quantity { get; }

        [JsonProperty("use_reserved", DefaultValueHandling = DefaultValueHandling.Ignore)]
        public bool UseReserved { get; }
    }

    public sealed class GrowthOperation
    {
        public GrowthOperation(GrowthAction action, long expectedVersion, int moduleId = 0, int generalId = 0,
            int targetGeneralId = 0, int targetRank = 0, string key = null, string slot = null, string itemId = null,
            string instanceId = null, IEnumerable<GrowthIngredient> ingredients = null, IEnumerable<int> keepSlots = null,
            string quote = null, string projectId = null, int count = 0, int choice = 0)
        {
            if (!Supports(moduleId, action))
                throw new ArgumentException($"模块 {moduleId} 不支持 {action}。", nameof(action));
            if (expectedVersion < 0) throw new ArgumentOutOfRangeException(nameof(expectedVersion));
            if (generalId < 0 || (moduleId == 0 && generalId == 0)) throw new ArgumentOutOfRangeException(nameof(generalId));
            if (action == GrowthAction.Inherit ? targetGeneralId <= 0 || targetGeneralId == generalId : targetGeneralId != 0)
                throw new ArgumentOutOfRangeException(nameof(targetGeneralId));
            if (moduleId != 9 && (count != 0 || choice != 0))
                throw new ArgumentException("洗练次数和选择仅供模块 9 使用。");
            if (!string.IsNullOrEmpty(projectId) && !(moduleId == 20 && action == GrowthAction.CommissionStart))
                throw new ArgumentException("委派项目仅供府邸发起委派时使用。", nameof(projectId));

            Action = action;
            ExpectedVersion = expectedVersion;
            ModuleId = moduleId;
            GeneralId = generalId;
            TargetGeneralId = targetGeneralId;
            TargetRank = targetRank;
            Key = key;
            Slot = slot;
            ItemId = itemId;
            InstanceId = instanceId;
            Quote = quote;
            ProjectId = projectId;
            Count = count;
            Choice = choice;
            Ingredients = DomainCollections.FreezeList(ingredients);
            KeepSlots = DomainCollections.FreezeList(keepSlots);
            if (Ingredients.Count > 32) throw new ArgumentOutOfRangeException(nameof(ingredients));
            if (KeepSlots.Count > 16) throw new ArgumentOutOfRangeException(nameof(keepSlots));
        }

        public GrowthAction Action { get; }
        public long ExpectedVersion { get; }
        public int ModuleId { get; }
        public int GeneralId { get; }
        public int TargetGeneralId { get; }
        public int TargetRank { get; }
        public string Key { get; }
        public string Slot { get; }
        public string ItemId { get; }
        public string InstanceId { get; }
        public IReadOnlyList<GrowthIngredient> Ingredients { get; }
        public IReadOnlyList<int> KeepSlots { get; }
        public string Quote { get; }
        public string ProjectId { get; }
        public int Count { get; }
        public int Choice { get; }

        public static bool Supports(int moduleId, GrowthAction action) => moduleId switch
        {
            0 => action is GrowthAction.Rebirth or GrowthAction.Inherit,
            1 or 2 or 4 or 5 or 13 or 15 or 16 or 25 or 26 or 29 => action == GrowthAction.Upgrade,
            3 => action is GrowthAction.Upgrade or GrowthAction.Exchange,
            6 => action is GrowthAction.Synthesize or GrowthAction.Equip or GrowthAction.Materialize
                or GrowthAction.Unequip or GrowthAction.Upgrade,
            7 => action is GrowthAction.Forge or GrowthAction.Equip or GrowthAction.Unequip or GrowthAction.Upgrade,
            8 => action is GrowthAction.Promote or GrowthAction.Upgrade,
            9 => action is GrowthAction.Wash or GrowthAction.Accept or GrowthAction.Discard,
            10 => action is GrowthAction.Synthesize or GrowthAction.Equip or GrowthAction.Unequip,
            11 => action is GrowthAction.Forge or GrowthAction.Equip or GrowthAction.Switch or GrowthAction.Unequip or GrowthAction.Upgrade,
            12 => action is GrowthAction.Forge or GrowthAction.Equip or GrowthAction.Materialize or GrowthAction.Unequip or GrowthAction.Upgrade,
            14 => action is GrowthAction.Upgrade or GrowthAction.Equip or GrowthAction.Unequip,
            17 => action is GrowthAction.Feed or GrowthAction.Acquire or GrowthAction.Tack,
            18 => action is GrowthAction.Feed or GrowthAction.Acquire,
            19 => action is GrowthAction.Consult or GrowthAction.Unlock or GrowthAction.Acquire or GrowthAction.Appoint or GrowthAction.Upgrade,
            20 => action is GrowthAction.Visit or GrowthAction.VisitBonus or GrowthAction.Unlock or GrowthAction.Synthesize
                or GrowthAction.Upgrade or GrowthAction.CommissionStart or GrowthAction.CommissionClaim,
            21 or 22 or 27 => action == GrowthAction.Inspect,
            23 => action == GrowthAction.Feed,
            24 => action is GrowthAction.Deposit or GrowthAction.Upgrade,
            28 => action is GrowthAction.Upgrade or GrowthAction.Switch,
            30 => action is GrowthAction.Preview or GrowthAction.Refine,
            31 or 32 => action is GrowthAction.Unlock or GrowthAction.Synthesize or GrowthAction.Upgrade,
            _ => false
        };
    }

    public readonly struct HeroGrowthLimit
    {
        public HeroGrowthLimit(int accountLevel)
        {
            if (accountLevel < 1) throw new ArgumentOutOfRangeException(nameof(accountLevel));
            LevelCap = Math.Min(accountLevel, 200);
        }

        public int LevelCap { get; }
        public bool CanUpgradeQuality => false;
        public string PermanentQualityNotice => "武将品阶固定。";
        public bool CanReach(int targetLevel) => targetLevel > 0 && targetLevel <= LevelCap;
    }
}
