package pve

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/pkg/gamedata"
)

type PublishedBattleCatalog func() (gamedata.BattleTables, map[int]gamedata.GeneralCfg)

type EngineRunner struct {
	catalog PublishedBattleCatalog
	teams   PlayerTeams
}

func NewEngineRunner(catalog PublishedBattleCatalog, teams PlayerTeams) *EngineRunner {
	return &EngineRunner{catalog: catalog, teams: teams}
}

func (r *EngineRunner) Run(ctx context.Context, p Player, match Encounter) (Outcome, error) {
	if err := ctx.Err(); err != nil {
		return Outcome{}, err
	}
	attackers := slices.Clone(match.Attackers)
	version := match.ConfigVersion
	if len(attackers) == 0 {
		team, err := r.teams.Capture(ctx, p.Role)
		if err != nil {
			return Outcome{}, err
		}
		attackers, version = slices.Clone(team.Units), team.ConfigVersion
	}
	tables, roster := r.catalog()
	if version != "" && version != tables.Version {
		return Outcome{}, ErrConflict
	}
	if len(attackers) < 1 || len(attackers) > 6 {
		return Outcome{}, ErrLocked
	}
	for i := range attackers {
		attackers[i].Side = 0
		if attackers[i].Modifiers == nil {
			attackers[i].Modifiers = match.Conditional[attackers[i].UnitID]
		}
	}
	if match.LoanStratagemID > 0 {
		selected := 0
		for i := range attackers {
			if attackers[i].IsCommander {
				selected = i
				break
			}
		}
		if attackers[selected].StratagemID != match.LoanStratagemID {
			attackers[selected].StratagemID = match.LoanStratagemID
			attackers[selected].StratagemLevel = max(1, match.LoanStratagemLevel)
		}
	}
	defenders := slices.Clone(match.DefenderUnits)
	if len(defenders) == 0 {
		var err error
		defenders, err = r.npcTeams(tables, roster, match)
		if err != nil {
			return Outcome{}, err
		}
	}
	if len(defenders) < 1 || len(defenders) > 6 {
		return Outcome{}, ErrInvalid
	}
	for i := range defenders {
		defenders[i].Side = 1
		if defenders[i].Modifiers == nil {
			defenders[i].Modifiers = match.Conditional[defenders[i].UnitID]
		}
	}
	for _, team := range [][]battle.SquadUnit{attackers, defenders} {
		for _, u := range team {
			if err := tables.Rules.ValidateSquad(u); err != nil {
				return Outcome{}, fmt.Errorf("validate PVE squad: %w", err)
			}
		}
	}
	seed := match.Seed
	if seed == 0 {
		seed = p.Seed
	}
	scene := match.Scene
	if scene == "" {
		scene = "pve"
	}
	replay := battle.SimulateWithScenario(battle.BattleRequest{Seed: seed, SceneType: scene, Terrain: match.Terrain, Weather: match.Weather, Attackers: attackers, Defenders: defenders},
		tables.Rules, battle.Scenario{Mechanic: match.Mechanic, Ignite: match.Ignite, DurationSeconds: match.DurationSeconds, InfiniteDefender: match.InfiniteHealth, CarryHP: scene == "bagua_maze"})
	if err := ctx.Err(); err != nil {
		return Outcome{}, err
	}
	initialUnits := make([]BattleInitialUnit, 0, len(attackers)+len(defenders))
	for _, team := range [][]battle.SquadUnit{attackers, defenders} {
		for _, u := range team {
			initialUnits = append(initialUnits, BattleInitialUnit{
				UnitID: u.UnitID, GeneralID: u.GeneralID, Name: u.Name, Side: u.Side,
				Row: u.Row, Col: u.Col, Troop: u.Troop,
			})
		}
	}
	return Outcome{
		Replay: replay, Attackers: attackers, Damage: dealtDamage(replay, attackers, defenders),
		Won: replay.WinnerSide == 0,
		Presentation: &BattlePresentation{
			SceneType: scene, Terrain: match.Terrain, ConfigVersion: tables.Version, InitialUnits: initialUnits,
		},
	}, nil
}

func (r *EngineRunner) npcTeams(tables gamedata.BattleTables, roster map[int]gamedata.GeneralCfg, match Encounter) ([]battle.SquadUnit, error) {
	if len(match.Defenders) < 1 || len(match.Defenders) > 6 {
		return nil, ErrInvalid
	}
	units := make([]battle.SquadUnit, 0, len(match.Defenders))
	for i, cfg := range match.Defenders {
		g, ok := roster[cfg.GeneralID]
		if !ok && cfg.GeneralID == 0 {
			for _, candidate := range roster {
				if candidate.Troop == string(cfg.Troop) && (g.ID == 0 || candidate.ID < g.ID) {
					g = candidate
				}
			}
			ok = g.ID > 0
		}
		if !ok || cfg.Row < 0 || cfg.Row >= 3 || cfg.Col < 0 || cfg.Col >= 4 {
			return nil, ErrInvalid
		}
		troop := cfg.Troop
		if troop == "" {
			troop = battle.TroopType(g.Troop)
		}
		u := battle.SquadUnit{UnitID: "npc:" + strconv.Itoa(i), GeneralID: g.ID, Name: g.Name, Level: max(1, cfg.Level), Side: 1, Row: cfg.Row, Col: cfg.Col, Troop: troop, Stats: cfg.Stats, IsCommander: cfg.Commander,
			PassiveLevel: max(1, cfg.PassiveLevel), UltLevel: max(1, cfg.UltimateLevel), StratagemID: cfg.StratagemID, StratagemLevel: cfg.StratagemLevel}
		if u.Stats[battle.StatHP] <= 0 {
			f := growth.Formation{Side: 1, Heroes: []growth.Hero{{UnitID: u.UnitID, GeneralID: g.ID, Level: u.Level, Stars: 1, Slot: cfg.Row*4 + cfg.Col}}}
			var baked [6]battle.SquadUnit
			if _, err := tables.Baker.BakeInto(growth.Account{Level: u.Level}, f, &baked); err != nil {
				return nil, err
			}
			u.Stats = baked[0].Stats
		}
		units = append(units, u)
	}
	return units, nil
}

func dealtDamage(replay battle.BattleReplay, attackers, defenders []battle.SquadUnit) int64 {
	var total int64
	for _, event := range replay.Events {
		if event.Damage <= 0 || event.Type == "shield" {
			continue
		}
		var attacker, defender bool
		for _, u := range attackers {
			attacker = attacker || event.ActorID == u.UnitID || strings.HasPrefix(event.ActorID, u.UnitID+"/decoy/")
		}
		for _, u := range defenders {
			defender = defender || event.TargetID == u.UnitID
		}
		if attacker && defender {
			total += min(event.Damage, math.MaxInt64-total)
		}
	}
	return total
}
