package formation

import (
	"context"
	"errors"
	"math"
	"strconv"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
)

// OpeningMetric reads the current authoritative formation and growth state for
// an opening contest. Unsupported days have no formation-derived metric.
func (s *Service) OpeningMetric(ctx context.Context, role model.Role, day int) (string, int64, error) {
	if !validRole(role) {
		return "", 0, ErrInvalid
	}
	var metric string
	switch day {
	case 2:
		metric = "barracks_and_equip_level_sum"
	case 4:
		metric = "equipped_gem_and_refine_level_sum"
	case 6:
		metric = "mount_and_barracks_level_sum"
	case 7:
		metric = "max_formation_power"
	default:
		return "", 0, nil
	}
	version, baker := s.baker()
	var result int64
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		source.CatalogVersion = version
		state, err := s.repo.LoadGrowth(tx, role, source)
		if err != nil {
			return err
		}
		switch day {
		case 2:
			result = openingBarracks(state.account) + equipmentEnhancement(state.heroes)
		case 4:
			result, err = s.openingMainEquipment(tx, role, state, baker)
		case 6:
			result = openingBarracks(state.account) + int64(min(10, max(0, state.account.MountRank)/2))
		case 7:
			var powers RankedPowers
			powers, err = s.currentPresetPowers(tx, role, state, baker)
			result = powers.Strongest
		}
		return err
	})
	return metric, result, err
}

func openingBarracks(a growth.Account) int64 {
	var sum int64
	for _, kind := range []string{"spear", "cav", "archer", "shield"} {
		sum += int64(max(0, a.Barracks[kind]))
	}
	return sum
}

func equipmentEnhancement(heroes map[int64]growth.Hero) int64 {
	var ranks map[string]int
	for id, hero := range heroes {
		for slot, piece := range hero.Equipment {
			ranks = addOpeningItem(ranks, piece.InstanceID, strconv.FormatInt(id, 10)+"/"+slot, piece.Enhance)
		}
	}
	return sumOpeningItems(ranks)
}

func (s *Service) openingMainEquipment(ctx context.Context, role model.Role, state roleState, baker *growth.Baker) (int64, error) {
	preset, err := s.repo.Preset(ctx, role, PVE)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var draft []growth.Hero
	if preset.legacy != nil {
		team, err := resolveLegacy(*preset.legacy, state)
		if err != nil {
			return 0, err
		}
		draft = team.Heroes
	} else if len(preset.Draft.Squads) > 0 {
		draft = make([]growth.Hero, 0, len(preset.Draft.Squads[0].Members))
		for _, slot := range preset.Draft.Squads[0].Members {
			if hero, ok := state.heroes[slot.GeneralInstanceID]; ok {
				draft = append(draft, hero)
			}
		}
	}
	heroIDs := make(map[string]bool, len(draft))
	var gems, equipment map[string]int
	for _, hero := range draft {
		id := hero.UnitID
		if id == "" || heroIDs[id] {
			continue
		}
		heroIDs[id] = true
		for slot, piece := range hero.Equipment {
			equipment = addOpeningItem(equipment, piece.InstanceID, id+"/"+slot, piece.Refine)
		}
		if len(hero.GemSlots) != 0 {
			for _, gem := range hero.GemSlots {
				gems = addOpeningItem(gems, gem.InstanceID, id+"/"+strconv.Itoa(gem.Slot), baker.GemLevel(gem.ItemID))
			}
			continue
		}
		// Legacy persisted jewels carry only their templates. The hero and slot
		// identify distinct equipped positions until the physical migration.
		for slot, item := range hero.Gems {
			gems = addOpeningItem(gems, "", id+"/"+strconv.Itoa(slot+1), baker.GemLevel(item))
		}
	}
	return sumOpeningItems(gems) + sumOpeningItems(equipment), nil
}

func addOpeningItem(levels map[string]int, id, legacy string, n int) map[string]int {
	if n <= 0 {
		return levels
	}
	if levels == nil {
		levels = make(map[string]int)
	}
	if id == "" {
		id = "legacy/" + legacy
	} else {
		id = "instance/" + id
	}
	levels[id] = max(levels[id], n)
	return levels
}

func sumOpeningItems(levels map[string]int) int64 {
	var sum int64
	for _, n := range levels {
		sum += int64(n)
	}
	return sum
}

type RankedPowers struct {
	Strongest, Primary int64
}

func (s *Service) RankCatalogVersion() string {
	version, _ := s.baker()
	return version
}

func (s *Service) RankedPowers(ctx context.Context, role model.Role) (RankedPowers, string, error) {
	version, baker := s.baker()
	var result RankedPowers
	err := s.repo.Within(ctx, func(tx context.Context) error {
		source, err := s.repo.LockSource(tx, role)
		if err != nil {
			return err
		}
		source.CatalogVersion = version
		rows, err := s.repo.Presets(tx, role)
		if err != nil || len(rows) == 0 {
			return err
		}
		state, err := s.repo.LoadGrowth(tx, role, source)
		if err != nil {
			return err
		}
		result, err = s.presetPowers(tx, role, rows, state, baker)
		return err
	})
	return result, version, err
}

func (s *Service) currentPresetPowers(ctx context.Context, role model.Role, state roleState, baker *growth.Baker) (RankedPowers, error) {
	rows, err := s.repo.Presets(ctx, role)
	if err != nil {
		return RankedPowers{}, err
	}
	return s.presetPowers(ctx, role, rows, state, baker)
}

func (s *Service) presetPowers(ctx context.Context, role model.Role, rows []Preset, state roleState, baker *growth.Baker) (RankedPowers, error) {
	usable := make([]Preset, 0, len(rows))
	stratagemSet := make(map[int64]struct{})
	for _, row := range rows {
		if row.legacy == nil {
			ids, err := s.rules.validateDraft(row.Mode, row.Draft)
			if err != nil {
				continue
			}
			for _, id := range ids {
				stratagemSet[id] = struct{}{}
			}
		}
		usable = append(usable, row)
	}
	var owned map[int64]growth.PhysicalStratagem
	var err error
	if len(stratagemSet) != 0 && s.stratagems != nil {
		keys := make([]int64, 0, len(stratagemSet))
		for id := range stratagemSet {
			keys = append(keys, id)
		}
		owned, err = s.stratagems.Stratagems(ctx, role, keys)
		if err != nil {
			return RankedPowers{}, err
		}
	}
	var result RankedPowers
	add := func(team growth.Formation, primary bool) {
		power := openingTeamPower(baker, state.account, team)
		result.Strongest = max(result.Strongest, power)
		if primary {
			result.Primary = power
		}
	}
	for _, row := range usable {
		if row.legacy != nil {
			team, err := resolveLegacy(*row.legacy, state)
			if err == nil {
				add(team, row.Mode == PVE)
			}
			continue
		}
		for i, squad := range row.Draft.Squads {
			if len(squad.Members) < s.rules.Grid.Minimum || squad.CommanderInstanceID == 0 {
				continue
			}
			team, err := s.rules.resolve(squad, state, owned)
			if err == nil {
				add(team, row.Mode == PVE && i == 0)
			}
		}
	}
	return result, nil
}

func openingTeamPower(baker *growth.Baker, a growth.Account, f growth.Formation) int64 {
	if len(f.Heroes) == 0 || baker == nil {
		return 0
	}
	out, err := baker.BakeDetailed(a, f)
	if err != nil {
		return 0
	}
	var power int64
	for _, unit := range out.Units {
		value := battle.CalcUnitPower(unit.Stats, unit.PassiveLevel, unit.UltLevel)
		if value > math.MaxInt64-power {
			return math.MaxInt64
		}
		power += value
	}
	return power
}
