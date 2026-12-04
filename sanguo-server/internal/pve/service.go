package pve

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type Service struct {
	repo     Repository
	reports  reportRepository
	window   ReportSettings
	accounts AccountProgress
	battles  BattleRunner
	now      func() time.Time
	modes    map[string]DungeonMode
	events   model.EventRecorder
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service {
	s.events = events
	return s
}

func NewService(repo Repository, accounts AccountProgress, battles BattleRunner, now func() time.Time, modes ...DungeonMode) (*Service, error) {
	if now == nil {
		now = clock.Now
	}
	s := &Service{repo: repo, accounts: accounts, battles: battles, now: now, modes: make(map[string]DungeonMode, len(modes))}
	for _, mode := range modes {
		if mode == nil || !validKey(mode.ID(), 32) || s.modes[mode.ID()] != nil {
			return nil, fmt.Errorf("invalid or duplicate PVE mode")
		}
		s.modes[mode.ID()] = mode
	}
	return s, nil
}

type readOnlyMode interface {
	ReadOnly(action string) bool
}

func (s *Service) Execute(ctx context.Context, role model.Role, cmd Command) (Result, error) {
	mode := s.modes[cmd.Mode]
	if mode == nil || !validKey(cmd.Action, 32) || role.ServerID <= 0 || role.OriginServerID <= 0 || role.RoleID <= 0 || len(cmd.Key) > 80 || len(cmd.Reference) > 80 || len(cmd.GeneralIDs) > 6 {
		return Result{}, ErrInvalid
	}
	if cmd.Action == "receipt" {
		return s.recover(ctx, role, cmd.Mode, cmd.Reference)
	}
	reader, canRead := mode.(readOnlyMode)
	readOnly := canRead && reader.ReadOnly(cmd.Action)
	if !readOnly && !validKey(cmd.RequestID, 64) {
		return Result{}, ErrInvalid
	}
	var fingerprint [32]byte
	if !readOnly {
		payload, err := json.Marshal(cmd)
		if err != nil {
			return Result{}, err
		}
		fingerprint = sha256.Sum256(payload)
	}
	var result Result
	err := s.repo.Transact(ctx, role, func(ctx context.Context) error {
		if !readOnly {
			past, found, err := s.repo.FindReceipt(ctx, role, cmd.RequestID)
			if err != nil {
				return err
			}
			if found {
				if past.Fingerprint != fingerprint || past.Mode != cmd.Mode {
					return ErrConflict
				}
				result = past.Result
				return nil
			}
		}
		state, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return err
		}
		p := Player{State: state, Now: s.now()}
		if !readOnly {
			var entropy [8]byte
			if _, err := rand.Read(entropy[:]); err != nil {
				return err
			}
			p.Seed = 1 + int64(binary.LittleEndian.Uint64(entropy[:])%math.MaxInt64)
		}
		if err := mode.Validate(ctx, p, cmd); err != nil {
			return err
		}
		encounter, err := mode.BuildEncounter(ctx, p, cmd)
		if err != nil {
			return err
		}
		var outcome *Outcome
		if encounter != nil {
			if readOnly {
				return fmt.Errorf("read-only PVE action requested a battle")
			}
			fight, err := s.battles.Run(ctx, p, *encounter)
			if err != nil {
				return err
			}
			outcome = &fight
		}
		result, err = mode.SettleRewards(ctx, p, cmd, outcome)
		if err != nil {
			return err
		}
		if outcome != nil {
			if result.Replay == nil {
				result.Replay = &outcome.Replay
			}
			result.Presentation = outcome.Presentation
		}
		if readOnly {
			return nil
		}
		if s.events != nil {
			event := model.GameEvent{ID: model.EventKey("pve:"+cmd.Mode, cmd.RequestID), At: p.Now, Progress: result.progress}
			if outcome != nil && encounter.Scene != "trial" {
				var facts [5]model.ActivityFact
				scene := encounter.Scene
				if scene == "" {
					scene = "pve"
				}
				event.Activities = outcome.Replay.AppendActivityFacts(facts[:0], scene, 0, false, 0)
				if encounter.InfiniteHealth && outcome.Damage > 0 {
					event.Activities = append(event.Activities, model.ActivityFact{Metric: "battle_damage", Amount: outcome.Damage, Subject: scene})
				}
			}
			if len(event.Progress)+len(event.Activities) > 0 {
				if err := s.events.RecordGameEvent(ctx, role, event); err != nil {
					return err
				}
			}
		}
		return s.repo.SaveReceipt(ctx, role, cmd.RequestID, Receipt{Mode: cmd.Mode, Fingerprint: fingerprint, Result: result})
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func (s *Service) recover(ctx context.Context, role model.Role, mode, requestID string) (Result, error) {
	if !validKey(requestID, 64) {
		return Result{}, ErrInvalid
	}
	receipt, found, err := s.repo.FindReceipt(ctx, role, requestID)
	if err != nil {
		return Result{}, err
	}
	if !found || receipt.Mode != mode {
		return Result{}, ErrNotFound
	}
	return receipt.Result, nil
}

func LedgerKey(mode, requestID, label string) string {
	hash := sha256.Sum256([]byte(mode + "\x00" + requestID + "\x00" + label))
	return "pve:" + base64.RawURLEncoding.EncodeToString(hash[:])
}

func validKey(key string, maxLen int) bool {
	if len(key) == 0 || len(key) > maxLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ':' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}
