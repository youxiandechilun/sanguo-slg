package pve

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type specialTestTeams struct {
	power   int64
	primary int
	owned   map[int]bool
}

func mazeTestUnit(id int) battle.SquadUnit {
	var stats battle.StatBlock
	stats[battle.StatHP] = 100
	stats[battle.StatATK] = 50
	stats[battle.StatDEF] = 30
	stats[battle.StatSPD] = 40
	return battle.SquadUnit{UnitID: strconv.Itoa(id), GeneralID: id, Troop: battle.TroopSpear, Stats: stats}
}

func (f *specialTestTeams) Capture(context.Context, model.Role) (Team, error) {
	return Team{Power: f.power, ConfigVersion: "team-version", Units: []battle.SquadUnit{mazeTestUnit(f.primary)}}, nil
}

func (f *specialTestTeams) Reserves(_ context.Context, _ model.Role, ids []int) (Team, error) {
	var units []battle.SquadUnit
	for _, id := range ids {
		if !f.owned[id] {
			return Team{}, ErrLocked
		}
		units = append(units, mazeTestUnit(id))
	}
	return Team{Power: f.power, ConfigVersion: "team-version", Units: units}, nil
}

func mazeTestOutcome(e *Encounter, hp int64, won bool) *Outcome {
	var units []battle.UnitResult
	for _, u := range e.Attackers {
		units = append(units, battle.UnitResult{UnitID: u.UnitID, Side: 0, CarryState: battle.CarryState{HP: hp}})
	}
	return &Outcome{Attackers: e.Attackers, Replay: battle.BattleReplay{FinalUnits: units}, Won: won}
}

func newMazeTest(t *testing.T) (*BaguaMode, specialStore, specialWallet, *specialTestTeams, Player) {
	t.Helper()
	state, wallet := make(specialStore), make(specialWallet)
	teams := &specialTestTeams{power: 1000, primary: 3401, owned: map[int]bool{3401: true, 3201: true}}
	mode, err := LoadBagua(specialDir(), Dependencies{State: state, Assets: wallet, Teams: teams})
	if err != nil {
		t.Fatal(err)
	}
	p := specialTestPlayer(time.Date(2026, 12, 6, 23, 0, 0, 0, clock.Location()))
	return mode, state, wallet, teams, p
}

func TestBaguaFrozenSnapshotAndCombatReserves(t *testing.T) {
	ctx := context.Background()
	m, store, _, teams, p := newMazeTest(t)
	state, err := m.load(ctx, p)
	if err != nil || state.Power != 1000 || state.Week != 20261130 || state.Floor != 1 {
		t.Fatalf("initial maze %+v, %v", state, err)
	}
	chooser := m.choices(p, state)
	if len(chooser) != 3 || !reflect.DeepEqual(chooser, m.choices(p, state)) {
		t.Fatalf("nondeterministic maze nodes: %+v", chooser)
	}
	var path int
	for _, node := range chooser {
		if isMazeBattle(node.ID) {
			path = node.Index
			break
		}
	}
	if path == 0 {
		t.Fatalf("no combat option: %+v", chooser)
	}
	teams.power = 9000
	command := Command{Action: "choose", Choice: path, RequestID: "fight-first"}
	if err := m.Validate(ctx, p, command); err != nil {
		t.Fatal(err)
	}
	first, err := m.BuildEncounter(ctx, p, command)
	if err != nil || first == nil || first.Power != chooser[path-1].Power {
		t.Fatalf("frozen power encounter: %+v, %v", first, err)
	}
	if _, err := m.SettleRewards(ctx, p, command, mazeTestOutcome(first, 0, false)); err != nil {
		t.Fatal(err)
	}
	state, err = m.load(ctx, p)
	if err != nil || state.Floor != 1 || state.Selected != path || state.Health[3401].HP != 0 {
		t.Fatalf("loss should persist selected floor and death: %+v %v", state, err)
	}
	if _, err := m.BuildEncounter(ctx, p, command); !errors.Is(err, ErrLocked) {
		t.Fatalf("default dead team should block: %v", err)
	}
	state.Relics = append(state.Relics, "maze_rage", "maze_heal")
	if err := SaveState(ctx, store, p.Role, m.ID(), strconv.Itoa(state.Week), state); err != nil {
		t.Fatal(err)
	}
	command.Choice = 0
	command.Action = "challenge"
	command.RequestID = "reserve"
	command.GeneralIDs = []int{3201}
	reserve, err := m.BuildEncounter(ctx, p, command)
	if err != nil || reserve == nil || reserve.Attackers[0].GeneralID != 3201 || reserve.Attackers[0].Stats[battle.StatRageInit] != 400 {
		t.Fatalf("reserve team %+v, %v", reserve, err)
	}
	if _, err := m.SettleRewards(ctx, p, command, mazeTestOutcome(reserve, 20, true)); err != nil {
		t.Fatal(err)
	}
	state, err = m.load(ctx, p)
	if err != nil || state.Floor != 2 || state.Health[3401].HP != 0 || state.Health[3201].HP != 40 {
		t.Fatalf("new health and relic restoration %+v, %v", state, err)
	}
	p.Now = p.Now.Add(time.Hour)
	state, err = m.load(ctx, p)
	if err != nil || state.Week != 20261207 || state.Floor != 1 || state.Power != 9000 || len(state.Health) != 0 || len(state.Relics) != 0 {
		t.Fatalf("Monday reset state %+v, %v", state, err)
	}
}

func TestBaguaBossChestAndFountain(t *testing.T) {
	ctx := context.Background()
	m, store, wallet, _, p := newMazeTest(t)
	state, err := m.load(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	state.Floor = 15
	if err := SaveState(ctx, store, p.Role, m.ID(), strconv.Itoa(state.Week), state); err != nil {
		t.Fatal(err)
	}
	command := Command{Action: "challenge", RequestID: "last-boss"}
	enc, err := m.BuildEncounter(ctx, p, command)
	if err != nil || enc.Power != 1440 || len(enc.Defenders) != 6 {
		t.Fatalf("final boss power or army %+v, %v", enc, err)
	}
	result, err := m.SettleRewards(ctx, p, command, mazeTestOutcome(enc, 25, true))
	if err != nil || len(result.Rewards) != 6 || wallet.purchase(p.Role)["tiger_tally"] != 22 || wallet.purchase(p.Role)["wushuang_stone"] != 20 {
		t.Fatalf("wrong final chest %+v, %v", result, err)
	}
	if err := m.Validate(ctx, p, command); !errors.Is(err, ErrLocked) {
		t.Fatalf("completed floor can be cleared twice: %v", err)
	}
	standalone := mazeProgress{Health: map[int]mazeHealth{1: {HP: 0, Max: 100}, 2: {HP: 0, Max: 100}, 3: {HP: 45, Max: 100}}}
	if err := applyFountain(&standalone, m.nodes["fountain"], 2); err != nil {
		t.Fatal(err)
	}
	if standalone.Health[1].HP != 0 || standalone.Health[2].HP != 50 || standalone.Health[3].HP != 95 {
		t.Fatalf("wrong node healing: %+v", standalone.Health)
	}
}

func TestBaguaWeeklyFreeAndPaidRevive(t *testing.T) {
	ctx := context.Background()
	m, store, wallet, _, p := newMazeTest(t)
	s, err := m.load(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	s.Health = map[int]mazeHealth{3401: {HP: 0, Max: 100}}
	if err := SaveState(ctx, store, p.Role, m.ID(), strconv.Itoa(s.Week), s); err != nil {
		t.Fatal(err)
	}
	wallet.purchase(p.Role)[inventory.Gold] = 100
	paid := Command{Action: "revive", RequestID: "paid", Key: "paid"}
	if err := m.Validate(ctx, p, paid); !errors.Is(err, ErrLocked) {
		t.Fatalf("paid before free: %v", err)
	}
	free := Command{Action: "revive", RequestID: "free", Key: "free"}
	if _, err := m.SettleRewards(ctx, p, free, nil); err != nil {
		t.Fatal(err)
	}
	s, err = m.load(ctx, p)
	if err != nil || len(s.Health) != 0 || s.FreeUsed != 1 {
		t.Fatalf("free revive state %+v, %v", s, err)
	}
	if err := m.Validate(ctx, p, free); !errors.Is(err, ErrLocked) {
		t.Fatalf("additional free revive: %v", err)
	}
	if _, err := m.SettleRewards(ctx, p, paid, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(ctx, p, paid); !errors.Is(err, ErrLocked) || wallet.purchase(p.Role)[inventory.Gold] != 0 {
		t.Fatalf("second paid revive or configured charge wrong: %v", err)
	}
}

func TestBaguaMerchantOnlyDiscountsConfiguredEligibleOffers(t *testing.T) {
	m, _, _, _, _ := newMazeTest(t)
	if got := m.offersByID["general_store_gem_choice_all_1"]; got.ID == "" || got.Price[0].Asset != "copper" || got.Price[0].Amount != 1500 || got.MinDay != 4 {
		t.Fatalf("configured price discount %+v", got)
	}
	for _, offer := range m.offers {
		for _, item := range offer.Grants {
			if item.Asset == "weapon_soul" || item.Asset == "merit_badge" || item.Asset == "siege_blueprint" {
				t.Fatalf("restricted item leaked to maze merchant: %s", item.Asset)
			}
		}
	}
}
