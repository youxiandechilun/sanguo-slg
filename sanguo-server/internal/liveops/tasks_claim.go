package liveops

import (
	"context"
	"math"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type taskAward struct {
	key    string
	grants []inventory.Delta
}

func (s *TaskService) Claim(ctx context.Context, role model.Role, claim TaskClaim) (TaskClaimResult, error) {
	if !taskRole(role) || !taskKey(claim.RequestID, 64) || !taskKey(claim.Key, 80) || claim.Day < 0 {
		return TaskClaimResult{}, ErrTaskInvalid
	}
	hash, err := hashTaskPayload(claim)
	if err != nil {
		return TaskClaimResult{}, err
	}
	var result TaskClaimResult
	err = s.repo.WithTaskRole(ctx, role, func(tx context.Context, created time.Time) error {
		previous, past, found, err := s.repo.TaskReceipt(tx, role, claim.RequestID)
		if err != nil {
			return err
		}
		if found {
			if previous != hash {
				return ErrTaskConflict
			}
			result = past
			return nil
		}
		result, err = s.claimNew(tx, role, created, claim)
		if err != nil {
			return err
		}
		return s.repo.PutTaskReceipt(tx, role, claim.RequestID, hash, result)
	})
	if err != nil {
		return TaskClaimResult{}, err
	}
	return result, nil
}

func (s *TaskService) claimNew(ctx context.Context, role model.Role, created time.Time, claim TaskClaim) (TaskClaimResult, error) {
	now := s.now()
	date, relative := businessDate(now), taskLocalDay(created, now)
	profile, err := s.profile(ctx, role, created)
	if err != nil {
		return TaskClaimResult{}, err
	}
	day, err := s.day(ctx, role, date)
	if err != nil {
		return TaskClaimResult{}, err
	}
	current, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return TaskClaimResult{}, err
	}
	s.observeAccount(&profile, current, now)
	if _, err := s.backfill(ctx, role, &profile, now); err != nil {
		return TaskClaimResult{}, err
	}
	late, err := s.closeOpening(&profile, now)
	if err != nil {
		return TaskClaimResult{}, err
	}
	if claim.Scope != TaskDailyChest && claim.Day != 0 {
		return TaskClaimResult{}, ErrTaskInvalid
	}
	result := TaskClaimResult{Scope: claim.Scope, Key: claim.Key}
	awards, period, err := s.claimPlan(&profile, &day, claim, date, relative, businessDate(created))
	if err != nil {
		return TaskClaimResult{}, err
	}
	if claim.Scope == TaskDailyChest {
		result.Day = date
	}
	if len(awards) == 0 {
		result.Already = true
	} else if claim.Scope == TaskDailyChest {
		s.observe(&profile, "claimed_activity_chests", 1, false, !profile.Closed && now.Unix() < profile.EndUnix)
		if err := s.repo.PutTaskDay(ctx, role, date, day); err != nil {
			return TaskClaimResult{}, err
		}
	}
	s.rules.refreshBadges(&profile, day, relative, false)
	// Save completion first so a nested event triggered by granting an asset
	// sees the settled task. Both writes stay in the same role transaction.
	if err := s.repo.PutTaskProfile(ctx, role, profile); err != nil {
		return TaskClaimResult{}, err
	}
	for _, award := range awards {
		key := taskLedgerKey(claim.Scope, award.key, period)
		if err := s.assets.ApplyWithReason(ctx, role, key, "liveops.tasks."+claim.Scope, award.grants); err != nil {
			return TaskClaimResult{}, err
		}
		result.Claims = append(result.Claims, award.key)
		result.Grants, err = mergeTaskGrants(result.Grants, award.grants)
		if err != nil {
			return TaskClaimResult{}, err
		}
	}
	if err := s.sendLate(ctx, role, created, late); err != nil {
		return TaskClaimResult{}, err
	}
	return result, nil
}

func mergeTaskGrants(existing, add []inventory.Delta) ([]inventory.Delta, error) {
	for _, grant := range add {
		found := false
		for i, row := range existing {
			if row.Asset != grant.Asset {
				continue
			}
			if row.Amount > math.MaxInt64-grant.Amount {
				return nil, ErrTaskInvalid
			}
			existing[i].Amount += grant.Amount
			found = true
			break
		}
		if !found {
			existing = append(existing, grant)
		}
	}
	return existing, nil
}

func (s *TaskService) claimPlan(p *taskProfile, d *taskDaily, claim TaskClaim, date, openingDay, born int) ([]taskAward, int, error) {
	switch claim.Scope {
	case TaskDailyChest:
		if claim.Day != 0 && claim.Day != date {
			return nil, 0, ErrTaskLocked
		}
		n, err := strconv.Atoi(claim.Key)
		if err != nil || taskNumber(n) != claim.Key {
			return nil, 0, ErrTaskInvalid
		}
		for _, chest := range s.rules.Chests {
			if chest.Points != n {
				continue
			}
			if d.Claimed[claim.Key] {
				return nil, date, nil
			}
			if d.Points < n {
				return nil, 0, ErrTaskLocked
			}
			d.Claimed[claim.Key] = true
			return []taskAward{{claim.Key, chest.Grants}}, date, nil
		}
	case TaskOpeningGoal:
		goal, ok := s.rules.goals[claim.Key]
		if !ok {
			return nil, 0, ErrTaskNotFound
		}
		if p.Claimed[claim.Key] {
			return nil, born, nil
		}
		if p.Closed || openingDay < goal.OpensDay || p.Opening[goal.Metric] < goal.Target {
			return nil, 0, ErrTaskLocked
		}
		p.Claimed[claim.Key] = true
		p.OpeningCount++
		s.rules.goalBadges(p, goal.Metric)
		return []taskAward{{claim.Key, goal.Grants}}, born, nil
	case TaskOpeningMilestone:
		n, err := strconv.Atoi(claim.Key)
		if err != nil || taskNumber(n) != claim.Key {
			return nil, 0, ErrTaskInvalid
		}
		for _, reward := range s.rules.Milestones {
			if reward.Completed != n {
				continue
			}
			key := openingPrizeKey(n)
			if p.Claimed[key] {
				return nil, born, nil
			}
			if p.Closed || openingDay < 1 || p.OpeningCount < n {
				return nil, 0, ErrTaskLocked
			}
			p.Claimed[key] = true
			return []taskAward{{claim.Key, reward.Grants}}, born, nil
		}
	case TaskAchievement:
		goal, ok := s.rules.achievements[claim.Key]
		if !ok {
			return nil, 0, ErrTaskNotFound
		}
		if p.Life[goal.Metric] < goal.Target {
			return nil, 0, ErrTaskLocked
		}
		earned := make([]taskAward, 0, len(s.rules.achByMetric[goal.Metric]))
		for _, row := range s.rules.achByMetric[goal.Metric] {
			if row.Target > goal.Target || p.Claimed[row.ID] {
				continue
			}
			p.Claimed[row.ID] = true
			earned = append(earned, taskAward{row.ID, row.Grants})
		}
		s.rules.goalBadges(p, goal.Metric)
		return earned, 0, nil
	default:
		return nil, 0, ErrTaskInvalid
	}
	return nil, 0, ErrTaskNotFound
}
