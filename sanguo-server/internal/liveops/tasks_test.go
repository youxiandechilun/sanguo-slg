package liveops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type taskTestReceipt struct {
	hash  [32]byte
	value TaskClaimResult
}
type taskTestMemory struct {
	mu       sync.Mutex
	role     model.Role
	created  time.Time
	account  account.State
	profile  taskProfile
	days     map[int]taskDaily
	events   map[string][32]byte
	receipts map[string]taskTestReceipt
	unique   map[string]bool
	mail     map[string][]inventory.Delta
	asset    map[string][]inventory.Delta
	points   int64
}

func (m *taskTestMemory) WithTaskRole(ctx context.Context, role model.Role, fn taskTransaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.role != role {
		return ErrTaskNotFound
	}
	return fn(ctx, m.created)
}
func (m *taskTestMemory) TaskProfile(context.Context, model.Role) (taskProfile, error) {
	return m.profile, nil
}
func (m *taskTestMemory) PutTaskProfile(_ context.Context, _ model.Role, p taskProfile) error {
	p.ID = 1
	m.profile = p
	return nil
}
func (m *taskTestMemory) TaskDay(_ context.Context, _ model.Role, day int) (taskDaily, error) {
	return m.days[day], nil
}
func (m *taskTestMemory) PutTaskDay(_ context.Context, _ model.Role, day int, d taskDaily) error {
	d.ID = 2
	m.days[day] = d
	return nil
}
func (m *taskTestMemory) TaskEvent(_ context.Context, _ model.Role, id string) ([32]byte, bool, error) {
	r, ok := m.events[id]
	return r, ok, nil
}
func (m *taskTestMemory) PutTaskEvent(_ context.Context, _ model.Role, id string, _ time.Time, hash [32]byte) error {
	m.events[id] = hash
	return nil
}
func (m *taskTestMemory) NewTaskSubject(_ context.Context, _ model.Role, metric TaskMetric, subject string) (bool, error) {
	id := string(metric) + ":" + subject
	if m.unique[id] {
		return false, nil
	}
	m.unique[id] = true
	return true, nil
}
func (m *taskTestMemory) TaskReceipt(_ context.Context, _ model.Role, id string) ([32]byte, TaskClaimResult, bool, error) {
	r, ok := m.receipts[id]
	return r.hash, r.value, ok, nil
}
func (m *taskTestMemory) PutTaskReceipt(_ context.Context, _ model.Role, id string, hash [32]byte, r TaskClaimResult) error {
	m.receipts[id] = taskTestReceipt{hash, r}
	return nil
}
func (m *taskTestMemory) DueTaskRoles(_ context.Context, server, until, after int64, _ int) ([]model.Role, error) {
	if server == m.role.ServerID && after < m.role.RoleID && m.profile.ID > 0 &&
		m.profile.EndUnix <= until && !m.profile.Closed {
		return []model.Role{m.role}, nil
	}
	return nil, nil
}
func (m *taskTestMemory) Progress(_ context.Context, role model.Role) (account.State, error) {
	if m.role != role {
		return account.State{}, ErrTaskNotFound
	}
	return m.account, nil
}
func (m *taskTestMemory) ApplyWithReason(_ context.Context, _ model.Role, key, _ string, assets []inventory.Delta) error {
	if _, exists := m.asset[key]; exists {
		return ErrTaskConflict
	}
	m.asset[key] = slices.Clone(assets)
	return nil
}
func (m *taskTestMemory) Enqueue(_ context.Context, _ model.Role, key, _ string, assets []inventory.Delta) error {
	if _, exists := m.mail[key]; exists {
		return ErrTaskConflict
	}
	m.mail[key] = slices.Clone(assets)
	return nil
}
func (m *taskTestMemory) CreditActivity(_ context.Context, _ model.Role, _ time.Time, _ string, points int64) error {
	m.points += points
	return nil
}

func taskFixture(t *testing.T) (*TaskService, *taskTestMemory, *time.Time, model.Role) {
	t.Helper()
	rules, err := LoadTaskRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, clock.Location())
	role := model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 100}
	m := &taskTestMemory{role: role, created: now.Add(-time.Hour), account: account.State{RoleCard: account.RoleCard{Role: role, Level: 25}},
		days: make(map[int]taskDaily), events: make(map[string][32]byte), receipts: make(map[string]taskTestReceipt), unique: make(map[string]bool),
		mail: make(map[string][]inventory.Delta), asset: make(map[string][]inventory.Delta)}
	return NewTaskService(rules, m, m, m, m, func() time.Time { return now }).WithActivitySink(m), m, &now, role
}

func fullActivity() []TaskProgress {
	return []TaskProgress{
		{Metric: "login", Amount: 1}, {Metric: "afk_claim", Amount: 1}, {Metric: "normal_draws", Amount: 1},
		{Metric: "main_sweep", Amount: 5}, {Metric: "dungeon_clear", Amount: 4},
		{Metric: "arena_unranked_drill_completed", Amount: 3}, {Metric: "training_dungeon_clear", Amount: 1},
		{Metric: "elite_clear", Amount: 1}, {Metric: "tower_sweep_claim", Amount: 1},
	}
}

func taskGold(rows []inventory.Delta) int64 {
	var total int64
	for _, row := range rows {
		if row.Asset == "gold" {
			total += row.Amount
		}
	}
	return total
}

func TestTasksDailyAlternativesAtMost500AndReplay(t *testing.T) {
	s, m, now, role := taskFixture(t)
	ctx := context.Background()
	event := TaskEvent{ID: "play:all-success", Progress: fullActivity()}
	var work sync.WaitGroup
	for range 8 {
		work.Add(1)
		go func() {
			defer work.Done()
			if err := s.Record(ctx, role, event); err != nil {
				t.Error(err)
			}
		}()
	}
	work.Wait()
	state, err := s.Status(ctx, role)
	if err != nil || state.DailyPoints != 100 || m.points != 100 || len(state.OpeningTasks) != 100 || len(state.Achievements) != 53 ||
		len(state.DailyTasks) != 10 || len(state.DailyChests) != 5 {
		t.Fatalf("wrong task catalog or progress: points=%d, commercial=%d, err=%v", state.DailyPoints, m.points, err)
	}
	if m.profile.Opening["login_days"] != 1 || m.profile.Life["lifetime_activity_points"] != 100 {
		t.Fatalf("derived metrics = %+v", m.profile.Life)
	}
	var payout int64
	for _, chest := range state.DailyChests {
		input := TaskClaim{RequestID: "claim:" + chest.ID, Scope: TaskDailyChest, Key: chest.ID, Day: state.BusinessDay}
		first, err := s.Claim(ctx, role, input)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := s.Claim(ctx, role, input)
		if err != nil || !slices.Equal(replay.Grants, first.Grants) {
			t.Fatalf("receipt = %+v %v", replay, err)
		}
		payout += taskGold(first.Grants)
		input.RequestID = "another:" + chest.ID
		if repeat, err := s.Claim(ctx, role, input); err != nil || !repeat.Already || len(repeat.Grants) != 0 {
			t.Fatalf("different request duplicated award: %+v %v", repeat, err)
		}
	}
	if payout != 500 || len(m.asset) != 5 || m.profile.Life["claimed_activity_chests"] != 5 {
		t.Fatalf("daily total %d, movements=%d", payout, len(m.asset))
	}
	earliest := now.Add(-time.Minute)
	*now = clock.DayStart(*now).AddDate(0, 0, 1)
	if err := s.Record(ctx, role, TaskEvent{ID: "late", At: earliest, Progress: []TaskProgress{{Metric: "main_sweep", Amount: 2}}}); err != nil {
		t.Fatal(err)
	}
	current, err := s.Status(ctx, role)
	if err != nil || current.DailyPoints != 0 || m.profile.Life["lifetime_activity_points"] != 100 {
		t.Fatalf("late event polluted current day: %+v %v", current, err)
	}
	if _, err := s.Claim(ctx, role, TaskClaim{RequestID: "claim:late", Scope: TaskDailyChest, Key: "20", Day: state.BusinessDay}); !errors.Is(err, ErrTaskLocked) {
		t.Fatalf("expired daily award = %v", err)
	}
}

func TestTasksWeightedAndDistinctWithOriginalRoute(t *testing.T) {
	s, m, _, role := taskFixture(t)
	ctx := context.Background()
	input := TaskEvent{ID: "merge-compatible", Progress: []TaskProgress{
		{Metric: "main_sweep", Amount: 2}, {Metric: "earn_sheji_coins", Amount: 30},
		{Metric: "first_obtain_general", Amount: 1, Subject: "3401"},
		{Metric: "first_obtain_general", Amount: 1, Subject: "3201"},
		{Metric: "first_equip_slot", Amount: 1, Subject: "3401:weapon"},
	}}
	if err := s.Record(ctx, role, input); err != nil {
		t.Fatal(err)
	}
	if got := m.profile.Opening["sheji_or_campaign_credit"]; got != 40 {
		t.Fatalf("weighted overlapping event = %d", got)
	}
	if m.profile.Life["owned_generals"] != 2 || m.profile.Opening["collect_or_elite"] != 2 || m.profile.Opening["equipped_slots"] != 1 {
		t.Fatalf("multi-entity credits %+v", m.profile.Opening)
	}
	role.ServerID = 1002
	m.role = role
	if err := s.Record(ctx, role, input); err != nil {
		t.Fatalf("same origin could not replay after merge: %v", err)
	}
	input.Progress[0].Amount = 999
	if err := s.Record(ctx, role, input); !errors.Is(err, ErrTaskConflict) {
		t.Fatalf("different event payload = %v", err)
	}
	duplicate := TaskEvent{ID: "distinct-repeat", Progress: []TaskProgress{{Metric: "first_obtain_general", Amount: 1, Subject: "3401"}}}
	if err := s.Record(ctx, role, duplicate); err != nil {
		t.Fatal(err)
	}
	if m.profile.Life["owned_generals"] != 2 {
		t.Fatalf("duplicate general inflated progress")
	}
	role.OriginServerID = 1002
	if err := s.Record(ctx, role, duplicate); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("cross-origin event = %v", err)
	}
}

func TestOpeningPersonalCalendarAndLateMilestone(t *testing.T) {
	s, m, now, role := taskFixture(t)
	ctx := context.Background()
	*now = clock.DayStart(m.created).AddDate(0, 0, 6).Add(time.Hour)
	status, err := s.Status(ctx, role)
	if err != nil || status.OpeningDay != 7 {
		t.Fatalf("personal opening day %d %v", status.OpeningDay, err)
	}
	for _, goal := range s.rules.Opening {
		m.profile.Opening[goal.Metric] = max(m.profile.Opening[goal.Metric], goal.Target)
	}
	for i, goal := range s.rules.Opening {
		claim := TaskClaim{RequestID: fmt.Sprintf("opening-%d", i), Scope: TaskOpeningGoal, Key: goal.ID}
		if _, err := s.Claim(ctx, role, claim); err != nil {
			t.Fatalf("claim %s: %v", goal.ID, err)
		}
	}
	if m.profile.OpeningCount != 100 {
		t.Fatalf("completed %d opening objectives", m.profile.OpeningCount)
	}
	*now = clock.DayStart(m.created).AddDate(0, 0, 14)
	if err := s.SettleDue(ctx, role.ServerID, *now); err != nil {
		t.Fatal(err)
	}
	if err := s.SettleDue(ctx, role.ServerID, *now); err != nil {
		t.Fatal(err)
	}
	if !m.profile.Closed || len(m.mail) != 5 {
		t.Fatalf("late milestone grants=%d, closed=%v", len(m.mail), m.profile.Closed)
	}
	final := m.mail[taskLedgerKey(TaskOpeningMilestone, "100", businessDate(m.created))]
	if !slices.Contains(final, inventory.Delta{Asset: "general_shard_3401", Amount: 420}) ||
		!slices.Contains(final, inventory.Delta{Asset: "stratagem_101", Amount: 1}) {
		t.Fatalf("wrong end prize %+v", final)
	}
}

func TestAchievementClaimPaysEarlierSatisfiedTiers(t *testing.T) {
	s, m, _, role := taskFixture(t)
	m.account.Level = 100
	var high string
	for _, row := range s.rules.Achievements {
		if row.Metric == "account_level" && row.Target == 100 {
			high = row.ID
		}
	}
	out, err := s.Claim(context.Background(), role, TaskClaim{RequestID: "level-100", Scope: TaskAchievement, Key: high})
	if err != nil || len(out.Claims) != 4 || len(m.asset) != 4 {
		t.Fatalf("achievement %+v, records=%d, err=%v", out, len(m.asset), err)
	}
}
