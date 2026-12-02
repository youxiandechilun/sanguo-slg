package activity

import (
	"encoding/json"
	"fmt"
	"math"

	"sanguo-server/internal/inventory"
)

type exchangeOffer struct {
	ID      string            `json:"id"`
	Costs   []inventory.Delta `json:"costs"`
	Rewards []inventory.Delta `json:"rewards"`
	Limit   int64             `json:"limit"`
	Require *ConditionExpr    `json:"require,omitempty"`
}

type exchangeShop struct {
	Offers []exchangeOffer `json:"offers"`
	byID   map[string]int
}

type exchangeState struct {
	Purchased map[string]int64 `json:"purchased,omitempty"`
}

type exchangeOfferView struct {
	ID        string            `json:"id"`
	Costs     []inventory.Delta `json:"costs"`
	Rewards   []inventory.Delta `json:"rewards"`
	Limit     int64             `json:"limit"`
	Remaining int64             `json:"remaining"`
	Require   *ConditionResult  `json:"require,omitempty"`
	Available bool              `json:"available"`
}

type exchangeView struct {
	Offers []exchangeOfferView `json:"offers"`
}

type exchangeResult struct {
	ID        string            `json:"id"`
	Quantity  int64             `json:"quantity"`
	Remaining int64             `json:"remaining"`
	Costs     []inventory.Delta `json:"costs"`
	Rewards   []inventory.Delta `json:"rewards"`
}

func decodeExchangeShop(raw json.RawMessage, assets AssetValidator) (Template, error) {
	var template exchangeShop
	if err := decodeOptions(raw, &template); err != nil {
		return nil, err
	}
	if len(template.Offers) == 0 {
		return nil, fmt.Errorf("exchange shop requires offers: %w", ErrInvalid)
	}
	template.byID = make(map[string]int, len(template.Offers))
	for index, row := range template.Offers {
		if !addTemplateID(template.byID, row.ID, index) || row.Limit <= 0 || !validTemplateDeltas(row.Costs, assets) || !validTemplateDeltas(row.Rewards, assets) {
			return nil, fmt.Errorf("invalid exchange offer %q: %w", row.ID, ErrInvalid)
		}
	}
	return &template, nil
}

func (t *exchangeShop) Conditions() []ConditionExpr {
	conditions := make([]ConditionExpr, 0, len(t.Offers))
	for _, offer := range t.Offers {
		if offer.Require != nil {
			conditions = append(conditions, *offer.Require)
		}
	}
	return conditions
}

func (t *exchangeShop) View(run *Run) (TemplateView, error) {
	var state exchangeState
	if err := run.Load(&state); err != nil {
		return TemplateView{}, err
	}
	details := exchangeView{Offers: make([]exchangeOfferView, 0, len(t.Offers))}
	for _, offer := range t.Offers {
		entry := exchangeOfferView{
			ID: offer.ID, Costs: offer.Costs, Rewards: offer.Rewards, Limit: offer.Limit,
			Remaining: max(0, offer.Limit-state.Purchased[offer.ID]),
		}
		if offer.Require != nil {
			result, err := run.Check(*offer.Require)
			if err != nil {
				return TemplateView{}, err
			}
			entry.Require = &result
		}
		entry.Available = entry.Remaining > 0 && (entry.Require == nil || entry.Require.Met)
		details.Offers = append(details.Offers, entry)
	}
	return TemplateView{Data: details}, nil
}

func (t *exchangeShop) Execute(run *Run, cmd Command) (TemplateResult, error) {
	if cmd.Action != "exchange" || cmd.Quantity < 0 {
		return TemplateResult{}, ErrInvalid
	}
	index, ok := t.byID[cmd.Key]
	if !ok {
		return TemplateResult{}, ErrNotFound
	}
	quantity := max(1, cmd.Quantity)
	offer := &t.Offers[index]
	var state exchangeState
	if err := run.Load(&state); err != nil {
		return TemplateResult{}, err
	}
	if available := offer.Limit - state.Purchased[offer.ID]; quantity > available {
		return TemplateResult{}, ErrConflict
	}
	if offer.Require != nil {
		condition, err := run.Check(*offer.Require)
		if err != nil {
			return TemplateResult{}, err
		}
		if !condition.Met {
			return TemplateResult{}, ErrLocked
		}
	}
	costs, err := scaleExchangeDeltas(offer.Costs, quantity)
	if err != nil {
		return TemplateResult{}, err
	}
	rewards, err := scaleExchangeDeltas(offer.Rewards, quantity)
	if err != nil {
		return TemplateResult{}, err
	}
	if state.Purchased == nil {
		state.Purchased = make(map[string]int64)
	}
	state.Purchased[offer.ID] += quantity
	if err := run.Save(state); err != nil {
		return TemplateResult{}, err
	}
	return TemplateResult{
		Data:  exchangeResult{ID: offer.ID, Quantity: quantity, Remaining: offer.Limit - state.Purchased[offer.ID], Costs: costs, Rewards: rewards},
		Costs: costs, Grants: rewards,
	}, nil
}

func scaleExchangeDeltas(deltas []inventory.Delta, quantity int64) ([]inventory.Delta, error) {
	if quantity == 1 {
		return deltas, nil
	}
	out := make([]inventory.Delta, len(deltas))
	for index, delta := range deltas {
		if delta.Amount > math.MaxInt64/quantity {
			return nil, inventory.ErrOverflow
		}
		out[index] = inventory.Delta{Asset: delta.Asset, Amount: quantity * delta.Amount}
	}
	return out, nil
}
