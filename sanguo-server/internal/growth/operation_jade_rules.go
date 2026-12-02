package growth

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) jade(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	if req.Action == "synthesize" {
		return r.synthesizeJade(req)
	}
	if len(s.Hero.Gems) != 0 {
		return OperationPlan{}, ErrOperationConflict
	}
	slot, err := loadID(req.Slot)
	if err != nil {
		return OperationPlan{}, err
	}
	index := slices.IndexFunc(s.Hero.GemSlots, func(row GemSlot) bool { return row.Slot == slot })
	if req.Action == "unequip" {
		if index < 0 {
			return OperationPlan{}, ErrGrowthOwner
		}
		if err := releaseItem(s, s.Hero.GemSlots[index].InstanceID); err != nil {
			return OperationPlan{}, err
		}
		s.Hero.GemSlots = slices.Delete(s.Hero.GemSlots, index, index+1)
		return OperationPlan{}, nil
	}
	if req.Action != "equip" || index >= 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	capacity := s.Hero.LegacyGemFloor
	for _, row := range r.gems.Sockets.Capacity {
		if s.Account.Level >= row.Level {
			capacity = max(capacity, row.Slots)
		}
	}
	if slot > capacity {
		return OperationPlan{}, ErrOperationLocked
	}
	var item PhysicalItem
	var cost []inventory.Delta
	if req.InstanceID != "" {
		item, err = locatePhysical(s, req.InstanceID, "gem")
		if err != nil {
			return OperationPlan{}, err
		}
		if item.GeneralID != 0 {
			return OperationPlan{}, ErrOperationConflict
		}
	} else {
		item = PhysicalItem{Kind: "gem", ItemID: req.ItemID}
		cost = []inventory.Delta{{Asset: req.ItemID, Amount: -1}}
	}
	info, ok := r.gemIDs[item.ItemID]
	if !ok {
		return OperationPlan{}, ErrOperationInvalid
	}
	count := 0
	for _, row := range s.Hero.GemSlots {
		if r.gemIDs[row.ItemID].Type == info.Type {
			count++
		}
	}
	if count >= r.gems.Sockets.MaximumPerType {
		return OperationPlan{}, ErrOperationLocked
	}
	item.GeneralID, item.Level, item.Slot = s.Hero.GeneralID, info.Level, req.Slot
	if item.ID == "" {
		item, err = createPhysical(s, item)
		if err != nil {
			return OperationPlan{}, err
		}
	}
	saveItem(s, item)
	s.Hero.GemSlots = append(s.Hero.GemSlots, GemSlot{Slot: slot, InstanceID: item.ID, ItemID: item.ItemID})
	return OperationPlan{Costs: cost}, nil
}

func (r *OperationRules) synthesizeJade(req OperationRequest) (OperationPlan, error) {
	source, ok := r.gemIDs[req.ItemID]
	if !ok || source.Level >= len(r.gems.Upgrades)+1 {
		return OperationPlan{}, ErrOperationInvalid
	}
	target := req.TargetRank
	if target == 0 {
		target = source.Level + 1
	}
	if target <= source.Level || target > len(r.gems.Upgrades)+1 {
		return OperationPlan{}, ErrOperationInvalid
	}
	output := int64(1)
	if len(req.Ingredients) > 0 {
		if len(req.Ingredients) != 1 || req.Ingredients[0].Asset != req.ItemID ||
			req.Ingredients[0].UseReserved || req.Ingredients[0].Quantity <= 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		output = req.Ingredients[0].Quantity
	}
	needed := output
	var dust int64
	for level := target - 1; level >= source.Level; level-- {
		row := r.gems.Upgrades[level-1]
		if row.Source != level || row.Target != level+1 || row.Output <= 0 || needed%row.Output != 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		batches := needed / row.Output
		amount, err := opMultiply(batches, row.Dust)
		if err != nil || amount > math.MaxInt64-dust {
			return OperationPlan{}, ErrOperationInvalid
		}
		dust += amount
		needed, err = opMultiply(batches, row.Input)
		if err != nil {
			return OperationPlan{}, err
		}
	}
	itemID := strings.ReplaceAll(source.Pattern, "{level}", strconv.Itoa(target))
	costs := []inventory.Delta{{Asset: req.ItemID, Amount: -needed}}
	if dust > 0 {
		costs = append(costs, inventory.Delta{Asset: r.gems.UpgradeRules.Dust, Amount: -dust})
	}
	costs = append(costs, inventory.Delta{Asset: itemID, Amount: output})
	return OperationPlan{Costs: costs}, nil
}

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

func (r *OperationRules) weapon(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Action {
	case "forge":
		if !slices.ContainsFunc(r.hero.Artifacts.Shapes, func(row struct{ ID string }) bool { return row.ID == req.Key }) {
			return OperationPlan{}, ErrOperationInvalid
		}
		_, err := createPhysical(s, PhysicalItem{Kind: "hero_artifact", ItemID: req.Key})
		if err != nil {
			return OperationPlan{}, err
		}
		deltas := make([]inventory.Delta, 0, len(r.hero.Artifacts.Forge.Create))
		for _, cost := range r.hero.Artifacts.Forge.Create {
			deltas = append(deltas, inventory.Delta{Asset: cost.Asset, Amount: -cost.Amount})
		}
		return OperationPlan{Costs: deltas}, nil
	case "equip", "switch":
		return r.equipWeapon(s, req)
	case "unequip":
		if err := releaseWeapon(s); err != nil {
			return OperationPlan{}, err
		}
		return OperationPlan{}, nil
	case "upgrade":
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	if s.Hero == nil || s.Hero.WeaponForm == "" {
		return OperationPlan{}, ErrGrowthOwner
	}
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
	return OperationPlan{Costs: costs, Refundable: true}, nil
}

func (r *OperationRules) equipWeapon(s *OperationState, req OperationRequest) (OperationPlan, error) {
	h := s.Hero
	switching := req.Action == "switch"
	if switching != (h.WeaponForm != "") {
		return OperationPlan{}, ErrOperationConflict
	}
	var item PhysicalItem
	var err error
	issuedKey := idKey(11, "exclusive:"+strconv.Itoa(h.GeneralID))
	if req.InstanceID != "" {
		item, err = locatePhysical(s, req.InstanceID, "hero_artifact")
		if err != nil {
			return OperationPlan{}, err
		}
		if item.ItemID == "exclusive" && item.BoundGeneralID != h.GeneralID || item.GeneralID != 0 {
			return OperationPlan{}, ErrGrowthOwner
		}
	} else {
		if req.Key != "exclusive" || r.hero.Artifacts.ExclusiveCaps[r.generals[h.GeneralID].Quality] <= 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		for _, current := range s.Items {
			if current.Kind == "hero_artifact" && current.ItemID == "exclusive" && current.BoundGeneralID == h.GeneralID {
				if current.GeneralID != 0 || item.ID != "" {
					return OperationPlan{}, ErrOperationConflict
				}
				item = current
			}
		}
		if item.ID == "" {
			if s.Ranks[issuedKey] != 0 || h.WeaponForm == "exclusive" {
				return OperationPlan{}, ErrOperationConflict
			}
			item, err = createPhysical(s, PhysicalItem{Kind: "hero_artifact", ItemID: "exclusive", BoundGeneralID: h.GeneralID})
			if err != nil {
				return OperationPlan{}, err
			}
		}
	}
	if switching {
		if err := releaseWeapon(s); err != nil {
			return OperationPlan{}, err
		}
	}
	item.GeneralID = h.GeneralID
	saveItem(s, item)
	if item.ItemID == "exclusive" {
		opMap(&s.Ranks)[issuedKey] = 1
	}
	h.WeaponInstanceID, h.WeaponForm = item.ID, item.ItemID
	return OperationPlan{}, nil
}

func releaseWeapon(s *OperationState) error {
	h := s.Hero
	if h.WeaponForm == "" {
		return ErrGrowthOwner
	}
	if h.WeaponInstanceID == "" {
		if h.UnitID == "" {
			return ErrOperationConflict
		}
		id := "legacy:" + h.UnitID + ":artifact"
		item := PhysicalItem{ID: id, Kind: "hero_artifact", ItemID: h.WeaponForm}
		if prior, exists := s.Items[id]; exists {
			item = prior
		}
		if h.WeaponForm == "exclusive" {
			item.BoundGeneralID = h.GeneralID
		}
		item.GeneralID = 0
		saveItem(s, item)
	} else if err := releaseItem(s, h.WeaponInstanceID); err != nil {
		return err
	}
	if h.WeaponForm == "exclusive" {
		opMap(&s.Ranks)[idKey(11, "exclusive:"+strconv.Itoa(h.GeneralID))] = 1
	}
	h.WeaponInstanceID, h.WeaponForm = "", ""
	return nil
}
