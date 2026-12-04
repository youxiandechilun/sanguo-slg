package pve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamedata"
)

type campaignTestRepo struct {
	state    account.State
	rows     map[[2]string][]byte
	receipts map[string]Receipt
	assets   map[string]int64
	ids      int64
	xp       int64
	terrain  int
	captures int
	failed   bool
	last     Encounter
}

func (r *campaignTestRepo) Transact(ctx context.Context, _ model.Role, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *campaignTestRepo) Get(_ context.Context, _ model.Role, mode, key string) ([]byte, error) {
	return r.rows[[2]string{mode, key}], nil
}
func (r *campaignTestRepo) Put(_ context.Context, _ model.Role, mode, key string, body []byte) error {
	r.rows[[2]string{mode, key}] = body
	return nil
}
func (r *campaignTestRepo) FindReceipt(_ context.Context, _ model.Role, key string) (Receipt, bool, error) {
	value, ok := r.receipts[key]
	return value, ok, nil
}
func (r *campaignTestRepo) SaveReceipt(_ context.Context, _ model.Role, key string, receipt Receipt) error {
	r.receipts[key] = receipt
	return nil
}
func (r *campaignTestRepo) Progress(_ context.Context, _ model.Role) (account.State, error) {
	return r.state, nil
}
func (r *campaignTestRepo) SettlePVE(_ context.Context, _ model.Role, _ string, mutation account.PVESettlement) (account.MutationResult, error) {
	if r.assets["stamina"] < mutation.StaminaSpent {
		return account.MutationResult{}, inventory.ErrInsufficient
	}
	r.assets["stamina"] -= mutation.StaminaSpent
	switch mutation.Mode {
	case account.MainFirst:
		if mutation.MainStage != r.state.MainClears+1 {
			return account.MutationResult{}, account.ErrUnavailable
		}
		r.state.MainClears = mutation.MainStage
		r.xp += mutation.Experience
	case account.MainRepeat:
		r.xp += mutation.StaminaSpent * 10
	default:
		r.xp += mutation.Experience
	}
	return account.MutationResult{MainClears: r.state.MainClears, Experience: r.xp}, nil
}
func (r *campaignTestRepo) RecordTutorialTerrain(_ context.Context, _ model.Role, _ string, _ int) (account.MutationResult, error) {
	r.terrain++
	return account.MutationResult{}, nil
}
func (r *campaignTestRepo) CompleteTutorialTrial(_ context.Context, _ model.Role, _ string) (account.MutationResult, error) {
	r.state.TutorialFlags |= 1
	return account.MutationResult{}, nil
}
func (*campaignTestRepo) SyncStamina(context.Context, model.Role) error { return nil }
func (r *campaignTestRepo) ApplyWithReason(_ context.Context, _ model.Role, _, _ string, changes []inventory.Delta) error {
	for _, change := range changes {
		if r.assets[change.Asset]+change.Amount < 0 {
			return inventory.ErrInsufficient
		}
	}
	for _, change := range changes {
		r.assets[change.Asset] += change.Amount
	}
	return nil
}
func (r *campaignTestRepo) Balance(_ context.Context, _ model.Role, asset string) (int64, error) {
	return r.assets[asset], nil
}
func (r *campaignTestRepo) Next() (int64, error) { r.ids++; return r.ids, nil }
func (r *campaignTestRepo) Capture(_ context.Context, _ model.Role) (Team, error) {
	r.captures++
	return Team{Units: []battle.SquadUnit{{UnitID: "g1", GeneralID: 3401, IsCommander: true, Stats: battle.StatBlock{battle.StatHP: 60}}},
		Conditional: map[string]map[string]float64{"g1": {"front_guard": .1}}, ConfigVersion: "fixed"}, nil
}
func (*campaignTestRepo) Reserves(context.Context, model.Role, []int) (Team, error) {
	return Team{}, ErrInvalid
}
func (r *campaignTestRepo) Run(_ context.Context, _ Player, c Encounter) (Outcome, error) {
	r.last = c
	replay := battle.BattleReplay{WinnerSide: 0, TotalTicks: 400, TickRateHz: 10, FinalUnits: []battle.UnitResult{
		{UnitID: "g1", Side: 0, CarryState: battle.CarryState{HP: 1}},
	}}
	if r.failed {
		replay.WinnerSide = 1
		replay.ResultReason = "timeout_defender"
	}
	return Outcome{Replay: replay, Won: !r.failed}, nil
}

func campaignFixture(t *testing.T) (*Service, *campaignTestRepo, *time.Time, model.Role) {
	t.Helper()
	role := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 1}
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, clock.Location())
	store := &campaignTestRepo{state: account.State{RoleCard: account.RoleCard{Role: role, Level: 18}},
		rows: make(map[[2]string][]byte), receipts: make(map[string]Receipt), assets: map[string]int64{"stamina": 120, "gold": 200}}
	deps := Dependencies{State: store, Accounts: store, Assets: store, Teams: store, IDs: store}
	campaign, err := LoadCampaign("../../configs", deps)
	if err != nil {
		t.Fatal(err)
	}
	afk, err := LoadAFK("../../configs", deps)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewService(store, store, store, func() time.Time { return now }, campaign, afk)
	if err != nil {
		t.Fatal(err)
	}
	return srv, store, &now, role
}

func campaignDecode[T any](t *testing.T, result Result) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(result.Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCampaignTrialUsesProductionBattleRules(t *testing.T) {
	service, players, _, role := campaignFixture(t)
	tables, err := gamedata.NewStore("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	service.battles = NewEngineRunner(tables.EncounterCatalog, players)
	trial, err := service.Execute(context.Background(), role, Command{Mode: "campaign", Action: "trial", RequestID: "battle-trial"})
	if err != nil {
		t.Fatal(err)
	}
	presentation := trial.Presentation
	if trial.Replay == nil || len(trial.Replay.Events) == 0 || presentation == nil || presentation.SceneType != "trial" ||
		len(presentation.InitialUnits) < 2 || presentation.InitialUnits[0].GeneralID != 6401 || presentation.InitialUnits[1].GeneralID != 6101 {
		t.Fatalf("actual trial did not produce a replay of both borrowed generals: %+v", presentation)
	}
	if !campaignDecode[campaignBattleResult](t, trial).Trial || len(trial.Rewards) != 0 || players.captures != 0 || players.state.MainClears != 0 {
		t.Fatal("trial used an owned lineup or changed campaign progression")
	}
}

func TestSpecialPveCanonicalSidesMatchReplayAndLeaveInputsUntouched(t *testing.T) {
	store, err := gamedata.NewStore("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	tables, _ := store.EncounterCatalog()
	var units [6]battle.SquadUnit
	_, err = tables.Baker.BakeInto(growth.Account{Level: 5}, growth.Formation{
		Side: 0, Heroes: []growth.Hero{{UnitID: "hero", GeneralID: 3401, Level: 5, Stars: 1, Slot: 0}},
	}, &units)
	if err != nil {
		t.Fatal(err)
	}
	boss := units[0]
	boss.UnitID = "boss"
	defenders := []battle.SquadUnit{boss}
	runner := NewEngineRunner(store.EncounterCatalog, nil)
	result, err := runner.Run(context.Background(), Player{Seed: 72}, Encounter{
		Scene: "demon_boss", Attackers: units[:1], DefenderUnits: defenders, DurationSeconds: 1, InfiniteHealth: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	initial := result.Presentation.InitialUnits
	if len(initial) != 2 || initial[0].Side != 0 || initial[1].Side != 1 || defenders[0].Side != 0 {
		t.Fatalf("invalid canonical sides or modified input: presentation=%+v, defender side=%d", initial, defenders[0].Side)
	}
	for _, final := range result.Replay.FinalUnits {
		for _, unit := range initial {
			if unit.UnitID == final.UnitID && unit.Side != final.Side {
				t.Fatalf("invalid side for %s: presentation=%d, replay=%d", unit.UnitID, unit.Side, final.Side)
			}
		}
	}
}

func TestCampaignTrialFirstClearAndSweep(t *testing.T) {
	s, store, now, role := campaignFixture(t)
	ctx := context.Background()
	trial := Command{Mode: campaignMode, Action: "trial", RequestID: "trial"}
	result, err := s.Execute(ctx, role, trial)
	if err != nil || !campaignDecode[campaignBattleResult](t, result).Trial || len(store.last.Attackers) != 2 ||
		store.last.Attackers[0].GeneralID != 6401 || store.last.Attackers[1].GeneralID != 6101 ||
		store.last.Scene != "trial" || len(result.Rewards) != 0 || store.xp != 0 || store.state.MainClears != 0 {
		t.Fatalf("trial changed progression: %+v err=%v", result, err)
	}
	if replay, err := s.Execute(ctx, role, trial); err != nil || replay.Replay == nil {
		t.Fatalf("trial receipt = %+v %v", replay, err)
	}
	if _, err := s.Execute(ctx, role, Command{Mode: campaignMode, Action: "trial", RequestID: "new-trial"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("second trial = %v", err)
	}
	locked := Command{Mode: campaignMode, Action: "fight", RequestID: "future", Stage: 2}
	if _, err := s.Execute(ctx, role, locked); !errors.Is(err, ErrLocked) {
		t.Fatalf("future stage = %v", err)
	}
	for i := 1; i <= 3; i++ {
		request := Command{Mode: campaignMode, Action: "fight", RequestID: fmt.Sprint("fight", i), Stage: i}
		out, err := s.Execute(ctx, role, request)
		if err != nil {
			t.Fatal(err)
		}
		row := campaignDecode[campaignBattleResult](t, out)
		if !row.FirstClear || row.Stars != 3 || row.Stamina != 0 || row.BestStars != 3 {
			t.Fatalf("first clear %+v", row)
		}
		if _, err = s.Execute(ctx, role, request); err != nil {
			t.Fatal(err)
		}
		*now = now.Add(time.Minute)
	}
	if store.assets["normal_recruit_token"] != 10 || store.assets["stamina"] != 120 || store.xp != 1379 {
		t.Fatalf("wrong first clear awards: bag=%v exp=%d", store.assets, store.xp)
	}
	result, err = s.Execute(ctx, role, Command{Mode: campaignMode, Action: "sweep", RequestID: "sweep", Stage: 3, Count: 2})
	if err != nil {
		t.Fatal(err)
	}
	row := campaignDecode[campaignBattleResult](t, result)
	if row.Experience != 120 || row.Stamina != 12 || store.assets["normal_recruit_token"] != 10 ||
		store.assets["stamina"] != 108 || store.xp != 1499 || store.state.MainClears != 3 {
		t.Fatalf("sweep changed progression: %+v assets=%+v XP=%d", row, store.assets, store.xp)
	}
}

func TestCampaignFireSnapshotResumeAndCleanOnTerminal(t *testing.T) {
	s, store, _, role := campaignFixture(t)
	ctx := context.Background()
	store.state.MainClears = 7
	if _, err := s.Execute(ctx, role, Command{Mode: campaignMode, Action: "fight", Stage: 8, RequestID: "no-snapshot"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("first 1-8 fight without durable snapshot = %v", err)
	}
	start := Command{Mode: campaignMode, Action: "start", Stage: 8, RequestID: "start"}
	result, err := s.Execute(ctx, role, start)
	if err != nil {
		t.Fatal(err)
	}
	attempt := campaignDecode[campaignAttemptStatus](t, result)
	if !attempt.Active || !attempt.Loan || attempt.Ignited || attempt.Reference == "" || store.terrain != 1 || store.captures != 1 {
		t.Fatalf("attempt = %+v", attempt)
	}
	ignite := Command{Mode: campaignMode, Action: "ignite", RequestID: "ignite", Reference: attempt.Reference, Stage: 8}
	result, err = s.Execute(ctx, role, ignite)
	if err != nil || !campaignDecode[campaignAttemptStatus](t, result).Ignited {
		t.Fatalf("ignition = %+v %v", result, err)
	}
	if _, err := s.Execute(ctx, role, ignite); err != nil {
		t.Fatalf("same ignition request = %v", err)
	}
	ignite.RequestID = "ignite-again"
	if _, err := s.Execute(ctx, role, ignite); !errors.Is(err, ErrConflict) {
		t.Fatalf("second ignition = %v", err)
	}
	resume := Command{Mode: campaignMode, Action: "resume", Reference: attempt.Reference}
	result, err = s.Execute(ctx, role, resume)
	if err != nil {
		t.Fatal(err)
	}
	current := campaignDecode[campaignAttemptStatus](t, result)
	if !current.Ignited || current.Reference != attempt.Reference || store.captures != 1 {
		t.Fatalf("resume %+v", current)
	}
	store.failed = true
	fight := Command{Mode: campaignMode, Action: "fight", Stage: 8, Reference: attempt.Reference, RequestID: "fight-timeout"}
	result, err = s.Execute(ctx, role, fight)
	if err != nil {
		t.Fatal(err)
	}
	if row := campaignDecode[campaignBattleResult](t, result); row.Outcome != "timeout" || row.Stamina != 0 {
		t.Fatalf("timeout %+v", row)
	}
	if !store.last.Ignite || store.last.LoanStratagemID != 101 || store.last.LoanStratagemLevel != 1 ||
		store.last.Seed <= 0 || store.last.Conditional["g1"]["front_guard"] != .1 ||
		store.state.MainClears != 7 || store.assets["stamina"] != 120 {
		t.Fatalf("stored tutorial snapshot or timeout %+v, %+v", store.last, store.assets)
	}
	if _, err = s.Execute(ctx, role, resume); !errors.Is(err, ErrNotFound) {
		t.Fatalf("timeout left attempt available: %v", err)
	}

	start.RequestID = "start-again"
	result, err = s.Execute(ctx, role, start)
	if err != nil {
		t.Fatal(err)
	}
	next := campaignDecode[campaignAttemptStatus](t, result)
	if next.Ignited || next.Reference == attempt.Reference || store.captures != 2 {
		t.Fatalf("next attempt %+v", next)
	}
	store.failed = false
	fight.RequestID, fight.Reference = "fight-next", next.Reference
	if _, err = s.Execute(ctx, role, fight); err != nil {
		t.Fatal(err)
	}
	if store.state.MainClears != 8 || store.last.Ignite || store.last.LoanStratagemID != 101 || store.assets["stamina"] != 120 {
		t.Fatalf("new attempt failed: %+v %+v", store.last, store.assets)
	}
	fight.RequestID, fight.Reference = "repeat", ""
	if _, err = s.Execute(ctx, role, fight); err != nil {
		t.Fatal(err)
	}
	if store.last.LoanStratagemID != 0 || store.assets["stamina"] != 114 {
		t.Fatalf("repeat borrowed or charged wrongly %+v", store.last)
	}
}

func TestCampaignEnemyBudgetAndStarCutoffs(t *testing.T) {
	d, err := LoadCampaign("../../configs", Dependencies{})
	if err != nil {
		t.Fatal(err)
	}
	mode := d.(*campaignDungeon)
	if len(mode.tables.Stages) != 400 {
		t.Fatalf("stages = %d", len(mode.tables.Stages))
	}
	first, err := mode.createEncounter(Player{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	guard := first.Defenders[0]
	if guard.Stats[battle.StatHP] != 605 || guard.Stats[battle.StatATK] != 62 || guard.Stats[battle.StatDEF] != 30 || guard.GeneralID != 3102 {
		t.Fatalf("first NPC %+v", guard)
	}
	last, err := mode.createEncounter(Player{}, 20)
	if err != nil {
		t.Fatal(err)
	}
	leader := last.Defenders[len(last.Defenders)-1]
	if !leader.Commander || leader.GeneralID != 6401 || leader.Troop != battle.TroopCav || leader.Stats[battle.StatHP] <= last.Defenders[0].Stats[battle.StatHP] {
		t.Fatalf("weighted main commander %+v", leader)
	}
	for _, test := range []struct{ ticks, casualties, stars int }{{400, 0, 3}, {401, 0, 2}, {380, 1, 2}, {380, 2, 2}, {380, 3, 1}} {
		units := make([]battle.UnitResult, 4)
		for i := test.casualties; i < len(units); i++ {
			units[i].CarryState.HP = 1
		}
		out := Outcome{Won: true, Replay: battle.BattleReplay{TickRateHz: 10, TotalTicks: test.ticks, FinalUnits: units}}
		if actual, err := mode.rate(&out); err != nil || actual != test.stars {
			t.Fatalf("stars %v = %d %v", test, actual, err)
		}
	}
}
