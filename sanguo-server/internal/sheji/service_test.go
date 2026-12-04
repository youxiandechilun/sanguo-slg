package sheji

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type memoryReceipt struct {
	hash   [32]byte
	result Result
}
type memoryRoleKey struct {
	role model.Role
	key  string
}
type memoryScoreKey struct {
	role model.Role
	week int
}

type testWorld struct {
	mu       sync.Mutex
	cities   map[int]City
	orders   map[model.Role]Orders
	receipt  map[memoryRoleKey]memoryReceipt
	score    map[memoryScoreKey]Standing
	mail     map[memoryRoleKey][]inventory.Delta
	credit   map[memoryRoleKey][]inventory.Delta
	tutorial map[model.Role]int
	week     int
	sequence int64
	opened   time.Time
}

func (w *testWorld) Next() (int64, error) { w.sequence++; return w.sequence, nil }
func (w *testWorld) Within(ctx context.Context, fn func(context.Context) error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return fn(ctx)
}
func (w *testWorld) Season(context.Context, int64, seasonLock) (int, error) {
	if w.week == 0 {
		return 0, ErrNotFound
	}
	return w.week, nil
}
func (w *testWorld) Init(_ context.Context, _ int64, week int, rules []cityRule) error {
	w.week = week
	for _, r := range rules {
		w.cities[r.ID] = City{ID: r.ID, Tier: r.Tier, ScoreRate: int64(r.Score)}
	}
	return nil
}
func (w *testWorld) SetWeek(_ context.Context, _ int64, value int) error { w.week = value; return nil }
func (*testWorld) LockRole(context.Context, model.Role) error            { return nil }
func (w *testWorld) Cities(_ context.Context, _ int64, _ bool) ([]City, error) {
	out := make([]City, 0, len(w.cities))
	for _, c := range w.cities {
		out = append(out, c)
	}
	return out, nil
}
func (w *testWorld) City(_ context.Context, _ int64, id int, _ bool) (City, error) {
	c, ok := w.cities[id]
	if !ok {
		return c, ErrNotFound
	}
	return c, nil
}
func (w *testWorld) Owned(_ context.Context, role model.Role) (City, error) {
	for _, c := range w.cities {
		if c.Owner == role {
			return c, nil
		}
	}
	return City{}, ErrNotFound
}
func (w *testWorld) PutCity(_ context.Context, _ int64, c City) error {
	if c.Owner.RoleID != 0 {
		for id, other := range w.cities {
			if id != c.ID && other.Owner == c.Owner {
				return ErrConflict
			}
		}
	}
	w.cities[c.ID] = c
	return nil
}
func (w *testWorld) ClearCities(_ context.Context, _ int64, rev int64) error {
	for id, row := range w.cities {
		w.cities[id] = City{Tier: row.Tier, ID: id, Version: rev, ScoreRate: row.ScoreRate}
	}
	return nil
}
func (w *testWorld) Orders(_ context.Context, role model.Role) (Orders, error) {
	return w.orders[role], nil
}
func (w *testWorld) PutOrders(_ context.Context, role model.Role, orders Orders) error {
	orders.id = 1
	w.orders[role] = orders
	return nil
}
func (w *testWorld) Receipt(_ context.Context, role model.Role, key string) ([32]byte, Result, bool, error) {
	row, ok := w.receipt[memoryRoleKey{role, key}]
	return row.hash, row.result, ok, nil
}
func (w *testWorld) PutReceipt(_ context.Context, role model.Role, key string, hash [32]byte, result Result) error {
	w.receipt[memoryRoleKey{role, key}] = memoryReceipt{hash, result}
	return nil
}
func (w *testWorld) AddScore(_ context.Context, role model.Role, week int, score, reached int64) error {
	key := memoryScoreKey{role, week}
	old := w.score[key]
	old.Role, old.Score, old.Reached = role, old.Score+score, max(old.Reached, reached)
	w.score[key] = old
	return nil
}
func (w *testWorld) StandingPage(_ context.Context, server int64, week, offset, limit int) ([]Standing, error) {
	var out []Standing
	for key, s := range w.score {
		if key.week == week && key.role.ServerID == server {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Standing) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Reached != b.Reached {
			if a.Reached < b.Reached {
				return -1
			}
			return 1
		}
		if a.Role.RoleID < b.Role.RoleID {
			return -1
		}
		return 1
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	if offset >= len(out) {
		return nil, nil
	}
	return out[offset:min(len(out), offset+limit)], nil
}
func (w *testWorld) MarkRank(_ context.Context, role model.Role, week, rank int) error {
	key := memoryScoreKey{role, week}
	row := w.score[key]
	row.Rank = rank
	w.score[key] = row
	return nil
}
func (w *testWorld) Rankings(ctx context.Context, role model.Role, week int, _ int64, _ bool) ([]Standing, error) {
	return w.StandingPage(ctx, role.ServerID, week, 0, 100)
}
func (w *testWorld) Progress(_ context.Context, role model.Role) (account.State, error) {
	return account.State{RoleCard: account.RoleCard{Role: role, Level: 25}}, nil
}
func (w *testWorld) RecordTutorialCity(_ context.Context, role model.Role, _ string) (account.MutationResult, error) {
	w.tutorial[role]++
	return account.MutationResult{}, nil
}
func (w *testWorld) Server(_ context.Context, id int64) (account.Server, error) {
	return account.Server{ID: id, OpenedAt: w.opened}, nil
}
func (w *testWorld) ApplyWithReason(_ context.Context, role model.Role, key, _ string, rows []inventory.Delta) error {
	entry := memoryRoleKey{role, key}
	if _, ok := w.credit[entry]; ok {
		return ErrConflict
	}
	w.credit[entry] = rows
	return nil
}
func (w *testWorld) EnqueueRanked(ctx context.Context, role model.Role, key, subject string, rows []inventory.Delta) error {
	return w.Enqueue(ctx, role, key, subject, rows)
}

func (w *testWorld) Enqueue(_ context.Context, role model.Role, key, _ string, rows []inventory.Delta) error {
	entry := memoryRoleKey{role, key}
	if _, ok := w.mail[entry]; ok {
		return ErrConflict
	}
	w.mail[entry] = rows
	return nil
}

func fixture(t *testing.T) (*Service, *testWorld, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, clock.Location())
	w := &testWorld{opened: now.AddDate(0, 0, -4), cities: make(map[int]City), orders: make(map[model.Role]Orders),
		receipt: make(map[memoryRoleKey]memoryReceipt), score: make(map[memoryScoreKey]Standing), mail: make(map[memoryRoleKey][]inventory.Delta),
		credit: make(map[memoryRoleKey][]inventory.Delta), tutorial: make(map[model.Role]int)}
	service := NewService(testRules(t), w, nil, nil, w, w, w, w, nil, func() time.Time { return now })
	if err := service.SettleDue(context.Background(), 1, now); err != nil {
		t.Fatal(err)
	}
	return service, w, &now
}

func TestStatusKeepsVIPOrderRecoveryAnchor(t *testing.T) {
	svc, world, now := fixture(t)
	role := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 10}
	command := Command{Action: "status"}
	initial, err := svc.read(context.Background(), role, 5, command, world.week, *now, world.opened)
	if err != nil || initial.Orders == nil || initial.Orders.Quantity != svc.rules.InitialOrders || world.orders[role].ResumeAt == 0 {
		t.Fatalf("initial orders: %+v, %v", initial.Orders, err)
	}
	then := now.Add(time.Duration(svc.rules.RegenMinutes) * time.Minute)
	updated, err := svc.read(context.Background(), role, 5, command, world.week, then, world.opened)
	if err != nil || updated.Orders == nil || updated.Orders.Quantity != svc.rules.InitialOrders+1 {
		t.Fatalf("recovered orders: %+v, %v", updated.Orders, err)
	}
}

func TestConcurrentCityDecisionAndAtomicSwap(t *testing.T) {
	s, w, now := fixture(t)
	ctx := context.Background()
	users := []model.Role{{ServerID: 1, OriginServerID: 1, RoleID: 10}, {ServerID: 1, OriginServerID: 2, RoleID: 20}}
	target := w.cities[51]
	week := w.week
	var wait sync.WaitGroup
	decisions := make(chan Result, 2)
	for i, role := range users {
		wait.Add(1)
		go func() {
			defer wait.Done()
			res, err := s.finishChallenge(ctx, role, Command{City: 51, RequestID: fmt.Sprint("capture", i)}, [32]byte{}, week, w.opened,
				captureAttempt{target: target, replay: battle.BattleReplay{WinnerSide: 0}})
			if err != nil {
				t.Error(err)
			} else {
				decisions <- res
			}
		}()
	}
	wait.Wait()
	close(decisions)
	wins, stale := 0, 0
	for value := range decisions {
		switch value.Outcome {
		case "win":
			wins++
			if value.OrdersSpent != 0 {
				t.Fatalf("first normal charged %+v", value)
			}
		case "stale":
			stale++
		}
	}
	if wins != 1 || stale != 1 || len(w.orders) != 1 {
		t.Fatalf("win/stale/orders = %d/%d/%d", wins, stale, len(w.orders))
	}
	owner := w.cities[51].Owner
	order := w.orders[owner]
	if !order.FreeNormalUsed || w.tutorial[owner] != 1 || order.Quantity != 6 || w.cities[51].Shield.Sub(*now) != 30*time.Minute {
		t.Fatalf("initial order/tutorial %v %+v", w.cities[51], order)
	}
	*now = now.Add(time.Hour)
	attempt := captureAttempt{target: w.cities[52], owned: w.cities[51], replay: battle.BattleReplay{WinnerSide: 1}}
	result, err := s.finishChallenge(ctx, owner, Command{City: 52, RequestID: "loss"}, [32]byte{}, week, w.opened, attempt)
	if err != nil || result.Outcome != "loss" || result.OrdersSpent != 1 || w.cities[51].Owner != owner {
		t.Fatalf("loss changed city or did not charge %+v %v", result, err)
	}
	attempt.replay.WinnerSide = 0
	result, err = s.finishChallenge(ctx, owner, Command{City: 52, RequestID: "swap"}, [32]byte{}, week, w.opened, attempt)
	if err != nil || result.Outcome != "win" || !w.cities[51].Occupied.IsZero() || w.cities[52].Owner != owner ||
		rewardAmount(result.Rewards, "sheji_coins") != 10 || w.orders[owner].Quantity != 4 {
		t.Fatalf("swap did not settle prior city %+v %v", result, err)
	}
	if _, err := s.finishChallenge(ctx, owner, Command{City: 52, RequestID: "swap"}, [32]byte{}, week, w.opened, attempt); err != nil || w.orders[owner].Quantity != 4 {
		t.Fatalf("swap replay spent again: %v", err)
	}
}

func TestMondayRolloverPaysProductionAndRankingOnce(t *testing.T) {
	s, w, now := fixture(t)
	ctx := context.Background()
	owner := model.Role{ServerID: 1, OriginServerID: 2, RoleID: 20}
	old, held := w.week, w.cities[51]
	held.Owner, held.Occupied, held.LastPaid = owner, *now, *now
	held.Defense = &formation.Snapshot{}
	w.cities[51] = held
	*now = now.AddDate(0, 0, 1).Add(5 * time.Minute)
	if err := s.SettleDue(ctx, 1, *now); err != nil {
		t.Fatal(err)
	}
	if err := s.SettleDue(ctx, 1, *now); err != nil {
		t.Fatal(err)
	}
	rank := w.score[memoryScoreKey{owner, old}]
	if rank.Score != 240 || rank.Rank != 1 || w.cities[51].Owner.RoleID != 0 || w.week == old || len(w.mail) != 2 {
		t.Fatalf("rollover rank=%+v week=%d mails=%v", rank, w.week, w.mail)
	}
	if got := rewardAmount(w.mail[memoryRoleKey{owner, fmt.Sprintf("sheji.rank:%d", old)}], "merit_badge"); got != 120 {
		t.Fatalf("rank merit = %d", got)
	}
	for key, items := range w.mail {
		if key.key == fmt.Sprintf("sheji.rank:%d", old) {
			continue
		}
		if rewardAmount(items, "sheji_coins") != 240 || rewardAmount(items, "copper_chest") != 6 {
			t.Fatalf("weekly production %+v", items)
		}
	}
}
