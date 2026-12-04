package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type item struct {
	ID              string   `json:"item_id"`
	Kind            string   `json:"kind"`
	Quality         string   `json:"quality"`
	Tier            string   `json:"tier"`
	GeneralID       int      `json:"general_id"`
	StratagemIDs    []int    `json:"stratagem_ids"`
	GrantLevel      int      `json:"grant_level"`
	EligibleQuality string   `json:"eligible_quality"`
	TargetStar      int      `json:"target_star"`
	Grants          []Delta  `json:"grants"`
	Choices         []string `json:"choices"`
	Filter          struct {
		Quantity int64    `json:"output_quantity"`
		Allowed  []string `json:"allowed"`
	} `json:"quality_filter"`
}

type inventoryRules struct {
	StackLimit       int64  `json:"stack_limit"`
	Overflow         string `json:"overflow"`
	MailDays         int    `json:"mail_claim_days"`
	SelectorQuantity int64  `json:"selector_unit_quantity"`
}

type exchange struct {
	Cost   []Delta `json:"cost"`
	Grants []Delta `json:"grants"`
}

// Catalog is constructed once at startup and is read-only during requests.
type Catalog struct {
	items                  map[string]item
	exchanges              map[[2]string]exchange
	equipmentSalvage       map[string][]Delta
	equipmentSalvageRefund *int64
	stackLimit             int64
	mailDuration           time.Duration
	selectorQuantity       int64
}

func (s *Service) CanMoveAsset(asset string) bool {
	item := s.catalog.items[asset]
	return item.Kind != "" && item.Kind != "general" && (item.Kind != "progress" || asset == Stamina)
}

func LoadCatalog(configDir string) (*Catalog, error) {
	var items struct {
		Items            []item                     `json:"items"`
		Rules            inventoryRules             `json:"inventory_rules"`
		EquipmentSalvage map[string]json.RawMessage `json:"equipment_salvage"`
	}
	var economy struct {
		Currencies []struct {
			ID string `json:"item_id"`
		} `json:"currency_rules"`
		Exchanges []exchange `json:"currency_exchange"`
	}
	if err := readConfig(configDir, "items.json", &items); err != nil {
		return nil, err
	}
	if err := readConfig(configDir, "economy.json", &economy); err != nil {
		return nil, err
	}
	rules := items.Rules
	if rules.StackLimit <= 0 || rules.SelectorQuantity <= 0 || rules.Overflow != "mail_remainder" ||
		rules.MailDays <= 0 || int64(rules.MailDays) > int64((1<<63-1)/(24*time.Hour)) {
		return nil, fmt.Errorf("inventory: invalid stack and overflow settings")
	}
	c := &Catalog{
		items: make(map[string]item, len(items.Items)), exchanges: make(map[[2]string]exchange, len(economy.Exchanges)),
		stackLimit: rules.StackLimit, mailDuration: time.Duration(rules.MailDays) * 24 * time.Hour, selectorQuantity: rules.SelectorQuantity,
	}
	for _, i := range items.Items {
		if !validKey(i.ID, 64) || i.Kind == "" {
			return nil, fmt.Errorf("inventory: invalid item %q", i.ID)
		}
		if _, found := c.items[i.ID]; found {
			return nil, fmt.Errorf("inventory: duplicate item %q", i.ID)
		}
		c.items[i.ID] = i
	}
	for _, i := range items.Items {
		if err := c.validateItem(i); err != nil {
			return nil, fmt.Errorf("inventory: invalid definition of %s: %w", i.ID, err)
		}
	}
	if err := c.loadEquipmentSalvage(items.EquipmentSalvage); err != nil {
		return nil, err
	}
	if len(economy.Currencies) != len(walletAssets)-1 {
		return nil, fmt.Errorf("inventory: currency count does not match wallet")
	}
	seen := make(map[string]bool, len(economy.Currencies))
	for _, row := range economy.Currencies {
		if walletIndex(row.ID) < 0 || c.items[row.ID].Kind != "currency" || seen[row.ID] {
			return nil, fmt.Errorf("inventory: invalid currency %q", row.ID)
		}
		seen[row.ID] = true
	}
	if c.items[Stamina].Kind != "progress" {
		return nil, fmt.Errorf("inventory: missing stamina progress item")
	}
	for _, x := range economy.Exchanges {
		if len(x.Cost) != 1 || len(x.Grants) != 1 {
			return nil, fmt.Errorf("inventory: exchange requires one cost and one grant")
		}
		cost, grant := x.Cost[0], x.Grants[0]
		key := [2]string{cost.Asset, grant.Asset}
		if cost.Amount <= 0 || grant.Amount <= 0 || cost.Asset == grant.Asset || !seen[cost.Asset] || !seen[grant.Asset] {
			return nil, fmt.Errorf("inventory: invalid exchange %s to %s", cost.Asset, grant.Asset)
		}
		if _, found := c.exchanges[key]; found {
			return nil, fmt.Errorf("inventory: duplicate exchange %s to %s", cost.Asset, grant.Asset)
		}
		c.exchanges[key] = x
	}
	return c, nil
}

func (c *Catalog) validateItem(i item) error {
	switch i.Kind {
	case "currency":
		if walletIndex(i.ID) < 0 || i.ID == Stamina {
			return ErrInvalid
		}
	case "general":
		if i.GeneralID <= 0 || i.Quality == "" {
			return ErrInvalid
		}
	case "bundle":
		if len(i.Grants) == 0 || len(i.Grants) >= maxMovements {
			return ErrInvalid
		}
		for _, g := range i.Grants {
			if g.Amount <= 0 || g.Asset == i.ID || c.items[g.Asset].Kind == "" {
				return ErrInvalid
			}
		}
	case "select_one":
		if len(i.Choices) == 0 || i.Filter.Quantity < 0 {
			return ErrInvalid
		}
		for _, choice := range i.Choices {
			if c.items[choice].Kind == "" || choice == i.ID {
				return ErrInvalid
			}
		}
	case "general_star_select":
		if i.EligibleQuality == "" || i.TargetStar <= 0 {
			return ErrInvalid
		}
	case "stratagem_select":
		if len(i.StratagemIDs) == 0 || i.GrantLevel <= 1 {
			return ErrInvalid
		}
		for _, id := range i.StratagemIDs {
			base := c.items["stratagem_"+strconv.Itoa(id)]
			if base.Kind != "stratagem" {
				return ErrInvalid
			}
			base.ID = levelAsset(base.ID, i.GrantLevel)
			c.items[base.ID] = base
		}
	}
	return nil
}

func readConfig[T any](dir, name string, into *T) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("inventory: read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("inventory: decode %s: %w", name, err)
	}
	return nil
}
