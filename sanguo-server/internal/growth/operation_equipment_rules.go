package growth

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

func createPhysical(s *OperationState, item PhysicalItem) (PhysicalItem, error) {
	if s.NewInstanceID == "" || s.Items[s.NewInstanceID].ID != "" {
		return PhysicalItem{}, ErrOperationConflict
	}
	item.ID = s.NewInstanceID
	opMap(&s.Items)[item.ID] = item
	return item, nil
}

func locatePhysical(s *OperationState, id, kind string) (PhysicalItem, error) {
	item, ok := s.Items[id]
	if id == "" || !ok || item.Kind != kind {
		return PhysicalItem{}, ErrGrowthOwner
	}
	return item, nil
}

func saveItem(s *OperationState, item PhysicalItem) {
	opMap(&s.Items)[item.ID] = item
}

func releaseItem(s *OperationState, id string) error {
	item, ok := s.Items[id]
	if id == "" || !ok {
		return ErrGrowthOwner
	}
	item.GeneralID, item.Slot = 0, ""
	saveItem(s, item)
	return nil
}

func (r *OperationRules) equipmentStrength(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Action {
	case "forge":
		if _, ok := r.detail.Equipment.Slots[req.Slot]; !ok || len(r.detail.Equipment.Qualities) == 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		q := r.detail.Equipment.Qualities[0]
		id := q + "_equip_" + req.Slot
		if r.items[id].Kind != "equipment" {
			return OperationPlan{}, ErrOperationInvalid
		}
		piece, err := createPhysical(s, PhysicalItem{Kind: "equipment", ItemID: id, Piece: Piece{Quality: q}})
		if err != nil {
			return OperationPlan{}, err
		}
		piece.Piece.InstanceID = piece.ID
		saveItem(s, piece)
		return OperationPlan{Costs: []inventory.Delta{{Asset: r.detail.Equipment.Forge.ItemID, Amount: -r.detail.Equipment.Forge.WhiteCost}}}, nil
	case "equip":
		return r.equipEquipment(s, req)
	case "unequip":
		piece := s.Hero.Equipment[req.Slot]
		if err := releaseItem(s, piece.InstanceID); err != nil {
			return OperationPlan{}, err
		}
		delete(s.Hero.Equipment, req.Slot)
		return OperationPlan{}, nil
	case "upgrade":
		item, err := selectedEquipment(s, req)
		if err != nil {
			return OperationPlan{}, err
		}
		plan, err := rankFromTable(req, m, &item.Piece.Enhance, s.Account.Level*3/2, false)
		if err != nil {
			return OperationPlan{}, err
		}
		adjustEquipmentCopper(s, r, &plan)
		saveEquippedPiece(s, item)
		return plan, nil
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
}

func (r *OperationRules) equipEquipment(s *OperationState, req OperationRequest) (OperationPlan, error) {
	if _, ok := r.detail.Equipment.Slots[req.Slot]; !ok || s.Hero.Equipment[req.Slot].Quality != "" {
		return OperationPlan{}, ErrOperationInvalid
	}
	var plan OperationPlan
	var item PhysicalItem
	var err error
	if req.InstanceID == "" {
		entry := r.items[req.ItemID]
		if entry.Kind != "equipment" || entry.Slot != req.Slot {
			return plan, ErrOperationInvalid
		}
		item, err = createPhysical(s, PhysicalItem{Kind: "equipment", ItemID: req.ItemID, Piece: Piece{Quality: entry.Tier}})
		plan.Costs = []inventory.Delta{{Asset: req.ItemID, Amount: -1}}
	} else {
		item, err = locatePhysical(s, req.InstanceID, "equipment")
		if err == nil && (item.GeneralID != 0 || r.items[item.ItemID].Slot != req.Slot) {
			return plan, ErrOperationConflict
		}
	}
	if err != nil {
		return plan, err
	}
	item.GeneralID, item.Slot = s.Hero.GeneralID, req.Slot
	item.Piece.InstanceID = item.ID
	saveEquippedPiece(s, item)
	return plan, nil
}

func selectedEquipment(s *OperationState, req OperationRequest) (PhysicalItem, error) {
	if s.Hero != nil {
		piece, ok := s.Hero.Equipment[req.Slot]
		if !ok || req.InstanceID != "" && req.InstanceID != piece.InstanceID {
			return PhysicalItem{}, ErrGrowthOwner
		}
		if piece.InstanceID == "" {
			// Legacy gear predates physical rows, so carry its exact stats forward when first edited.
			item, err := createPhysical(s, PhysicalItem{Kind: "equipment", ItemID: piece.Quality + "_equip_" + req.Slot,
				Slot: req.Slot, GeneralID: s.Hero.GeneralID, Piece: piece})
			if err != nil {
				return PhysicalItem{}, err
			}
			item.Piece.InstanceID = item.ID
			return item, nil
		}
		return locatePhysical(s, piece.InstanceID, "equipment")
	}
	item, err := locatePhysical(s, req.InstanceID, "equipment")
	if err == nil && item.GeneralID != 0 {
		return PhysicalItem{}, ErrGrowthOwner
	}
	return item, err
}

func saveEquippedPiece(s *OperationState, item PhysicalItem) {
	saveItem(s, item)
	if s.Hero != nil && item.GeneralID == s.Hero.GeneralID && item.Slot != "" {
		opMap(&s.Hero.Equipment)[item.Slot] = item.Piece
	}
}

func (r *OperationRules) equipmentRefine(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	item, err := selectedEquipment(s, req)
	if err != nil {
		return OperationPlan{}, err
	}
	if req.Action == "promote" {
		index := slices.Index(r.detail.Equipment.Qualities, item.Piece.Quality)
		if index < 0 || index+1 >= len(r.detail.Equipment.Qualities) {
			return OperationPlan{}, ErrOperationInvalid
		}
		if item.Piece.Refine < index*5 {
			return OperationPlan{}, ErrOperationLocked
		}
		target := r.detail.Equipment.Qualities[index+1]
		slot := r.items[item.ItemID].Slot
		newID := target + "_equip_" + slot
		if r.items[newID].Kind != "equipment" {
			return OperationPlan{}, ErrOperationInvalid
		}
		debit := inventory.Delta{Asset: item.ItemID, Amount: -2}
		item.Piece.Quality, item.ItemID = target, newID
		saveEquippedPiece(s, item)
		return OperationPlan{Costs: []inventory.Delta{debit}}, nil
	}
	plan, err := rankFromTable(req, m, &item.Piece.Refine, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	saveEquippedPiece(s, item)
	return plan, nil
}

func (r *OperationRules) rollAffix(s *OperationState, forced bool) (Affix, error) {
	cfg := r.detail.Affix
	tier := len(cfg.Weights)
	if !forced {
		world, err := getRoll(s, cfg.Scale)
		if err != nil {
			return Affix{}, err
		}
		for i, weight := range cfg.Weights {
			if world < weight {
				tier = i + 1
				break
			}
			world -= weight
		}
	}
	i, err := getRoll(s, len(r.affixStats))
	if err != nil {
		return Affix{}, err
	}
	stat := r.affixStats[i]
	span := cfg.Ranges[stat]
	if len(span) != 2 || cfg.Step <= 0 {
		return Affix{}, ErrOperationInvalid
	}
	width := int(math.Round((span[1]-span[0])/cfg.Step)) + 1
	roll, err := getRoll(s, width)
	if err != nil {
		return Affix{}, err
	}
	return Affix{Stat: stat, Tier: tier, Roll: roll}, nil
}

func (r *OperationRules) seal(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Action {
	case "forge":
		if !slices.ContainsFunc(r.detail.Seals, func(item struct{ ID string }) bool { return item.ID == req.Key }) {
			return OperationPlan{}, ErrOperationInvalid
		}
		costs, err := tableCost(m, 0, 1)
		if err != nil {
			return OperationPlan{}, err
		}
		_, err = createPhysical(s, PhysicalItem{Kind: "seal", ItemID: "seal_" + req.Key, Rank: 1})
		if err != nil {
			return OperationPlan{}, err
		}
		return OperationPlan{Costs: costs}, nil
	case "equip", "materialize":
		return r.useSeal(s, req)
	case "unequip":
		if err := releaseItem(s, s.Hero.SealInstanceID); err != nil {
			return OperationPlan{}, err
		}
		s.Hero.SealInstanceID, s.Hero.SealID, s.Hero.SealRank = "", "", 0
		return OperationPlan{}, nil
	case "upgrade":
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	id := req.InstanceID
	if s.Hero != nil {
		id = s.Hero.SealInstanceID
	}
	item, err := locatePhysical(s, id, "seal")
	if err != nil {
		return OperationPlan{}, err
	}
	if s.Hero == nil && item.GeneralID != 0 || s.Hero != nil && item.GeneralID != s.Hero.GeneralID {
		return OperationPlan{}, ErrGrowthOwner
	}
	if req.ItemID == "" || req.TargetRank != 0 && req.TargetRank != item.Rank+1 {
		return OperationPlan{}, ErrOperationInvalid
	}
	fromStack := req.ItemID == item.ItemID
	if fromStack {
		if item.Rank != 1 || r.items[req.ItemID].Kind != "seal" {
			return OperationPlan{}, ErrOperationInvalid
		}
	} else {
		other, err := locatePhysical(s, req.ItemID, "seal")
		if err != nil || other.GeneralID != 0 || other.Rank != item.Rank || item.ID == other.ID || item.ItemID != other.ItemID {
			return OperationPlan{}, ErrOperationInvalid
		}
	}
	plan, err := rankFromTable(req, m, &item.Rank, m.Cap, false)
	if err != nil {
		return OperationPlan{}, err
	}
	if fromStack {
		plan.Costs = append(plan.Costs, inventory.Delta{Asset: req.ItemID, Amount: -1})
	} else {
		delete(s.Items, req.ItemID)
	}
	saveItem(s, item)
	if s.Hero != nil {
		s.Hero.SealRank = item.Rank
	}
	return plan, nil
}

func (r *OperationRules) useSeal(s *OperationState, req OperationRequest) (OperationPlan, error) {
	equip := req.Action == "equip"
	if equip && s.Hero.SealID != "" || !equip && req.InstanceID != "" {
		return OperationPlan{}, ErrOperationConflict
	}
	var plan OperationPlan
	var item PhysicalItem
	var err error
	if req.InstanceID != "" {
		item, err = locatePhysical(s, req.InstanceID, "seal")
	} else {
		if r.items[req.ItemID].Kind != "seal" {
			return OperationPlan{}, ErrOperationInvalid
		}
		item, err = createPhysical(s, PhysicalItem{Kind: "seal", ItemID: req.ItemID, Rank: 1})
		plan.Costs = []inventory.Delta{{Asset: req.ItemID, Amount: -1}}
	}
	if err != nil {
		return OperationPlan{}, err
	}
	if item.GeneralID != 0 || r.items[item.ItemID].Kind != "seal" {
		return OperationPlan{}, ErrOperationConflict
	}
	if equip {
		item.GeneralID = s.Hero.GeneralID
		saveItem(s, item)
		s.Hero.SealInstanceID, s.Hero.SealID, s.Hero.SealRank = item.ID, strings.TrimPrefix(item.ItemID, "seal_"), item.Rank
	}
	return plan, nil
}

func spellItem(id int) string { return "stratagem_" + strconv.Itoa(id) }
