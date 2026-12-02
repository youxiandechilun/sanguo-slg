package pve

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var routineConfigs = filepath.Join("..", "..", "configs")

type routineTestStore struct {
	data map[[2]string][]byte
}

func (f *routineTestStore) Get(_ context.Context, _ model.Role, mode, key string) ([]byte, error) {
	return f.data[[2]string{mode, key}], nil
}

func (f *routineTestStore) Put(_ context.Context, _ model.Role, mode, key string, data []byte) error {
	f.data[[2]string{mode, key}] = data
	return nil
}

type routineTestAssets struct{ values map[string]int64 }

func (f *routineTestAssets) ApplyWithReason(_ context.Context, _ model.Role, _, _ string, deltas []inventory.Delta) error {
	for _, d := range deltas {
		if f.values[d.Asset]+d.Amount < 0 {
			return inventory.ErrInsufficient
		}
	}
	for _, d := range deltas {
		f.values[d.Asset] += d.Amount
	}
	return nil
}

func (f *routineTestAssets) Balance(_ context.Context, _ model.Role, asset string) (int64, error) {
	return f.values[asset], nil
}

type routineTestAccount struct {
	AccountProgress
	assets     *routineTestAssets
	experience int64
	refreshed  int
}

func (f *routineTestAccount) SyncStamina(_ context.Context, _ model.Role) error {
	f.refreshed++
	return nil
}

func (f *routineTestAccount) SettlePVE(ctx context.Context, role model.Role, _ string, s account.PVESettlement) (account.MutationResult, error) {
	if s.Mode != account.Elite || s.StaminaSpent <= 0 {
		return account.MutationResult{}, ErrInvalid
	}
	if err := f.assets.ApplyWithReason(ctx, role, "", "", []inventory.Delta{{Asset: inventory.Stamina, Amount: -s.StaminaSpent}}); err != nil {
		return account.MutationResult{}, err
	}
	f.experience += s.StaminaSpent * 10
	return account.MutationResult{Experience: f.experience}, nil
}

func newRoutineTest() (Dependencies, *routineTestAssets, *routineTestAccount, Player) {
	now := time.Date(2026, 12, 2, 15, 59, 0, 0, time.UTC)
	player := Player{State: account.State{RoleCard: account.RoleCard{Role: model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 101},
		Level: 200}, OpenedAt: now.AddDate(0, 0, -30), MainClears: 400}, Now: now, Seed: 1234}
	store := &routineTestStore{data: make(map[[2]string][]byte)}
	assets := &routineTestAssets{values: map[string]int64{inventory.Gold: 2000, inventory.Stamina: 250}}
	accounts := &routineTestAccount{assets: assets}
	return Dependencies{State: store, Accounts: accounts, Assets: assets}, assets, accounts, player
}

func runRoutine(t *testing.T, m DungeonMode, p Player, c Command, o *Outcome) Result {
	t.Helper()
	ctx := context.Background()
	if err := m.Validate(ctx, p, c); err != nil {
		t.Fatal(err)
	}
	out, err := m.SettleRewards(ctx, p, c, o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func unpackRoutine[T any](t *testing.T, result Result) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(result.Data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func routineVictory() *Outcome {
	return &Outcome{Won: true, Attackers: []battle.SquadUnit{{UnitID: "one"}}, Replay: battle.BattleReplay{TickRateHz: 10, TotalTicks: 400,
		FinalUnits: []battle.UnitResult{{UnitID: "one", Side: 0, CarryState: battle.CarryState{HP: 100}},
			{UnitID: "shadow", Side: 0, CarryState: battle.CarryState{HP: 0}}}}}
}

func TestEliteCoverageAndIndependentDrops(t *testing.T) {
	d, _, _, p := newRoutineTest()
	mode, err := LoadElite(routineConfigs, d)
	if err != nil {
		t.Fatal(err)
	}
	m := mode.(*eliteModeRules)
	list := unpackRoutine[[]eliteEntry](t, runRoutine(t, m, p, Command{Action: "list"}, nil))
	if len(list) != 40 {
		t.Fatalf("elite list length %d", len(list))
	}
	seen := make(map[int]bool)
	for _, row := range list {
		seen[row.GeneralID] = true
	}
	if len(seen) != 40 {
		t.Fatalf("blue shard targets %d", len(seen))
	}
	filtered := unpackRoutine[[]eliteEntry](t, runRoutine(t, m, p, Command{Action: "list", GeneralID: 3101}, nil))
	if len(filtered) == 0 || filtered[0].Boss != 1 {
		t.Fatalf("target list %+v", filtered)
	}
	var minShard, maxShard int64 = 2, 1
	extraHits := make(map[string]int)
	for seed := int64(0); seed < 512; seed++ {
		rewards, err := m.rewards(m.stages[0], seed, 1)
		if err != nil || rewards[0].Asset != "general_shard_3101" {
			t.Fatalf("shard reward %+v %v", rewards, err)
		}
		minShard = min(minShard, rewards[0].Amount)
		maxShard = max(maxShard, rewards[0].Amount)
		for _, reward := range rewards[1:] {
			extraHits[reward.Asset]++
		}
	}
	if minShard != 1 || maxShard != 2 || len(extraHits) != len(m.rules.Extras) {
		t.Fatalf("observed %d..%d, extras %v", minShard, maxShard, extraHits)
	}
}

func TestEliteLocksSweepsAndUsesSharedVIPResetFirst(t *testing.T) {
	ctx := context.Background()
	deps, assets, accountTest, p := newRoutineTest()
	m, err := LoadElite(routineConfigs, deps)
	if err != nil {
		t.Fatal(err)
	}
	p.MainClears = 9
	challenge := Command{Action: "challenge", Stage: 1, RequestID: "challenge"}
	if err := m.Validate(ctx, p, challenge); !errors.Is(err, ErrLocked) {
		t.Fatalf("early Elite chapter %v", err)
	}
	p.MainClears = 10
	sweep := Command{Action: "sweep", Stage: 1, RequestID: "sweep"}
	if err := m.Validate(ctx, p, sweep); !errors.Is(err, ErrLocked) {
		t.Fatalf("unearned sweep %v", err)
	}
	runRoutine(t, m, p, challenge, &Outcome{})
	if assets.values[inventory.Stamina] != 250 || accountTest.experience != 0 {
		t.Fatal("loss spent stamina or granted experience")
	}
	result := runRoutine(t, m, p, challenge, routineVictory())
	row := unpackRoutine[eliteEntry](t, result)
	if row.Stars != 3 || row.Remaining != 2 || assets.values[inventory.Stamina] != 238 || accountTest.experience != 120 {
		t.Fatalf("challenge state %+v balance %d XP %d", row, assets.values[inventory.Stamina], accountTest.experience)
	}
	sweep.Count = 2
	if err := m.Validate(ctx, p, sweep); !errors.Is(err, ErrLocked) {
		t.Fatalf("VIP0 batch sweep %v", err)
	}
	p.VIP = 18
	runRoutine(t, m, p, sweep, nil)
	free := Command{Action: "reset", Stage: 1, RequestID: "free-reset"}
	freeRow := unpackRoutine[eliteEntry](t, runRoutine(t, m, p, free, nil))
	if freeRow.Remaining != 3 || freeRow.VIPFreeLeft != 0 || assets.values[inventory.Gold] != 2000 {
		t.Fatalf("free reset %+v", freeRow)
	}
	paid := Command{Action: "reset", Stage: 2, RequestID: "other-reset"}
	if err := m.Validate(ctx, p, paid); !errors.Is(err, ErrLocked) {
		t.Fatalf("stage 2 should require main stage 20, got %v", err)
	}
	p.MainClears = 20
	runRoutine(t, m, p, paid, nil)
	runRoutine(t, m, p, paid, nil)
	if assets.values[inventory.Gold] != 1850 {
		t.Fatalf("shared quota/paid prices %d", assets.values[inventory.Gold])
	}
	if err := m.Validate(ctx, p, paid); !errors.Is(err, ErrConflict) {
		t.Fatalf("paid reset limit %v", err)
	}
	p.Now = p.Now.Add(2 * time.Minute)
	resetDay := unpackRoutine[eliteEntry](t, runRoutine(t, m, p, paid, nil))
	if resetDay.PaidResets != 0 || assets.values[inventory.Gold] != 1850 {
		t.Fatalf("day rollover %+v", resetDay)
	}
}
