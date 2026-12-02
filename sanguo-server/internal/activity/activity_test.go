package activity

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type activityTestRole struct{ origin, id int64 }

func testRoleKey(role model.Role) activityTestRole {
	return activityTestRole{role.OriginServerID, role.RoleID}
}

type activityTestData struct {
	states   map[stateKey]json.RawMessage
	events   map[string][32]byte
	actions  map[string]actionReceipt
	balances map[string]int64
}

type activityTestTx struct {
	role activityTestRole
	data activityTestData
}

type activityTestTxKey struct{}

type activityTestRepo struct {
	roles         map[activityTestRole]activityTestData
	opened        map[int64]time.Time
	roleCalls     int
	loadKeys      []stateKey
	ledgerReasons []string
	failReceipt   error
}

func testMap[K comparable, V any](items map[K]V) map[K]V {
	if items == nil {
		return make(map[K]V)
	}
	return maps.Clone(items)
}

func (r *activityTestRepo) WithRole(ctx context.Context, role model.Role, work roleWork) error {
	r.roleCalls++
	key := testRoleKey(role)
	if nested, ok := ctx.Value(activityTestTxKey{}).(*activityTestTx); ok {
		if nested.role != key {
			return ErrInvalid
		}
		return work(ctx, r.opened[key.origin])
	}
	prior := r.roles[key]
	tx := &activityTestTx{role: key, data: activityTestData{
		states: testMap(prior.states), events: testMap(prior.events),
		actions: testMap(prior.actions), balances: testMap(prior.balances),
	}}
	if err := work(context.WithValue(ctx, activityTestTxKey{}, tx), r.opened[key.origin]); err != nil {
		return err
	}
	r.roles[key] = tx.data
	return nil
}

func testActivityTx(ctx context.Context) *activityTestTx {
	return ctx.Value(activityTestTxKey{}).(*activityTestTx)
}

func (r *activityTestRepo) LoadStates(ctx context.Context, _ model.Role, keys []stateKey) (map[stateKey]playerState, error) {
	r.loadKeys = append(r.loadKeys, keys...)
	states := make(map[stateKey]playerState, len(keys))
	for _, key := range keys {
		if raw := testActivityTx(ctx).data.states[key]; len(raw) > 0 {
			var state playerState
			if err := json.Unmarshal(raw, &state); err != nil {
				return nil, err
			}
			states[key] = state
		}
	}
	return states, nil
}

func (*activityTestRepo) SaveStates(ctx context.Context, _ model.Role, states map[stateKey]playerState, _ time.Time) error {
	for key, state := range states {
		raw, err := json.Marshal(state)
		if err != nil {
			return err
		}
		testActivityTx(ctx).data.states[key] = raw
	}
	return nil
}

func (*activityTestRepo) EventReceipt(ctx context.Context, _ model.Role, id string) ([32]byte, bool, error) {
	digest, found := testActivityTx(ctx).data.events[id]
	return digest, found, nil
}

func (*activityTestRepo) SaveEventReceipt(ctx context.Context, _ model.Role, id string, digest [32]byte, _ time.Time) error {
	testActivityTx(ctx).data.events[id] = digest
	return nil
}

func (*activityTestRepo) ActionReceipt(ctx context.Context, _ model.Role, id string) (actionReceipt, bool, error) {
	receipt, found := testActivityTx(ctx).data.actions[id]
	return receipt, found, nil
}

func (r *activityTestRepo) SaveActionReceipt(ctx context.Context, _ model.Role, receipt actionReceipt, _ time.Time) error {
	if r.failReceipt != nil {
		return r.failReceipt
	}
	testActivityTx(ctx).data.actions[receipt.Result.RequestID] = receipt
	return nil
}

func (r *activityTestRepo) ApplyWithReason(ctx context.Context, _ model.Role, _, reason string, deltas []inventory.Delta) error {
	r.ledgerReasons = append(r.ledgerReasons, reason)
	balances := testActivityTx(ctx).data.balances
	for _, delta := range deltas {
		if balances[delta.Asset]+delta.Amount < 0 {
			return inventory.ErrInsufficient
		}
		balances[delta.Asset] += delta.Amount
	}
	return nil
}

func fixtureActivityService(t *testing.T, now *time.Time, states *StateRegistry, definitions ...Definition) (*Service, *activityTestRepo, model.Role) {
	t.Helper()
	templates := &TemplateRegistry{}
	if err := RegisterBuiltins(templates); err != nil {
		t.Fatal(err)
	}
	catalog, err := compileCatalog(definitions, templates, states, func(item string) bool { return item == inventory.Copper })
	if err != nil {
		t.Fatal(err)
	}
	role := model.Role{ServerID: 101, OriginServerID: 101, RoleID: 1}
	repo := &activityTestRepo{roles: make(map[activityTestRole]activityTestData), opened: map[int64]time.Time{role.OriginServerID: *now}}
	return NewService(catalog, repo, repo, func() time.Time { return *now }), repo, role
}

func TestActivityConditionsFoldEventsAndReverseRefundOnPaymentDay(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 16, 30, 0, 0, time.UTC)
	var levelReads int
	states := &StateRegistry{}
	if err := states.Register("account_level", func(context.Context, model.Role, string) (int64, error) {
		levelReads++
		return 9, nil
	}); err != nil {
		t.Fatal(err)
	}
	service, _, role := fixtureActivityService(t, &now, states, Definition{
		ID: "commission", Name: "悬赏", Type: "task_ladder", Cycle: Cycle{Type: "weekly"},
		Gate: &ConditionExpr{Rule: &Rule{Operator: "state", Metric: "account_level", Target: 5}},
		Options: json.RawMessage(`{"tasks":[
			{"id":"all_modes","condition":{"all":[
				{"rule":{"operator":"sum","metric":"recharge_fen","target":2500}},
				{"rule":{"operator":"sum","metric":"recharge_fen","subject":"sku_a","target":1200}},
				{"rule":{"operator":"count","metric":"recharge_fen","min_event_amount":600,"target":3}},
				{"any":[
					{"rule":{"operator":"max","metric":"recharge_fen","target":1000}},
					{"rule":{"operator":"state","metric":"account_level","target":9}}
				]},
				{"rule":{"operator":"distinct_days","metric":"recharge_fen","daily_min_amount":600,"target":3}},
				{"rule":{"operator":"distinct_days","metric":"recharge_fen","daily_min_amount":600,"consecutive":true,"target":2}}
			]},"rewards":[{"item_id":"copper","quantity":5}]},
			{"id":"already_met","condition":{"rule":{"operator":"state","metric":"account_level","target":9}},
			"rewards":[{"item_id":"copper","quantity":2}]}
		]}`),
	})
	check := func(wantClaims int, values []int64) {
		t.Helper()
		previousReads := levelReads
		list, err := service.List(ctx, role)
		if err != nil || len(list.Activities) != 1 || list.ClaimableCount != wantClaims || levelReads-previousReads != 1 {
			t.Fatalf("activity list = %+v, %v, state reads = %d", list, err, levelReads-previousReads)
		}
		conditions := list.Activities[0].Data.(ladderView).Tasks[0].Condition.All
		any := conditions[3].Any
		actual := []int64{conditions[0].Value, conditions[1].Value, conditions[2].Value,
			any[0].Value, any[1].Value, conditions[4].Value, conditions[5].Value}
		if !slices.Equal(actual, values) || any[0].Met || !any[1].Met || !conditions[3].Met {
			t.Fatalf("condition values = %v and OR = %+v, want %v", actual, conditions[3], values)
		}
	}
	check(1, []int64{0, 0, 0, 0, 9, 0, 0})
	dayOne := time.Date(2026, 11, 30, 15, 30, 0, 0, time.UTC)
	dayTwo, dayFour := dayOne.Add(time.Hour), dayOne.Add(3*24*time.Hour)
	a, b := model.ActivityFact{Metric: "recharge_fen", Subject: "sku_a", Amount: 600}, model.ActivityFact{Metric: "recharge_fen", Subject: "sku_b", Amount: 600}
	for _, event := range []struct {
		id    string
		at    time.Time
		facts []model.ActivityFact
	}{
		{"first", dayOne, []model.ActivityFact{a, b}},
		{"first", dayOne, []model.ActivityFact{b, a}},
		{"second", dayTwo, []model.ActivityFact{a}},
		{"third", dayFour, []model.ActivityFact{{Metric: "recharge_fen", Subject: "sku_b", Amount: 700}}},
		{"minor", dayFour, []model.ActivityFact{{Metric: "recharge_fen", Subject: "sku_a", Amount: 100}}},
	} {
		if err := service.RecordActivity(ctx, role, event.id, event.at, event.facts); err != nil {
			t.Fatal(err)
		}
	}
	check(2, []int64{2600, 1300, 3, 700, 9, 3, 2})
	if err := service.RecordActivity(ctx, role, "first", dayOne, []model.ActivityFact{b}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed event receipt = %v", err)
	}
	a.Amount = -600
	if err := service.RecordActivity(ctx, role, "refund", dayTwo, []model.ActivityFact{a}); err != nil {
		t.Fatal(err)
	}
	check(1, []int64{2000, 700, 3, 700, 9, 2, 1})
	if _, err := service.Execute(ctx, role, Command{Action: "claim", ActivityID: "commission", Key: "all_modes", RequestID: "post_refund"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("claim after refund = %v", err)
	}
}

func TestActivityIndexSkipsUnmatchedAndClosedEvents(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	start, end := now.Add(-48*time.Hour), now.Add(-24*time.Hour)
	options := func(metric, subject string) json.RawMessage {
		return json.RawMessage(`{"tasks":[{"id":"item","condition":{"rule":{"operator":"sum","metric":"` + metric + `","subject":"` + subject + `","target":1}},"rewards":[{"item_id":"copper","quantity":1}]}]}`)
	}
	service, repo, role := fixtureActivityService(t, &now, &StateRegistry{},
		Definition{ID: "wanted", Name: "wanted", Type: "task_ladder", Cycle: Cycle{Type: "daily"}, Options: options("gain", "ore")},
		Definition{ID: "other", Name: "other", Type: "task_ladder", Cycle: Cycle{Type: "daily"}, Options: options("spend", "ore")},
		Definition{ID: "closed", Name: "closed", Type: "task_ladder", Cycle: Cycle{Type: "fixed", StartAt: &start, EndAt: &end}, Options: options("gain", "ore")},
	)
	for _, event := range []struct {
		at   time.Time
		fact model.ActivityFact
	}{
		{now, model.ActivityFact{Metric: "untracked", Subject: "ore", Amount: 8}},
		{now, model.ActivityFact{Metric: "gain", Subject: "cotton", Amount: 8}},
		{start, model.ActivityFact{Metric: "gain", Subject: "ore", Amount: 8}},
	} {
		if err := service.RecordActivity(ctx, role, "ignored", event.at, []model.ActivityFact{event.fact}); err != nil {
			t.Fatal(err)
		}
	}
	if repo.roleCalls != 0 || len(repo.loadKeys) != 0 {
		t.Fatalf("unmatched events accessed repository: %d, %v", repo.roleCalls, repo.loadKeys)
	}
	if err := service.RecordActivity(ctx, role, "active", now, []model.ActivityFact{{Metric: "gain", Subject: "ore", Amount: 8}}); err != nil {
		t.Fatal(err)
	}
	if repo.roleCalls != 1 || !slices.Equal(repo.loadKeys, []stateKey{{ActivityID: "wanted", CycleKey: "daily:20261204"}}) {
		t.Fatalf("indexed delivery loaded %v across %d transactions", repo.loadKeys, repo.roleCalls)
	}
}

func TestActivityActionTransactionAndOriginReceipts(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	service, repo, role := fixtureActivityService(t, &now, &StateRegistry{}, Definition{
		ID: "market", Name: "礼包兑换", Type: "exchange_shop", Cycle: Cycle{Type: "open_days", StartDay: 1, EndDay: 5},
		Options: json.RawMessage(`{"offers":[{"id":"offer","limit":1,"costs":[{"item_id":"copper","quantity":2}],"rewards":[{"item_id":"copper","quantity":3}]}]}`),
	})
	key := testRoleKey(role)
	repo.roles[key] = activityTestData{balances: map[string]int64{inventory.Copper: 1}}
	cmd := Command{Action: "exchange", ActivityID: "market", RequestID: "request", Key: "offer"}
	if _, err := service.Execute(ctx, role, cmd); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("reward cannot cover cost before payment: %v", err)
	}
	state := repo.roles[key]
	if len(state.states) != 0 || len(state.actions) != 0 || state.balances[inventory.Copper] != 1 || !slices.Equal(repo.ledgerReasons, []string{"activity.cost"}) {
		t.Fatalf("insufficient balance committed changes: %+v", state)
	}
	state.balances[inventory.Copper] = 2
	repo.failReceipt = errors.New("receipt unavailable")
	if _, err := service.Execute(ctx, role, cmd); !errors.Is(err, repo.failReceipt) {
		t.Fatalf("receipt write failure = %v", err)
	}
	state = repo.roles[key]
	if len(state.states) != 0 || len(state.actions) != 0 || state.balances[inventory.Copper] != 2 ||
		!slices.Equal(repo.ledgerReasons[1:], []string{"activity.cost", "activity.reward"}) {
		t.Fatalf("receipt failure did not roll back state and assets: %+v", state)
	}
	repo.failReceipt = nil
	first, err := service.Execute(ctx, role, cmd)
	if err != nil || repo.roles[key].balances[inventory.Copper] != 3 {
		t.Fatalf("retry = %+v, %v, balance = %d", first, err, repo.roles[key].balances[inventory.Copper])
	}
	moved := role
	moved.ServerID = 202
	if result, err := service.Execute(ctx, moved, cmd); err != nil || !reflect.DeepEqual(result, first) || len(repo.ledgerReasons) != 5 {
		t.Fatalf("merged role action changed the receipt or applied ledger again: %+v, %v", result, err)
	}
	if result, err := service.Receipt(ctx, moved, cmd.RequestID); err != nil || !reflect.DeepEqual(result, first) {
		t.Fatalf("receipt on merged server = %+v, %v", result, err)
	}
	otherOrigin := moved
	otherOrigin.OriginServerID = moved.ServerID
	if _, err := service.Receipt(ctx, otherOrigin, cmd.RequestID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("receipt leaked into a different origin: %v", err)
	}
	modified := cmd
	modified.Quantity = 1
	if _, err := service.Execute(ctx, moved, modified); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed fingerprint = %v", err)
	}
	modified.RequestID = "another"
	if _, err := service.Execute(ctx, moved, modified); !errors.Is(err, ErrConflict) {
		t.Fatalf("cycle limit changed after merge: %v", err)
	}
	now = now.AddDate(0, 0, 7)
	if result, err := service.Execute(ctx, moved, cmd); err != nil || !reflect.DeepEqual(result, first) {
		t.Fatalf("retry after cycle closure = %+v, %v", result, err)
	}
}

func TestActivityCheckInUpdatesItsOwnTaskWithoutOverwritingState(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	service, _, role := fixtureActivityService(t, &now, &StateRegistry{}, Definition{
		ID: "checkins", Name: "签到", Type: "task_ladder", Cycle: Cycle{Type: "weekly"},
		Options: json.RawMessage(`{"sign_in":true,"tasks":[{
			"id":"signed","condition":{"rule":{"operator":"sum","metric":"sign_in","subject":"checkins","target":1}},
			"rewards":[{"item_id":"copper","quantity":2}]
		}]}`),
	})
	command := Command{Action: "check_in", ActivityID: "checkins", RequestID: "first"}
	if _, err := service.Execute(ctx, role, command); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(ctx, role, command); err != nil {
		t.Fatalf("check-in replay = %v", err)
	}
	view, err := service.List(ctx, role)
	if err != nil || len(view.Activities) != 1 || view.ClaimableCount != 1 {
		t.Fatalf("check-in view = %+v, %v", view, err)
	}
	ladder := view.Activities[0].Data.(ladderView)
	if !ladder.SignedToday || ladder.Tasks[0].Condition.Value != 1 {
		t.Fatalf("check-in and its event did not persist together: %+v", ladder)
	}
}
