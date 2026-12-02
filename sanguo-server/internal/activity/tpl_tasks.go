package activity

import (
	"encoding/json"
	"fmt"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

const maxTemplateMovements = 256 // inventory.ApplyWithReason movement limit

// RegisterBuiltins installs the four templates available to the game server.
func RegisterBuiltins(registry *TemplateRegistry) error {
	for _, template := range [...]struct {
		name   string
		decode TemplateDecoder
	}{
		{"task_ladder", decodeTaskLadder},
		{"online_reward", decodeOnlineReward},
		{"wheel", decodeWheel},
		{"exchange_shop", decodeExchangeShop},
	} {
		if err := registry.Register(template.name, template.decode); err != nil {
			return err
		}
	}
	return nil
}

type ladderTask struct {
	ID        string            `json:"id"`
	Condition ConditionExpr     `json:"condition"`
	Rewards   []inventory.Delta `json:"rewards"`
}

type taskLadder struct {
	Tasks  []ladderTask `json:"tasks"`
	SignIn bool         `json:"sign_in,omitempty"`
	byID   map[string]int
}

type ladderState struct {
	LastSignIn int64           `json:"last_sign_in,omitempty"`
	Claimed    map[string]bool `json:"claimed,omitempty"`
}

type ladderTaskView struct {
	ID        string            `json:"id"`
	Condition ConditionResult   `json:"condition"`
	Rewards   []inventory.Delta `json:"rewards"`
	Claimed   bool              `json:"claimed"`
}

type ladderView struct {
	Tasks       []ladderTaskView `json:"tasks"`
	SignIn      bool             `json:"sign_in"`
	SignedToday bool             `json:"signed_today"`
}

type rewardClaim struct {
	ID      string            `json:"id"`
	Rewards []inventory.Delta `json:"rewards"`
}

func decodeTaskLadder(raw json.RawMessage, assets AssetValidator) (Template, error) {
	var template taskLadder
	if err := decodeOptions(raw, &template); err != nil {
		return nil, err
	}
	if len(template.Tasks) == 0 && !template.SignIn {
		return nil, fmt.Errorf("task ladder requires tasks or sign-in: %w", ErrInvalid)
	}
	template.byID = make(map[string]int, len(template.Tasks))
	for index, task := range template.Tasks {
		if !addTemplateID(template.byID, task.ID, index) || !validTemplateDeltas(task.Rewards, assets) {
			return nil, fmt.Errorf("invalid activity task %q: %w", task.ID, ErrInvalid)
		}
	}
	return &template, nil
}

func (t *taskLadder) Conditions() []ConditionExpr {
	conditions := make([]ConditionExpr, 0, len(t.Tasks))
	for _, task := range t.Tasks {
		conditions = append(conditions, task.Condition)
	}
	return conditions
}

func (t *taskLadder) View(run *Run) (TemplateView, error) {
	var state ladderState
	if err := run.Load(&state); err != nil {
		return TemplateView{}, err
	}
	details := ladderView{
		Tasks: make([]ladderTaskView, 0, len(t.Tasks)), SignIn: t.SignIn,
		SignedToday: t.SignIn && state.LastSignIn == businessDay(run.Now),
	}
	view := TemplateView{}
	for _, task := range t.Tasks {
		condition, err := run.Check(task.Condition)
		if err != nil {
			return TemplateView{}, err
		}
		claimed := state.Claimed[task.ID]
		if condition.Met && !claimed {
			view.ClaimableCount++
		}
		details.Tasks = append(details.Tasks, ladderTaskView{ID: task.ID, Condition: condition, Rewards: task.Rewards, Claimed: claimed})
	}
	view.Data = details
	return view, nil
}

func (t *taskLadder) Execute(run *Run, cmd Command) (TemplateResult, error) {
	var state ladderState
	if err := run.Load(&state); err != nil {
		return TemplateResult{}, err
	}
	switch cmd.Action {
	case "check_in":
		if cmd.Key != "" || cmd.Quantity != 0 || !t.SignIn {
			return TemplateResult{}, ErrInvalid
		}
		day := businessDay(run.Now)
		if state.LastSignIn != 0 && state.LastSignIn >= day {
			return TemplateResult{}, ErrConflict
		}
		state.LastSignIn = day
		if err := run.Save(state); err != nil {
			return TemplateResult{}, err
		}
		return TemplateResult{
			Data: struct {
				SignedToday bool `json:"signed_today"`
			}{SignedToday: true},
			Facts: []model.ActivityFact{{Metric: "sign_in", Amount: 1, Subject: cmd.ActivityID}},
		}, nil
	case "claim":
		if cmd.Quantity != 0 {
			return TemplateResult{}, ErrInvalid
		}
		index, ok := t.byID[cmd.Key]
		if !ok {
			return TemplateResult{}, ErrNotFound
		}
		task := &t.Tasks[index]
		if state.Claimed[task.ID] {
			return TemplateResult{}, ErrConflict
		}
		condition, err := run.Check(task.Condition)
		if err != nil {
			return TemplateResult{}, err
		}
		if !condition.Met {
			return TemplateResult{}, ErrLocked
		}
		state.Claimed = markRewardClaimed(state.Claimed, task.ID)
		if err := run.Save(state); err != nil {
			return TemplateResult{}, err
		}
		return TemplateResult{Data: rewardClaim{ID: task.ID, Rewards: task.Rewards}, Grants: task.Rewards}, nil
	default:
		return TemplateResult{}, ErrInvalid
	}
}

func markRewardClaimed(claimed map[string]bool, id string) map[string]bool {
	if claimed == nil {
		claimed = make(map[string]bool)
	}
	claimed[id] = true
	return claimed
}

func addTemplateID(ids map[string]int, id string, index int) bool {
	if _, exists := ids[id]; exists || !validKey(id) {
		return false
	}
	ids[id] = index
	return true
}

func validTemplateDeltas(deltas []inventory.Delta, assets AssetValidator) bool {
	if len(deltas) == 0 || len(deltas) > maxTemplateMovements || assets == nil {
		return false
	}
	for _, delta := range deltas {
		if delta.Amount <= 0 || !assets(delta.Asset) {
			return false
		}
	}
	return true
}
