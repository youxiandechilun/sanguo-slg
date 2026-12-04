package arena

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

type memoryArena struct {
	seats         map[int64]Seat
	receipts      map[string]testReceipt
	days          map[int]DayRow
	delivered     map[int]bool
	post          map[string]int64
	ladder        Ladder
	gold          int64
	changed       func()
	captureErrors map[formation.Mode]error
	captures      []formation.Mode
}

type testReceipt struct {
	Hash   [32]byte
	Result Result
}

func (m *memoryArena) Within(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}
func (m *memoryArena) LockRole(context.Context, model.Role) error { return nil }
func (m *memoryArena) LockLadder(_ context.Context, _ int64, init int64) (Ladder, bool, error) {
	if init > 0 && m.ladder.StartedMS == 0 {
		m.ladder.StartedMS = init
	}
	return m.ladder, m.ladder.StartedMS != 0, nil
}
func (m *memoryArena) SetTail(_ context.Context, _ int64, rank int) error {
	m.ladder.Tail = rank
	return nil
}
func (m *memoryArena) FindSeat(_ context.Context, _ int64, role int64) (Seat, bool, error) {
	s, ok := m.seats[role]
	return s, ok, nil
}
func (m *memoryArena) InsertSeat(_ context.Context, s Seat) error { m.seats[s.RoleID] = s; return nil }
func (m *memoryArena) SaveSeat(_ context.Context, s Seat) error   { m.seats[s.RoleID] = s; return nil }
func (m *memoryArena) SwapSeats(_ context.Context, a, b Seat) error {
	m.seats[a.RoleID], m.seats[b.RoleID] = a, b
	return nil
}
func (m *memoryArena) SeatsByRank(_ context.Context, _ int64, ranks []int) ([]Seat, error) {
	var out []Seat
	for _, r := range ranks {
		for _, s := range m.seats {
			if s.Rank == r {
				out = append(out, s)
			}
		}
	}
	return out, nil
}
func (m *memoryArena) TopSeats(_ context.Context, _ int64, limit int) ([]Seat, error) {
	var out []Seat
	for _, s := range m.seats {
		if s.Rank <= limit {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rank < out[j].Rank })
	return out, nil
}
func (m *memoryArena) FindReceipt(_ context.Context, r model.Role, id string) ([32]byte, Result, bool, error) {
	p, ok := m.receipts[fmt.Sprintf("%d:%s", r.RoleID, id)]
	return p.Hash, p.Result, ok, nil
}
func (m *memoryArena) SaveReceipt(_ context.Context, r model.Role, id string, hash [32]byte, value Result) error {
	m.receipts[fmt.Sprintf("%d:%s", r.RoleID, id)] = testReceipt{hash, value}
	return nil
}
func (m *memoryArena) LatestDay(_ context.Context, _ int64) (int, error) {
	maximum := 0
	for d := range m.days {
		maximum = max(maximum, d)
	}
	return maximum, nil
}
func (m *memoryArena) SaveDay(_ context.Context, _ int64, value DayRow) error {
	m.days[value.Day] = value
	return nil
}
func (m *memoryArena) PendingDays(_ context.Context, _ int64, _ int) ([]DayRow, error) {
	var rows []DayRow
	for d, row := range m.days {
		if !m.delivered[d] {
			rows = append(rows, row)
		}
	}
	return rows, nil
}
func (m *memoryArena) MarkDelivered(_ context.Context, _ int64, d int) error {
	m.delivered[d] = true
	return nil
}
func (m *memoryArena) Progress(_ context.Context, r model.Role) (account.State, error) {
	return account.State{RoleCard: account.RoleCard{Role: r, Level: 18}}, nil
}
func (m *memoryArena) ApplyWithReason(_ context.Context, _ model.Role, _, _ string, d []inventory.Delta) error {
	m.gold += d[0].Amount
	return nil
}
func (m *memoryArena) EnqueueRanked(_ context.Context, r model.Role, id, _ string, d []inventory.Delta) error {
	m.post[fmt.Sprintf("%d:%s", r.RoleID, id)] = d[0].Amount
	return nil
}
func (m *memoryArena) Capture(_ context.Context, r model.Role, mode formation.Mode) (formation.Snapshot, error) {
	m.captures = append(m.captures, mode)
	if err := m.captureErrors[mode]; err != nil {
		return formation.Snapshot{}, err
	}
	if m.changed != nil {
		m.changed()
		m.changed = nil
	}
	unit := battle.SquadUnit{UnitID: fmt.Sprintf("attack:%d", r.RoleID), GeneralID: 3101, Row: 1, Col: 3, Troop: battle.TroopArcher,
		Stats: battle.StatBlock{battle.StatHP: 100_000, battle.StatATK: 100_000, battle.StatDEF: 1_000, battle.StatSPD: 200, battle.StatCritDmg: 1.5}}
	return formation.Snapshot{Role: r, Squads: []growth.Result{{Units: []battle.SquadUnit{unit}}}}, nil
}
func (m *memoryArena) Defense(_ context.Context, r model.Role, _ formation.Mode) (formation.Snapshot, error) {
	var units []battle.SquadUnit
	for i := 0; i < 6; i++ {
		units = append(units, battle.SquadUnit{UnitID: fmt.Sprintf("defense:%d:%d", r.RoleID, i), GeneralID: 3101, Row: i % 3, Col: 2 + i/3,
			Troop: battle.TroopSpear, Stats: battle.StatBlock{battle.StatHP: 100, battle.StatATK: 1, battle.StatDEF: 1, battle.StatSPD: 100, battle.StatCritDmg: 1.5}})
	}
	return formation.Snapshot{Role: r, Squads: []growth.Result{{Units: units}}}, nil
}

func arenaFixture(t *testing.T) (*Service, *memoryArena, *time.Time, model.Role) {
	t.Helper()
	r, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 12, 59, 0, 0, time.UTC)
	m := &memoryArena{seats: map[int64]Seat{}, receipts: map[string]testReceipt{}, days: map[int]DayRow{}, delivered: map[int]bool{}, post: map[string]int64{}}
	source := func() (string, *battle.RuleSet) { return "", &battle.RuleSet{Loop: battle.DefaultLoopRules()} }
	s := NewService(r, m, m, m, m, m, source, func() time.Time { return now })
	return s, m, &now, model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 1}
}

func TestArenaCandidateRangesHistoryAndRules(t *testing.T) {
	s, _, now, _ := arenaFixture(t)
	want := "[47 42 35]"
	if got := fmt.Sprint(s.rules.candidateRanks(50, 80)); got != want {
		t.Fatalf("candidates %s want %s", got, want)
	}
	if got := fmt.Sprint(s.rules.candidateRanks(1, 2)); got != "[2]" {
		t.Fatalf("leader options %s", got)
	}
	if gold := s.rules.historyReward(50, 10); gold != 100 || s.rules.historyReward(10, 20) != 0 {
		t.Fatalf("crossed gold %d", gold)
	}
	if old := s.rules.mostRecentCutoff(*now); arenaDate(old) == arenaDate(*now) {
		t.Fatal("day froze before 21:00")
	}
	if got := s.rules.dailyReward(1); got != 300 || s.rules.dailyReward(16) != 120 || s.rules.dailyReward(51) != 0 {
		t.Fatalf("daily rank reward %d", got)
	}
}

func TestArenaPracticeFallsBackToCampaignFormation(t *testing.T) {
	storageError := errors.New("formation storage unavailable")
	tests := []struct {
		name        string
		arenaErr    error
		campaignErr error
		status      int
		code        int
		captures    []formation.Mode
	}{
		{"arena preset missing", formation.ErrNotFound, nil, http.StatusOK, 0, []formation.Mode{formation.Arena, formation.PVE}},
		{"arena preset not ready", formation.ErrNotReady, nil, http.StatusOK, 0, []formation.Mode{formation.Arena, formation.PVE}},
		{"both presets missing", formation.ErrNotFound, formation.ErrNotFound, http.StatusConflict, 40961, []formation.Mode{formation.Arena, formation.PVE}},
		{"campaign preset not ready", formation.ErrNotFound, formation.ErrNotReady, http.StatusConflict, 40961, []formation.Mode{formation.Arena, formation.PVE}},
		{"arena storage failure", storageError, nil, http.StatusInternalServerError, 50061, []formation.Mode{formation.Arena}},
		{"campaign storage failure", formation.ErrNotFound, storageError, http.StatusInternalServerError, 50061, []formation.Mode{formation.Arena, formation.PVE}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, m, _, role := arenaFixture(t)
			m.captureErrors = map[formation.Mode]error{formation.Arena: tc.arenaErr, formation.PVE: tc.campaignErr}
			mux := http.NewServeMux()
			NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
			request := httptest.NewRequest(http.MethodPost, "/api/game/v1/arena.practice", strings.NewReader(`{"request_id":"practice-fallback"}`))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request.WithContext(gamehttp.WithRole(request.Context(), role)))
			var envelope struct {
				Code int    `json:"code"`
				Data Result `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || response.Code != tc.status || envelope.Code != tc.code {
				t.Fatalf("status=%d body=%s decode error=%v, want %d/%d", response.Code, response.Body, err, tc.status, tc.code)
			}
			if !slices.Equal(m.captures, tc.captures) {
				t.Fatalf("captured %v, want %v", m.captures, tc.captures)
			}
			if tc.status == http.StatusOK && (!envelope.Data.Practice || envelope.Data.Replay == nil || len(m.seats) != 0) {
				t.Fatal("practice did not return a replay without modifying the ranked ladder")
			}
		})
	}
}

func TestArenaPracticeRankSwapRefreshAndFrozenMail(t *testing.T) {
	ctx := context.Background()
	s, m, now, actor := arenaFixture(t)
	events := &arenaEventCollector{}
	s.WithGameEvents(events)
	defender := actor
	defender.RoleID = 2
	practice, err := s.Execute(ctx, actor, Command{Action: "practice", RequestID: "practice"})
	if err != nil || !practice.Practice || practice.Replay == nil || practice.Presentation == nil || len(m.seats) != 0 || m.gold != 0 {
		t.Fatalf("practice mutated ladder: %+v %v", practice, err)
	}
	m.ladder = Ladder{Tail: 2, StartedMS: now.Add(-time.Hour).UnixMilli()}
	m.seats[actor.RoleID] = Seat{Role: actor, Rank: 2, Best: 2, Revision: 1}
	m.seats[defender.RoleID] = Seat{Role: defender, Rank: 1, Best: 1, Revision: 1}
	fresh, err := s.Execute(ctx, actor, Command{Action: "refresh", RequestID: "refresh"})
	if err != nil || len(fresh.Candidates) != 1 || fresh.Candidates[0].RoleID != defender.RoleID {
		t.Fatalf("refresh %+v %v", fresh, err)
	}
	if _, err = s.Execute(ctx, actor, Command{Action: "refresh", RequestID: "new-refresh"}); !errors.Is(err, ErrRefresh) {
		t.Fatalf("refresh cooldown %v", err)
	}
	m.changed = func() { other := m.seats[2]; other.Revision++; m.seats[2] = other }
	stale, err := s.Execute(ctx, actor, Command{Action: "challenge", RequestID: "stale", Target: 2})
	if err != nil || !stale.Stale || stale.Remaining != 5 || stale.Presentation == nil {
		t.Fatalf("stale battle %+v %v", stale, err)
	}
	request := Command{Action: "challenge", RequestID: "swap", Target: 2}
	won, err := s.Execute(ctx, actor, request)
	if err != nil || won.Replay == nil || won.Presentation == nil || won.Replay.WinnerSide != 0 || won.Seat.Rank != 1 || won.Remaining != 4 ||
		m.seats[2].Rank != 2 || m.gold != 100 {
		t.Fatalf("rank swap %+v def %+v gold=%d err=%v", won, m.seats[2], m.gold, err)
	}
	if _, err = s.Execute(ctx, actor, request); err != nil || m.gold != 100 || m.seats[1].Used != 1 {
		t.Fatalf("replay lost idempotency: %v", err)
	}
	if len(events.metrics) != 2 || events.metrics[0] != "arena_unranked_drill_completed" || events.metrics[1] != "arena_challenge" {
		t.Fatalf("unexpected arena participation events: %v", events.metrics)
	}
	if len(events.activities) < 3 || events.activities[0] != (model.ActivityFact{Metric: "battle_finish", Amount: 1, Subject: "arena"}) ||
		events.activities[1] != (model.ActivityFact{Metric: "battle_win", Amount: 1, Subject: "arena"}) ||
		events.activities[2] != (model.ActivityFact{Metric: "pvp_battle_win", Amount: 1, Subject: "arena"}) || len(events.activities) > 4 {
		t.Fatalf("ranked-only battle facts: %+v", events.activities)
	}
	*now = now.Add(time.Minute)
	if err = s.Settle(ctx, actor.ServerID, *now); err != nil {
		t.Fatal(err)
	}
	day := arenaDate(*now)
	snapshot := m.days[day]
	if len(snapshot.Rewards) != 2 || snapshot.Rewards[0].Role != actor || snapshot.Rewards[0].Gold != 300 ||
		snapshot.Rewards[1].Role != defender || snapshot.Rewards[1].Gold != 200 || len(m.post) != 2 || !m.delivered[day] {
		t.Fatalf("frozen payout day=%+v posted=%v", snapshot, m.post)
	}
	if err = s.Settle(ctx, actor.ServerID, *now); err != nil || len(m.post) != 2 {
		t.Fatalf("daily settlement replay %v", err)
	}
}

type arenaEventCollector struct {
	metrics    []string
	activities []model.ActivityFact
}

func (c *arenaEventCollector) RecordGameEvent(_ context.Context, _ model.Role, value model.GameEvent) error {
	for _, fact := range value.Progress {
		c.metrics = append(c.metrics, fact.Metric)
	}
	c.activities = append(c.activities, value.Activities...)
	return nil
}
