package imperial

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type Service struct {
	rules    *Rules
	repo     Repository
	teams    TeamSnapshots
	accounts AccountProgress
	assets   Ledger
	mail     Mailbox
	ids      IDGenerator
	source   func() (string, *battle.RuleSet)
	now      func() time.Time
	events   model.EventRecorder
}

func NewService(rules *Rules, repo Repository, formations TeamSnapshots, accounts AccountProgress, assets Ledger, mailbox Mailbox,
	ids IDGenerator, ruleSource func() (string, *battle.RuleSet), now func() time.Time) *Service {
	return &Service{rules: rules, repo: repo, teams: formations, accounts: accounts, assets: assets, mail: mailbox, ids: ids, source: ruleSource, now: now}
}

func (s *Service) WithGameEvents(recorder model.EventRecorder) *Service {
	s.events = recorder
	return s
}

func load[T any](ctx context.Context, r Repository, server, scope int64, key string) (T, error) {
	var value T
	data, err := r.Get(ctx, server, scope, key)
	if err != nil || len(data) == 0 {
		return value, err
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return value, fmt.Errorf("read Imperial %s: %w", key, err)
	}
	return value, nil
}

func store[T any](ctx context.Context, r Repository, server, scope int64, key string, value T) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return r.Put(ctx, server, scope, key, data)
}

func ledgerID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "imperial:" + base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Service) move(ctx context.Context, role model.Role, key, reason string, entries ...inventory.Delta) error {
	if len(entries) == 0 {
		return nil
	}
	return s.assets.ApplyWithReason(ctx, role, key, "imperial."+reason, entries)
}

func rewards(values itemMap) []inventory.Delta {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]inventory.Delta, 0, len(keys))
	for _, k := range keys {
		out = append(out, inventory.Delta{Asset: k, Amount: values[k]})
	}
	return out
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > 64 {
		return false
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == ':' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (s *Service) Execute(ctx context.Context, role model.Role, cmd Command) (Result, error) {
	if role.RoleID <= 0 || role.ServerID <= 0 || role.OriginServerID <= 0 || cmd.Target < 0 || cmd.Legion < 0 ||
		cmd.Amount < 0 || cmd.Index < 0 || len(cmd.Key) > 64 || len(cmd.Name) > 256 || len(cmd.Text) > 640 || len(cmd.Members) > s.rules.legion.MergedCapacity {
		return Result{}, ErrInvalid
	}
	if cmd.Action == "list" {
		rows, err := s.repo.Legions(ctx, role.ServerID, cmd.Target, 100)
		if err != nil {
			return Result{}, err
		}
		return resultData(rows)
	}
	if cmd.Action == "status" || cmd.Action == "event" {
		a, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return Result{}, err
		}
		if cmd.Action == "status" {
			return s.legionStatus(ctx, a)
		}
		return s.eventStatus(ctx, a, s.now())
	}
	if !validKey(cmd.RequestID) {
		return Result{}, ErrInvalid
	}
	body, err := json.Marshal(cmd)
	if err != nil {
		return Result{}, err
	}
	hash := sha256.Sum256(body)
	var result Result
	err = s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.Lock(ctx, role.ServerID, fmt.Sprintf("role:%d", role.RoleID)); err != nil {
			return err
		}
		fp, old, ok, err := s.repo.Receipt(ctx, role, cmd.RequestID)
		if err != nil {
			return err
		}
		if ok {
			if fp != hash {
				return ErrConflict
			}
			result = old
			return nil
		}
		route := imperialRoute(cmd.Action)
		if route == "" {
			return ErrInvalid
		}
		if cmd.Action == "register" {
			if err := s.repo.Lock(ctx, role.ServerID, "legion"); err != nil {
				return err
			}
		}
		if err := s.repo.Lock(ctx, role.ServerID, route); err != nil {
			return err
		}
		if route == "daily" {
			if err := s.repo.Lock(ctx, role.ServerID, "legion"); err != nil {
				return err
			}
		}
		state, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return err
		}
		now := s.now()
		switch route {
		case "legion":
			result, err = s.legionCommand(ctx, state, cmd, now)
		case "daily":
			result, err = s.dailyCommand(ctx, state, cmd, now)
		case "war":
			result, err = s.warCommand(ctx, state, cmd, now)
		default:
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		if s.events != nil && cmd.Action == "checkin" {
			event := model.GameEvent{ID: model.EventKey("imperial.checkin", cmd.RequestID), At: now, Progress: []model.ProgressFact{{Metric: "guild_signin", Amount: 1}}}
			if err := s.events.RecordGameEvent(ctx, role, event); err != nil {
				return err
			}
		}
		return s.repo.SaveReceipt(ctx, role, cmd.RequestID, hash, result)
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func imperialRoute(action string) string {
	switch action {
	case "create", "apply", "approve", "leave", "remove", "promote", "transfer", "disband", "announce", "admission":
		return "legion"
	case "checkin", "claim_checkin", "research", "boss", "boss_claim":
		return "daily"
	case "register", "place", "camp", "deploy", "march", "hit_gate", "repair", "accelerate", "equip", "prediction", "bid":
		return "war"
	default:
		return ""
	}
}

func (s *Service) IsOpen(ctx context.Context, role model.Role, now time.Time) (bool, error) {
	offset := now.Sub(weekStart(now))
	if !s.rules.during(now, "qualification") && !s.rules.during(now, "semifinal") &&
		(offset < s.rules.gate || offset >= s.rules.end) {
		return false, nil
	}
	p, err := s.accounts.Progress(ctx, role)
	if err != nil || p.LegionID == 0 {
		return false, err
	}
	war, err := s.loadWar(ctx, role.ServerID, now)
	if err != nil {
		return false, err
	}
	entry, ok := war.Entries[p.LegionID]
	return ok && hasParticipant(entry, role.RoleID), nil
}

type clanView struct {
	Legion  Legion     `json:"legion"`
	Members []Member   `json:"members"`
	Info    legionInfo `json:"info"`
}

func (s *Service) clan(ctx context.Context, p account.State) (Legion, []Member, error) {
	if p.LegionID <= 0 {
		return Legion{}, nil, ErrPermission
	}
	l, err := s.repo.Legion(ctx, p.ServerID, p.LegionID)
	if err != nil {
		return l, nil, err
	}
	roster, err := s.repo.Members(ctx, l, s.rules.legion.MergedCapacity+1)
	if err != nil {
		return l, nil, err
	}
	if len(roster) > s.rules.legion.MergedCapacity {
		return l, nil, ErrConflict
	}
	return l, roster, nil
}

func (s *Service) legionStatus(ctx context.Context, p account.State) (Result, error) {
	if p.LegionID <= 0 {
		return resultData(struct {
			Legion int64 `json:"legion_id"`
		}{})
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	info, err := load[legionInfo](ctx, s.repo, l.ServerID, l.ID, "info")
	if err != nil {
		return Result{}, err
	}
	return resultData(clanView{l, roster, info})
}

func findMember(roster []Member, id int64) (Member, bool) {
	for _, m := range roster {
		if m.RoleID == id {
			return m, true
		}
	}
	return Member{}, false
}
