using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using Newtonsoft.Json.Linq;
using Sanguo.Domains.Formation;
using Sanguo.Domains.Growth;
using Sanguo.UI.Growth.Hero;
using Sanguo.UI.PlayerHub;

namespace Sanguo.UI
{
    public sealed partial class GeneralsPanelController
    {
        private JToken _formalPotentialRules;
        private JToken _formalStratagemCatalog;
        private JToken _formalStratagemRecipes;
        private JToken _formalRankTables;
        private JToken _formalBonds;

        private HeroGrowthDetailState PresentFormalPotential(GrowthStatus status)
        {
            var rules = _formalPotentialRules ??= _formalGrowthApp.Config.GetTable("hero_growth")["potential"];
            int rank = status.Growth.Hero.Potential;
            int maximum = (int)rules["cap"];
            var costs = rank < maximum ? rules["rank_rows"][rank]["cost"] : null;
            var actions = new List<HeroGrowthActionView>
            {
                FormalAction(status.Growth.Account, 25, HeroGrowthAction.Upgrade, "训练潜力",
                    locked: rank >= maximum ? "潜力已达上限" : FormalCostLock(costs), costs: ReadFormalCosts(costs))
            };
            var hero = status.Growth.Hero;
            if (!string.IsNullOrEmpty(hero.EliteTroop))
                actions.Add(FormalAction(status.Growth.Account, 14, HeroGrowthAction.Unequip, $"卸下{hero.EliteTroop}"));
            foreach (var option in FormalGrowthDetails["elite_troops"])
            {
                string name = (string)option["name"];
                if ((string)option["base"] != _selectedGeneral.Troop || name == hero.EliteTroop) continue;
                var troopRank = status.Growth.Account.EliteRanks.GetValueOrDefault(name);
                actions.Add(FormalAction(status.Growth.Account, 14, HeroGrowthAction.Equip, $"装配{name}",
                    key: name, locked: troopRank <= 0 ? "请先在主公养成训练该特种兵" : null));
            }
            return new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Potential, Title = "资质潜力",
                StatusText = $"潜力 {rank}/{maximum} · 原生资质 {_selectedGeneral.Aptitude} · 有效资质 {_selectedGeneral.Aptitude + rank / 10m:F1}",
                Actions = actions
            };
        }

        private HeroGrowthDetailState PresentFormalBonds(GrowthStatus status)
        {
            var account = status.Growth.Account;
            var hero = status.Growth.Hero;
            var formation = _formalGrowthApp.Formation.Store.Snapshot;
            var deployed = formation.PresetFor(FormationMode.Pve).Draft.Squads.FirstOrDefault()?.Slots
                .Select(slot => slot.GeneralInstanceId).ToHashSet() ?? new HashSet<long>();
            var owned = formation.Owned.ToDictionary(general => general.GeneralId);
            var config = _formalBonds ??= _formalGrowthApp.Config.GetTable("hero_growth")["bonds"];
            var variants = (JObject)config["subject_variants"];
            var subject = variants.Properties().FirstOrDefault(group => group.Value.Values<int>().Contains(hero.GeneralId));
            var rows = new List<HeroGrowthSlotView>();
            if (subject != null)
            {
                var mine = SelectBondVariant(subject.Value);
                string opening = OpeningDayLock(account, 27);
                foreach (var relation in config["relations"])
                {
                    var names = relation["subjects"].Values<string>().ToArray();
                    if (!names.Contains(subject.Name)) continue;
                    var peer = SelectBondVariant(variants[names.First(name => name != subject.Name)]);
                    int stars = peer == null || mine?.GeneralId != hero.GeneralId ? 0 : Math.Min(hero.Stars, peer.Stars);
                    if (opening != null) stars = 0;
                    string bonus = stars <= 0 ? peer == null ? "尚未拥有羁绊武将" : opening ?? "同角色的另一位武将优先" :
                        $"{stars} 星 · " + string.Join("、", ((JObject)config["profiles_bp"][(string)relation["profile"]]).Properties()
                            .Select(effect => $"{TalentStatName(effect.Name)} +{(decimal)effect.Value[stars - 1] / 10000m:P2}"));
                    rows.Add(new HeroGrowthSlotView { Slot = rows.Count + 1, Key = (string)relation["id"], Name = (string)relation["name"],
                        ProgressText = bonus, IsAvailable = stars > 0 });
                }
            }
            return new HeroGrowthDetailState { Section = HeroGrowthSection.Bond, Title = "双将羁绊", Slots = rows,
                StatusText = "按当前主线预设和武将名册计算，实际效果以出战编队为准。" };

            OwnedGeneral SelectBondVariant(JToken list) => list.Values<int>().Where(owned.ContainsKey).Select(id => owned[id])
                .OrderByDescending(value => deployed.Contains(value.GeneralInstanceId))
                .ThenByDescending(value => value.GeneralId == hero.GeneralId ? hero.Stars : value.Stars)
                .ThenByDescending(value => _repo.All.FirstOrDefault(record => record.Id == value.GeneralId)?.Aptitude ?? 0)
                .ThenBy(value => value.GeneralId).FirstOrDefault();
        }

        private HeroGrowthDetailState PresentFormalTalent(GrowthStatus status)
        {
            var ranks = status.Growth.Hero.Talents;
            var abilities = (JObject)FormalGrowthDetails["talent_effects"];
            var rules = FormalGrowthModuleTable(5);
            int cap = (int)rules["max_rank"];
            var slots = new List<HeroGrowthSlotView>();
            foreach (var branch in abilities.Properties())
            {
                ranks.TryGetValue(branch.Name, out var values);
                string name = branch.Name switch { "pojun" => "破军", "tiebi" => "铁壁", "qimou" => "奇谋", _ => branch.Name };
                for (int i = 0; i < branch.Value.Count(); i++)
                {
                    int level = values != null && i < values.Count ? values[i] : 0;
                    slots.Add(new HeroGrowthSlotView { Slot = i + 1, Key = branch.Name, Name = $"{name} · 第 {i + 1} 节点",
                        ProgressText = $"{level}/{cap} 级", IsAvailable = true });
                }
            }
            ranks.TryGetValue(_formalTalentBranch, out var selected);
            var nodes = abilities[_formalTalentBranch];
            int index = Math.Clamp(_formalTalentNode - 1, 0, nodes.Count() - 1);
            int current = selected != null && index < selected.Count ? selected[index] : 0;
            bool gate = index == 0 || selected != null && index - 1 < selected.Count && selected[index - 1] >= 3;
            var cost = FormalRankCosts(rules, current);
            string description = string.Join(" · ", ((JObject)nodes[index]).Properties().Select(value =>
                $"{TalentStatName(value.Name)} +{(decimal)value.Value:P0}"));
            return new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Talent, Title = "武将天赋", SelectedSlot = index + 1, SelectedKey = _formalTalentBranch,
                Slots = slots, StatusText = $"该节点满级效果　{description}",
                Actions = new[] { FormalAction(status.Growth.Account, 5, HeroGrowthAction.Upgrade, "升级节点", index + 1,
                    _formalTalentBranch, locked: !gate ? "前一节点达到 3 级后开放" : current >= cap ? "已达上限" : FormalCostLock(cost),
                    costs: ReadFormalCosts(cost)) }
            };
        }

        private HeroGrowthDetailState PresentFormalStratagem(GrowthStatus status, GrowthSnapshot snapshot)
        {
            var hero = status.Growth.Hero;
            var account = status.Growth.Account;
            var inventory = _formalGrowthApp.Inventory.Store.Snapshot;
            string equipped = hero.StratagemId > 0 ? "stratagem_" + hero.StratagemId : null;
            var slots = FormalEquipmentSlots.Select((key, index) => new HeroGrowthSlotView
            {
                Slot = index + 1, Key = key, Name = GearSlotNames[index], IsAvailable = true
            }).ToList();
            slots.Add(FormalStratagemSlot(hero));
            var catalog = _formalStratagemCatalog ??= _formalGrowthApp.Config.GetTable("stratagems");
            var recipes = _formalStratagemRecipes ??= _formalGrowthApp.Config.GetTable("items")["stratagem_shard_recipe_by_quality"];
            JToken entry = null;
            string selectedKey = _formalStratagemKey ?? equipped;
            string targetItem = null;
            foreach (var row in catalog)
            {
                int id = (int)row["id"];
                string key = "stratagem_" + id;
                if (key == selectedKey || entry == null)
                {
                    entry = row;
                    targetItem = key;
                }
                long count = inventory.QuantityOf(key);
                slots.Add(new HeroGrowthSlotView { Slot = slots.Count + 1, Key = key, Name = (string)row["name"],
                    ProgressText = key == equipped ? $"已装备 · Lv.{hero.StratagemLevel}" : $"成品 {count:N0}", IsAvailable = true });
            }

            var result = new HeroGrowthDetailState { Section = HeroGrowthSection.Stratagem, Title = "自由锦囊", Slots = slots,
                SelectedKey = targetItem, StatusText = (string)entry?["effect"] };
            if (entry == null) return result;
            var actions = new List<HeroGrowthActionView>();
            var idText = ((int)entry["id"]).ToString(CultureInfo.InvariantCulture);
            string shard = "stratagem_shard_" + idText;
            long required = (long)recipes[(string)entry["quality"]];
            long available = inventory.QuantityOf(targetItem);
            actions.Add(FormalAction(account, 6, HeroGrowthAction.Synthesize, "合成锦囊", key: idText,
                locked: inventory.QuantityOf(shard) < required ? "锦囊碎片不足" : null, confirm: true,
                costs: new[] { FormalReward(shard, required) }));

            var qualityCost = new[] { FormalReward(targetItem, 1) };
            var choices = snapshot.Items.Where(item => item.Kind == "stratagem" && item.ItemId == targetItem && item.GeneralId == 0).ToArray();
            var reserved = !string.IsNullOrEmpty(equipped) ? "请先卸下当前锦囊" : null;
            if (targetItem == equipped)
            {
                var rank = hero.StratagemLevel;
                var cap = (int)entry["max_level"];
                var materials = FormalRankCosts(FormalGrowthModuleTable(6), rank);
                var duplicate = (rank + 1) switch { 4 => 1, 7 => 2, 10 => 3, _ => 0 };
                if (duplicate > 0) materials.Add(new JObject { ["item_id"] = targetItem, ["quantity"] = duplicate });
                actions.Add(FormalAction(account, 6, HeroGrowthAction.Upgrade, "升级已装备锦囊",
                    locked: rank >= cap ? "锦囊已达上限" : FormalCostLock(materials), costs: ReadFormalCosts(materials)));
                actions.Add(FormalAction(account, 6, HeroGrowthAction.Unequip, "卸下锦囊"));
            }
            else
                actions.Add(PhysicalStratagemAction(account, HeroGrowthAction.Equip, "装备成品", targetItem, null,
                    reserved ?? (available == 0 ? "缺少同名成品" : null), qualityCost));
            actions.Add(PhysicalStratagemAction(account, HeroGrowthAction.Materialize, "生成独立锦囊", targetItem, null,
                available == 0 ? "缺少同名成品" : null, qualityCost));
            foreach (var item in choices)
                actions.Add(PhysicalStratagemAction(account, HeroGrowthAction.Equip, $"装备 Lv.{item.Level} 锦囊 · {item.Id}",
                    null, item.Id, reserved));
            if (snapshot.NextAfterId > 0 || snapshot.RequiresItemRefresh)
                actions.Add(FormalAction(account, 6, HeroGrowthAction.LoadMore, snapshot.RequiresItemRefresh ? "读取独立锦囊" : "加载更多独立锦囊"));
            result.Actions = actions;
            return result;
        }

        private HeroGrowthActionView PhysicalStratagemAction(AccountGrowth account, HeroGrowthAction action,
            string label, string item, string instance, string blocked, IReadOnlyList<PlayerHubReward> costs = null)
        {
            blocked = OpeningDayLock(account, 6) ?? blocked;
            return new HeroGrowthActionView
            {
                Intent = new HeroGrowthIntent(6, action, 0, null, 0, item, instance), Name = label,
                LockReason = blocked, CanExecute = blocked == null, Costs = costs, RequiresConfirmation = costs?.Count > 0
            };
        }

        private HeroGrowthSlotView FormalStratagemSlot(HeroGrowth hero) => new HeroGrowthSlotView
        {
            Slot = 5, Key = "stratagem", Name = "自由锦囊", IsAvailable = true,
            ProgressText = hero.StratagemId > 0 ? $"{FormalReward("stratagem_" + hero.StratagemId, 1).Name} · Lv.{hero.StratagemLevel}" : "尚未装备"
        };

        private JToken FormalGrowthModuleTable(int moduleId) =>
            (_formalRankTables ??= _formalGrowthApp.Config.GetTable("growth_upgrades")["modules"])
                .First(module => (int)module["module_id"] == moduleId);

        private static JArray FormalRankCosts(JToken table, int rank)
        {
            int offset = rank - (int)table["start_rank"];
            var costs = new JArray();
            foreach (var item in table["costs"])
            {
                var amounts = (JArray)item["quantities"];
                if (offset < 0 || offset >= amounts.Count || (long)amounts[offset] <= 0) continue;
                costs.Add(new JObject { ["item_id"] = item["item_id"].DeepClone(), ["quantity"] = amounts[offset].DeepClone() });
            }
            return costs;
        }

        private string FormalCostLock(JToken costs)
        {
            if (costs == null) return null;
            foreach (var cost in costs)
            {
                var item = (string)cost["item_id"];
                if (_formalGrowthApp.Inventory.Store.Snapshot.QuantityOf(item) < (long)cost["quantity"])
                    return $"{FormalReward(item, 1).Name}不足";
            }
            return null;
        }

        private static string TalentStatName(string key) => key switch
        {
            "ATK" => "攻击", "DEF" => "防御", "HP" => "兵力", "SPD" => "速度", "CritRate" => "暴击率",
            "CritDmg" => "暴击伤害", "ArmorPen" => "破甲", "FinalDmgUp" => "最终伤害", "damage_vs_below_30pct_hp" => "对低兵力目标增伤",
            _ => key
        };

        private static HeroGrowthSlotView[] FormalResetTabs() => new[]
        {
            new HeroGrowthSlotView { Slot = 1, Key = "rebirth", Name = "重生", IsAvailable = true },
            new HeroGrowthSlotView { Slot = 2, Key = "inheritance", Name = "继承", IsAvailable = true }
        };

        private HeroGrowthDetailState PresentFormalInheritance(GrowthStatus status)
        {
            int source = status.Growth.Hero.GeneralId;
            var slots = new List<HeroGrowthSlotView>(FormalResetTabs());
            var generals = _formalGrowthApp.Config.Generals;
            string selectedKey = null;
            int selectedSlot = 2;
            foreach (int id in _onlineOwned.OrderBy(id => id))
            {
                if (id == source || !generals.TryGetValue(id, out var general)) continue;
                string key = id.ToString(CultureInfo.InvariantCulture);
                var row = new HeroGrowthSlotView { Slot = slots.Count + 1, Key = key, Name = general.Name, IsAvailable = true };
                slots.Add(row);
                if (_formalInheritanceTarget == id) { selectedKey = key; selectedSlot = row.Slot; }
            }

            var preview = _formalInheritance;
            bool loaded = selectedKey != null && preview?.Source?.GeneralId == source &&
                preview.Target?.GeneralId == _formalInheritanceTarget && preview.Version == status.Version;
            var view = new HeroGrowthDetailState
            {
                Section = HeroGrowthSection.Inheritance, Title = "武将继承", Slots = slots, SelectedSlot = selectedSlot,
                StatusText = selectedKey == null ? "请选择接收养成的武将" : null,
                Actions = new[]
                {
                    new HeroGrowthActionView
                    {
                        Name = "预览继承", CanExecute = selectedKey != null,
                        Intent = new HeroGrowthIntent(0, HeroGrowthAction.PreviewInheritance, 0, null, 0, targetGeneralId: _formalInheritanceTarget)
                    },
                    new HeroGrowthActionView
                    {
                        Name = "确认继承", CanExecute = loaded && preview.CanSubmit, RequiresConfirmation = true,
                        LockReason = loaded ? preview.Reason : "请读取当前版本的继承预览",
                        Intent = new HeroGrowthIntent(0, HeroGrowthAction.Inherit, 0, null, 0,
                            targetGeneralId: _formalInheritanceTarget, expectedVersion: status.Version)
                    }
                }
            };
            if (!loaded) return view;
            var info = new HeroGrowthPreviewView
            {
                Title = "继承预览", Description = preview.CanSubmit ? "预览确认后，养成投入及进度移交给所选武将。" : null,
                LockReason = preview.Reason, CanConfirm = preview.CanSubmit, ExpectedVersion = preview.Version,
                TargetGeneralId = _formalInheritanceTarget, DetachedStratagems = preview.TransferredStratagemInstances
            };
            if (preview.SourceAfter != null && preview.TargetAfter != null)
                info.Changes = new[]
                {
                    InheritanceChange("原武将等级", preview.Source.Level, preview.SourceAfter.Level),
                    InheritanceChange("接收武将等级", preview.Target.Level, preview.TargetAfter.Level),
                    InheritanceChange("接收武将潜力", preview.Target.Potential, preview.TargetAfter.Potential),
                    InheritanceChange("接收武将觉醒", preview.Target.Awakening, preview.TargetAfter.Awakening),
                    InheritanceChange("接收武将星级", preview.Target.Stars, preview.TargetAfter.Stars)
                };
            view.Preview = info;
            return view;
        }

        private static HeroGrowthChangeView InheritanceChange(string label, int before, int after) => new HeroGrowthChangeView
        {
            Label = label, Before = before.ToString(CultureInfo.InvariantCulture), After = after.ToString(CultureInfo.InvariantCulture)
        };

        private bool TryShowFormalBondCustomView()
        {
            _formalBondView ??= new GeneralBondView();
            ShowCachedDynamicView(_formalBondView);
            var snapshot = _formalGrowthApp.Growth.Store.Snapshot;
            var status = snapshot.Status;
            if (status?.Growth?.Hero?.GeneralId != _selectedGeneral.Id || status.Version != snapshot.Version)
            {
                _formalBondView.Show(null, "正在读取武将羁绊…");
                return true;
            }
            var cards = BuildFormalBondCards(status);
            _formalBondView.Show(cards, "该武将暂无双将羁绊关系");
            return true;
        }

        private List<GeneralBondCardData> BuildFormalBondCards(GrowthStatus status)
        {
            var account = status.Growth.Account;
            var hero = status.Growth.Hero;
            var formation = _formalGrowthApp.Formation.Store.Snapshot;
            var deployed = formation.PresetFor(FormationMode.Pve).Draft.Squads.FirstOrDefault()?.Slots
                .Select(slot => slot.GeneralInstanceId).ToHashSet() ?? new HashSet<long>();
            var owned = formation.Owned.ToDictionary(general => general.GeneralId);
            var config = _formalBonds ??= _formalGrowthApp.Config.GetTable("hero_growth")["bonds"];
            var variants = (JObject)config["subject_variants"];
            var subject = variants.Properties().FirstOrDefault(group => group.Value.Values<int>().Contains(hero.GeneralId));
            var result = new List<GeneralBondCardData>();
            if (subject == null) return result;

            var mine = SelectBondVariant(subject.Value);
            string opening = OpeningDayLock(account, 27);
            string[] tierNames = { "一星羁绊", "二星羁绊", "三星羁绊", "四星羁绊", "五星羁绊" };
            var primaryChip = new GeneralBondHeroChip
            {
                GeneralId = hero.GeneralId,
                Name = _selectedGeneral.DisplayName,
                Stars = hero.Stars,
                Level = hero.Level,
                Owned = true
            };

            foreach (var relation in config["relations"])
            {
                var names = relation["subjects"].Values<string>().ToArray();
                if (!names.Contains(subject.Name)) continue;
                string partnerSubject = names.First(name => name != subject.Name);
                var partnerVariants = variants[partnerSubject];
                var peer = SelectBondVariant(partnerVariants);
                int partnerId = peer?.GeneralId ?? (partnerVariants.Values<int>().FirstOrDefault());
                var partnerRecord = FindGeneral(partnerId);
                var partnerChip = new GeneralBondHeroChip
                {
                    GeneralId = partnerId,
                    Name = partnerRecord?.DisplayName ?? partnerSubject,
                    Stars = peer?.Stars ?? 0,
                    Level = partnerRecord?.Level ?? 1,
                    Owned = peer != null
                };

                int stars = peer == null || mine?.GeneralId != hero.GeneralId ? 0 : Math.Min(hero.Stars, peer.Stars);
                if (opening != null) stars = 0;

                var profileObj = (JObject)config["profiles_bp"][(string)relation["profile"]];
                var tierLines = new string[5];
                for (int s = 0; s < 5; s++)
                {
                    string eff = string.Join("  ", profileObj.Properties()
                        .Select(effect => $"{TalentStatName(effect.Name)} +{(decimal)effect.Value[s] / 10000m:P2}"));
                    tierLines[s] = $"{tierNames[s]}: {eff}";
                }

                string bonusLine = stars <= 0
                    ? (peer == null ? "尚未拥有羁绊武将" : (opening ?? "同角色的另一位武将优先"))
                    : $"{stars} 星  " + string.Join("、", profileObj.Properties()
                        .Select(effect => $"{TalentStatName(effect.Name)} +{(decimal)effect.Value[stars - 1] / 10000m:P2}"));

                result.Add(new GeneralBondCardData
                {
                    Id = (string)relation["id"],
                    Name = (string)relation["name"],
                    ActiveStars = stars,
                    IsActive = stars > 0,
                    StatusText = stars > 0 ? $"已激活 {stars}星" : "未激活",
                    SummaryLine = bonusLine,
                    PrimaryHero = primaryChip,
                    PartnerHero = partnerChip,
                    TierLines = tierLines
                });
            }
            return result;

            OwnedGeneral SelectBondVariant(JToken list) => list.Values<int>().Where(owned.ContainsKey).Select(id => owned[id])
                .OrderByDescending(value => deployed.Contains(value.GeneralInstanceId))
                .ThenByDescending(value => value.GeneralId == hero.GeneralId ? hero.Stars : value.Stars)
                .ThenByDescending(value => _repo.All.FirstOrDefault(record => record.Id == value.GeneralId)?.Aptitude ?? 0)
                .ThenBy(value => value.GeneralId).FirstOrDefault();
        }

        private bool TryShowFormalTalentCustomView()
        {
            if (_formalTalentView == null)
            {
                _formalTalentView = new GeneralTalentView();
                _formalTalentView.BranchSelected += branch =>
                {
                    _formalTalentBranch = branch;
                    _formalTalentNode = 1;
                    TryShowFormalTalentCustomView();
                };
                _formalTalentView.NodeSelected += (branch, nodeIdx) =>
                {
                    _formalTalentBranch = branch;
                    _formalTalentNode = nodeIdx;
                    TryShowFormalTalentCustomView();
                };
                _formalTalentView.ActivateRequested += (branch, nodeIdx) =>
                {
                    SubmitFormalGrowth(new HeroGrowthIntent(5, HeroGrowthAction.Upgrade, nodeIdx, branch, 0));
                };
                _formalTalentView.BlockedActionClicked += msg => _onToast?.Invoke(msg);
                _formalTalentView.SummaryClicked += summary => _onToast?.Invoke(summary);
            }
            ShowCachedDynamicView(_formalTalentView);

            var snapshot = _formalGrowthApp.Growth.Store.Snapshot;
            var status = snapshot.Status;
            if (status?.Growth?.Hero?.GeneralId != _selectedGeneral.Id || status.Version != snapshot.Version)
            {
                _formalTalentView.SetPending(true);
                return true;
            }

            _formalTalentView.Show(BuildFormalTalentState(status));
            _formalTalentView.SetPending(_formalGrowthPending);
            return true;
        }

        private GeneralTalentBranchState BuildFormalTalentState(GrowthStatus status)
        {
            var ranks = status.Growth.Hero.Talents;
            var abilities = (JObject)FormalGrowthDetails["talent_effects"];
            var rules = FormalGrowthModuleTable(5);
            int cap = (int)rules["max_rank"];
            string branchKey = string.IsNullOrEmpty(_formalTalentBranch) || abilities[_formalTalentBranch] == null ? "pojun" : _formalTalentBranch;
            _formalTalentBranch = branchKey;

            ranks.TryGetValue(branchKey, out var selectedValues);
            var branchNodes = (JArray)abilities[branchKey];
            int nodeCount = branchNodes.Count;
            _formalTalentNode = Math.Clamp(_formalTalentNode, 1, Math.Max(1, nodeCount));

            var nodes = new List<GeneralTalentNodeData>(nodeCount);
            for (int i = 0; i < nodeCount; i++)
            {
                int lv = selectedValues != null && i < selectedValues.Count ? selectedValues[i] : 0;
                bool unlocked = i == 0 || (selectedValues != null && i - 1 < selectedValues.Count && selectedValues[i - 1] >= 3);
                var props = ((JObject)branchNodes[i]).Properties().FirstOrDefault();
                string shortBonus = props != null
                    ? $"{TalentStatName(props.Name)}+{(decimal)props.Value:P0}"
                    : $"节点 {i + 1}";
                nodes.Add(new GeneralTalentNodeData
                {
                    BranchKey = branchKey,
                    NodeIndex = i + 1,
                    Level = lv,
                    MaxLevel = cap,
                    Unlocked = unlocked,
                    BonusLabel = shortBonus,
                    IsUltimate = i == nodeCount - 1
                });
            }

            int selIdx = _formalTalentNode - 1;
            int currentLv = selIdx < nodes.Count ? nodes[selIdx].Level : 0;
            bool gateOpen = selIdx < nodes.Count && nodes[selIdx].Unlocked;
            var costs = currentLv < cap ? FormalRankCosts(rules, currentLv) : new JArray();
            var inv = _formalGrowthApp.Inventory.Store.Snapshot;

            string primaryName = "天赋石";
            long primaryNeed = 0, primaryOwned = 0, copperNeed = 0, copperOwned = inv.QuantityOf("copper");
            foreach (var c in costs)
            {
                string itemId = (string)c["item_id"];
                long qty = (long)c["quantity"];
                if (itemId == "copper")
                {
                    copperNeed = qty;
                }
                else
                {
                    primaryName = FormalReward(itemId, 1).Name;
                    primaryNeed = qty;
                    primaryOwned = inv.QuantityOf(itemId);
                }
            }

            string opening = OpeningDayLock(status.Growth.Account, 5);
            string blockReason = opening
                ?? (!gateOpen ? "前一节点达到 3 级后开放" : (currentLv >= cap ? "该天赋节点已满级" : FormalCostLock(costs)));

            string vertTitle = branchKey switch
            {
                "tiebi" => "铁\n壁\n重\n天",
                "qimou" => "奇\n谋\n重\n天",
                _ => "破\n军\n重\n天"
            };

            var summaryParts = new List<string>();
            foreach (var br in abilities.Properties())
            {
                ranks.TryGetValue(br.Name, out var vals);
                int sum = vals != null ? vals.Sum() : 0;
                string bn = br.Name switch { "pojun" => "破军", "tiebi" => "铁壁", "qimou" => "奇谋", _ => br.Name };
                summaryParts.Add($"{bn} {sum}级");
            }

            return new GeneralTalentBranchState
            {
                SelectedBranch = branchKey,
                BranchVerticalTitle = vertTitle,
                SelectedNodeIndex = _formalTalentNode,
                Nodes = nodes,
                PrimaryCostName = primaryName,
                PrimaryCostNeed = primaryNeed,
                PrimaryCostOwned = primaryOwned,
                CopperCostNeed = copperNeed,
                CopperCostOwned = copperOwned,
                HasOwnedCounts = true,
                CanActivate = blockReason == null,
                BlockReason = blockReason,
                TotalBonusSummary = $"当前天赋总投入: {string.Join("  ", summaryParts)}"
            };
        }
    }
}
