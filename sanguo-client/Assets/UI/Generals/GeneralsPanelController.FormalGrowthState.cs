using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Growth;
using Sanguo.UI.Growth.Hero;
using Sanguo.UI.PlayerHub;

namespace Sanguo.UI
{
    public sealed partial class GeneralsPanelController
    {
        private JToken _formalGrowthDetails;
        private JToken _formalGemCatalog;
        private JToken FormalGrowthDetails => _formalGrowthDetails ??= _formalGrowthApp.Config.GetTable("growth_details");
        private JToken FormalGemCatalog => _formalGemCatalog ??= _formalGrowthApp.Config.GetTable("gem_catalog");

        private HeroGrowthDetailState PresentFormalEquipment(GrowthStatus status)
        {
            var growth = status.Growth;
            var account = growth.Account;
            var hero = growth.Hero;
            int selected = Math.Clamp(_selectedGearSlot, 0, FormalEquipmentSlots.Length - 1);
            _selectedGearSlot = selected;
            string key = FormalEquipmentSlots[selected];
            var constants = FormalGrowthDetails["equipment"];
            string defaultQuality = (string)constants["default_quality"];
            int rankCap = (int)constants["max_level"];
            var slots = new HeroGrowthSlotView[FormalEquipmentSlots.Length + 1];
            for (int i = 0; i < FormalEquipmentSlots.Length; i++)
            {
                string slot = FormalEquipmentSlots[i];
                hero.Equipment.TryGetValue(slot, out var item);
                slots[i] = new HeroGrowthSlotView
                {
                    Slot = i + 1, Key = slot, Name = GearSlotNames[i], IsAvailable = true,
                    ProgressText = $"{EquipmentQualityName(item?.Quality ?? defaultQuality)} · 强化 {item?.Enhance ?? 0} · 精炼 {item?.Refine ?? 0}"
                };
            }
            slots[4] = FormalStratagemSlot(hero);

            hero.Equipment.TryGetValue(key, out var piece);
            int enhance = piece?.Enhance ?? 0;
            int refine = piece?.Refine ?? 0;
            string quality = piece?.Quality ?? defaultQuality;
            JToken promotion = null;
            foreach (var row in constants["promote_costs"])
                if ((string)row["from"] == quality) { promotion = row; break; }
            string promotionLock = promotion == null ? "已达最高品阶" :
                refine < (int)promotion["min_refine"] ? $"精炼达到 {promotion["min_refine"]} 后可升品" : null;
            int slotIndex = selected + 1;
            var actions = new List<HeroGrowthActionView>
            {
                FormalAction(account, 7, HeroGrowthAction.Upgrade, "强化", slotIndex,
                    locked: enhance >= Math.Min(rankCap, Math.Max(10, account.Level * 2)) ? "已达当前强化上限" : null),
                FormalAction(account, 8, HeroGrowthAction.Upgrade, "精炼", slotIndex,
                    locked: refine >= rankCap ? "已达精炼上限" : null),
                FormalAction(account, 8, HeroGrowthAction.Promote, "升品", slotIndex, locked: promotionLock,
                    costs: ReadFormalCosts(promotion?["cost"]))
            };
            string affixKey = $"hero:{hero.GeneralId}:equip:{key}";
            growth.PendingAffixes.TryGetValue(affixKey, out var pending);
            int affixSlots = (int)FormalGrowthDetails["affix_roll"]["slots"];
            bool hasPending = pending?.Count > 0;
            HeroGrowthPreviewView preview = null;
            if (hasPending)
            {
                var changes = new List<HeroGrowthChangeView>(pending.Count);
                int optionCount = pending.Count / affixSlots;
                for (int option = 0; option < optionCount; option++)
                {
                    for (int i = 0; i < affixSlots; i++)
                    {
                        var before = piece != null && i < piece.Affixes.Count ? piece.Affixes[i] : null;
                        changes.Add(new HeroGrowthChangeView
                        {
                            Label = optionCount > 1 ? $"方案 {option + 1} · 词条 {i + 1}" : $"词条 {i + 1}",
                            Before = AffixText(before), After = AffixText(pending[option * affixSlots + i])
                        });
                    }
                    actions.Add(FormalAction(account, 9, HeroGrowthAction.Accept,
                        optionCount > 1 ? $"采用方案 {option + 1}" : "采用新词条", slotIndex, count: option + 1));
                }
                actions.Add(FormalAction(account, 9, HeroGrowthAction.Discard, "保留原词条", slotIndex));
                preview = new HeroGrowthPreviewView { Title = "洗练结果", Changes = changes };
            }
            else
            {
                actions.Add(FormalAction(account, 9, HeroGrowthAction.Wash, "洗练", slotIndex, count: 1,
                    costs: new[] { FormalReward("wash_stone", 10) }));
                if (piece?.Affixes.Count > 0)
                {
                    var changes = new HeroGrowthChangeView[piece.Affixes.Count];
                    for (int i = 0; i < changes.Length; i++)
                        changes[i] = new HeroGrowthChangeView { Label = $"词条 {i + 1}", Before = AffixText(piece.Affixes[i]) };
                    preview = new HeroGrowthPreviewView { Title = "当前词条", Changes = changes };
                }
            }
            return new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Equipment, Title = "自带战装", SelectedSlot = slotIndex, SelectedKey = key,
                Slots = slots, Actions = actions, Preview = preview
            };
        }

        private HeroGrowthDetailState PresentFormalJade(GrowthStatus status)
        {
            var hero = status.Growth.Hero;
            var account = status.Growth.Account;
            var catalog = FormalGemCatalog;
            var rules = catalog["socket_rules"];
            int capacity = hero.LegacyGemFloor;
            foreach (var entry in rules["free_capacity_by_account_level"])
                if (account.Level >= (int)entry["min_account_level"]) capacity = Math.Max(capacity, (int)entry["slots"]);
            string opening = OpeningDayLock(account, 10);
            _formalJadeSlot = Math.Clamp(_formalJadeSlot, 1, capacity);
            var slots = new HeroGrowthSlotView[capacity];
            var types = new string[capacity];
            var names = new Dictionary<string, string>(StringComparer.Ordinal);
            foreach (var type in catalog["types"]) names.Add((string)type["type_id"], (string)type["name"]);
            int level = 1;
            for (int i = 0; i < slots.Length; i++)
            {
                string type = (string)rules["default_slot_types"][i];
                int currentLevel = 1;
                foreach (var jade in hero.GemSlots)
                {
                    if (jade.Slot != i + 1) continue;
                    int split = jade.ItemId.LastIndexOf('_');
                    if (split > 4 && int.TryParse(jade.ItemId.AsSpan(split + 1), NumberStyles.None, CultureInfo.InvariantCulture, out int parseLevel))
                    {
                        type = jade.ItemId.Substring(4, split - 4);
                        currentLevel = parseLevel;
                    }
                    break;
                }
                types[i] = type;
                if (i + 1 == _formalJadeSlot) level = currentLevel;
                slots[i] = new HeroGrowthSlotView
                {
                    Slot = i + 1, Key = type, Name = $"{i + 1} · {names.GetValueOrDefault(type, type)}",
                    ProgressText = GeneralRecord.FormatStageShort(currentLevel), IsAvailable = opening == null,
                    LockReason = opening
                };
            }
            var actions = new List<HeroGrowthActionView>();
            int maximum = (int)rules["max_level"];
            string legacy = hero.Gems.Count > 0 || hero.GemSlots.Any(jade => !string.IsNullOrEmpty(jade.InstanceId))
                ? "旧版实体灵玉保留在原槽位，当前无法改配"
                : null;
            PlayerHubReward[] upgradeCosts = null;
            if (level < maximum)
            {
                var upgrade = catalog["upgrades"][level - 1];
                string dust = (string)catalog["upgrade_rules"]["dust_item_id"];
                upgradeCosts = new[] { FormalReward(dust, (long)upgrade["dust"]), FormalReward("copper", (long)upgrade["copper"]) };
            }
            actions.Add(FormalAction(account, 10, HeroGrowthAction.Upgrade, "升级灵玉", _formalJadeSlot,
                locked: legacy ?? (level >= maximum ? "已达灵玉上限" : null), costs: upgradeCosts));
            string currentType = types[_formalJadeSlot - 1];
            int maxType = (int)rules["max_per_type"];
            foreach (var type in names)
            {
                if (type.Key == currentType) continue;
                int used = 0;
                foreach (string selectedType in types)
                    if (selectedType == type.Key) used++;
                actions.Add(FormalAction(account, 10, HeroGrowthAction.Switch, $"切换为{type.Value}",
                    _formalJadeSlot, type.Key, locked: legacy ?? (used >= maxType ? "同类槽位已满" : null)));
            }
            return new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Jade, Title = "自带灵玉", SelectedSlot = _formalJadeSlot, SelectedKey = currentType,
                Slots = slots, Actions = actions, StatusText = opening
            };
        }

        private HeroGrowthDetailState PresentFormalSeal(GrowthStatus status)
        {
            var hero = status.Growth.Hero;
            var account = status.Growth.Account;
            var rules = FormalGrowthDetails["seal_rules"];
            string key = string.IsNullOrEmpty(hero.SealId) ? (string)rules["default_by_troop"][_selectedGeneral.Troop] : hero.SealId;
            var actions = new List<HeroGrowthActionView>();
            int maxLevel = (int)rules["max_level"];
            var costs = hero.SealRank < maxLevel ? FormalRankCosts(FormalGrowthModuleTable(12), hero.SealRank) : null;
            actions.Add(FormalAction(account, 12, HeroGrowthAction.Upgrade, "升级将印",
                locked: hero.SealRank >= maxLevel ? "已达将印上限" : FormalCostLock(costs), costs: ReadFormalCosts(costs)));
            string name = key;
            foreach (var seal in FormalGrowthDetails["seals"])
            {
                string id = (string)seal["id"];
                string label = (string)seal["name"];
                if (id == key) name = label;
                else actions.Add(FormalAction(account, 12, HeroGrowthAction.Switch, $"切换为{label}", key: id));
            }
            return new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Seal, Title = "自带将印", Actions = actions,
                StatusText = $"{name} · {GeneralRecord.FormatStageShort(hero.SealRank)}"
            };
        }

        private HeroGrowthDetailState PresentFormalRebirth(GrowthStatus status)
        {
            var account = status.Growth.Account;
            var preview = _formalRebirth;
            bool ready = preview?.Version == status.Version && preview.GeneralId == status.Growth.Hero.GeneralId;
            var state = new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Rebirth, Title = "武将重生", Slots = FormalResetTabs(), SelectedSlot = 1, Actions = new[]
                {
                    FormalAction(account, 0, HeroGrowthAction.PreviewRebirth, "预览重生"),
                    FormalAction(account, 0, HeroGrowthAction.Rebirth, "重生", confirm: true,
                        locked: ready ? null : "请读取当前版本的重生预览")
                }
            };
            if (!ready) return state;
            var refunds = new PlayerHubReward[preview.Refunds.Count];
            for (int i = 0; i < refunds.Length; i++)
                refunds[i] = FormalReward(preview.Refunds[i].ItemId, preview.Refunds[i].Quantity);
            state.Preview = new HeroGrowthPreviewView
            {
                Title = "重生预览", Description = "保留武将本体与星级，返还可核验的养成投入。",
                Refunds = refunds, DetachedStratagems = preview.DetachedInstances, CanConfirm = true
            };
            return state;
        }

        private PlayerHubReward[] ReadFormalCosts(JToken rows)
        {
            if (rows is not JArray costs) return null;
            var rewards = new PlayerHubReward[costs.Count];
            for (int i = 0; i < rewards.Length; i++)
                rewards[i] = FormalReward((string)costs[i]["item_id"], (long)costs[i]["quantity"]);
            return rewards;
        }

        private PlayerHubReward FormalReward(string id, long quantity) =>
            new PlayerHubReward(_formalGrowthApp.Config.Items.TryGetValue(id, out var config) ? config.Name : id, quantity);

        private static string EquipmentQualityName(string quality) => quality switch
        {
            "white" => "白品", "green" => "绿品", "blue" => "蓝品", "purple" => "紫品", "orange" => "橙品",
            "red" => "红品", "gold" => "金品", _ => quality
        };

        private static string AffixText(GrowthAffix affix) => affix == null ? "空" : $"{affix.Stat} · 品阶 {affix.Tier} · 档位 {affix.Roll}";
    }
}
