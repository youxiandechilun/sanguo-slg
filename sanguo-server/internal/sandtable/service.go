package sandtable

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamedata"
)

type AccountReader interface {
	Progress(context.Context, model.Role) (account.State, error)
}
type FormationReader interface {
	Capture(context.Context, model.Role, formation.Mode) (formation.Snapshot, error)
}
type AssetLedger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}
type Mailer interface {
	Enqueue(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
}
type BattleCatalog func() (gamedata.BattleTables, map[int]gamedata.GeneralCfg)

type Service struct {
	rules          *Rules
	repo           Repository
	accounts       AccountReader
	formations     FormationReader
	assets         AssetLedger
	mail           Mailer
	catalog        BattleCatalog
	now            func() time.Time
	events         model.EventRecorder
	worldAnalytics model.WorldFactSink
}

func NewService(rules *Rules, repo Repository, accounts AccountReader, formations FormationReader, assets AssetLedger, mail Mailer, catalog BattleCatalog, now func() time.Time) *Service {
	return &Service{rules: rules, repo: repo, accounts: accounts, formations: formations, assets: assets, mail: mail, catalog: catalog, now: now}
}

func (s *Service) WithGameEvents(recorder model.EventRecorder) *Service {
	s.events = recorder
	return s
}

func (s *Service) WithWorldAnalytics(recorder model.WorldFactSink) *Service {
	s.worldAnalytics = recorder
	return s
}

func canRead(action string) bool {
	return action == "status" || action == "forecast" || action == "route" || action == "report" || action == "reports" || action == "rank"
}
func validate(c Command, role model.Role) error {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 || c.Team < 0 || c.Team > TeamCount || c.Node < 0 || c.Node > NodeCount || c.TargetSeat < 0 || c.TargetSeat > SeatCount {
		return ErrInvalid
	}
	switch c.Action {
	case "status", "forecast", "route", "report", "reports", "rank", "register", "march", "recall", "scout", "build_camp", "abandon_camp", "resupply", "tactic":
	default:
		return ErrInvalid
	}
	if canRead(c.Action) {
		return nil
	}
	if len(c.RequestID) == 0 || len(c.RequestID) > 64 {
		return ErrInvalid
	}
	for _, r := range c.RequestID {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '_' || r == '.' || r == ':') {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Service) Execute(ctx context.Context, role model.Role, c Command) (Result, error) {
	if err := validate(c, role); err != nil {
		return Result{}, err
	}
	at := s.now()
	window := s.rules.Window(at)
	base := Result{Phase: s.rules.phaseAt(window, at), Window: window, MapID: s.rules.mapID, WarningAt: s.rules.warning(window, at.Unix())}
	if c.Action == "forecast" {
		base.Forecast = s.rules.forecast(at)
		return base, nil
	}
	if c.Action == "report" {
		if c.ReportID <= 0 {
			return Result{}, ErrInvalid
		}
		report, err := s.repo.Report(ctx, role, c.ReportID)
		if err != nil {
			return Result{}, err
		}
		base.Report = &report
		return base, nil
	}
	if c.Action == "reports" {
		return s.listReports(ctx, role, c.ReportID, window.Week, base)
	}
	var hash [32]byte
	if !canRead(c.Action) {
		body, err := json.Marshal(c)
		if err != nil {
			return Result{}, err
		}
		hash = sha256.Sum256(body)
		prior, found, err := s.repo.Request(ctx, role, c.RequestID)
		if err != nil {
			return Result{}, err
		}
		if found {
			if prior.Hash != hash {
				return Result{}, ErrConflict
			}
			return prior.Result, nil
		}
	}
	if c.Action == "register" {
		return s.register(ctx, role, c, base, at, hash)
	}
	ticket, err := s.repo.Ticket(ctx, role, window.Week)
	if errors.Is(err, ErrNotFound) && (c.Action == "status" || c.Action == "rank") {
		return base, nil
	}
	if err != nil {
		return Result{}, err
	}
	base.Registered = true
	if ticket.Shard == 0 && at.Before(window.Start) && c.Action == "status" {
		return base, nil
	}
	if ticket.Shard == 0 {
		if at.Before(window.Start) {
			return base, ErrLocked
		}
		if err := s.prepare(ctx, ticket.Server, window); err != nil {
			return Result{}, err
		}
		ticket, err = s.repo.Ticket(ctx, role, window.Week)
		if err != nil {
			return Result{}, err
		}
		if ticket.Shard == 0 {
			if c.Action == "status" || c.Action == "rank" {
				base.Cancelled = true
				return base, nil
			}
			return Result{}, ErrLocked
		}
	}
	key := MapKey{Server: ticket.Server, Week: window.Week, Number: ticket.Shard}
	result := base
	var pending bool
	err = s.repo.Within(ctx, func(tx context.Context) error {
		state, err := s.loadWorldMap(tx, key)
		if err != nil {
			return err
		}
		if !canRead(c.Action) {
			prior, found, err := s.repo.Request(tx, role, c.RequestID)
			if err != nil {
				return err
			}
			if found {
				if prior.Hash != hash {
					return ErrConflict
				}
				result = prior.Result
				return nil
			}
		}
		seat := findSeat(state, role)
		if seat == 0 {
			return ErrNotFound
		}
		changed := state.Now < at.Unix() && !state.Settled
		if changed {
			complete, err := s.advance(tx, state, at.Unix())
			if err != nil {
				return err
			}
			pending = !complete
			if pending {
				return s.saveWorldMap(tx, state)
			}
		}
		result.Shard, result.Seat, result.Revision = state.Number, int(seat), state.Sequence
		if c.Action == "status" || c.Action == "rank" {
			s.views(&result, state, seat, c.Action == "status", at.Unix())
		} else {
			if at.Before(window.Start) || state.Settled || state.Seats[seat-1].Eliminated {
				return ErrLocked
			}
			before := state.Seats[seat-1].Score
			if err := s.command(tx, state, seat, c, &result, at.Unix()); err != nil {
				return err
			}
			if s.events != nil && !canRead(c.Action) {
				if err := s.recordAction(tx, state, seat, c, before, at); err != nil {
					return err
				}
			}
			result.Revision = state.Sequence
			result.Player = ownView(state.Seats[seat-1])
		}
		if changed || !canRead(c.Action) {
			if err := s.saveWorldMap(tx, state); err != nil {
				return err
			}
		}
		if !canRead(c.Action) {
			return s.repo.SaveRequest(tx, role, c.RequestID, RequestRecord{hash, result})
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	if pending {
		return Result{}, ErrPending
	}
	return result, nil
}

func (s *Service) listReports(ctx context.Context, role model.Role, before int64, week int, result Result) (Result, error) {
	const pageSize = 20
	if before < 0 {
		return Result{}, ErrInvalid
	}
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := s.repo.ReportSummaries(ctx, role, week, before, pageSize+1)
	if err != nil {
		return Result{}, err
	}
	page := ReportPage{Entries: rows}
	if len(rows) > pageSize {
		page.Entries = rows[:pageSize]
		page.NextBefore = rows[pageSize-1].ID
	}
	result.Reports = &page
	return result, nil
}

func (s *Service) register(ctx context.Context, role model.Role, c Command, base Result, at time.Time, hash [32]byte) (Result, error) {
	if at.Before(base.Window.Open) || !at.Before(base.Window.Close) {
		return Result{}, ErrLocked
	}
	accountState, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return Result{}, err
	}
	if accountState.Level < s.rules.config.Unlock || accountState.OpenedAt.After(base.Window.Open) {
		return Result{}, ErrLocked
	}
	var result Result
	err = s.repo.Within(ctx, func(tx context.Context) error {
		week, err := s.repo.Week(tx, role.ServerID, base.Window.Week, true)
		if err != nil {
			return err
		}
		previous, found, err := s.repo.Request(tx, role, c.RequestID)
		if err != nil {
			return err
		}
		if found {
			if previous.Hash != hash {
				return ErrConflict
			}
			result = previous.Result
			return nil
		}
		if week.Prepared || !s.now().Before(base.Window.Close) {
			return ErrLocked
		}
		snapshot, err := s.formations.Capture(tx, role, formation.Sandtable)
		if errors.Is(err, formation.ErrNotReady) {
			return ErrLocked
		}
		if err != nil {
			return err
		}
		signup, err := makeSignup(role, accountState.Nickname, snapshot)
		if err != nil {
			return err
		}
		previousTicket, lookupErr := s.repo.Ticket(tx, role, base.Window.Week)
		if lookupErr != nil && !errors.Is(lookupErr, ErrNotFound) {
			return lookupErr
		}
		if lookupErr == nil && (previousTicket.Shard != 0 || previousTicket.Server != role.ServerID) {
			return ErrConflict
		}
		if err := s.repo.SaveSignup(tx, base.Window.Week, signup); err != nil {
			return err
		}
		if s.worldAnalytics != nil && errors.Is(lookupErr, ErrNotFound) {
			id := model.EventKey("sandtable.signup", fmt.Sprintf("%d:%d:%d", base.Window.Week, role.OriginServerID, role.RoleID))
			fact := model.WorldFact{ID: id, Role: role, At: at, Payload: model.SandtableRegistration{Season: base.Window.Week}}
			if err := s.worldAnalytics.RecordWorldFact(tx, fact); err != nil {
				return err
			}
		}
		result = base
		result.Registered = true
		return s.repo.SaveRequest(tx, role, c.RequestID, RequestRecord{hash, result})
	})
	return result, err
}

func makeSignup(role model.Role, name string, snapshot formation.Snapshot) (Signup, error) {
	if len(snapshot.Squads) == 0 || len(snapshot.Squads) > TeamCount || len(snapshot.Power) == 0 || snapshot.Power[0] <= 0 {
		return Signup{}, ErrLocked
	}
	out := Signup{Role: role, Name: name, Power: snapshot.Power[0]}
	var used [TeamCount * UnitsPerTeam]string
	count := 0
	for i := range snapshot.Squads {
		units, err := snapshot.BattleUnits(i, 0)
		if err != nil || len(units) > UnitsPerTeam {
			return Signup{}, ErrLocked
		}
		army := &out.Teams[i]
		army.Units = make([]Fighter, 0, len(units))
		for _, u := range units {
			if u.UnitID == "" {
				return Signup{}, ErrInvalid
			}
			for _, id := range used[:count] {
				if id == u.UnitID {
					return Signup{}, ErrConflict
				}
			}
			used[count] = u.UnitID
			count++
			mod := u.Modifiers
			u.Modifiers = nil
			army.Units = append(army.Units, Fighter{Unit: u, Modifiers: mod, HP: fighterMax(u.Stats[battle.StatHP]), Rage: u.Stats[battle.StatRageInit]})
		}
	}
	return out, nil
}

func findSeat(state *ShardState, role model.Role) uint8 {
	for i, row := range state.Seats {
		if row.AI == 0 && row.Role.OriginServerID == role.OriginServerID && row.Role.RoleID == role.RoleID {
			return uint8(i + 1)
		}
	}
	return 0
}

func assetKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return "sandtable:" + base64.RawURLEncoding.EncodeToString(hash[:])
}

func rankDeliveryKey(mapID int64) string {
	return fmt.Sprintf("sandtable:map:%d:rank", mapID)
}

func (s *Service) deliver(ctx context.Context, server int64) error {
	entries, err := s.repo.Pending(ctx, server, 128)
	if err != nil {
		return err
	}
	var result error
	for _, entry := range entries {
		var err error
		switch {
		case entry.Mail && (entry.Ranked || entry.MapID > 0 && entry.Key == rankDeliveryKey(entry.MapID)):
			err = s.mail.EnqueueRanked(ctx, entry.Role, entry.Key, entry.Subject, entry.Grants)
		case entry.Mail:
			err = s.mail.Enqueue(ctx, entry.Role, entry.Key, entry.Subject, entry.Grants)
		default:
			err = s.assets.ApplyWithReason(ctx, entry.Role, assetKey(entry.Key), "sandtable.bandit", entry.Grants)
		}
		if err == nil {
			err = s.repo.Acknowledge(ctx, entry.ID)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("deliver sandtable event %d: %w", entry.ID, err))
		}
	}
	return result
}
