package growth

import (
	"slices"

	"sanguo-server/internal/inventory"
)

type washPrivileges struct {
	Pity            int   `json:"red_wash_pity"`
	TwoLockDiscount int64 `json:"lock_two_wash_cost_discount_bp"`
	Batch           int   `json:"wash_batch"`
}

var washEquipmentSlots = [...]string{"weapon", "helm", "armor", "boots"}

func washReceiptKey(generalID int) string { return idKey(9, idKey(generalID, "paid_wash")) }

func (s *OperationState) unverifiedWash(hero Hero) bool {
	if s.Numbers[washReceiptKey(hero.GeneralID)] != 0 {
		return false
	}
	for _, slot := range washEquipmentSlots {
		key := innateEquipmentAffixKey(hero.GeneralID, slot)
		// The old implementation saved the pity entry even when a red affix reset it to zero.
		if _, stored := s.Ranks[idKey(9, key)]; stored || len(s.PendingAffixes[key]) != 0 || len(hero.Equipment[slot].Affixes) != 0 {
			return true
		}
	}
	return false
}

func (s *OperationState) moveWashState(source, target int) {
	moveWashEntry(s.Numbers, washReceiptKey(source), washReceiptKey(target), target != 0)
	for _, slot := range washEquipmentSlots {
		from, to := innateEquipmentAffixKey(source, slot), innateEquipmentAffixKey(target, slot)
		moveWashEntry(s.Ranks, idKey(9, from), idKey(9, to), target != 0)
		moveWashEntry(s.PendingAffixes, from, to, target != 0)
	}
}

func moveWashEntry[T any](entries map[string]T, source, target string, transfer bool) {
	if value, exists := entries[source]; exists {
		delete(entries, source)
		if transfer {
			entries[target] = value
		}
	}
}

// 模块 9：武将自带四件套装备词条洗练（直接按 general_id + slot 运作，无需实体装备实例）。
func (r *OperationRules) affix(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	piece, err := r.ensureInnatePiece(s, req.Slot)
	if err != nil {
		return OperationPlan{}, err
	}
	id := innateEquipmentAffixKey(s.Hero.GeneralID, req.Slot)
	pending := s.PendingAffixes[id]
	slots := r.detail.Affix.Slots
	switch req.Action {
	case "accept":
		if req.Count != 0 || len(pending) == 0 || slots <= 0 || len(pending)%slots != 0 {
			return OperationPlan{}, ErrOperationConflict
		}
		choice := req.Choice
		if choice == 0 && len(pending) == slots {
			choice = 1
		}
		if choice < 1 || choice > len(pending)/slots {
			return OperationPlan{}, ErrOperationInvalid
		}
		piece.Affixes = slices.Clone(pending[(choice-1)*slots : choice*slots])
		delete(s.PendingAffixes, id)
		saveInnatePiece(s, req.Slot, piece)
		return OperationPlan{}, nil
	case "discard":
		if req.Count != 0 || req.Choice != 0 || len(pending) == 0 {
			return OperationPlan{}, ErrOperationConflict
		}
		delete(s.PendingAffixes, id)
		saveInnatePiece(s, req.Slot, piece)
		return OperationPlan{}, nil
	case "wash":
		if req.Choice != 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	cfg := r.detail.Affix
	if len(pending) != 0 || len(req.KeepSlots) > cfg.Keep {
		return OperationPlan{}, ErrOperationConflict
	}
	if s.Account.VIP < 0 || s.Account.VIP >= len(r.washVIP) {
		return OperationPlan{}, ErrOperationInvalid
	}
	privilege := r.washVIP[s.Account.VIP]
	count := max(1, req.Count)
	if count != 1 && count != privilege.Batch {
		return OperationPlan{}, ErrOperationLocked
	}
	kept := make([]bool, slots)
	for _, at := range req.KeepSlots {
		if at <= 0 || at > len(piece.Affixes) || at > len(kept) || kept[at-1] {
			return OperationPlan{}, ErrOperationInvalid
		}
		kept[at-1] = true
	}
	key := idKey(m.ID, id)
	pity := s.Ranks[key]
	if pity < 0 || pity >= m.Cap {
		return OperationPlan{}, ErrOperationConflict
	}
	limit := m.Cap
	if privilege.Pity > 0 {
		limit = min(limit, privilege.Pity)
	}
	list := make([]Affix, slots*count)
	var costs []inventory.Delta
	for i := range count {
		one, err := r.washPrice(m, pity, len(req.KeepSlots), privilege.TwoLockDiscount)
		if err != nil {
			return OperationPlan{}, err
		}
		for _, d := range one {
			costs, err = accumulateDelta(costs, d.Asset, d.Amount)
			if err != nil {
				return OperationPlan{}, err
			}
		}
		attained, err := r.rollWash(s, piece, kept, list[i*slots:(i+1)*slots], pity+1 >= limit)
		if err != nil {
			return OperationPlan{}, err
		}
		if attained {
			pity = 0
		} else {
			pity++
		}
	}
	if !s.unverifiedWash(*s.Hero) {
		opMap(&s.Numbers)[washReceiptKey(s.Hero.GeneralID)] = 1
	}
	opMap(&s.Ranks)[key] = pity
	opMap(&s.PendingAffixes)[id] = list
	saveInnatePiece(s, req.Slot, piece)
	return OperationPlan{Costs: costs, Refundable: true}, nil
}

func (r *OperationRules) washPrice(module opModule, pity, locks int, discount int64) ([]inventory.Delta, error) {
	costs, err := tableCost(module, pity, pity+1)
	if err != nil || locks == 0 {
		return costs, err
	}
	if len(module.Costs) != 1 {
		return nil, ErrOperationInvalid
	}
	asset := module.Costs[0].Asset
	costs, err = accumulateDelta(costs, asset, -int64(locks)*r.detail.Affix.Extra)
	if err != nil {
		return nil, err
	}
	if locks == 2 && discount > 0 {
		for i := range costs {
			if costs[i].Asset == asset {
				price := -costs[i].Amount
				reduction := price/10000*discount + price%10000*discount/10000
				costs[i].Amount = -(price - reduction)
			}
		}
	}
	return costs, nil
}

func (r *OperationRules) rollWash(s *OperationState, piece Piece, kept []bool, into []Affix, forced bool) (bool, error) {
	attained := false
	for i := range into {
		if kept[i] {
			into[i] = piece.Affixes[i]
			continue
		}
		affix, err := r.rollAffix(s, forced)
		if err != nil {
			return false, err
		}
		into[i] = affix
		attained = attained || affix.Tier == len(r.detail.Affix.Weights)
		forced = false
	}
	return attained, nil
}
