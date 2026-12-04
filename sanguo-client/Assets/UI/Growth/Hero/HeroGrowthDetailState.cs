using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;

namespace Sanguo.UI.Growth.Hero
{
    /// <summary>
    /// 武将养成右侧详情页签分类。
    /// </summary>
    public enum HeroGrowthSection
    {
        Equipment,
        Jade,
        Seal,
        Rebirth,
        Potential,
        Talent,
        Stratagem,
        Inheritance,
        Bond
    }

    /// <summary>
    /// 武将养成操作类型。
    /// </summary>
    public enum HeroGrowthAction
    {
        Upgrade,
        Promote,
        Wash,
        Accept,
        Discard,
        Switch,
        PreviewRebirth,
        Rebirth,
        Synthesize,
        Materialize,
        Equip,
        Unequip,
        LoadMore,
        PreviewInheritance,
        Inherit
    }

    /// <summary>
    /// 武将养成操作意图。
    /// </summary>
    public readonly struct HeroGrowthIntent
    {
        public HeroGrowthIntent(
            int moduleId,
            HeroGrowthAction action,
            int slot,
            string key,
            int count,
            string itemId = null,
            string instanceId = null,
            int targetGeneralId = 0,
            int targetRank = 0,
            long expectedVersion = 0)
        {
            ModuleId = moduleId;
            Action = action;
            Slot = slot;
            Key = key;
            Count = count;
            ItemId = itemId;
            InstanceId = instanceId;
            TargetGeneralId = targetGeneralId;
            TargetRank = targetRank;
            ExpectedVersion = expectedVersion;
        }

        public int ModuleId { get; }
        public HeroGrowthAction Action { get; }
        public int Slot { get; }
        public string Key { get; }
        public int Count { get; }
        public string ItemId { get; }
        public string InstanceId { get; }
        public int TargetGeneralId { get; }
        public int TargetRank { get; }
        public long ExpectedVersion { get; }
    }

    /// <summary>
    /// 武将养成右侧详情面板视图状态。
    /// </summary>
    public class HeroGrowthDetailState
    {
        public HeroGrowthSection Section { get; set; }
        public string Title { get; set; }
        public string StatusText { get; set; }
        public int? SelectedSlot { get; set; }
        public string SelectedKey { get; set; }
        public IReadOnlyList<HeroGrowthSlotView> Slots { get; set; }
        public IReadOnlyList<HeroGrowthActionView> Actions { get; set; }
        public HeroGrowthPreviewView Preview { get; set; }
    }

    /// <summary>
    /// 武将养成槽位视图数据。
    /// </summary>
    public class HeroGrowthSlotView
    {
        public int Slot { get; set; }
        public string Key { get; set; }
        public string Name { get; set; }
        public string ProgressText { get; set; }
        public string LockReason { get; set; }
        public bool IsAvailable { get; set; }
        public Texture2D Icon { get; set; }
    }

    /// <summary>
    /// 武将养成操作按钮视图数据。
    /// </summary>
    public class HeroGrowthActionView
    {
        public HeroGrowthIntent Intent { get; set; }
        public string Name { get; set; }
        public string LockReason { get; set; }
        public bool CanExecute { get; set; }
        public IReadOnlyList<PlayerHubReward> Costs { get; set; }
        public bool RequiresConfirmation { get; set; }
    }

    /// <summary>
    /// 武将养成预览视图数据。
    /// </summary>
    public class HeroGrowthPreviewView
    {
        public string Title { get; set; }
        public string Description { get; set; }
        public string LockReason { get; set; }
        public IReadOnlyList<PlayerHubReward> Refunds { get; set; }
        public IReadOnlyList<string> DetachedStratagems { get; set; }
        public IReadOnlyList<HeroGrowthChangeView> Changes { get; set; }
        public bool CanConfirm { get; set; }
        public int TargetGeneralId { get; set; }
        public long? ExpectedVersion { get; set; }
    }

    /// <summary>
    /// 武将养成前后变化对比项视图数据。
    /// </summary>
    public class HeroGrowthChangeView
    {
        public string Label { get; set; }
        public string Before { get; set; }
        public string After { get; set; }
    }
}
