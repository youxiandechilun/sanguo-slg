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

func (r *OperationRules) affix(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	item, err := selectedEquipment(s, req)
	if err != nil {
		return OperationPlan{}, err
	}
	id := item.ID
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
		item.Piece.Affixes = slices.Clone(pending[(choice-1)*slots : choice*slots])
		delete(s.PendingAffixes, id)
		saveEquippedPiece(s, item)
		return OperationPlan{}, nil
	case "discard":
		if req.Count != 0 || req.Choice != 0 || len(pending) == 0 {
			return OperationPlan{}, ErrOperationConflict
		}
		delete(s.PendingAffixes, id)
		saveEquippedPiece(s, item)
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
		if at <= 0 || at > len(item.Piece.Affixes) || at > len(kept) || kept[at-1] {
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
		attained, err := r.rollWash(s, item, kept, list[i*slots:(i+1)*slots], pity+1 >= limit)
		if err != nil {
			return OperationPlan{}, err
		}
		if attained {
			pity = 0
		} else {
			pity++
		}
	}
	opMap(&s.Ranks)[key] = pity
	opMap(&s.PendingAffixes)[id] = list
	saveEquippedPiece(s, item)
	return OperationPlan{Costs: costs}, nil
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
				// Round the resulting debit up to the smallest whole stone.
				reduction := price/10000*discount + price%10000*discount/10000
				costs[i].Amount = -(price - reduction)
			}
		}
	}
	return costs, nil
}

func (r *OperationRules) rollWash(s *OperationState, item PhysicalItem, kept []bool, into []Affix, forced bool) (bool, error) {
	attained := false
	for i := range into {
		if kept[i] {
			into[i] = item.Piece.Affixes[i]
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
