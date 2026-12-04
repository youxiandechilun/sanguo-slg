package growth

import (
	"math"
	"slices"
	"sort"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) barrack(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Key {
	case "spear", "cav", "archer", "shield":
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	value := s.Account.Barracks[req.Key]
	plan, err := rankFromTable(req, m, &value, s.Account.Level, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Account.Barracks)[req.Key] = value
	return plan, nil
}

func (r *OperationRules) elite(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	base := ""
	for _, row := range r.detail.Elites {
		if row.Name == req.Key {
			base = row.Base
			break
		}
	}
	if req.Action == "unequip" {
		if s.Hero == nil || s.Hero.EliteTroop == "" {
			return OperationPlan{}, ErrGrowthOwner
		}
		s.Hero.EliteTroop, s.Hero.EliteRank = "", 0
		return OperationPlan{}, nil
	}
	if base == "" {
		return OperationPlan{}, ErrOperationInvalid
	}
	rank := s.Account.EliteRanks[req.Key]
	if req.Action == "equip" {
		if s.Hero == nil || r.generals[s.Hero.GeneralID].Troop != base || rank <= 0 {
			return OperationPlan{}, ErrOperationLocked
		}
		s.Hero.EliteTroop, s.Hero.EliteRank = req.Key, rank
		return OperationPlan{}, nil
	}
	plan, err := rankFromTable(req, m, &rank, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Account.EliteRanks)[req.Key] = rank
	if s.Hero != nil && s.Hero.EliteTroop == req.Key {
		s.Hero.EliteRank = rank
	}
	return plan, nil
}

func (r *OperationRules) siegeRank(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if !r.siege[req.Key] {
		return OperationPlan{}, ErrOperationInvalid
	}
	value := s.Account.Siege[req.Key]
	plan, err := rankFromTable(req, m, &value, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Account.Siege)[req.Key] = value
	return plan, nil
}

func (r *OperationRules) formationRank(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	id, err := loadID(req.Key)
	if err != nil || !r.formations[id] {
		return OperationPlan{}, ErrOperationInvalid
	}
	value := s.Account.Formations[id]
	plan, err := rankFromTable(req, m, &value, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Account.Formations)[id] = value
	return plan, nil
}

func (r *OperationRules) mountProgress(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	cfg := r.mount.Progress
	switch req.Action {
	case "tack":
		if s.Account.MountRank < cfg.Start || !slices.Contains(r.mount.Legacy.Gear.Slots, req.Key) {
			return OperationPlan{}, ErrOperationLocked
		}
		current := s.Account.MountTack[req.Key]
		req.Action = "upgrade"
		target, err := upgradeRank(req, current, r.detail.Tack.Cap)
		if err != nil {
			return OperationPlan{}, err
		}
		var costs []inventory.Delta
		if current == 0 {
			costs = append(costs, inventory.Delta{Asset: req.Key, Amount: -1})
		}
		sum := int64(target*(target+1)-current*(current+1)) / 2
		costs = append(costs, inventory.Delta{Asset: r.detail.Tack.Asset, Amount: -sum * r.detail.Tack.Quantity})
		opMap(&s.Account.MountTack)[req.Key] = target
		return OperationPlan{Costs: costs, TargetRank: target}, nil
	case "acquire":
		for _, row := range r.mount.Special {
			if row.Legacy != "" && req.ItemID == row.Legacy {
				if slices.Contains(s.Account.Mounts, row.ID) {
					return OperationPlan{}, ErrOperationConflict
				}
				s.Account.Mounts = append(s.Account.Mounts, row.ID)
				return OperationPlan{Costs: []inventory.Delta{{Asset: req.ItemID, Amount: -1}}}, nil
			}
		}
		return OperationPlan{}, ErrOperationInvalid
	case "feed":
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	if len(req.Ingredients) == 0 || len(req.Ingredients) > len(cfg.Advance.Order) {
		return OperationPlan{}, ErrOperationInvalid
	}
	input, err := namedInputs(req.Ingredients, cfg.Materials)
	if err != nil {
		return OperationPlan{}, err
	}
	key := idKey(m.ID, "mount_xp")
	rank := max(s.Account.MountRank, cfg.Start)
	if rank <= 0 || rank > len(r.mount.Forms) {
		return OperationPlan{}, ErrOperationConflict
	}
	xp := max(s.Numbers[key], r.mount.Forms[rank-1].Experience)
	if xp >= cfg.Maximum {
		return OperationPlan{}, ErrOperationConflict
	}
	costs := make([]inventory.Delta, 0, len(input)+1)
	for _, asset := range cfg.Advance.Order {
		amount := input[asset]
		unit := cfg.Materials[asset]
		if amount == 0 || xp >= cfg.Maximum {
			continue
		}
		needed := cfg.Maximum - xp
		use := min(amount, (needed+unit-1)/unit)
		granted, err := opMultiply(use, unit)
		if err != nil {
			return OperationPlan{}, err
		}
		costs = append(costs, inventory.Delta{Asset: asset, Amount: -use})
		if granted > needed {
			costs = append(costs, inventory.Delta{Asset: cfg.Advance.Change, Amount: granted - needed})
			xp = cfg.Maximum
		} else {
			xp += granted
		}
	}
	opMap(&s.Numbers)[key] = xp
	s.Account.MountRank = sort.Search(len(r.mount.Forms), func(i int) bool { return r.mount.Forms[i].Experience > xp })
	return OperationPlan{Costs: costs}, nil
}

func namedInputs(rows []Ingredient, allowed map[string]int64) (map[string]int64, error) {
	items := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.Quantity <= 0 || row.UseReserved || allowed[row.Asset] <= 0 || items[row.Asset] != 0 {
			return nil, ErrOperationInvalid
		}
		items[row.Asset] = row.Quantity
	}
	return items, nil
}

func (r *OperationRules) treasureProgress(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if req.Action == "acquire" {
		id := r.treasure.Legacy.ItemAlias[req.ItemID]
		if id == "" {
			return OperationPlan{}, ErrOperationInvalid
		}
		costs := []inventory.Delta{{Asset: req.ItemID, Amount: -1}}
		if !slices.Contains(s.Account.Treasures, id) {
			s.Account.Treasures = append(s.Account.Treasures, id)
		} else {
			refund := r.treasure.Legacy.Duplicate.Grant
			if refund.Asset == "" || refund.Amount <= 0 {
				return OperationPlan{}, ErrOperationInvalid
			}
			costs = append(costs, inventory.Delta{Asset: refund.Asset, Amount: refund.Amount})
		}
		return OperationPlan{Costs: costs}, nil
	}
	return applyXPProgress(s, req, idKey(m.ID, "treasure_xp"), &s.Account.TreasureRank, r.treasure)
}

func (r *OperationRules) nobilityProgress(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	return applyXPProgress(s, req, idKey(m.ID, "nobility_xp"), &s.Account.NobilityRank, r.nobility)
}

func applyXPProgress(s *OperationState, req OperationRequest, key string, rank *int, table opXPTable) (OperationPlan, error) {
	xpCfg := table.Progression.Item
	if req.Action != "feed" || len(req.Ingredients) != 1 || req.Ingredients[0].Asset != xpCfg.ID || req.Ingredients[0].Quantity <= 0 ||
		req.Ingredients[0].UseReserved || xpCfg.XP <= 0 || len(table.Regular) == 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	current := max(*rank, table.Progression.Start)
	if current < 0 || current > len(table.Regular) {
		return OperationPlan{}, ErrOperationInvalid
	}
	xp := s.Numbers[key]
	if current > 0 {
		xp = max(xp, table.Regular[current-1].Experience)
	}
	ceiling := table.Regular[len(table.Regular)-1].Experience
	if xp >= ceiling {
		return OperationPlan{}, ErrOperationConflict
	}
	need := min(req.Ingredients[0].Quantity, (ceiling-xp+xpCfg.XP-1)/xpCfg.XP)
	gain, err := opMultiply(need, xpCfg.XP)
	if err != nil || gain > math.MaxInt64-xp {
		return OperationPlan{}, ErrOperationInvalid
	}
	xp = min(ceiling, xp+gain)
	*rank = sort.Search(len(table.Regular), func(i int) bool { return table.Regular[i].Experience > xp })
	opMap(&s.Numbers)[key] = xp
	return OperationPlan{Costs: []inventory.Delta{{Asset: xpCfg.ID, Amount: -need}}}, nil
}

func (r *OperationRules) advisor(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	id, err := loadID(req.Key)
	if err != nil {
		return OperationPlan{}, err
	}
	index := slices.IndexFunc(r.advisors.Advisors, func(entry advisorOption) bool {
		return entry.ID == id
	})
	if index < 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	ownershipKey := idKey(m.ID, req.Key)
	rank, owned := s.Ranks[ownershipKey]
	if s.Account.AdvisorID == id {
		rank, owned = max(rank, s.Account.AdvisorRank), true
	}
	option := r.advisors.Advisors[index]
	switch req.Action {
	case "consult":
		if owned {
			return OperationPlan{}, ErrOperationConflict
		}
		return r.consultAdvisor(s, option, ownershipKey)
	case "unlock":
		legacy := r.advisors.Ownership.Legacy
		if !slices.Contains(legacy.IDs, id) || owned || legacy.Cost.Amount <= 0 {
			return OperationPlan{}, ErrOperationConflict
		}
		opMap(&s.Ranks)[ownershipKey] = legacy.UnlockRank
		return OperationPlan{Costs: []inventory.Delta{{Asset: legacy.Cost.Asset, Amount: -legacy.Cost.Amount}}}, nil
	case "acquire":
		asset := option.Source.Item
		if asset == "" || r.items[asset].Kind != "advisor" {
			return OperationPlan{}, ErrOperationConflict
		}
		rows := []inventory.Delta{{Asset: asset, Amount: -1}}
		if owned {
			refund := r.advisors.Ownership.Legacy.Duplicate
			if refund.Amount <= 0 || r.items[refund.Asset].ID == "" {
				return OperationPlan{}, ErrOperationInvalid
			}
			rows = append(rows, inventory.Delta{Asset: refund.Asset, Amount: refund.Amount})
		} else {
			opMap(&s.Ranks)[ownershipKey] = r.advisors.Ownership.Legacy.UnlockRank
		}
		return OperationPlan{Costs: rows}, nil
	case "appoint":
		if !owned {
			return OperationPlan{}, ErrGrowthOwner
		}
		s.Account.AdvisorID, s.Account.AdvisorRank = id, rank
		return OperationPlan{}, nil
	case "upgrade":
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	if !owned {
		return OperationPlan{}, ErrGrowthOwner
	}
	plan, err := rankFromTable(req, m, &rank, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Ranks)[ownershipKey] = rank
	if s.Account.AdvisorID == id {
		s.Account.AdvisorRank = rank
	}
	return plan, nil
}

func (r *OperationRules) residence(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Action {
	case "visit_bonus", "commission_claim":
		return r.residenceClaim(s, req)
	}
	id, err := loadID(req.Key)
	if err != nil {
		return OperationPlan{}, err
	}
	var character residenceCharacter
	for _, row := range r.residences.Characters {
		if row.ID == id {
			character = row
			break
		}
	}
	if character.ID == 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	rank, owned := s.Account.Residence[id]
	switch req.Action {
	case "visit":
		return r.residenceVisit(s, character, owned)
	case "commission_start":
		return r.residenceStart(s, req.ProjectID, character, rank, owned)
	}
	if req.Action == "unlock" || req.Action == "synthesize" {
		if owned {
			return OperationPlan{}, ErrOperationConflict
		}
		spec := r.residences.Acquisition.Synthesis
		opMap(&s.Account.Residence)[id] = spec.Initial
		return OperationPlan{Costs: []inventory.Delta{{Asset: character.Shard, Amount: -spec.Shards}}}, nil
	}
	if !owned {
		return OperationPlan{}, ErrGrowthOwner
	}
	plan, err := rankFromTable(req, m, &rank, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Account.Residence)[id] = rank
	return plan, nil
}

func (r *OperationRules) lordArtifact(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	return r.collection(s, req, "lord_artifact", &s.Account.Artifacts)
}

func (r *OperationRules) antique(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	return r.collection(s, req, "antique", &s.Account.Antiques)
}

func (r *OperationRules) collection(_ *OperationState, req OperationRequest, family string, ranks *map[string]int) (OperationPlan, error) {
	cfg := r.collections.Collections[family]
	var shard string
	for _, row := range cfg.Entries {
		if row.ID == req.Key {
			shard = row.Shard
			break
		}
	}
	if shard == "" {
		return OperationPlan{}, ErrOperationInvalid
	}
	current := (*ranks)[req.Key]
	rules := r.collections.Rules
	if req.Action == "unlock" || req.Action == "synthesize" {
		if current != 0 {
			return OperationPlan{}, ErrOperationConflict
		}
		opMap(ranks)[req.Key] = rules.Start
		return OperationPlan{Costs: []inventory.Delta{{Asset: shard, Amount: -rules.Quantity}}}, nil
	}
	if current < rules.Start {
		return OperationPlan{}, ErrGrowthOwner
	}
	target, err := upgradeRank(req, current, rules.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	var cost int64
	for _, amount := range cfg.Levels[current-rules.Start : target-rules.Start] {
		if amount <= 0 || amount > math.MaxInt64-cost {
			return OperationPlan{}, ErrOperationInvalid
		}
		cost += amount
	}
	opMap(ranks)[req.Key] = target
	return OperationPlan{Costs: []inventory.Delta{{Asset: cfg.Asset, Amount: -cost}}, TargetRank: target}, nil
}

func (r *OperationRules) ValidateInheritance(account Account, source, target Hero) error {
	if source.GeneralID == target.GeneralID {
		return &inheritanceBlock{ErrOperationInvalid, "请选择两名不同武将"}
	}
	if source.Level > account.Level || source.Level > r.cap {
		return &inheritanceBlock{ErrOperationInvalid, "来源武将等级超过当前可继承上限"}
	}
	if source.WeaponForm == "exclusive" || target.WeaponForm == "exclusive" {
		return &inheritanceBlock{ErrOperationLocked, "专属神器形态暂不能继承"}
	}
	maxArtifact := max(r.hero.Artifacts.GenericCap, r.hero.Artifacts.ExclusiveCaps[r.generals[target.GeneralID].Quality])
	if source.WeaponRank > maxArtifact {
		return &inheritanceBlock{ErrOperationLocked, "来源武将的本命神器等级超过目标武将上限"}
	}
	maxSlot := r.gemSlotCapacity(account.Level, target.LegacyGemFloor)
	for _, slot := range source.GemSlots {
		if slot.Slot > maxSlot {
			return &inheritanceBlock{ErrOperationLocked, "目标武将尚未开放来源武将占用的灵玉槽位"}
		}
	}
	if len(source.Gems) > maxSlot {
		return &inheritanceBlock{ErrOperationLocked, "目标武将的灵玉槽位不足"}
	}
	if target.Level > account.Level || target.Level > r.cap {
		return &inheritanceBlock{ErrOperationInvalid, "目标武将等级超过当前可继承上限"}
	}
	return nil
}
