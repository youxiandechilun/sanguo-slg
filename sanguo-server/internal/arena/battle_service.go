package arena

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"slices"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/model"
)

type challengeTicket struct {
	Started            time.Time
	Attacker, Defender Seat
}

func (s *Service) challenge(ctx context.Context, role model.Role, cmd Command, hash [32]byte) (Result, error) {
	ticket, err := s.ticket(ctx, role, cmd.Target)
	if err != nil {
		return s.failedChallenge(ctx, role, cmd, hash, err)
	}
	fight, err := s.fight(ctx, role, ticket.Defender.Role, false)
	if err != nil {
		return s.failedChallenge(ctx, role, cmd, hash, err)
	}
	var out Result
	err = s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		prior, exists, err := s.prior(ctx, role, cmd.RequestID, hash)
		if err != nil || exists {
			out = prior
			return err
		}
		now := s.now()
		ladder, found, err := s.repo.LockLadder(ctx, role.ServerID, 0)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		if err := s.freezeDue(ctx, role.ServerID, ladder, now); err != nil {
			return err
		}
		attacker, okA, err := s.repo.FindSeat(ctx, role.ServerID, role.RoleID)
		if err != nil {
			return err
		}
		defender, okD, err := s.repo.FindSeat(ctx, role.ServerID, cmd.Target)
		if err != nil {
			return err
		}
		if !okA {
			return ErrNotFound
		}
		attacker = refreshDay(attacker, now)
		stale := !okD || attacker.Revision != ticket.Attacker.Revision || defender.Revision != ticket.Defender.Revision ||
			s.rules.mostRecentCutoff(ticket.Started) != s.rules.mostRecentCutoff(now) || arenaDate(ticket.Started) != arenaDate(now)
		if stale {
			out = s.seatResult(attacker, now)
			out.Stale = true
			out.Replay, out.Presentation = fight.Replay, fight.Presentation
			return s.repo.SaveReceipt(ctx, role, cmd.RequestID, hash, out)
		}
		if attacker.Used >= s.rules.Attempts {
			return ErrAttempts
		}
		attacker.Used++
		var gold int64
		if fight.Replay.WinnerSide == 0 && attacker.Rank > defender.Rank {
			attacker.Rank, defender.Rank = defender.Rank, attacker.Rank
			gold = s.rules.historyReward(attacker.Best, attacker.Rank)
			attacker.Best = min(attacker.Best, attacker.Rank)
			attacker.Revision++
			defender.Revision++
			if err := s.repo.SwapSeats(ctx, attacker, defender); err != nil {
				return err
			}
			if err := s.creditHistory(ctx, role, cmd.RequestID, gold); err != nil {
				return err
			}
		} else if err := s.repo.SaveSeat(ctx, attacker); err != nil {
			return err
		}
		out = s.seatResult(attacker, now)
		out.Replay, out.Presentation, out.HistoryGold = fight.Replay, fight.Presentation, gold
		var activity [4]model.ActivityFact
		facts := fight.Replay.AppendActivityFacts(activity[:0], "arena", 0, true, 0)
		if err := s.recordParticipation(ctx, role, cmd.RequestID, now, "arena_challenge", facts); err != nil {
			return err
		}
		return s.repo.SaveReceipt(ctx, role, cmd.RequestID, hash, out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

func (s *Service) failedChallenge(ctx context.Context, role model.Role, cmd Command, hash [32]byte, failure error) (Result, error) {
	prior, exists, err := s.prior(ctx, role, cmd.RequestID, hash)
	if err != nil || exists {
		return prior, err
	}
	return Result{}, failure
}

func (s *Service) ticket(ctx context.Context, role model.Role, target int64) (challengeTicket, error) {
	var out challengeTicket
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		out.Started = s.now()
		ladder, exists, err := s.repo.LockLadder(ctx, role.ServerID, 0)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		a, exists, err := s.repo.FindSeat(ctx, role.ServerID, role.RoleID)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		a = refreshDay(a, out.Started)
		if a.Used >= s.rules.Attempts {
			return ErrAttempts
		}
		options, err := s.candidates(ctx, role.ServerID, a.Rank, ladder.Tail)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(options, func(row Seat) bool { return row.RoleID == target })
		if at < 0 {
			return ErrLocked
		}
		out.Attacker, out.Defender = a, options[at]
		return nil
	})
	return out, err
}

func (s *Service) practice(ctx context.Context, role model.Role, cmd Command, hash [32]byte) (Result, error) {
	var target model.Role
	if cmd.Target != 0 {
		seat, ok, err := s.repo.FindSeat(ctx, role.ServerID, cmd.Target)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			return Result{}, ErrNotFound
		}
		target = seat.Role
	}
	out, err := s.fight(ctx, role, target, true)
	if err != nil {
		return Result{}, err
	}
	err = s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		prior, exists, err := s.prior(ctx, role, cmd.RequestID, hash)
		if err != nil || exists {
			out = prior
			return err
		}
		if err := s.recordParticipation(ctx, role, cmd.RequestID, s.now(), "arena_unranked_drill_completed", nil); err != nil {
			return err
		}
		return s.repo.SaveReceipt(ctx, role, cmd.RequestID, hash, out)
	})
	return out, err
}

func (s *Service) fight(ctx context.Context, role, opponent model.Role, practice bool) (Result, error) {
	version, rules := s.source()
	if rules == nil {
		return Result{}, ErrConflict
	}
	draft, err := s.teams.Capture(ctx, role, formation.Arena)
	if practice && (errors.Is(err, formation.ErrNotReady) || errors.Is(err, formation.ErrNotFound)) {
		draft, err = s.teams.Capture(ctx, role, formation.PVE)
		if errors.Is(err, formation.ErrNotFound) {
			return Result{}, ErrLocked
		}
	}
	if err != nil {
		return Result{}, err
	}
	units, err := draft.BattleUnits(0, 0)
	if err != nil {
		return Result{}, err
	}
	if practice && len(units) < s.rules.Practice.Minimum {
		return Result{}, ErrLocked
	}
	defense := draft
	if opponent.RoleID != 0 {
		defense, err = s.teams.Defense(ctx, opponent, formation.Arena)
		if err != nil {
			return Result{}, err
		}
	}
	other, err := defense.BattleUnits(0, 1)
	if err != nil {
		return Result{}, err
	}
	if opponent.RoleID != 0 && len(other) < s.rules.defenseMin {
		return Result{}, ErrLocked
	}
	if version != "" && (draft.Source.CatalogVersion != version || defense.Source.CatalogVersion != version) {
		return Result{}, ErrConflict
	}
	if opponent.RoleID == 0 {
		for i := range other {
			other[i].UnitID = "arena-practice:" + other[i].UnitID
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Result{}, err
	}
	request := battle.BattleRequest{
		Seed: int64(binary.LittleEndian.Uint64(nonce[:])), SceneType: "arena", Attackers: units, Defenders: other,
	}
	replay := battle.SimulateWithRules(request, rules)
	return Result{Practice: practice, Replay: &replay, Presentation: request.Presentation(version)}, nil
}
