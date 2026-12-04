package formation

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type Service struct {
	repo         Repository
	rules        *Rules
	baker        func() (string, *growth.Baker)
	ids          IDGenerator
	stratagems   StratagemReader
	captureCache captureCache
	events       model.EventRecorder
	rankChanged  func(context.Context, model.Role) error
}

func NewService(repo Repository, rules *Rules, baker func() (string, *growth.Baker), ids IDGenerator, stratagems StratagemReader) *Service {
	return &Service{repo: repo, rules: rules, baker: baker, ids: ids, stratagems: stratagems}
}

func (s *Service) WithGameEvents(recorder model.EventRecorder) *Service {
	s.events = recorder
	return s
}

func (s *Service) WithRankProjection(changed func(context.Context, model.Role) error) *Service {
	s.rankChanged = changed
	return s
}

func validRole(role model.Role) bool {
	return role.ServerID > 0 && role.OriginServerID > 0 && role.RoleID > 0
}

func (s *Service) Owned(ctx context.Context, role model.Role) ([]OwnedGeneral, error) {
	if !validRole(role) {
		return nil, ErrInvalid
	}
	var out []OwnedGeneral
	err := s.repo.Within(ctx, func(tx context.Context) error {
		if _, err := s.repo.LockSource(tx, role); err != nil {
			return err
		}
		var err error
		out, err = s.repo.Owned(tx, role, s.rules.rosterLimit)
		return err
	})
	return out, err
}

func (s *Service) List(ctx context.Context, role model.Role) ([]Preset, error) {
	if !validRole(role) {
		return nil, ErrInvalid
	}
	var out []Preset
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		stored, err := s.repo.Presets(tx, role)
		if err != nil {
			return err
		}
		out = make([]Preset, 0, len(s.rules.Presets))
		var state roleState
		for _, mode := range s.rules.Presets {
			current := Preset{Mode: mode, Draft: Draft{Squads: []Squad{}}}
			for _, found := range stored {
				if found.Mode != mode {
					continue
				}
				if found.legacy != nil {
					if state.heroes == nil {
						state, err = s.repo.LoadGrowth(tx, role, source)
						if err != nil {
							return err
						}
					}
					found.Draft, err = legacyDraft(*found.legacy, state)
					if err != nil {
						return err
					}
				}
				current = found
				break
			}
			out = append(out, current)
		}
		return nil
	})
	return out, err
}

func (s *Service) Save(ctx context.Context, role model.Role, request SaveRequest) (WriteResult, error) {
	if request.Version < 0 || !s.rules.validMode(request.Mode) {
		return WriteResult{}, ErrInvalid
	}
	request.Draft = canonicalDraft(request.Draft)
	payload, err := json.Marshal(request)
	if err != nil {
		return WriteResult{}, err
	}
	return s.write(ctx, role, request.RequestID, "save", payload, func(tx context.Context, source SnapshotSource) (WriteResult, error) {
		current, err := s.repo.Preset(tx, role, request.Mode)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return WriteResult{}, err
		}
		if current.Version != request.Version {
			return WriteResult{}, ErrStale
		}
		if _, err := s.resolve(tx, role, source, request.Mode, request.Draft); err != nil {
			return WriteResult{}, err
		}
		version, err := s.ids.Next()
		if err != nil {
			return WriteResult{}, err
		}
		if err := s.repo.PutPreset(tx, role, Preset{Mode: request.Mode, Version: version, Draft: request.Draft}); err != nil {
			return WriteResult{}, err
		}
		if s.rankChanged != nil {
			if err := s.rankChanged(tx, role); err != nil {
				return WriteResult{}, err
			}
		}
		if s.events != nil {
			if err := s.events.RecordGameEvent(tx, role, model.GameEvent{
				ID: model.EventKey("formation.save", request.RequestID), At: clock.Now(), MeasureFormation: true,
			}); err != nil {
				return WriteResult{}, err
			}
		}
		return WriteResult{Version: version}, nil
	})
}

// PublishArena commits the latest eligible role-owned arena draft as the ranked defense.
func (s *Service) PublishArena(ctx context.Context, role model.Role, request PublishRequest) (WriteResult, error) {
	if request.Version <= 0 {
		return WriteResult{}, ErrInvalid
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return WriteResult{}, err
	}
	return s.write(ctx, role, request.RequestID, "arena-defense", payload, func(tx context.Context, source SnapshotSource) (WriteResult, error) {
		preset, err := s.repo.Preset(tx, role, Arena)
		if err != nil {
			return WriteResult{}, err
		}
		if preset.Version != request.Version {
			return WriteResult{}, ErrStale
		}
		snapshot, err := s.bake(tx, role, source, preset, true)
		if err != nil {
			return WriteResult{}, err
		}
		err = s.repo.PutDefense(tx, role, defense{Preset: preset, Snapshot: snapshot})
		return WriteResult{Version: snapshot.ID}, err
	})
}

// Capture freezes the selected draft for a new battle, march or imperial dispatch.
// An active encounter owns the returned snapshot through completion.
func (s *Service) Capture(ctx context.Context, role model.Role, mode Mode) (Snapshot, error) {
	if !validRole(role) || !s.rules.validMode(mode) {
		return Snapshot{}, ErrInvalid
	}
	version, baker := s.baker()
	return s.capture(ctx, role, mode, version, baker)
}

// Defense loads the separately published arena lineup, refreshing a stale baked panel once.
func (s *Service) Defense(ctx context.Context, role model.Role, mode Mode) (Snapshot, error) {
	if !validRole(role) || mode != Arena {
		return Snapshot{}, ErrInvalid
	}
	version, baker := s.baker()
	return s.defense(ctx, role, mode, version, baker)
}

func (s *Service) defense(ctx context.Context, role model.Role, mode Mode, version string, baker *growth.Baker) (Snapshot, error) {
	var out Snapshot
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		source.CatalogVersion = version
		current, err := s.repo.Defense(tx, role, mode)
		if err != nil {
			return err
		}
		if current.Snapshot.Source == source && current.Snapshot.Role == role {
			out = current.Snapshot
			return nil
		}
		out, err = s.bakeWithCatalog(tx, role, source, current.Preset, true, baker)
		if err != nil {
			return err
		}
		current.Snapshot = out
		return s.repo.PutDefense(tx, role, current)
	})
	return out, err
}

func (s *Service) MarkGrowthDirty(ctx context.Context, role model.Role) error {
	if !validRole(role) {
		return ErrInvalid
	}
	return s.repo.Within(ctx, func(tx context.Context) error {
		// A revision taken before a transaction rolls back is never allocated again.
		revision, err := s.ids.Next()
		if err != nil {
			return err
		}
		if err := s.repo.MarkGrowthDirty(tx, role, revision); err != nil {
			return err
		}
		if s.rankChanged != nil {
			return s.rankChanged(tx, role)
		}
		return nil
	})
}

type writeAction func(context.Context, SnapshotSource) (WriteResult, error)

func (s *Service) write(ctx context.Context, role model.Role, key, operation string, payload []byte, fn writeAction) (WriteResult, error) {
	if !validRole(role) || !validWriteKey(key) {
		return WriteResult{}, ErrInvalid
	}
	digest := sha256.Sum256(append([]byte(operation+"\x00"), payload...))
	var out WriteResult
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		record, found, err := s.repo.Command(tx, role, key)
		if err != nil {
			return err
		}
		if found {
			if record.Fingerprint != digest {
				return ErrConflict
			}
			out = record.Result
			return nil
		}
		out, err = fn(tx, source)
		if err != nil {
			return err
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		return s.repo.PutCommand(tx, role, key, receipt{ID: id, Fingerprint: digest, Result: out})
	})
	if err != nil {
		return WriteResult{}, err
	}
	return out, nil
}

func canonicalDraft(input Draft) Draft {
	out := Draft{Squads: make([]Squad, len(input.Squads))}
	for i, squad := range input.Squads {
		squad.Members = append(make([]Selection, 0, len(squad.Members)), squad.Members...)
		slices.SortStableFunc(squad.Members, func(a, b Selection) int {
			if a.Row != b.Row {
				if a.Row < b.Row {
					return -1
				}
				return 1
			}
			if a.Col < b.Col {
				return -1
			}
			if a.Col > b.Col {
				return 1
			}
			return 0
		})
		out.Squads[i] = squad
	}
	return out
}

type creationState struct {
	account growth.Account
	teams   []growth.Formation
}

func (s *Service) resolve(ctx context.Context, role model.Role, source SnapshotSource, mode Mode, draft Draft) (creationState, error) {
	keys, err := s.rules.validateDraft(mode, draft)
	if err != nil {
		return creationState{}, err
	}
	state, err := s.repo.LoadGrowth(ctx, role, source)
	if err != nil {
		return creationState{}, err
	}
	var owned map[int64]growth.PhysicalStratagem
	if len(keys) > 0 {
		if s.stratagems == nil {
			return creationState{}, ErrOwnership
		}
		owned, err = s.stratagems.Stratagems(ctx, role, keys)
		if err != nil {
			return creationState{}, err
		}
	}
	out := creationState{account: state.account, teams: make([]growth.Formation, len(draft.Squads))}
	for i, squad := range draft.Squads {
		out.teams[i], err = s.rules.resolve(squad, state, owned)
		if err != nil {
			return creationState{}, err
		}
	}
	return out, nil
}

func (s *Service) bake(ctx context.Context, role model.Role, source SnapshotSource, preset Preset, defending bool) (Snapshot, error) {
	version, baker := s.baker()
	source.CatalogVersion = version
	return s.bakeWithCatalog(ctx, role, source, preset, defending, baker)
}

func (s *Service) bakeWithCatalog(ctx context.Context, role model.Role, source SnapshotSource, preset Preset, defending bool, baker *growth.Baker) (Snapshot, error) {
	var resolved creationState
	if preset.legacy != nil {
		state, err := s.repo.LoadGrowth(ctx, role, source)
		if err != nil {
			return Snapshot{}, err
		}
		battleLineup, err := resolveLegacy(*preset.legacy, state)
		if err != nil {
			return Snapshot{}, err
		}
		resolved = creationState{account: state.account, teams: []growth.Formation{battleLineup}}
	} else {
		var err error
		resolved, err = s.resolve(ctx, role, source, preset.Mode, preset.Draft)
		if err != nil {
			return Snapshot{}, err
		}
	}
	minimum := s.rules.Grid.Minimum
	if defending {
		minimum = s.rules.Validation.ArenaMin
	}
	if len(resolved.teams) == 0 || len(resolved.teams[0].Heroes) < minimum {
		return Snapshot{}, ErrNotReady
	}
	out := Snapshot{Role: role, Mode: preset.Mode, PresetVersion: preset.Version, Source: source, Squads: make([]growth.Result, len(resolved.teams)),
		Power: make([]int64, len(resolved.teams))}
	for i, team := range resolved.teams {
		if len(team.Heroes) == 0 {
			continue
		}
		if preset.legacy == nil && team.CommanderGeneralID == 0 {
			return Snapshot{}, ErrNotReady
		}
		result, err := baker.BakeDetailed(resolved.account, team)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%w: %v", ErrNotReady, err)
		}
		out.Squads[i] = result
		for _, unit := range result.Units {
			power := battle.CalcUnitPower(unit.Stats, unit.PassiveLevel, unit.UltLevel)
			if power > math.MaxInt64-out.Power[i] {
				out.Power[i] = math.MaxInt64
				break
			}
			out.Power[i] += power
		}
	}
	var err error
	out.ID, err = s.ids.Next()
	return out, err
}

func legacyDraft(legacy lineup, state roleState) (Draft, error) {
	ids := make(map[int]int64, len(state.heroes))
	for id, hero := range state.heroes {
		ids[hero.GeneralID] = id
	}
	squad := Squad{FormationID: legacy.FormationID, TreasureID: legacy.TreasureID, MountTrait: legacy.MountTrait,
		CommanderInstanceID: ids[legacy.Commander], VanguardInstanceID: ids[legacy.Vanguard], Members: make([]Selection, 0, len(legacy.Slots))}
	for _, member := range legacy.Slots {
		id, ok := ids[member.GeneralID]
		if !ok {
			return Draft{}, ErrOwnership
		}
		var stratagemID int64
		if member.StratagemInstanceID != nil {
			parsed, err := strconv.ParseInt(*member.StratagemInstanceID, 10, 64)
			if err == nil && parsed > 0 {
				stratagemID = parsed
			}
		}
		squad.Members = append(squad.Members, Selection{Row: member.Row, Col: member.Col, GeneralInstanceID: id, StratagemInstanceID: stratagemID})
	}
	return Draft{Squads: []Squad{squad}}, nil
}

func resolveLegacy(legacy lineup, state roleState) (growth.Formation, error) {
	byCfg := make(map[int]growth.Hero, len(state.heroes))
	for _, hero := range state.heroes {
		byCfg[hero.GeneralID] = hero
	}
	dupe := uint16(0)
	f := growth.Formation{CommanderGeneralID: legacy.Commander, VanguardGeneralID: legacy.Vanguard, FormationID: legacy.FormationID,
		TreasureID: legacy.TreasureID, TreasureLegacyStars: legacy.LegacyStars, MountTrait: legacy.MountTrait, Heroes: make([]growth.Hero, 0, len(legacy.Slots))}
	for _, member := range legacy.Slots {
		hero, ok := byCfg[member.GeneralID]
		if !ok {
			return growth.Formation{}, ErrOwnership
		}
		if member.Row < 0 || member.Row >= 3 || member.Col < 0 || member.Col >= 4 {
			return growth.Formation{}, ErrInvalid
		}
		hero.Slot = member.Row*4 + member.Col
		if dupe&(1<<hero.Slot) != 0 {
			return growth.Formation{}, ErrInvalid
		}
		dupe |= 1 << hero.Slot
		hero = legacyStratagem(hero, member)
		f.Heroes = append(f.Heroes, hero)
	}
	return f, nil
}
