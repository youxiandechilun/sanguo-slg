package growth

import (
	"math"
	"slices"
	"strconv"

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

// ensureInnatePiece 返回武将天生自带的指定部位装备；首次培养时自动初始化为初始白品。
func (r *OperationRules) ensureInnatePiece(s *OperationState, slot string) (Piece, error) {
	if s.Hero == nil {
		return Piece{}, ErrGrowthOwner
	}
	if _, ok := r.detail.Equipment.Slots[slot]; !ok || len(r.detail.Equipment.Qualities) == 0 {
		return Piece{}, ErrOperationInvalid
	}
	piece, ok := s.Hero.Equipment[slot]
	if !ok || piece.Quality == "" {
		piece = Piece{Quality: r.detail.Equipment.Qualities[0]}
	}
	return piece, nil
}

func saveInnatePiece(s *OperationState, slot string, piece Piece) {
	piece.InstanceID = ""
	opMap(&s.Hero.Equipment)[slot] = piece
}

func innateEquipmentAffixKey(generalID int, slot string) string {
	return "hero:" + strconv.Itoa(generalID) + ":equip:" + slot
}

// 模块 7：武将自带四件套装备强化（仅支持 upgrade，无需锻造/穿戴/卸下）。
func (r *OperationRules) equipmentStrength(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if req.Action != "upgrade" {
		return OperationPlan{}, ErrOperationInvalid
	}
	piece, err := r.ensureInnatePiece(s, req.Slot)
	if err != nil {
		return OperationPlan{}, err
	}
	plan, err := rankFromTable(req, m, &piece.Enhance, s.Account.Level*3/2, true)
	if err != nil {
		return OperationPlan{}, err
	}
	adjustEquipmentCopper(s, r, &plan)
	saveInnatePiece(s, req.Slot, piece)
	return plan, nil
}

// 模块 8：武将自带四件套装备精炼（upgrade）与直耗道具升品（promote，升品后外观演进）。
func (r *OperationRules) equipmentRefine(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	piece, err := r.ensureInnatePiece(s, req.Slot)
	if err != nil {
		return OperationPlan{}, err
	}
	switch req.Action {
	case "promote":
		index := slices.Index(r.detail.Equipment.Qualities, piece.Quality)
		if index < 0 || index+1 >= len(r.detail.Equipment.Qualities) {
			return OperationPlan{}, ErrOperationInvalid
		}
		var step *opEquipmentPromoteCost
		for i := range r.detail.Equipment.PromoteCosts {
			if r.detail.Equipment.PromoteCosts[i].From == piece.Quality {
				step = &r.detail.Equipment.PromoteCosts[i]
				break
			}
		}
		if step == nil {
			return OperationPlan{}, ErrOperationInvalid
		}
		if piece.Refine < step.MinRefine {
			return OperationPlan{}, ErrOperationLocked
		}
		costs := make([]inventory.Delta, 0, len(step.Cost))
		for _, c := range step.Cost {
			costs, err = accumulateDelta(costs, c.Asset, -c.Amount)
			if err != nil {
				return OperationPlan{}, err
			}
		}
		piece.Quality = step.To
		saveInnatePiece(s, req.Slot, piece)
		return OperationPlan{Costs: costs, Refundable: true}, nil
	case "upgrade":
		plan, err := rankFromTable(req, m, &piece.Refine, m.Cap, true)
		if err != nil {
			return OperationPlan{}, err
		}
		saveInnatePiece(s, req.Slot, piece)
		return plan, nil
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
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

func (r *OperationRules) defaultSealID(generalID int) string {
	troop := r.generals[generalID].Troop
	if id := r.detail.SealRules.DefaultByTroop[troop]; id != "" {
		return id
	}
	if len(r.detail.Seals) > 0 {
		return r.detail.Seals[0].ID
	}
	return "vajra"
}

// 模块 12：武将自带本命将印兵符，支持直耗道具逐品升阶（upgrade，1~5 品外观演进）与免费切换三印形态（switch）。
func (r *OperationRules) seal(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if s.Hero == nil {
		return OperationPlan{}, ErrGrowthOwner
	}
	switch req.Action {
	case "switch":
		if !slices.ContainsFunc(r.detail.Seals, func(item struct{ ID string }) bool { return item.ID == req.Key }) {
			return OperationPlan{}, ErrOperationInvalid
		}
		s.Hero.SealInstanceID = ""
		s.Hero.SealID = req.Key
		if s.Hero.SealRank == 0 {
			s.Hero.SealRank = 1
		}
		return OperationPlan{}, nil
	case "upgrade":
		if s.Hero.SealID == "" {
			s.Hero.SealID = r.defaultSealID(s.Hero.GeneralID)
		}
		s.Hero.SealInstanceID = ""
		plan, err := rankFromTable(req, m, &s.Hero.SealRank, m.Cap, true)
		if err != nil {
			return OperationPlan{}, err
		}
		return plan, nil
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
}

func spellItem(id int) string { return "stratagem_" + strconv.Itoa(id) }
