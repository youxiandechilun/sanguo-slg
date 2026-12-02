package activity

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"sanguo-server/internal/inventory"
)

type wheelPrize struct {
	Weight  int64             `json:"weight"`
	Rewards []inventory.Delta `json:"rewards"`
}

type wheelMilestone struct {
	ID      string            `json:"id"`
	Draws   int64             `json:"draws"`
	Rewards []inventory.Delta `json:"rewards"`
}

type prizeWheel struct {
	DailyFree  int64            `json:"daily_free,omitempty"`
	Cost       inventory.Delta  `json:"cost"`
	Pool       []wheelPrize     `json:"pool"`
	PityPool   []wheelPrize     `json:"pity_pool,omitempty"`
	PityEvery  int64            `json:"pity_every,omitempty"`
	Milestones []wheelMilestone `json:"milestones,omitempty"`
	UnlockGate *ConditionExpr   `json:"unlock_gate,omitempty"`
	prefix     []int64
	pityPrefix []int64
	byID       map[string]int
}

type wheelState struct {
	Day      int64           `json:"day"`
	FreeUsed int64           `json:"free_used"`
	Draws    int64           `json:"draws"`
	Claimed  map[string]bool `json:"claimed,omitempty"`
}

type wheelMilestoneView struct {
	wheelMilestone
	Claimed   bool `json:"claimed"`
	Claimable bool `json:"claimable"`
}

type wheelView struct {
	Draws         int64                `json:"draws"`
	FreeRemaining int64                `json:"free_remaining"`
	PityIn        int64                `json:"pity_in,omitempty"`
	Cost          inventory.Delta      `json:"cost"`
	Pool          []wheelPrize         `json:"pool"`
	PityPool      []wheelPrize         `json:"pity_pool,omitempty"`
	UnlockGate    *ConditionResult     `json:"unlock_gate,omitempty"`
	Milestones    []wheelMilestoneView `json:"milestones"`
}

type wheelOutcome struct {
	Draw    int64             `json:"draw"`
	Pity    bool              `json:"pity"`
	Rewards []inventory.Delta `json:"rewards"`
}

type wheelDrawResult struct {
	Draws         int64          `json:"draws"`
	FreeRemaining int64          `json:"free_remaining"`
	Outcomes      []wheelOutcome `json:"outcomes"`
}

func decodeWheel(raw json.RawMessage, assets AssetValidator) (Template, error) {
	var template prizeWheel
	if err := decodeOptions(raw, &template); err != nil {
		return nil, err
	}
	if template.DailyFree < 0 || template.PityEvery < 0 || (template.PityEvery > 0) != (len(template.PityPool) > 0) ||
		len(template.Pool) == 0 || !validTemplateDeltas([]inventory.Delta{template.Cost}, assets) {
		return nil, fmt.Errorf("invalid wheel free count, cost or pity pool: %w", ErrInvalid)
	}
	var err error
	template.prefix, err = wheelWeights(template.Pool, assets)
	if err != nil {
		return nil, err
	}
	template.pityPrefix, err = wheelWeights(template.PityPool, assets)
	if err != nil {
		return nil, err
	}
	template.byID = make(map[string]int, len(template.Milestones))
	for index, row := range template.Milestones {
		if !addTemplateID(template.byID, row.ID, index) || row.Draws <= 0 || !validTemplateDeltas(row.Rewards, assets) {
			return nil, fmt.Errorf("invalid wheel milestone %q: %w", row.ID, ErrInvalid)
		}
	}
	return &template, nil
}

func wheelWeights(pool []wheelPrize, assets AssetValidator) ([]int64, error) {
	prefix := make([]int64, len(pool))
	var total int64
	for index, row := range pool {
		if row.Weight <= 0 || row.Weight > math.MaxInt64-total || !validTemplateDeltas(row.Rewards, assets) {
			return nil, fmt.Errorf("invalid wheel prize %d: %w", index, ErrInvalid)
		}
		total += row.Weight
		prefix[index] = total
	}
	return prefix, nil
}

func (t *prizeWheel) Conditions() []ConditionExpr {
	if t.UnlockGate == nil {
		return nil
	}
	return []ConditionExpr{*t.UnlockGate}
}

func (t *prizeWheel) View(run *Run) (TemplateView, error) {
	state, err := loadWheelState(run)
	if err != nil {
		return TemplateView{}, err
	}
	details := wheelView{
		Draws: state.Draws, FreeRemaining: max(0, t.DailyFree-state.FreeUsed),
		Cost: t.Cost, Pool: t.Pool, PityPool: t.PityPool, Milestones: make([]wheelMilestoneView, 0, len(t.Milestones)),
	}
	if t.PityEvery > 0 {
		details.PityIn = t.PityEvery - state.Draws%t.PityEvery
	}
	unlocked := true
	if t.UnlockGate != nil {
		gate, err := run.Check(*t.UnlockGate)
		if err != nil {
			return TemplateView{}, err
		}
		details.UnlockGate, unlocked = &gate, gate.Met
	}
	view := TemplateView{}
	for _, milestone := range t.Milestones {
		claimed := state.Claimed[milestone.ID]
		claimable := !claimed && unlocked && state.Draws >= milestone.Draws
		if claimable {
			view.ClaimableCount++
		}
		details.Milestones = append(details.Milestones, wheelMilestoneView{wheelMilestone: milestone, Claimed: claimed, Claimable: claimable})
	}
	view.Data = details
	return view, nil
}

func (t *prizeWheel) Execute(run *Run, cmd Command) (TemplateResult, error) {
	if cmd.Action != "draw" && cmd.Action != "claim" {
		return TemplateResult{}, ErrInvalid
	}
	if t.UnlockGate != nil {
		gate, err := run.Check(*t.UnlockGate)
		if err != nil {
			return TemplateResult{}, err
		}
		if !gate.Met {
			return TemplateResult{}, ErrLocked
		}
	}
	state, err := loadWheelState(run)
	if err != nil {
		return TemplateResult{}, err
	}
	if cmd.Action == "draw" {
		quantity := cmd.Quantity
		if quantity == 0 {
			quantity = 1
		}
		if cmd.Key != "" || (quantity != 1 && quantity != 10) {
			return TemplateResult{}, ErrInvalid
		}
		return t.draw(run, state, quantity)
	}
	if cmd.Quantity != 0 {
		return TemplateResult{}, ErrInvalid
	}
	index, ok := t.byID[cmd.Key]
	if !ok {
		return TemplateResult{}, ErrNotFound
	}
	milestone := t.Milestones[index]
	if state.Claimed[milestone.ID] {
		return TemplateResult{}, ErrConflict
	}
	if state.Draws < milestone.Draws {
		return TemplateResult{}, ErrLocked
	}
	state.Claimed = markRewardClaimed(state.Claimed, milestone.ID)
	if err := run.Save(state); err != nil {
		return TemplateResult{}, err
	}
	return TemplateResult{Data: rewardClaim{ID: milestone.ID, Rewards: milestone.Rewards}, Grants: milestone.Rewards}, nil
}

func loadWheelState(run *Run) (wheelState, error) {
	var state wheelState
	if err := run.Load(&state); err != nil {
		return wheelState{}, err
	}
	day := businessDay(run.Now)
	if state.Day > day {
		return wheelState{}, ErrConflict
	}
	if state.Day != day {
		state.Day, state.FreeUsed = day, 0
	}
	return state, nil
}

func (t *prizeWheel) draw(run *Run, state wheelState, quantity int64) (TemplateResult, error) {
	if state.Draws > math.MaxInt64-quantity {
		return TemplateResult{}, ErrConflict
	}
	free := min(quantity, max(0, t.DailyFree-state.FreeUsed))
	paid := quantity - free
	result := TemplateResult{}
	if paid > 0 {
		if t.Cost.Amount > math.MaxInt64/paid {
			return TemplateResult{}, ErrInvalid
		}
		result.Costs = []inventory.Delta{{Asset: t.Cost.Asset, Amount: t.Cost.Amount * paid}}
	}
	state.FreeUsed += free
	outcomes := make([]wheelOutcome, 0, quantity)
	grantIndices := make(map[string]int, quantity)
	for range quantity {
		state.Draws++
		pity := t.PityEvery > 0 && state.Draws%t.PityEvery == 0
		pool, prefix := t.Pool, t.prefix
		if pity {
			pool, prefix = t.PityPool, t.pityPrefix
		}
		ticket, err := run.Random(prefix[len(prefix)-1])
		if err != nil {
			return TemplateResult{}, err
		}
		prize := pool[sort.Search(len(prefix), func(i int) bool { return ticket < prefix[i] })]
		for _, delta := range prize.Rewards {
			if index, ok := grantIndices[delta.Asset]; ok {
				if delta.Amount > math.MaxInt64-result.Grants[index].Amount {
					return TemplateResult{}, inventory.ErrOverflow
				}
				result.Grants[index].Amount += delta.Amount
				continue
			}
			grantIndices[delta.Asset] = len(result.Grants)
			result.Grants = append(result.Grants, delta)
		}
		outcomes = append(outcomes, wheelOutcome{Draw: state.Draws, Pity: pity, Rewards: prize.Rewards})
	}
	if len(result.Grants) > maxTemplateMovements {
		return TemplateResult{}, inventory.ErrOverflow
	}
	if err := run.Save(state); err != nil {
		return TemplateResult{}, err
	}
	result.Data = wheelDrawResult{Draws: state.Draws, FreeRemaining: max(0, t.DailyFree-state.FreeUsed), Outcomes: outcomes}
	return result, nil
}
