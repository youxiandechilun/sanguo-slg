package activity

import (
	"encoding/json"
	"fmt"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

const secondsPerDay = 24 * 60 * 60

type onlineTier struct {
	ID      string            `json:"id"`
	Seconds int64             `json:"seconds"`
	Rewards []inventory.Delta `json:"rewards"`
}

type onlineReward struct {
	MaxStepSeconds int64        `json:"max_step_seconds"`
	Tiers          []onlineTier `json:"tiers"`
	byID           map[string]int
}

type onlineState struct {
	Day     int64           `json:"day"`
	Anchor  time.Time       `json:"anchor"`
	Seconds int64           `json:"seconds"`
	Claimed map[string]bool `json:"claimed,omitempty"`
}

type onlineTierView struct {
	onlineTier
	Claimed   bool `json:"claimed"`
	Claimable bool `json:"claimable"`
}

type onlineView struct {
	Seconds        int64            `json:"seconds"`
	MaxStepSeconds int64            `json:"max_step_seconds"`
	Tiers          []onlineTierView `json:"tiers"`
}

type onlineHeartbeat struct {
	Seconds  int64 `json:"seconds"`
	Credited int64 `json:"credited_seconds"`
}

func decodeOnlineReward(raw json.RawMessage, assets AssetValidator) (Template, error) {
	var template onlineReward
	if err := decodeOptions(raw, &template); err != nil {
		return nil, err
	}
	if template.MaxStepSeconds <= 0 || template.MaxStepSeconds > secondsPerDay || len(template.Tiers) == 0 {
		return nil, fmt.Errorf("invalid online reward timing or tiers: %w", ErrInvalid)
	}
	template.byID = make(map[string]int, len(template.Tiers))
	for index, tier := range template.Tiers {
		if !addTemplateID(template.byID, tier.ID, index) || tier.Seconds <= 0 || tier.Seconds > secondsPerDay || !validTemplateDeltas(tier.Rewards, assets) {
			return nil, fmt.Errorf("invalid online reward tier %q: %w", tier.ID, ErrInvalid)
		}
	}
	return &template, nil
}

func (*onlineReward) Conditions() []ConditionExpr { return nil }

func (t *onlineReward) View(run *Run) (TemplateView, error) {
	state, err := loadOnlineState(run)
	if err != nil {
		return TemplateView{}, err
	}
	details := onlineView{Seconds: state.Seconds, MaxStepSeconds: t.MaxStepSeconds, Tiers: make([]onlineTierView, 0, len(t.Tiers))}
	view := TemplateView{}
	for _, tier := range t.Tiers {
		claimed := state.Claimed[tier.ID]
		claimable := !claimed && state.Seconds >= tier.Seconds
		if claimable {
			view.ClaimableCount++
		}
		details.Tiers = append(details.Tiers, onlineTierView{onlineTier: tier, Claimed: claimed, Claimable: claimable})
	}
	view.Data = details
	return view, nil
}

func (t *onlineReward) Execute(run *Run, cmd Command) (TemplateResult, error) {
	if cmd.Quantity != 0 {
		return TemplateResult{}, ErrInvalid
	}
	state, err := loadOnlineState(run)
	if err != nil {
		return TemplateResult{}, err
	}
	switch cmd.Action {
	case "heartbeat":
		if cmd.Key != "" {
			return TemplateResult{}, ErrInvalid
		}
		credited := t.creditHeartbeat(run, &state)
		if err := run.Save(state); err != nil {
			return TemplateResult{}, err
		}
		result := TemplateResult{Data: onlineHeartbeat{Seconds: state.Seconds, Credited: credited}}
		if credited > 0 {
			result.Facts = []model.ActivityFact{{Metric: "online_seconds", Amount: credited, Subject: cmd.ActivityID}}
		}
		return result, nil
	case "claim":
		index, ok := t.byID[cmd.Key]
		if !ok {
			return TemplateResult{}, ErrNotFound
		}
		tier := t.Tiers[index]
		if state.Claimed[tier.ID] {
			return TemplateResult{}, ErrConflict
		}
		if state.Seconds < tier.Seconds {
			return TemplateResult{}, ErrLocked
		}
		state.Claimed = markRewardClaimed(state.Claimed, tier.ID)
		if err := run.Save(state); err != nil {
			return TemplateResult{}, err
		}
		return TemplateResult{Data: rewardClaim{ID: tier.ID, Rewards: tier.Rewards}, Grants: tier.Rewards}, nil
	default:
		return TemplateResult{}, ErrInvalid
	}
}

func loadOnlineState(run *Run) (onlineState, error) {
	var state onlineState
	if err := run.Load(&state); err != nil {
		return onlineState{}, err
	}
	day := businessDay(run.Now)
	if state.Day > day {
		return onlineState{}, ErrConflict
	}
	if state.Day != day {
		state.Day, state.Seconds, state.Claimed = day, 0, nil
	}
	return state, nil
}

func (t *onlineReward) creditHeartbeat(run *Run, state *onlineState) int64 {
	if state.Anchor.IsZero() {
		state.Anchor = run.Now.UTC()
		return 0
	}
	start := state.Anchor
	if day := clock.DayStart(run.Now); start.Before(day) {
		start = day
	}
	if start.Before(run.CycleStart) {
		start = run.CycleStart
	}
	if run.Now.Before(start) {
		return 0
	}
	elapsed := run.Now.Sub(start)
	credited := min(int64(elapsed/time.Second), t.MaxStepSeconds)
	state.Seconds += credited
	if elapsed > time.Duration(t.MaxStepSeconds)*time.Second {
		state.Anchor = run.Now.UTC()
	} else {
		// Keep fractional seconds so rapid valid heartbeats cannot lose or duplicate time.
		state.Anchor = start.Add(time.Duration(credited) * time.Second).UTC()
	}
	return credited
}
