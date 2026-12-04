package inventory

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

var (
	ErrLegacyEquipmentEquipped   = errors.New("legacy equipment is active or bound")
	ErrLegacyEquipmentUnverified = errors.New("legacy equipment investment cannot be verified")
)

type LegacyEquipmentPayment struct {
	RequestID string
	Reason    string
	Debits    []Delta
}

type LegacyEquipmentSalvageSource interface {
	LockLegacyEquipmentForSalvage(context.Context, Role, string) (string, []LegacyEquipmentPayment, error)
	DeleteLegacyEquipmentForSalvage(context.Context, Role, string) error
}

type EquipmentSalvageResult struct {
	RequestID         string  `json:"request_id"`
	InstanceID        string  `json:"instance_id"`
	ItemID            string  `json:"item_id"`
	BaseRewards       []Delta `json:"base_rewards"`
	RefundedMaterials []Delta `json:"refunded_materials"`
}

type legacyEquipmentSalvageStore interface {
	FindEquipmentSalvageResult(context.Context, Role, string) (EquipmentSalvageResult, error)
	SaveEquipmentSalvageResult(context.Context, Role, string, EquipmentSalvageResult, []string) error
	VerifyLegacyEquipmentPayment(context.Context, Role, LegacyEquipmentPayment) error
}

func (s *Service) WithLegacyEquipmentSalvage(source LegacyEquipmentSalvageSource) *Service {
	s.legacyEquipment = source
	return s
}

func (s *Service) SalvageLegacyEquipment(ctx context.Context, role Role, requestID string, req SalvageRequest) (EquipmentSalvageResult, error) {
	var result EquipmentSalvageResult
	if !validKey(req.InstanceID, 64) || req.Asset != "" || req.Quantity != 0 {
		return result, ErrInvalid
	}
	store, ok := s.repo.(legacyEquipmentSalvageStore)
	if !ok {
		return result, ErrUnavailable
	}
	const reason = "inventory.salvage_instance"
	signature, err := fingerprint(reason, req)
	if err != nil {
		return result, err
	}
	err = s.repo.Within(ctx, func(tx context.Context) error {
		err := s.mutate(tx, role, requestID, reason, signature, func(tx context.Context, wallet Wallet, now time.Time) (Mutation, error) {
			if s.legacyEquipment == nil || s.catalog.equipmentSalvageRefund == nil {
				return Mutation{}, ErrUnavailable
			}
			itemID, payments, err := s.legacyEquipment.LockLegacyEquipmentForSalvage(tx, role, req.InstanceID)
			if err != nil {
				return Mutation{}, err
			}
			item := s.catalog.items[itemID]
			if item.Kind != "equipment" {
				return Mutation{}, ErrLegacyEquipmentUnverified
			}
			base := append([]Delta{}, s.catalog.equipmentSalvage[item.Tier]...)
			refunds, verified, err := s.verifiedEquipmentMaterialRefund(tx, role, store, payments)
			if err != nil {
				return Mutation{}, err
			}
			if len(base) == 0 && len(refunds) == 0 {
				return Mutation{}, ErrInvalid
			}
			movements := append(append([]Delta(nil), base...), refunds...)
			change, err := s.movementWithoutOverflow(tx, role, wallet, movements, now)
			if err != nil {
				return Mutation{}, err
			}
			if err := s.legacyEquipment.DeleteLegacyEquipmentForSalvage(tx, role, req.InstanceID); err != nil {
				return Mutation{}, err
			}
			receipt := EquipmentSalvageResult{
				RequestID: strings.TrimPrefix(requestID, "inventory.client:"), InstanceID: req.InstanceID,
				ItemID: itemID, BaseRewards: base, RefundedMaterials: refunds,
			}
			if err := store.SaveEquipmentSalvageResult(tx, role, requestID, receipt, verified); err != nil {
				return Mutation{}, err
			}
			change.Lines = append([]LedgerLine{{Asset: itemID, Amount: -1, Scope: "instance"}}, change.Lines...)
			return change, nil
		})
		if err != nil {
			return err
		}
		result, err = store.FindEquipmentSalvageResult(tx, role, requestID)
		return err
	})
	if err != nil {
		return EquipmentSalvageResult{}, err
	}
	return result, nil
}

func (s *Service) verifiedEquipmentMaterialRefund(ctx context.Context, role Role, store legacyEquipmentSalvageStore, payments []LegacyEquipmentPayment) ([]Delta, []string, error) {
	amounts := make(map[string]int64)
	verified := make([]string, 0, len(payments))
	seen := make(map[string]struct{}, len(payments))
	for _, payment := range payments {
		if _, duplicate := seen[payment.RequestID]; duplicate || len(payment.Debits) == 0 {
			return nil, nil, ErrLegacyEquipmentUnverified
		}
		seen[payment.RequestID] = struct{}{}
		if err := store.VerifyLegacyEquipmentPayment(ctx, role, payment); err != nil {
			return nil, nil, err
		}
		verified = append(verified, payment.RequestID)
		for _, debit := range payment.Debits {
			kind := s.catalog.items[debit.Asset].Kind
			if kind == "" || debit.Amount >= 0 || debit.Amount == math.MinInt64 {
				return nil, nil, ErrLegacyEquipmentUnverified
			}
			if kind != "material" {
				continue
			}
			amount := -debit.Amount
			if amount > math.MaxInt64-amounts[debit.Asset] {
				return nil, nil, ErrOverflow
			}
			amounts[debit.Asset] += amount
		}
	}
	keys := make([]string, 0, len(amounts))
	for asset := range amounts {
		keys = append(keys, asset)
	}
	sort.Strings(keys)
	refunds := make([]Delta, 0, len(keys))
	percentage := *s.catalog.equipmentSalvageRefund
	for _, asset := range keys {
		amount := amounts[asset]
		refund := amount/100*percentage + amount%100*percentage/100
		if refund > 0 {
			refunds = append(refunds, Delta{Asset: asset, Amount: refund})
		}
	}
	return refunds, verified, nil
}
