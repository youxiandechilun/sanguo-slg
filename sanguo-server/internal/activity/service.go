package activity

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type Service struct {
	catalog    atomic.Pointer[Catalog]
	reloadMu   sync.Mutex
	knownRules map[string][32]byte
	repo       Repository
	assets     AssetLedger
	now        func() time.Time
	random     func(int64) (int64, error)
}

func NewService(catalog *Catalog, repo Repository, assets AssetLedger, now func() time.Time) *Service {
	if now == nil {
		now = clock.Now
	}
	service := &Service{repo: repo, assets: assets, now: now, random: randomIndex, knownRules: maps.Clone(catalog.rules)}
	service.catalog.Store(catalog)
	return service
}

func validRole(role model.Role) bool {
	return role.ServerID > 0 && role.OriginServerID > 0 && role.RoleID > 0
}

func (s *Service) List(ctx context.Context, role model.Role) (ListResult, error) {
	if !validRole(role) {
		return ListResult{}, ErrInvalid
	}
	catalog := s.catalog.Load()
	out := ListResult{Activities: make([]ActivityView, 0, len(catalog.activities))}
	if len(catalog.activities) == 0 {
		return out, nil
	}
	err := s.repo.WithRole(ctx, role, func(ctx context.Context, opened time.Time) error {
		now := s.now()
		type openActivity struct {
			activity compiledActivity
			window   Window
		}
		open := make([]openActivity, 0, len(catalog.activities))
		keys := make([]stateKey, 0, len(catalog.activities))
		for _, def := range catalog.activities {
			if window, ok := def.def.Cycle.window(now, opened); ok {
				open = append(open, openActivity{def, window})
				keys = append(keys, stateKey{def.def.ID, window.Key})
			}
		}
		states, err := s.repo.LoadStates(ctx, role, keys)
		if err != nil {
			return err
		}
		eval := evaluation{ctx: ctx, role: role, registry: &catalog.states}
		for i, entry := range open {
			state := states[keys[i]]
			run := Run{Now: now, CycleStart: entry.window.Start, state: &state, eval: &eval, random: s.random}
			view, err := s.view(entry.activity, entry.window, &run)
			if err != nil {
				return err
			}
			out.Activities = append(out.Activities, view)
			out.ClaimableCount += view.ClaimableCount
		}
		return nil
	})
	return out, err
}

func (s *Service) view(activity compiledActivity, window Window, run *Run) (ActivityView, error) {
	out := ActivityView{ID: activity.def.ID, Name: activity.def.Name, Template: activity.def.Type, Window: window}
	if activity.def.Gate != nil {
		gate, err := run.Check(*activity.def.Gate)
		if err != nil {
			return ActivityView{}, err
		}
		out.Gate = &gate
	}
	tpl, err := activity.template.View(run)
	if err != nil {
		return ActivityView{}, err
	}
	out.Data = tpl.Data
	if out.Gate == nil || out.Gate.Met {
		out.ClaimableCount = tpl.ClaimableCount
	}
	return out, nil
}

func (s *Service) Receipt(ctx context.Context, role model.Role, requestID string) (ActionResult, error) {
	if !validRole(role) || !validKey(requestID) {
		return ActionResult{}, ErrInvalid
	}
	var out ActionResult
	err := s.repo.WithRole(ctx, role, func(tx context.Context, _ time.Time) error {
		entry, found, err := s.repo.ActionReceipt(tx, role, requestID)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		out = entry.Result
		return nil
	})
	return out, err
}

func (s *Service) Execute(ctx context.Context, role model.Role, cmd Command) (ActionResult, error) {
	if !validRole(role) || !validKey(cmd.RequestID) || !validKey(cmd.ActivityID) || !validKey(cmd.Action) ||
		cmd.Action == "list" || cmd.Action == "receipt" || cmd.Key != "" && !validKey(cmd.Key) || cmd.Quantity < 0 {
		return ActionResult{}, ErrInvalid
	}
	fingerprint, err := digestJSON(cmd)
	if err != nil {
		return ActionResult{}, err
	}
	catalog := s.catalog.Load()
	ctx = context.WithValue(ctx, activityCatalogKey{}, catalog)
	var out ActionResult
	err = s.repo.WithRole(ctx, role, func(tx context.Context, opened time.Time) error {
		entry, exists, err := s.repo.ActionReceipt(tx, role, cmd.RequestID)
		if err != nil {
			return err
		}
		if exists {
			if entry.Digest != fingerprint {
				return ErrConflict
			}
			out = entry.Result
			return nil
		}
		index, exists := catalog.byID[cmd.ActivityID]
		if !exists {
			return ErrNotFound
		}
		activity := catalog.activities[index]
		now := s.now()
		window, open := activity.def.Cycle.window(now, opened)
		if !open {
			return ErrLocked
		}
		out, err = s.executeNew(tx, role, catalog, activity, window, cmd, now)
		if err != nil {
			return err
		}
		return s.repo.SaveActionReceipt(tx, role, actionReceipt{fingerprint, out}, now)
	})
	return out, err
}

type activityCatalogKey struct{}

func (s *Service) executeNew(ctx context.Context, role model.Role, catalog *Catalog, activity compiledActivity, window Window, cmd Command, now time.Time) (ActionResult, error) {
	key := stateKey{activity.def.ID, window.Key}
	states, err := s.repo.LoadStates(ctx, role, []stateKey{key})
	if err != nil {
		return ActionResult{}, err
	}
	state := states[key]
	eval := evaluation{ctx: ctx, role: role, registry: &catalog.states}
	run := Run{Now: now, CycleStart: window.Start, state: &state, eval: &eval, random: s.random}
	if activity.def.Gate != nil {
		gate, err := run.Check(*activity.def.Gate)
		if err != nil {
			return ActionResult{}, err
		}
		if !gate.Met {
			return ActionResult{}, ErrLocked
		}
	}
	out, err := activity.template.Execute(&run, cmd)
	if err != nil {
		return ActionResult{}, err
	}
	data, err := json.Marshal(out.Data)
	if err != nil {
		return ActionResult{}, err
	}
	// Record the template state before inventory emits facts. A listener can
	// update this same activity within the same database transaction.
	states[key] = state
	if err := s.repo.SaveStates(ctx, role, states, now); err != nil {
		return ActionResult{}, err
	}
	if err := s.applyAssets(ctx, role, cmd.RequestID, out); err != nil {
		return ActionResult{}, err
	}
	if len(out.Facts) != 0 {
		if err := s.record(ctx, role, model.EventKey("activity.action", cmd.RequestID), now, now, out.Facts); err != nil {
			return ActionResult{}, err
		}
	}
	return ActionResult{RequestID: cmd.RequestID, ActivityID: cmd.ActivityID, Action: cmd.Action, CycleKey: window.Key, Data: data}, nil
}

func (s *Service) applyAssets(ctx context.Context, role model.Role, requestID string, out TemplateResult) error {
	if len(out.Costs) > 0 {
		costs := make([]inventory.Delta, len(out.Costs))
		for i, row := range out.Costs {
			if row.Amount <= 0 {
				return fmt.Errorf("invalid activity cost: %w", ErrInvalid)
			}
			costs[i] = inventory.Delta{Asset: row.Asset, Amount: -row.Amount}
		}
		if err := s.assets.ApplyWithReason(ctx, role, model.EventKey("activity.cost", requestID), "activity.cost", costs); err != nil {
			return err
		}
	}
	if len(out.Grants) > 0 {
		for _, row := range out.Grants {
			if row.Amount <= 0 {
				return fmt.Errorf("invalid activity reward: %w", ErrInvalid)
			}
		}
		return s.assets.ApplyWithReason(ctx, role, model.EventKey("activity.reward", requestID), "activity.reward", out.Grants)
	}
	return nil
}

func digestJSON(value any) ([32]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}
