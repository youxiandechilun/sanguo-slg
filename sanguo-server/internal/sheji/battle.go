package sheji

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"strconv"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/pkg/gamedata"
)

type neutralFormation struct {
	ID        string
	Positions []int `json:"grid_slots"`
	Generals  []int `json:"general_ids"`
	Troops    []battle.TroopType
}

func loadNeutralFormations(dir string) (map[string]neutralFormation, error) {
	var campaign struct{ Encounters []neutralFormation }
	if err := readJSON(dir, "campaign", &campaign); err != nil {
		return nil, err
	}
	patterns := make(map[string]neutralFormation, 3)
	for _, p := range campaign.Encounters {
		switch p.ID {
		case "outpost", "vanguard", "command":
			if len(p.Generals) == 0 || len(p.Generals) != len(p.Positions) || len(p.Generals) != len(p.Troops) {
				return nil, ErrInvalid
			}
			patterns[p.ID] = p
		}
	}
	if len(patterns) != 3 {
		return nil, ErrInvalid
	}
	return patterns, nil
}

func (r *Rules) npcUnits(city cityRule, power int64, roster map[int]gamedata.GeneralCfg) ([]battle.SquadUnit, error) {
	id := "command"
	switch city.Tier {
	case "normal":
		id = "outpost"
	case "rare", "epic":
		id = "vanguard"
	}
	pattern := r.neutral[id]
	out := make([]battle.SquadUnit, 0, len(pattern.Generals))
	for i, gid := range pattern.Generals {
		g, ok := roster[gid]
		if !ok {
			return nil, ErrNotFound
		}
		slot := pattern.Positions[i]
		base := battle.CalcUnitPower(battle.StatBlock{battle.StatHP: g.BaseHP, battle.StatATK: g.BaseATK, battle.StatDEF: g.BaseDEF}, 1, 1)
		speed := battle.CalcUnitPower(battle.StatBlock{battle.StatSPD: g.BaseSPD}, 1, 1)
		scale := float64(max(1, power/int64(len(pattern.Generals))-speed)) / float64(max(1, base))
		out = append(out, battle.SquadUnit{UnitID: "sg-npc:" + strconv.Itoa(i), GeneralID: gid, Name: g.Name, Level: 1,
			Side: 1, Row: slot / 4, Col: slot % 4, Troop: pattern.Troops[i], PassiveLevel: 1, UltLevel: 1, IsCommander: i == len(pattern.Generals)-1,
			Stats: battle.StatBlock{battle.StatHP: max(1, g.BaseHP*scale), battle.StatATK: max(1, g.BaseATK*scale),
				battle.StatDEF: max(1, g.BaseDEF*scale), battle.StatSPD: g.BaseSPD, battle.StatCritDmg: 1.5}})
	}
	return out, nil
}

func (s *Service) fight(ctx context.Context, seedCity City, attack formation.Snapshot, protect time.Time, open time.Time) (battle.BattleReplay, error) {
	if err := ctx.Err(); err != nil {
		return battle.BattleReplay{}, err
	}
	tables, roster := s.catalog()
	if attack.Source.CatalogVersion != tables.Version {
		return battle.BattleReplay{}, ErrConflict
	}
	attackers, err := attack.BattleUnits(0, 0)
	if err != nil {
		return battle.BattleReplay{}, err
	}
	rule := s.rules.cities[seedCity.ID-1]
	var defenders []battle.SquadUnit
	if seedCity.Owner.RoleID == 0 {
		power := s.rules.neutralPower(rule, openingDay(protect, open))
		defenders, err = s.rules.npcUnits(rule, power, roster)
	} else {
		if seedCity.Defense == nil {
			legacy, loadErr := s.teams.Capture(ctx, seedCity.Owner, formation.Sheji)
			if loadErr != nil {
				return battle.BattleReplay{}, loadErr
			}
			seedCity.Defense = &legacy
		}
		defenders, err = seedCity.Defense.BattleUnits(0, 1)
		if err == nil {
			_, def, dmg := fatigue(rule, seedCity, protect)
			for i := range defenders {
				defenders[i].Stats[battle.StatDEF] = max(1, defenders[i].Stats[battle.StatDEF]*(1-def))
				defenders[i].Stats[battle.StatFinalDmgDown] -= dmg
			}
		}
	}
	if err != nil {
		return battle.BattleReplay{}, err
	}
	for _, team := range [][]battle.SquadUnit{attackers, defenders} {
		for _, unit := range team {
			if err := tables.Rules.ValidateSquad(unit); err != nil {
				return battle.BattleReplay{}, err
			}
		}
	}
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return battle.BattleReplay{}, err
	}
	replay := battle.SimulateWithRules(battle.BattleRequest{Seed: int64(binary.LittleEndian.Uint64(entropy[:])),
		SceneType: "sheji", Terrain: "city", Attackers: attackers, Defenders: defenders}, tables.Rules)
	return replay, ctx.Err()
}

func snapshotHasStratagem(snapshot formation.Snapshot, stat int) bool {
	for _, squad := range snapshot.Squads {
		for _, unit := range squad.Units {
			if unit.StratagemID == stat {
				return true
			}
		}
	}
	return false
}
