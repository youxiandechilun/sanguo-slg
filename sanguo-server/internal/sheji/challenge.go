package sheji

import (
	"context"
	"fmt"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
)

type captureAttempt struct {
	target, owned City
	attack        formation.Snapshot
	replay        battle.BattleReplay
}

func (s *Service) challenge(ctx context.Context, role model.Role, cmd Command, hash [32]byte, week int, at, opened time.Time) (Result, error) {
	target, err := s.repo.City(ctx, role.ServerID, cmd.City, false)
	if err != nil {
		return Result{}, err
	}
	if target.Version != *cmd.Version || target.Owner == role {
		return Result{}, ErrConflict
	}
	if at.Before(target.Shield) {
		return Result{}, ErrShield
	}
	old, err := s.owned(ctx, role)
	if err != nil {
		return Result{}, err
	}
	state, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return Result{}, err
	}
	orders, err := s.loadOrders(ctx, role, at, state.VIP)
	if err != nil {
		return Result{}, err
	}
	if orders.Quantity < s.orderCost(target, orders) {
		return Result{}, ErrOrders
	}
	attack, err := s.teams.Capture(ctx, role, formation.Sheji)
	if err != nil {
		return Result{}, err
	}
	replay, err := s.fight(ctx, target, attack, at, opened)
	if err != nil {
		return Result{}, err
	}
	attempt := captureAttempt{target: target, owned: old, attack: attack, replay: replay}
	return s.finishChallenge(ctx, role, cmd, hash, week, opened, attempt)
}

func (s *Service) orderCost(target City, orders Orders) int64 {
	if target.Owner.RoleID == 0 && target.Tier == "normal" && !orders.FreeNormalUsed {
		return s.rules.TrialCost
	}
	return s.rules.Cost
}

func orderedRoles(actor, other model.Role) [2]model.Role {
	if other.RoleID == 0 || actor.RoleID <= other.RoleID {
		return [2]model.Role{actor, other}
	}
	return [2]model.Role{other, actor}
}

func (s *Service) lockCaptureRoles(ctx context.Context, actor, defender model.Role) error {
	for _, role := range orderedRoles(actor, defender) {
		if role.RoleID == 0 {
			continue
		}
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
	}
	return nil
}

func sameOccupation(a, b City) bool {
	return a.ID == b.ID && a.Version == b.Version && a.Owner == b.Owner
}

func (s *Service) finishChallenge(ctx context.Context, role model.Role, cmd Command, hash [32]byte, week int, opened time.Time, attempt captureAttempt) (Result, error) {
	var out Result
	err := s.repo.Within(ctx, func(tx context.Context) error {
		currentWeek, err := s.repo.Season(tx, role.ServerID, shareSeason)
		if err != nil {
			return err
		}
		if err := s.lockCaptureRoles(tx, role, attempt.target.Owner); err != nil {
			return err
		}
		if past, found, err := s.prior(tx, role, cmd.RequestID, hash); err != nil || found {
			out = past
			return err
		}
		now := s.now().UTC().Truncate(time.Second)
		out = Result{Week: week, Replay: &attempt.replay, Outcome: "stale"}
		if currentWeek != week || s.rules.currentWeek(now) != week {
			return s.repo.PutReceipt(tx, role, cmd.RequestID, hash, out)
		}
		owned, err := s.owned(tx, role)
		if err != nil {
			return err
		}
		if !sameOccupation(owned, attempt.owned) {
			return s.repo.PutReceipt(tx, role, cmd.RequestID, hash, out)
		}
		var target City
		if owned.ID > 0 && owned.ID < cmd.City {
			owned, err = s.repo.City(tx, role.ServerID, owned.ID, true)
			if err != nil {
				return err
			}
		}
		target, err = s.repo.City(tx, role.ServerID, cmd.City, true)
		if err != nil {
			return err
		}
		if owned.ID > cmd.City {
			owned, err = s.repo.City(tx, role.ServerID, owned.ID, true)
			if err != nil {
				return err
			}
		}
		if !sameOccupation(target, attempt.target) || !sameOccupation(owned, attempt.owned) || now.Before(target.Shield) {
			view := s.view(target, now, opened)
			out.City = &view
			return s.repo.PutReceipt(tx, role, cmd.RequestID, hash, out)
		}
		state, err := s.accounts.Progress(tx, role)
		if err != nil {
			return err
		}
		if state.Level < s.rules.Level {
			return ErrLocked
		}
		orders, err := s.loadOrders(tx, role, now, state.VIP)
		if err != nil {
			return err
		}
		cost := s.orderCost(target, orders)
		if orders.Quantity < cost {
			return ErrOrders
		}
		orders.Quantity -= cost
		if orders.ResumeAt == 0 && orders.Quantity < s.rules.orderCap(state.VIP) {
			orders.ResumeAt = now.Unix()
		}
		trialTarget := target.Owner.RoleID == 0 && target.Tier == "normal"
		if trialTarget {
			orders.FreeNormalUsed = true
		}
		out.Orders, out.OrderCap, out.OrdersSpent = &orders, s.rules.orderCap(state.VIP), cost
		switch {
		case attempt.replay.WinnerSide == 0:
			out.Outcome = "win"
			target, err = s.captureCity(tx, role, owned, target, attempt.attack, week, now, opened, &out)
			if err != nil {
				return err
			}
			if trialTarget && !orders.TutorialFinished {
				_, err = s.accounts.RecordTutorialCity(tx, role, ledgerKey("tutorial:"+cmd.RequestID))
				if err != nil {
					return err
				}
				orders.TutorialFinished = true
			}
		case attempt.replay.ResultReason == "timeout_defender":
			out.Outcome = "timeout"
		default:
			out.Outcome = "loss"
		}
		if err := s.repo.PutOrders(tx, role, orders); err != nil {
			return err
		}
		if s.events != nil {
			event := model.GameEvent{ID: model.EventKey("sheji.attack", cmd.RequestID), At: now, Progress: []model.ProgressFact{{Metric: "city_attack", Amount: 1}}}
			var facts [4]model.ActivityFact
			event.Activities = attempt.replay.AppendActivityFacts(facts[:0], "sheji", 0, attempt.target.Owner.RoleID > 0, 0)
			if out.Outcome == "win" {
				event.Analytics.OccupiedCity = target.ID
			}
			if out.Outcome == "win" && target.Tier == "mythic" {
				event.Notice = &model.GameNotice{Kind: "city_mythic_taken", Subject: fmt.Sprintf("city:%d", target.ID), Text: "神话城易主", Entry: "sheji"}
			}
			if err := s.events.RecordGameEvent(tx, role, event); err != nil {
				return err
			}
		}
		view := s.view(target, now, opened)
		out.City = &view
		return s.repo.PutReceipt(tx, role, cmd.RequestID, hash, out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

func (s *Service) captureCity(ctx context.Context, role model.Role, owned, target City, attack formation.Snapshot,
	week int, now, opened time.Time, out *Result) (City, error) {
	if owned.ID > 0 {
		gains, err := s.settleCity(ctx, &owned, week, now, opened, false)
		if err != nil {
			return City{}, err
		}
		out.Rewards = gains
		revision, err := s.nextVersion()
		if err != nil {
			return City{}, err
		}
		if err := s.repo.PutCity(ctx, role.ServerID, City{ID: owned.ID, Tier: owned.Tier, ScoreRate: owned.ScoreRate, Version: revision}); err != nil {
			return City{}, err
		}
	}
	if target.Owner.RoleID > 0 {
		if _, err := s.settleCity(ctx, &target, week, now, opened, false); err != nil {
			return City{}, err
		}
	}
	rule := s.rules.cities[target.ID-1]
	version, err := s.nextVersion()
	if err != nil {
		return City{}, err
	}
	fresh := City{ID: target.ID, Tier: target.Tier, Owner: role, Version: version, Occupied: now, LastPaid: now,
		Shield: now.Add(rule.Shield), ScoreRate: int64(rule.Score), Defense: &attack}
	if rule.Fatigue > 0 {
		fresh.Fatigue = now.Add(rule.Fatigue)
		if snapshotHasStratagem(attack, s.rules.FatigueStratagem) {
			fresh.Fatigue = fresh.Fatigue.Add(time.Duration(s.rules.FatigueExtra) * time.Hour)
		}
	}
	if err := s.repo.PutCity(ctx, role.ServerID, fresh); err != nil {
		return City{}, fmt.Errorf("put sheji owner: %w", err)
	}
	return fresh, nil
}
