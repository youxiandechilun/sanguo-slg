package formation

import (
	"context"
	"math"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
)

// CaptureReserves resolves selected generals from the role's whole roster without editing presets.
func (s *Service) CaptureReserves(ctx context.Context, role model.Role, generalIDs []int) (Snapshot, error) {
	if !validRole(role) || len(generalIDs) < 1 || len(generalIDs) > s.rules.Grid.Capacity {
		return Snapshot{}, ErrInvalid
	}
	var out Snapshot
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		source, err := s.repo.LockSource(ctx, role)
		if err != nil {
			return err
		}
		state, err := s.repo.LoadGrowth(ctx, role, source)
		if err != nil {
			return err
		}
		var held [6]growth.Hero
		for index, selected := range generalIDs {
			for _, candidate := range state.heroes {
				if candidate.GeneralID == selected {
					candidate.Slot = index%3*4 + index/3
					held[index] = candidate
					break
				}
			}
			if held[index].GeneralID == 0 {
				return ErrOwnership
			}
		}
		version, baker := s.baker()
		source.CatalogVersion = version
		formed, err := baker.BakeDetailed(state.account, growth.Formation{Heroes: held[:len(generalIDs)], CommanderGeneralID: generalIDs[0]})
		if err != nil {
			return ErrNotReady
		}
		var power int64
		for _, unit := range formed.Units {
			power += min(math.MaxInt64-power, battle.CalcUnitPower(unit.Stats, unit.PassiveLevel, unit.UltLevel))
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		out = Snapshot{ID: id, Role: role, Mode: PVE, Source: source, Squads: []growth.Result{formed}, Power: []int64{power}}
		return nil
	})
	return out, err
}
