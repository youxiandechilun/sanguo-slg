package liveops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

type MergeIDGenerator interface{ Next() (int64, error) }
type MergeMailer interface {
	EnqueueMerge(context.Context, model.Role, string, string, []inventory.Delta) error
}

type MergeService struct {
	db          *sql.DB
	rules       *MergeRules
	ids         MergeIDGenerator
	mail        MergeMailer
	now         func() time.Time
	boundary    func(context.Context, int64, time.Time) error
	clearCities func(context.Context, int64, string, time.Time) error
	mergedBoard func(context.Context, int64, int64, time.Time) error
}

func NewMergeService(db *sql.DB, rules *MergeRules, ids MergeIDGenerator, mail MergeMailer, now func() time.Time) *MergeService {
	if now == nil {
		now = clock.Now
	}
	return &MergeService{db: db, rules: rules, ids: ids, mail: mail, now: now}
}

func (s *MergeService) WithBoundary(fn func(context.Context, int64, time.Time) error) *MergeService {
	s.boundary = fn
	return s
}
func (s *MergeService) WithCityClear(fn func(context.Context, int64, string, time.Time) error) *MergeService {
	s.clearCities = fn
	return s
}
func (s *MergeService) WithMergedBoard(fn func(context.Context, int64, int64, time.Time) error) *MergeService {
	s.mergedBoard = fn
	return s
}

func (s *MergeService) request(ctx context.Context, req MergeRequest, at time.Time) (MergeRequest, time.Time, [32]byte, mergeRecord, bool, error) {
	if !mergeKey(req.BatchID) {
		return req, time.Time{}, [32]byte{}, mergeRecord{}, false, ErrMergeInvalid
	}
	old, found, err := s.batch(ctx, req.BatchID, false)
	if err != nil {
		return req, time.Time{}, [32]byte{}, old, found, err
	}
	if found && req.WindowMonday == "" {
		req.WindowMonday = old.Plan.Request.WindowMonday
	}
	validated, monday, hash, err := s.rules.normalize(req, at)
	if err == nil && found && old.Hash != hash {
		err = ErrMergeConflict
	}
	return validated, monday, hash, old, found, err
}

func (s *MergeService) Preview(ctx context.Context, req MergeRequest) (MergePlan, error) {
	at := s.now()
	req, monday, _, old, found, err := s.request(ctx, req, at)
	if err != nil {
		return MergePlan{}, err
	}
	if found && old.Status == mergeCommitted {
		return old.Plan, nil
	}
	return s.buildPlan(ctx, req, monday, at, false)
}

func (s *MergeService) Prepare(ctx context.Context, req MergeRequest) (MergePlan, error) {
	at := s.now()
	req, monday, hash, old, found, err := s.request(ctx, req, at)
	if err != nil {
		return MergePlan{}, err
	}
	if found && old.Status != mergeAborted {
		return old.Plan, nil
	}
	if !at.Before(monday.Add(s.rules.until)) {
		return MergePlan{}, ErrMergeWindow
	}
	return s.prepare(ctx, req, monday, hash, at)
}

func (s *MergeService) prepare(ctx context.Context, req MergeRequest, monday time.Time, hash [32]byte, at time.Time) (MergePlan, error) {
	var result MergePlan
	err := dbtx.Within(ctx, s.db, func(tx context.Context) error {
		plan, err := s.buildPlan(tx, req, monday, at, true)
		if err != nil {
			return err
		}
		result = plan
		if len(plan.Blockers) > 0 {
			return ErrMergeIneligible
		}
		old, found, err := s.batch(tx, req.BatchID, true)
		if err != nil {
			return err
		}
		if found {
			if old.Hash != hash {
				return ErrMergeConflict
			}
			if old.Status != mergeAborted {
				result = old.Plan
				return nil
			}
		}
		if err := s.checkOverlap(tx, plan); err != nil {
			return err
		}
		if found {
			result.ID = old.Plan.ID
			return s.saveBatch(tx, mergeRecord{Plan: result, Hash: hash, Status: mergePlanned})
		}
		result.ID, err = s.ids.Next()
		if err != nil {
			return err
		}
		return s.createBatch(tx, mergeRecord{Plan: result, Hash: hash, Status: mergePlanned})
	})
	return result, err
}

func (s *MergeService) Apply(ctx context.Context, req MergeRequest) (MergePlan, error) {
	at := s.now()
	req, monday, hash, old, found, err := s.request(ctx, req, at)
	if err != nil {
		return MergePlan{}, err
	}
	if found && old.Status == mergeCommitted {
		return old.Plan, nil
	}
	if at.Before(monday.Add(s.rules.from)) || !at.Before(monday.Add(s.rules.until)) {
		return MergePlan{}, ErrMergeWindow
	}
	if s.mergedBoard == nil || s.mail == nil {
		return MergePlan{}, fmt.Errorf("merge board or mailbox adapter unavailable: %w", ErrMergeInvalid)
	}
	if !found || old.Status == mergeAborted {
		if _, err := s.prepare(ctx, req, monday, hash, at); err != nil {
			return MergePlan{}, err
		}
	}
	plan, err := s.freeze(ctx, req, hash, monday)
	if err != nil {
		return plan, err
	}
	if plan.Stage == "committed" {
		return plan, nil
	}
	if s.boundary != nil {
		for _, id := range req.Sources {
			if err := s.boundary(ctx, id, at); err != nil {
				return plan, s.abortAfter(ctx, req.BatchID, fmt.Errorf("settle source %d: %w", id, err))
			}
		}
	}
	plan, err = s.applyFrozen(ctx, req, hash)
	if err != nil {
		return plan, s.abortAfter(ctx, req.BatchID, err)
	}
	return plan, nil
}

func (s *MergeService) freeze(ctx context.Context, req MergeRequest, hash [32]byte, monday time.Time) (MergePlan, error) {
	var plan MergePlan
	err := dbtx.Within(ctx, s.db, func(tx context.Context) error {
		row, found, err := s.batch(tx, req.BatchID, true)
		if err != nil {
			return err
		}
		if !found || row.Hash != hash || row.Status == mergeAborted {
			return ErrMergeConflict
		}
		plan = row.Plan
		if row.Status == mergeCommitted || row.Status == mergeFrozen {
			return nil
		}
		at := s.now()
		if at.Before(plan.WindowFrom) || !at.Before(plan.WindowUntil) {
			return ErrMergeWindow
		}
		plan, err = s.buildPlan(tx, req, monday, at, true)
		if err != nil {
			return err
		}
		if len(plan.Blockers) > 0 {
			return ErrMergeIneligible
		}
		plan.ID, plan.Stage = row.Plan.ID, "frozen"
		if err := s.setMaintenance(tx, plan); err != nil {
			return err
		}
		return s.saveBatch(tx, mergeRecord{Plan: plan, Hash: hash, Status: mergeFrozen})
	})
	return plan, err
}

func (s *MergeService) applyFrozen(ctx context.Context, req MergeRequest, hash [32]byte) (MergePlan, error) {
	var plan MergePlan
	err := dbtx.Within(ctx, s.db, func(tx context.Context) error {
		batch, found, err := s.batch(tx, req.BatchID, true)
		if err != nil {
			return err
		}
		if !found || batch.Hash != hash || batch.Status != mergeFrozen && batch.Status != mergeCommitted {
			return ErrMergeConflict
		}
		plan = batch.Plan
		if batch.Status == mergeCommitted {
			return nil
		}
		at := s.now()
		if !at.Before(plan.WindowUntil) {
			return ErrMergeWindow
		}
		if err := s.lockPopulation(tx, plan); err != nil {
			return err
		}
		if err := s.ensureSettled(tx, plan); err != nil {
			return err
		}
		before, err := s.snapshot(tx, plan)
		if err != nil {
			return err
		}
		plan.Before = &before
		if s.clearCities != nil {
			for _, id := range req.Sources {
				if err := s.clearCities(tx, id, req.BatchID, at); err != nil {
					return fmt.Errorf("compensate sheji server %d: %w", id, err)
				}
			}
		}
		if err := s.ensureNeutral(tx, plan); err != nil {
			return err
		}
		plan.RenamedRoles, plan.RenamedLegions, err = s.moveNames(tx, plan)
		if err != nil {
			return err
		}
		if err := s.moveActiveState(tx, plan, at); err != nil {
			return err
		}
		plan.Archived, err = s.archive(tx, plan, at)
		if err != nil {
			return err
		}
		if err := s.rebuildArena(tx, plan, at); err != nil {
			return err
		}
		after, err := s.snapshot(tx, plan)
		if err != nil {
			return err
		}
		plan.After = &after
		if err := validateMergeSnapshot(before, after); err != nil {
			return err
		}
		at = s.now()
		if !at.Before(plan.WindowUntil) {
			return ErrMergeWindow
		}
		if err := s.mergedBoard(tx, req.Target, plan.ID, at); err != nil {
			return err
		}
		if err := s.switchRoutes(tx, plan); err != nil {
			return err
		}
		if !s.now().Before(plan.WindowUntil) {
			return ErrMergeWindow
		}
		plan.AppliedAt = &at
		plan.Stage = "committed"
		plan.ConfigVersion = s.rules.configVersion
		return s.saveBatch(tx, mergeRecord{Plan: plan, Hash: hash, Status: mergeCommitted})
	})
	return plan, err
}

func (s *MergeService) abortAfter(ctx context.Context, key string, cause error) error {
	recovery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	return errors.Join(cause, s.reopen(recovery, key, false))
}

func validateMergeSnapshot(before, after MergeSnapshot) error {
	if before.Hot+before.Cold != after.Hot+after.Cold || before.BeforeAssets() != after.BeforeAssets() || before.LedgerRows != after.LedgerRows || before.LedgerDelta != after.LedgerDelta || before.LedgerWatermark != after.LedgerWatermark || before.GrantedHistories != after.GrantedHistories || before.GeneralAudits != after.GeneralAudits || before.PaidOrders != after.PaidOrders || before.FrozenGold != after.FrozenGold || after.Mail < before.Mail || after.UnclaimedMail < before.UnclaimedMail || before.Legions != after.Legions || before.Members != after.Members {
		return ErrMergeReconcile
	}
	return nil
}

type mergeAssets struct {
	Wallet                                              [7]string
	Generals, Formations, Stacks, Overflow, LegacyItems int64
	StackUnits, OverflowUnits, LegacyUnits              string
}

func (m MergeSnapshot) BeforeAssets() mergeAssets {
	return mergeAssets{m.Wallet, m.Generals, m.Formations, m.Stacks, m.Overflow, m.LegacyItems, m.StackUnits, m.OverflowUnits, m.LegacyUnits}
}
