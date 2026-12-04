package growth

import (
	"crypto/sha256"
	"encoding/json"
	"slices"
	"sort"

	"sanguo-server/internal/inventory"
)

const (
	legacyEquipmentEnhanceCap = 300
	legacyEquipmentRefineCap  = 40
	legacyWashSlots           = 4
)

func (r *OperationRules) legacyEquipmentPayments(item PhysicalItem, slot string, receipts []growthReceipt, pity int) ([]inventory.LegacyEquipmentPayment, error) {
	final := item.Piece
	if final.Enhance < 0 || final.Enhance > legacyEquipmentEnhanceCap || final.Refine < 0 || final.Refine > legacyEquipmentRefineCap {
		return nil, inventory.ErrLegacyEquipmentUnverified
	}
	sort.SliceStable(receipts, func(i, j int) bool { return receipts[i].Result.Version < receipts[j].Result.Version })
	var payments []inventory.LegacyEquipmentPayment
	var enhanced, refined int
	var acquired, washed bool
	for _, receipt := range receipts {
		result := receipt.Result
		if result.Version <= 0 || result.Hero == nil || result.Hero.GeneralID <= 0 {
			return nil, inventory.ErrLegacyEquipmentUnverified
		}
		piece := result.Hero.Equipment[slot]
		switch {
		case matchesLegacyRankReceipt(receipt, slot, 7, piece.Enhance):
			if !r.legacyRankDebitsAreComplete(receipt, 7, enhanced, piece.Enhance, final.Enhance) {
				return nil, inventory.ErrLegacyEquipmentUnverified
			}
			enhanced = piece.Enhance
			payments = append(payments, legacyEquipmentPayment(receipt, "upgrade"))
		case matchesLegacyRankReceipt(receipt, slot, 8, piece.Refine):
			if !r.legacyRankDebitsAreComplete(receipt, 8, refined, piece.Refine, final.Refine) {
				return nil, inventory.ErrLegacyEquipmentUnverified
			}
			refined = piece.Refine
			payments = append(payments, legacyEquipmentPayment(receipt, "upgrade"))
		case matchesLegacyEquipmentAcquisition(receipt, slot, item.ID):
			acquired = true
		case hasLegacyWashDebit(result.Changes):
			washSlot := r.legacyWashSlot(receipt)
			if washSlot == "" || len(result.Changes) != 1 || result.Changes[0].Amount >= 0 {
				return nil, inventory.ErrLegacyEquipmentUnverified
			}
			if washSlot == slot {
				washed = true
				payments = append(payments, legacyEquipmentPayment(receipt, "wash"))
			}
		}
	}
	if enhanced != final.Enhance || refined != final.Refine || (len(final.Affixes) > 0 || pity != 0) && !washed ||
		len(payments) == 0 && !acquired {
		return nil, inventory.ErrLegacyEquipmentUnverified
	}
	return payments, nil
}

func (r *OperationRules) legacyRankDebitsAreComplete(receipt growthReceipt, module, previous, target, final int) bool {
	if target > final {
		return false
	}
	// Legacy rank costs are an unchanged prefix of the current tables. Only copper may be discounted.
	verified, err := tableCost(r.modules[module], previous, target)
	if err != nil || len(verified) != len(receipt.Result.Changes) {
		return false
	}
	for i, expected := range verified {
		paid := receipt.Result.Changes[i]
		if paid.Asset != expected.Asset || paid.Amount >= 0 {
			return false
		}
		if paid.Asset == inventory.Copper {
			if paid.Amount < expected.Amount {
				return false
			}
		} else if paid.Amount != expected.Amount {
			return false
		}
	}
	return true
}

func legacyEquipmentPayment(receipt growthReceipt, action string) inventory.LegacyEquipmentPayment {
	return inventory.LegacyEquipmentPayment{
		RequestID: growthRequestID(receipt.Result.RequestID, "assets"), Reason: "growth." + action, Debits: receipt.Result.Changes,
	}
}

func legacyEquipmentRequest(receipt growthReceipt, slot, action string, module int) OperationRequest {
	result := receipt.Result
	return OperationRequest{
		RequestID: result.RequestID, GeneralID: result.Hero.GeneralID, ModuleID: module,
		Slot: slot, Action: action, ExpectedVersion: result.Version - 1,
	}
}

func matchesLegacyRankReceipt(receipt growthReceipt, slot string, module, target int) bool {
	if target <= 0 || len(receipt.Result.Changes) == 0 {
		return false
	}
	req := legacyEquipmentRequest(receipt, slot, "upgrade", module)
	for _, id := range []string{"", receipt.Result.Hero.Equipment[slot].InstanceID} {
		req.InstanceID = id
		for _, rank := range []int{0, target} {
			req.TargetRank = rank
			if legacyEquipmentRequestHashMatches(req, receipt.Hash) {
				return true
			}
		}
	}
	return false
}

func matchesLegacyEquipmentAcquisition(receipt growthReceipt, slot, instanceID string) bool {
	if !slices.Contains(receipt.Result.NewInstances, instanceID) {
		return false
	}
	req := legacyEquipmentRequest(receipt, slot, "equip", 7)
	req.ItemID = receipt.Result.Hero.Equipment[slot].Quality + "_equip_" + slot
	return len(receipt.Result.Changes) == 1 && receipt.Result.Changes[0] == (inventory.Delta{Asset: req.ItemID, Amount: -1}) &&
		legacyEquipmentRequestHashMatches(req, receipt.Hash)
}

func hasLegacyWashDebit(changes []inventory.Delta) bool {
	return slices.ContainsFunc(changes, func(change inventory.Delta) bool { return change.Asset == "wash_stone" })
}

func (r *OperationRules) legacyWashSlot(receipt growthReceipt) string {
	counts := []int{0, 1}
	if account := receipt.Result.Account; account != nil && account.VIP >= 0 && account.VIP < len(r.washVIP) {
		counts = append(counts, r.washVIP[account.VIP].Batch)
	}
	for slot, piece := range receipt.Result.Hero.Equipment {
		if legacyWashReceiptMatches(receipt, slot, piece.InstanceID, counts) {
			return slot
		}
	}
	return ""
}

func legacyWashReceiptMatches(receipt growthReceipt, slot, instanceID string, counts []int) bool {
	request := legacyEquipmentRequest(receipt, slot, "wash", 9)
	for _, count := range counts {
		request.Count = count
		for _, id := range []string{"", instanceID} {
			request.InstanceID = id
			request.KeepSlots = nil
			if legacyEquipmentRequestHashMatches(request, receipt.Hash) {
				return true
			}
			for first := 1; first <= legacyWashSlots; first++ {
				request.KeepSlots = []int{first}
				if legacyEquipmentRequestHashMatches(request, receipt.Hash) {
					return true
				}
				for second := 1; second <= legacyWashSlots; second++ {
					if first == second {
						continue
					}
					request.KeepSlots = []int{first, second}
					if legacyEquipmentRequestHashMatches(request, receipt.Hash) {
						return true
					}
				}
			}
		}
	}
	return false
}

func legacyEquipmentRequestHashMatches(req OperationRequest, hash [32]byte) bool {
	data, err := json.Marshal(req)
	return err == nil && sha256.Sum256(data) == hash
}
