package growth

import (
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) gemSlotCapacity(accountLevel, legacyFloor int) int {
	return r.gems.Sockets.capacity(accountLevel, legacyFloor)
}

func (r *OperationRules) defaultGemTypeForSlot(slot int) string {
	if slot >= 1 && slot <= len(r.gems.Sockets.DefaultSlotTypes) {
		return r.gems.Sockets.DefaultSlotTypes[slot-1]
	}
	if len(r.gems.Types) > 0 {
		return r.gems.Types[(slot-1)%len(r.gems.Types)].ID
	}
	return "ruby"
}

func (r *OperationRules) gemItemID(typeID string, level int) (string, bool) {
	for _, t := range r.gems.Types {
		if t.ID == typeID {
			id := strings.ReplaceAll(t.Pattern, "{level}", strconv.Itoa(level))
			_, ok := r.gemIDs[id]
			return id, ok
		}
	}
	return "", false
}

func hasPhysicalGemSlots(slots []GemSlot) bool {
	return slices.ContainsFunc(slots, func(slot GemSlot) bool { return slot.InstanceID != "" })
}

// 模块 10：武将天生自带 8~18 个灵玉槽，无需收集实体宝石与三合一；
// 研磨砂与铜钱用于升至 Lv.360，免费切换流派保留等级，每类最多 2 槽。
func (r *OperationRules) jade(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	if s.Hero == nil {
		return OperationPlan{}, ErrGrowthOwner
	}
	// A slot with a legacy physical item must keep its original owner and item identity until reconciled.
	if len(s.Hero.Gems) != 0 || hasPhysicalGemSlots(s.Hero.GemSlots) {
		return OperationPlan{}, ErrOperationConflict
	}
	slot, err := loadID(req.Slot)
	if err != nil {
		return OperationPlan{}, err
	}
	capacity := r.gemSlotCapacity(s.Account.Level, s.Hero.LegacyGemFloor)
	if slot > capacity {
		return OperationPlan{}, ErrOperationLocked
	}
	index := slices.IndexFunc(s.Hero.GemSlots, func(row GemSlot) bool { return row.Slot == slot })
	currentType := r.defaultGemTypeForSlot(slot)
	currentLevel := 1
	if index >= 0 {
		info, ok := r.gemIDs[s.Hero.GemSlots[index].ItemID]
		if !ok {
			return OperationPlan{}, ErrOperationInvalid
		}
		currentType = info.Type
		currentLevel = info.Level
	}

	switch req.Action {
	case "switch":
		targetType := req.Key
		newID, ok := r.gemItemID(targetType, currentLevel)
		if !ok || targetType == currentType {
			return OperationPlan{}, ErrOperationInvalid
		}
		// 统计除当前槽外已激活/默认的同类槽数量，保证每类最多 2 槽
		sameCount := 0
		for otherSlot := 1; otherSlot <= capacity; otherSlot++ {
			if otherSlot == slot {
				continue
			}
			otherType := r.defaultGemTypeForSlot(otherSlot)
			if oi := slices.IndexFunc(s.Hero.GemSlots, func(row GemSlot) bool { return row.Slot == otherSlot }); oi >= 0 {
				if oiInfo, ok2 := r.gemIDs[s.Hero.GemSlots[oi].ItemID]; ok2 {
					otherType = oiInfo.Type
				}
			}
			if otherType == targetType {
				sameCount++
			}
		}
		if sameCount >= r.gems.Sockets.MaximumPerType {
			return OperationPlan{}, ErrOperationLocked
		}
		if index >= 0 {
			s.Hero.GemSlots[index] = GemSlot{Slot: slot, ItemID: newID}
		} else {
			s.Hero.GemSlots = append(s.Hero.GemSlots, GemSlot{Slot: slot, ItemID: newID})
		}
		return OperationPlan{}, nil

	case "upgrade":
		maxLevel := len(r.gems.Upgrades) + 1
		target, err := upgradeRank(req, currentLevel, maxLevel)
		if err != nil {
			return OperationPlan{}, err
		}
		var costs []inventory.Delta
		for lvl := currentLevel; lvl < target; lvl++ {
			row := r.gems.Upgrades[lvl-1]
			if row.Source != lvl || row.Target != lvl+1 {
				return OperationPlan{}, ErrOperationInvalid
			}
			if row.Dust > 0 {
				costs, err = accumulateDelta(costs, r.gems.UpgradeRules.Dust, -row.Dust)
				if err != nil {
					return OperationPlan{}, err
				}
			}
			if row.Copper > 0 {
				costs, err = accumulateDelta(costs, "copper", -row.Copper)
				if err != nil {
					return OperationPlan{}, err
				}
			}
		}
		newID, ok := r.gemItemID(currentType, target)
		if !ok {
			return OperationPlan{}, ErrOperationInvalid
		}
		if index >= 0 {
			s.Hero.GemSlots[index] = GemSlot{Slot: slot, ItemID: newID}
		} else {
			s.Hero.GemSlots = append(s.Hero.GemSlots, GemSlot{Slot: slot, ItemID: newID})
		}
		return OperationPlan{Costs: costs, TargetRank: target, Refundable: true}, nil

	default:
		return OperationPlan{}, ErrOperationInvalid
	}
}

// 模块 6：自由锦囊（全武将体系中唯一由玩家收集碎片合成、自由给单将装卸与升级的系统）。
func (r *OperationRules) stratagem(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Action {
	case "synthesize":
		id, err := loadID(req.Key)
		if err != nil {
			return OperationPlan{}, err
		}
		base := spellItem(id)
		spell := r.stratagems[id]
		shard, qty := "stratagem_shard_"+req.Key, r.stratagemShards[spell.Quality]
		if qty <= 0 || r.items[shard].Kind != "stratagem_shard" || r.items[base].Kind != "stratagem" {
			return OperationPlan{}, ErrOperationInvalid
		}
		return OperationPlan{Costs: []inventory.Delta{{Asset: shard, Amount: -qty}, {Asset: base, Amount: 1}}}, nil
	case "equip", "materialize":
		return r.equipStratagem(s, req)
	case "unequip":
		if err := releaseItem(s, s.Hero.StratagemInstanceID); err != nil {
			return OperationPlan{}, err
		}
		s.Hero.StratagemInstanceID, s.Hero.StratagemID, s.Hero.StratagemLevel = "", 0, 0
		return OperationPlan{}, nil
	case "upgrade":
		return r.upgradeStratagem(s, req, m)
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
}

func (r *OperationRules) equipStratagem(s *OperationState, req OperationRequest) (OperationPlan, error) {
	equip := req.Action == "equip"
	if equip && s.Hero.StratagemID != 0 {
		return OperationPlan{}, ErrOperationConflict
	}
	var costs []inventory.Delta
	var item PhysicalItem
	var err error
	if req.InstanceID == "" {
		base, encoded, leveled := strings.Cut(req.ItemID, "@")
		id, err := strconv.Atoi(strings.TrimPrefix(base, "stratagem_"))
		spell := r.stratagems[id]
		if err != nil || r.items[base].Kind != "stratagem" || spell.ID == 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		level := 1
		if leveled {
			level, err = loadID(encoded)
			if err != nil || level <= 1 || level > spell.Cap {
				return OperationPlan{}, ErrOperationInvalid
			}
		}
		item, err = createPhysical(s, PhysicalItem{Kind: "stratagem", ItemID: base, Level: level})
		if err != nil {
			return OperationPlan{}, err
		}
		costs = []inventory.Delta{{Asset: req.ItemID, Amount: -1}}
	} else {
		if !equip {
			return OperationPlan{}, ErrOperationInvalid
		}
		item, err = locatePhysical(s, req.InstanceID, "stratagem")
		if err != nil {
			return OperationPlan{}, err
		}
	}
	if item.GeneralID != 0 {
		return OperationPlan{}, ErrOperationConflict
	}
	if equip {
		id, err := loadID(strings.TrimPrefix(item.ItemID, "stratagem_"))
		if err != nil {
			return OperationPlan{}, err
		}
		item.GeneralID = s.Hero.GeneralID
		saveItem(s, item)
		s.Hero.StratagemInstanceID, s.Hero.StratagemID, s.Hero.StratagemLevel = item.ID, id, item.Level
	}
	return OperationPlan{Costs: costs}, nil
}

func (r *OperationRules) upgradeStratagem(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	id := req.InstanceID
	if s.Hero != nil {
		id = s.Hero.StratagemInstanceID
	}
	item, err := locatePhysical(s, id, "stratagem")
	if err != nil {
		return OperationPlan{}, err
	}
	if s.Hero == nil && item.GeneralID != 0 {
		return OperationPlan{}, ErrGrowthOwner
	}
	cfgID, err := loadID(strings.TrimPrefix(item.ItemID, "stratagem_"))
	if err != nil {
		return OperationPlan{}, err
	}
	before := item.Level
	plan, err := rankFromTable(req, m, &item.Level, r.stratagems[cfgID].Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	for i, gate := range []int{4, 7, 10} {
		if before < gate && item.Level >= gate {
			plan.Costs, err = accumulateDelta(plan.Costs, item.ItemID, -int64(i+1))
			if err != nil {
				return OperationPlan{}, err
			}
		}
	}
	saveItem(s, item)
	if s.Hero != nil {
		s.Hero.StratagemLevel = item.Level
	}
	return plan, nil
}

func (r *OperationRules) innateWeaponForm(generalID int) string {
	g := r.generals[generalID]
	if r.hero.Artifacts.ExclusiveCaps[g.Quality] > 0 {
		return "exclusive"
	}
	if shape := r.hero.Artifacts.DefaultShapeByTroop[g.Troop]; shape != "" {
		return shape
	}
	if len(r.hero.Artifacts.Shapes) > 0 {
		return r.hero.Artifacts.Shapes[0].ID
	}
	return "jian"
}

// 模块 11：武将天生自带本命神器/专武，仅支持 upgrade（消耗通用材料进阶并同步演进 5 阶外观）。
func (r *OperationRules) weapon(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if req.Action != "upgrade" {
		return OperationPlan{}, ErrOperationInvalid
	}
	if s.Hero == nil {
		return OperationPlan{}, ErrGrowthOwner
	}
	if s.Hero.WeaponForm == "" {
		s.Hero.WeaponForm = r.innateWeaponForm(s.Hero.GeneralID)
	}
	s.Hero.WeaponInstanceID = ""
	cap := r.hero.Artifacts.GenericCap
	if s.Hero.WeaponForm == "exclusive" {
		cap = r.hero.Artifacts.ExclusiveCaps[r.generals[s.Hero.GeneralID].Quality]
	}
	target, err := upgradeRank(req, s.Hero.WeaponRank, min(cap, m.Cap))
	if err != nil {
		return OperationPlan{}, err
	}
	costs, err := rankSeries(r.hero.Artifacts.Rows, s.Hero.WeaponRank, target)
	if err != nil {
		return OperationPlan{}, err
	}
	s.Hero.WeaponRank = target
	return OperationPlan{Costs: costs, TargetRank: target, Refundable: true}, nil
}
