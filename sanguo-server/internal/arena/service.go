package arena

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type Service struct {
	rules           *Rules
	repo            Repository
	teams           TeamSnapshots
	accounts        AccountProgress
	assets          AssetLedger
	mailbox         Mailbox
	source          func() (string, *battle.RuleSet)
	now             func() time.Time
	events          model.EventRecorder
	friendMirror    func(context.Context, model.Role, int64) (model.Role, error)
	reportRetention time.Duration
	reportLimit     int
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service {
	s.events = events
	return s
}

func (s *Service) recordParticipation(ctx context.Context, role model.Role, requestID string, at time.Time, metric string, facts []model.ActivityFact) error {
	if s.events == nil {
		return nil
	}
	return s.events.RecordGameEvent(ctx, role, model.GameEvent{
		ID: model.EventKey("arena:"+metric, requestID), At: at,
		Progress:   []model.ProgressFact{{Metric: metric, Amount: 1}},
		Activities: facts,
	})
}

func NewService(rules *Rules, repo Repository, teams TeamSnapshots, accounts AccountProgress, assets AssetLedger, mailbox Mailbox,
	source func() (string, *battle.RuleSet), now func() time.Time) *Service {
	return &Service{rules: rules, repo: repo, teams: teams, accounts: accounts, assets: assets, mailbox: mailbox, source: source, now: now}
}

func (s *Service) Execute(ctx context.Context, role model.Role, cmd Command) (Result, error) {
	if role.RoleID <= 0 || role.ServerID <= 0 || role.OriginServerID <= 0 || cmd.Target < 0 || cmd.Target == role.RoleID {
		return Result{}, ErrInvalid
	}
	state, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return Result{}, err
	}
	if cmd.Action != "spar" && state.Level < s.rules.Level {
		return Result{}, ErrLocked
	}
	if cmd.Action == "status" {
		if cmd.Target != 0 {
			return Result{}, ErrInvalid
		}
		seat, present, err := s.repo.FindSeat(ctx, role.ServerID, role.RoleID)
		if err != nil {
			return Result{}, err
		}
		if !present {
			return Result{}, nil
		}
		return s.seatResult(seat, s.now()), nil
	}
	if !validArenaKey(cmd.RequestID) {
		return Result{}, ErrInvalid
	}
	payload, err := json.Marshal(cmd)
	if err != nil {
		return Result{}, err
	}
	hash := sha256.Sum256(payload)
	prior, exists, err := s.prior(ctx, role, cmd.RequestID, hash)
	if err != nil || exists {
		return prior, err
	}
	switch cmd.Action {
	case "enter":
		if cmd.Target != 0 {
			return Result{}, ErrInvalid
		}
		defense, err := s.teams.Defense(ctx, role, formation.Arena)
		if errors.Is(err, formation.ErrNotFound) {
			return Result{}, ErrLocked
		}
		if err != nil {
			return Result{}, err
		}
		units, err := defense.BattleUnits(0, 1)
		if err != nil {
			return Result{}, err
		}
		if len(units) < s.rules.defenseMin {
			return Result{}, ErrLocked
		}
		return s.ladderCommand(ctx, role, cmd, hash)
	case "refresh":
		if cmd.Target != 0 {
			return Result{}, ErrInvalid
		}
		return s.ladderCommand(ctx, role, cmd, hash)
	case "challenge":
		if cmd.Target <= 0 {
			return Result{}, ErrInvalid
		}
		return s.challenge(ctx, role, cmd, hash)
	case "practice":
		return s.practice(ctx, role, cmd, hash)
	case "spar":
		return s.spar(ctx, role, cmd, hash)
	default:
		return Result{}, ErrInvalid
	}
}

func validArenaKey(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ':' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func (s *Service) prior(ctx context.Context, role model.Role, key string, hash [32]byte) (Result, bool, error) {
	persisted, out, exists, err := s.repo.FindReceipt(ctx, role, key)
	if err == nil && exists && persisted != hash {
		return Result{}, false, ErrConflict
	}
	return out, exists, err
}

func (s *Service) ladderCommand(ctx context.Context, role model.Role, cmd Command, hash [32]byte) (Result, error) {
	var out Result
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		prior, exists, err := s.prior(ctx, role, cmd.RequestID, hash)
		if err != nil || exists {
			out = prior
			return err
		}
		now := s.now()
		create := int64(0)
		if cmd.Action == "enter" {
			create = now.UnixMilli()
		}
		ladder, found, err := s.repo.LockLadder(ctx, role.ServerID, create)
		if err != nil {
			return err
		}
		if !found {
			return ErrNotFound
		}
		if err := s.freezeDue(ctx, role.ServerID, ladder, now); err != nil {
			return err
		}
		seat, exists, err := s.repo.FindSeat(ctx, role.ServerID, role.RoleID)
		if err != nil {
			return err
		}
		switch cmd.Action {
		case "enter":
			if !exists {
				if ladder.Tail >= math.MaxInt32 {
					return ErrConflict
				}
				rank := ladder.Tail + 1
				seat = Seat{Role: role, Rank: rank, Best: rank, Revision: 1, Day: arenaDate(now)}
				if err := s.repo.InsertSeat(ctx, seat); err != nil {
					return err
				}
				if err := s.repo.SetTail(ctx, role.ServerID, rank); err != nil {
					return err
				}
				gold := s.rules.historyReward(0, rank)
				if err := s.creditHistory(ctx, role, cmd.RequestID, gold); err != nil {
					return err
				}
				out = s.seatResult(seat, now)
				out.HistoryGold = gold
			} else {
				out = s.seatResult(seat, now)
			}
		case "refresh":
			if !exists {
				return ErrNotFound
			}
			seat = refreshDay(seat, now)
			if seat.NextRefresh > now.UnixMilli() {
				return ErrRefresh
			}
			candidates, err := s.candidates(ctx, role.ServerID, seat.Rank, ladder.Tail)
			if err != nil {
				return err
			}
			seat.NextRefresh = now.Add(time.Duration(s.rules.Refresh) * time.Second).UnixMilli()
			if err := s.repo.SaveSeat(ctx, seat); err != nil {
				return err
			}
			out = s.seatResult(seat, now)
			out.Candidates = candidates
		}
		return s.repo.SaveReceipt(ctx, role, cmd.RequestID, hash, out)
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

func (s *Service) seatResult(seat Seat, now time.Time) Result {
	seat = refreshDay(seat, now)
	out := Result{Seat: &seat, Remaining: max(0, s.rules.Attempts-seat.Used)}
	if seat.NextRefresh > now.UnixMilli() {
		t := time.UnixMilli(seat.NextRefresh).UTC()
		out.RefreshAt = &t
	}
	return out
}

func (s *Service) candidates(ctx context.Context, server int64, rank, tail int) ([]Seat, error) {
	ranks := s.rules.candidateRanks(rank, tail)
	rows, err := s.repo.SeatsByRank(ctx, server, ranks)
	if err != nil {
		return nil, err
	}
	out := make([]Seat, 0, len(ranks))
	for _, want := range ranks {
		for _, candidate := range rows {
			if candidate.Rank == want {
				out = append(out, candidate)
				break
			}
		}
	}
	return out, nil
}

func (s *Service) creditHistory(ctx context.Context, role model.Role, requestID string, gold int64) error {
	if gold == 0 {
		return nil
	}
	return s.assets.ApplyWithReason(ctx, role, arenaLedgerKey("milestone", requestID), "arena.milestone", []inventory.Delta{{Asset: inventory.Gold, Amount: gold}})
}

func arenaLedgerKey(kind, key string) string {
	digest := sha256.Sum256([]byte(kind + "\x00" + key))
	return "arena:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func (s *Service) Settle(ctx context.Context, serverID int64, now time.Time) error {
	if serverID <= 0 {
		return ErrInvalid
	}
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		ladder, exists, err := s.repo.LockLadder(ctx, serverID, 0)
		if err != nil || !exists {
			return err
		}
		return s.freezeDue(ctx, serverID, ladder, now)
	})
	if err != nil {
		return err
	}
	pending, err := s.repo.PendingDays(ctx, serverID, 7)
	if err != nil {
		return err
	}
	for _, day := range pending {
		for _, row := range day.Rewards {
			key := arenaLedgerKey("day", fmt.Sprintf("%d", day.Day))
			if err := s.mailbox.EnqueueRanked(ctx, row.Role, key, "校场演武每日排名奖励", []inventory.Delta{{Asset: inventory.Gold, Amount: row.Gold}}); err != nil {
				return err
			}
		}
		if err := s.repo.MarkDelivered(ctx, serverID, day.Day); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) freezeDue(ctx context.Context, server int64, ladder Ladder, now time.Time) error {
	if ladder.Tail == 0 {
		return nil
	}
	due := s.rules.mostRecentCutoff(now)
	started := time.UnixMilli(ladder.StartedMS)
	if !started.Before(due) {
		return nil
	}
	latest, err := s.repo.LatestDay(ctx, server)
	if err != nil {
		return err
	}
	if latest >= arenaDate(due) {
		return nil
	}
	at := s.rules.cutoff(started)
	if !started.Before(at) {
		at = at.AddDate(0, 0, 1)
	}
	if latest != 0 {
		at = s.rules.cutoff(arenaUTCFromDate(latest)).AddDate(0, 0, 1)
	}
	rows, err := s.repo.TopSeats(ctx, server, s.rules.topRank)
	if err != nil {
		return err
	}
	rewards := make([]RewardRow, 0, len(rows))
	for _, row := range rows {
		if gold := s.rules.dailyReward(row.Rank); gold > 0 {
			rewards = append(rewards, RewardRow{Role: row.Role, Rank: row.Rank, Gold: gold})
		}
	}
	for !at.After(due) {
		if err := s.repo.SaveDay(ctx, server, DayRow{Day: arenaDate(at), Rewards: rewards}); err != nil {
			return err
		}
		at = at.AddDate(0, 0, 1)
	}
	return nil
}
