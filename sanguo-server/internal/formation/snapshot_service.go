package formation

import (
	"context"
	"maps"
	"slices"
	"sync/atomic"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
)

const captureCacheSize = 128

type captureKey struct {
	role    model.Role
	mode    Mode
	version int64
	source  SnapshotSource
}

type captureEntry struct {
	key      captureKey
	snapshot Snapshot
}

type captureCache [captureCacheSize]atomic.Pointer[captureEntry]

func (c *captureCache) slot(key captureKey) *atomic.Pointer[captureEntry] {
	hash := uint64(key.role.RoleID) ^ uint64(key.role.ServerID)<<32 ^ uint64(key.role.OriginServerID)<<11
	hash = (hash ^ hash>>33) * 0xff51afd7ed558ccd
	for i := range key.mode {
		hash = (hash ^ uint64(key.mode[i])) * 1099511628211
	}
	return &c[(hash^hash>>33)&(captureCacheSize-1)]
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	snapshot.Power = slices.Clone(snapshot.Power)
	snapshot.Squads = slices.Clone(snapshot.Squads)
	for i := range snapshot.Squads {
		squad := &snapshot.Squads[i]
		squad.Units = slices.Clone(squad.Units)
		for j := range squad.Units {
			unit := &squad.Units[j]
			if unit.Carry != nil {
				carry := *unit.Carry
				unit.Carry = &carry
			}
			unit.Modifiers = maps.Clone(unit.Modifiers)
		}
		squad.Conditional = maps.Clone(squad.Conditional)
		for unit, modifiers := range squad.Conditional {
			squad.Conditional[unit] = maps.Clone(modifiers)
		}
	}
	return snapshot
}

func (s *Service) capture(ctx context.Context, role model.Role, mode Mode, version string, baker *growth.Baker) (Snapshot, error) {
	var snapshot Snapshot
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		preset, err := s.repo.Preset(tx, role, mode)
		if err != nil {
			return err
		}
		source.CatalogVersion = version
		key := captureKey{role: role, mode: mode, version: preset.Version, source: source}
		slot := s.captureCache.slot(key)
		if entry := slot.Load(); entry != nil && entry.key == key {
			snapshot = cloneSnapshot(entry.snapshot)
			snapshot.ID, err = s.ids.Next()
			return err
		}
		snapshot, err = s.bakeWithCatalog(tx, role, source, preset, false, baker)
		if err != nil {
			return err
		}
		immutable := cloneSnapshot(snapshot)
		immutable.ID = 0
		slot.Store(&captureEntry{key: key, snapshot: immutable})
		return nil
	})
	return snapshot, err
}

// match orders player locks across concurrent challenges and freezes both sides before releasing them.
func (s *Service) match(ctx context.Context, attacker model.Role, opponent int64, mode Mode) ([2]Team, error) {
	var teams [2]Team
	if !validRole(attacker) || opponent <= 0 || !s.rules.validMode(mode) {
		return teams, ErrInvalid
	}
	version, baker := s.baker()
	err := s.repo.Within(ctx, func(tx context.Context) error {
		defender, err := s.repo.RoleOnServer(tx, attacker.ServerID, opponent)
		if err != nil {
			return err
		}
		first, second := attacker, defender
		if second.RoleID < first.RoleID {
			first, second = second, first
		}
		if _, err := s.repo.LockSource(tx, first); err != nil {
			return err
		}
		if _, err := s.repo.LockSource(tx, second); err != nil {
			return err
		}
		attack, err := s.capture(tx, attacker, mode, version, baker)
		if err != nil {
			return err
		}
		var defend Snapshot
		if mode == Arena {
			defend, err = s.defense(tx, defender, mode, version, baker)
		} else {
			defend, err = s.capture(tx, defender, mode, version, baker)
		}
		if err != nil {
			return err
		}
		teams[0].Baked, err = attack.BattleUnits(0, 0)
		if err != nil {
			return err
		}
		teams[0].ConfigVersion = attack.Source.CatalogVersion
		teams[1].Baked, err = defend.BattleUnits(0, 1)
		teams[1].ConfigVersion = defend.Source.CatalogVersion
		return err
	})
	return teams, err
}
