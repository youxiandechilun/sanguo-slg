package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type SalvageRequest struct {
	Asset      string `json:"item_id"`
	Quantity   int64  `json:"quantity"`
	InstanceID string `json:"instance_id,omitempty"`
}

func (c *Catalog) loadEquipmentSalvage(rows map[string]json.RawMessage) error {
	equipmentTiers := make(map[string]bool)
	for _, template := range c.items {
		if template.Kind == "equipment" && template.Tier != "" {
			equipmentTiers[template.Tier] = true
		}
	}
	c.equipmentSalvage = make(map[string][]Delta)
	c.equipmentSalvageRefund = nil
	for tier, raw := range rows {
		if tier == "refund_invested_materials_percent" {
			var percentage *int64
			if err := json.Unmarshal(raw, &percentage); err != nil || percentage == nil || *percentage < 0 || *percentage > 100 {
				return fmt.Errorf("inventory: invalid invested material salvage percentage")
			}
			c.equipmentSalvageRefund = percentage
			continue
		}
		if !equipmentTiers[tier] {
			return fmt.Errorf("inventory: salvage tier %q has no equipment templates", tier)
		}
		var grants []Delta
		if err := json.Unmarshal(raw, &grants); err != nil {
			return fmt.Errorf("inventory: decode equipment salvage tier %q: %w", tier, err)
		}
		if len(grants) == 0 || len(grants) >= maxMovements {
			return fmt.Errorf("inventory: invalid equipment salvage recipe size for %q", tier)
		}
		seen := make(map[string]bool, len(grants))
		for _, grant := range grants {
			if grant.Amount <= 0 || c.items[grant.Asset].Kind != "material" || seen[grant.Asset] {
				return fmt.Errorf("inventory: invalid equipment salvage material %q for %q", grant.Asset, tier)
			}
			seen[grant.Asset] = true
		}
		c.equipmentSalvage[tier] = grants
	}
	return nil
}

func (c *Catalog) salvage(req SalvageRequest) ([]Delta, error) {
	template := c.items[req.Asset]
	grants := c.equipmentSalvage[template.Tier]
	if template.Kind != "equipment" || req.Quantity <= 0 || len(grants) == 0 {
		return nil, ErrInvalid
	}
	changes := make([]Delta, 1, len(grants)+1)
	changes[0] = Delta{Asset: template.ID, Amount: -req.Quantity}
	for _, grant := range grants {
		count, err := multiply(grant.Amount, req.Quantity)
		if err != nil {
			return nil, err
		}
		changes = append(changes, Delta{Asset: grant.Asset, Amount: count})
	}
	return changes, nil
}

func (s *Service) Salvage(ctx context.Context, role Role, requestID string, req SalvageRequest) error {
	if req.InstanceID != "" {
		return ErrInvalid
	}
	const reason = "inventory.salvage"
	signature, err := fingerprint(reason, req)
	if err != nil {
		return err
	}
	return s.mutate(ctx, role, requestID, reason, signature, func(ctx context.Context, wallet Wallet, now time.Time) (Mutation, error) {
		changes, err := s.catalog.salvage(req)
		if err != nil {
			return Mutation{}, err
		}
		return s.movementWithoutOverflow(ctx, role, wallet, changes, now)
	})
}
