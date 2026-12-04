package sheji

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"sanguo-server/internal/cache"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type Service struct {
	rules           *Rules
	repo            repository
	locker          Locker
	teams           Teams
	accounts        Accounts
	servers         Servers
	assets          Ledger
	mail            Mailbox
	catalog         CatalogSource
	now             func() time.Time
	monthly         MonthlyBonus
	events          model.EventRecorder
	reportRetention time.Duration
	reportLimit     int
}

func NewService(rules *Rules, repo repository, locker Locker, teams Teams, accounts Accounts, servers Servers,
	assets Ledger, mail Mailbox, source CatalogSource, now func() time.Time) *Service {
	if now == nil {
		now = clock.Now
	}
	return &Service{rules: rules, repo: repo, locker: locker, teams: teams, accounts: accounts, servers: servers,
		assets: assets, mail: mail, catalog: source, now: now}
}

func (s *Service) WithMonthlyBonus(source MonthlyBonus) *Service { s.monthly = source; return s }

func (s *Service) WithGameEvents(recorder model.EventRecorder) *Service {
	s.events = recorder
	return s
}

func (s *Service) Execute(ctx context.Context, role model.Role, cmd Command) (Result, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 || role.ServerID > math.MaxInt32 ||
		cmd.City < 0 || cmd.City > len(s.rules.cities) || cmd.Version != nil && *cmd.Version < 0 {
		return Result{}, ErrInvalid
	}
	state, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return Result{}, err
	}
	if state.Level < s.rules.Level {
		return Result{}, ErrLocked
	}
	at := s.now().UTC().Truncate(time.Second)
	switch cmd.Action {
	case "receipt":
		if !validRequest(cmd.RequestID) {
			return Result{}, ErrInvalid
		}
		_, value, found, err := s.repo.Receipt(ctx, role, cmd.RequestID)
		if err == nil && !found {
			return Result{}, ErrNotFound
		}
		return value, err
	case "list", "city", "status", "rank", "challenge", "claim", "leave", "defend":
	default:
		return Result{}, ErrInvalid
	}
	if cmd.Action == "city" && cmd.City == 0 || cmd.Action == "challenge" && (cmd.City == 0 || cmd.Version == nil) {
		return Result{}, ErrInvalid
	}
	server, err := s.servers.Server(ctx, role.ServerID)
	if err != nil {
		return Result{}, err
	}
	if err := s.ensureSeason(ctx, server.ID, at); err != nil {
		return Result{}, err
	}
	week := s.rules.currentWeek(at)
	switch cmd.Action {
	case "list", "city", "status", "rank":
		return s.read(ctx, role, state.VIP, cmd, week, at, server.OpenedAt)
	}
	if !validRequest(cmd.RequestID) || cmd.Week != 0 {
		return Result{}, ErrInvalid
	}
	body, err := json.Marshal(cmd)
	if err != nil {
		return Result{}, err
	}
	hash := sha256.Sum256(body)
	if prior, found, err := s.prior(ctx, role, cmd.RequestID, hash); err != nil || found {
		return prior, err
	}
	var value Result
	keys := []string{fmt.Sprintf("sg:%d:lock:sheji:role:%d", role.ServerID, role.RoleID)}
	if cmd.Action == "challenge" {
		keys = append(keys, cache.KeyLockShejiCity(int32(role.ServerID), int32(cmd.City)))
	}
	err = s.locked(ctx, keys, func() error {
		var err error
		if cmd.Action == "challenge" {
			value, err = s.challenge(ctx, role, cmd, hash, week, at, server.OpenedAt)
		} else {
			value, err = s.changeOwn(ctx, role, cmd, hash, week, at, server.OpenedAt)
		}
		return err
	})
	return value, err
}

func (s *Service) ensureSeason(ctx context.Context, server int64, at time.Time) error {
	week, err := s.repo.Season(ctx, server, noLock)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if week == s.rules.currentWeek(at) {
		return nil
	}
	return s.SettleDue(ctx, server, at)
}

func (s *Service) prior(ctx context.Context, role model.Role, id string, digest [32]byte) (Result, bool, error) {
	hash, value, found, err := s.repo.Receipt(ctx, role, id)
	if err == nil && found && hash != digest {
		return Result{}, false, ErrConflict
	}
	return value, found, err
}

func (s *Service) locked(ctx context.Context, keys []string, fn func() error) error {
	const lockTTL = 30 * time.Second
	unlock := make([]func(context.Context) error, 0, len(keys))
	defer func() {
		after, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		for i := len(unlock) - 1; i >= 0; i-- {
			if err := unlock[i](after); err != nil {
				slog.ErrorContext(after, "release sheji locks", "err", err)
			}
		}
	}()
	for _, key := range keys {
		release, ok, err := s.locker.Acquire(ctx, key, lockTTL)
		if err != nil {
			return err
		}
		if !ok {
			return ErrConflict
		}
		unlock = append(unlock, release)
	}
	return fn()
}

func (s *Service) nextVersion() (int64, error) {
	return s.repo.Next()
}

func (r *MySQLRepo) Next() (int64, error) { return r.ids.Next() }

func (s *Service) loadOrders(ctx context.Context, role model.Role, at time.Time, vip int) (Orders, error) {
	orders, err := s.repo.Orders(ctx, role)
	if err != nil {
		return orders, err
	}
	return s.ordersAt(orders, at, vip), nil
}

func (s *Service) ordersAt(orders Orders, at time.Time, vip int) Orders {
	if orders.id == 0 {
		orders.Quantity = s.rules.InitialOrders
	}
	return s.rules.recoverOrders(orders, at, vip)
}

func (s *Service) owned(ctx context.Context, role model.Role) (City, error) {
	city, err := s.repo.Owned(ctx, role)
	if errors.Is(err, ErrNotFound) {
		return City{}, nil
	}
	return city, err
}

func (s *Service) checkWeek(ctx context.Context, server int64, expected int, now time.Time) error {
	week, err := s.repo.Season(ctx, server, shareSeason)
	if err != nil {
		return err
	}
	if week != expected || s.rules.currentWeek(now) != expected {
		return ErrConflict
	}
	return nil
}

func validRequest(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ':' || c == '_' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

func ledgerKey(parts string) string {
	d := sha256.Sum256([]byte(parts))
	return "sheji:" + base64.RawURLEncoding.EncodeToString(d[:])
}

func cityIncomeKey(city, week int, revision, from, to int64) string {
	return ledgerKey(fmt.Sprintf("city:%d:%d:%d:%d:%d", city, week, revision, from, to))
}
