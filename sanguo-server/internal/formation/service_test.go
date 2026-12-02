package formation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

type testIDs struct{ next atomic.Int64 }

func (g *testIDs) Next() (int64, error) { return g.next.Add(1), nil }

type formationMemory struct {
	mu          sync.Mutex
	owner       model.Role
	state       roleState
	stratagems  map[int64]growth.PhysicalStratagem
	presets     map[Mode]Preset
	defensive   map[Mode]defense
	commands    map[string]receipt
	growthReads int
}

type formationTx struct{}

func (m *formationMemory) Within(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(formationTx{}) == m {
		return fn(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	presets, defenseCopies, commands, state := maps.Clone(m.presets), maps.Clone(m.defensive), maps.Clone(m.commands), m.state
	state.heroes = maps.Clone(state.heroes)
	if err := fn(context.WithValue(ctx, formationTx{}, m)); err != nil {
		m.presets, m.defensive, m.commands = presets, defenseCopies, commands
		m.state = state
		return err
	}
	return nil
}
func (m *formationMemory) LockSource(_ context.Context, role model.Role) (SnapshotSource, error) {
	if role != m.owner {
		return SnapshotSource{}, ErrNotFound
	}
	return m.state.source, nil
}
func (m *formationMemory) RoleOnServer(_ context.Context, server, role int64) (model.Role, error) {
	if server != m.owner.ServerID || role != m.owner.RoleID {
		return model.Role{}, ErrNotFound
	}
	return m.owner, nil
}
func (m *formationMemory) LoadGrowth(_ context.Context, _ model.Role, _ SnapshotSource) (roleState, error) {
	m.growthReads++
	return m.state, nil
}
func (m *formationMemory) Owned(_ context.Context, _ model.Role, limit int) ([]OwnedGeneral, error) {
	out := make([]OwnedGeneral, 0, len(m.state.heroes))
	for id, hero := range m.state.heroes {
		out = append(out, OwnedGeneral{InstanceID: id, GeneralID: hero.GeneralID, Stars: hero.Stars})
	}
	slices.SortFunc(out, func(a, b OwnedGeneral) int { return a.GeneralID - b.GeneralID })
	return out[:min(len(out), limit)], nil
}
func (m *formationMemory) Presets(_ context.Context, _ model.Role) ([]Preset, error) {
	var out []Preset
	for _, preset := range m.presets {
		out = append(out, preset)
	}
	return out, nil
}
func (m *formationMemory) Preset(_ context.Context, _ model.Role, mode Mode) (Preset, error) {
	out, ok := m.presets[mode]
	if !ok {
		return Preset{}, ErrNotFound
	}
	return out, nil
}
func (m *formationMemory) PutPreset(_ context.Context, _ model.Role, preset Preset) error {
	m.presets[preset.Mode] = preset
	return nil
}
func (m *formationMemory) Defense(_ context.Context, _ model.Role, mode Mode) (defense, error) {
	out, ok := m.defensive[mode]
	if !ok {
		return defense{}, ErrNotFound
	}
	return out, nil
}
func (m *formationMemory) PutDefense(_ context.Context, _ model.Role, out defense) error {
	m.defensive[out.Preset.Mode] = out
	return nil
}
func (m *formationMemory) Command(_ context.Context, _ model.Role, key string) (receipt, bool, error) {
	out, ok := m.commands[key]
	return out, ok, nil
}
func (m *formationMemory) PutCommand(_ context.Context, _ model.Role, key string, out receipt) error {
	m.commands[key] = out
	return nil
}
func (m *formationMemory) MarkGrowthDirty(_ context.Context, _ model.Role, revision int64) error {
	m.state.source.GrowthRevision = revision
	return nil
}
func (m *formationMemory) Stratagems(_ context.Context, role model.Role, ids []int64) (map[int64]growth.PhysicalStratagem, error) {
	if role != m.owner {
		return nil, ErrNotFound
	}
	out := make(map[int64]growth.PhysicalStratagem)
	for _, id := range ids {
		if item, ok := m.stratagems[id]; ok {
			out[id] = item
		}
	}
	return out, nil
}

func formationFixture(t *testing.T) (*Service, *formationMemory, model.Role) {
	t.Helper()
	rules, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	baker, err := growth.Load("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	role := model.Role{ServerID: 101, OriginServerID: 100, RoleID: 500}
	memo := &formationMemory{
		owner: role, presets: make(map[Mode]Preset), defensive: make(map[Mode]defense), commands: make(map[string]receipt),
		stratagems: map[int64]growth.PhysicalStratagem{100: {ID: 100, ConfigID: 101, Level: 1}, 101: {ID: 101, ConfigID: 101, Level: 2}},
		state:      roleState{source: SnapshotSource{ServerDay: 30, Level: 60}, account: growth.Account{Level: 60, ServerDay: 30, OwnedStars: make(map[int]int)}, heroes: make(map[int64]growth.Hero)},
	}
	for i, cfg := range []int{3401, 3201, 3308, 3111, 3413, 3105} {
		memo.state.heroes[int64(i+1)] = growth.Hero{UnitID: fmt.Sprintf("g%v", i+1), GeneralID: cfg, Stars: 1, Level: 1}
		memo.state.account.OwnedStars[cfg] = 1
	}
	return NewService(memo, rules, func() (string, *growth.Baker) { return "catalog-a", baker }, &testIDs{}, memo), memo, role
}

func mainTeam(count int) Draft {
	draft := Draft{Squads: []Squad{{CommanderInstanceID: 1}}}
	for i := range count {
		draft.Squads[0].Members = append(draft.Squads[0].Members, Selection{Row: i / 4, Col: i % 4, GeneralInstanceID: int64(i + 1)})
	}
	return draft
}

func TestFiveIndependentPresetsAndDraftConflicts(t *testing.T) {
	s, _, role := formationFixture(t)
	ctx := context.Background()
	presets, err := s.List(ctx, role)
	if err != nil || len(presets) != 5 {
		t.Fatalf("presets = %v %v", presets, err)
	}
	for _, preset := range presets {
		req := SaveRequest{RequestID: "save-" + string(preset.Mode), Mode: preset.Mode, Draft: mainTeam(1)}
		result, err := s.Save(ctx, role, req)
		if err != nil || result.Version == 0 {
			t.Fatalf("save %s = %v %v", preset.Mode, result, err)
		}
		retry, err := s.Save(ctx, role, req)
		if err != nil || retry != result {
			t.Fatalf("retry %s = %v %v", preset.Mode, retry, err)
		}
	}
	if _, err := s.Save(ctx, role, SaveRequest{RequestID: "save-pve", Mode: PVE, Draft: mainTeam(2)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("request collision = %v", err)
	}
	if _, err := s.Save(ctx, role, SaveRequest{RequestID: "stale", Mode: PVE, Draft: mainTeam(2)}); !errors.Is(err, ErrStale) {
		t.Fatalf("version collision = %v", err)
	}
}

func TestFormationDraftOwnershipAndSandtableConstraints(t *testing.T) {
	s, _, role := formationFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		mode   Mode
		change func(*Draft)
		want   error
	}{
		{"unowned_general", PVE, func(d *Draft) { d.Squads[0].Members[1].GeneralInstanceID = 99 }, ErrOwnership},
		{"unowned_stratagem", PVE, func(d *Draft) { d.Squads[0].Members[1].StratagemInstanceID = 666 }, ErrOwnership},
		{"grid_out_of_bounds", PVE, func(d *Draft) { d.Squads[0].Members[1].Col = 4 }, ErrInvalid},
		{"duplicate_grid", PVE, func(d *Draft) { d.Squads[0].Members[1].Col = 0 }, ErrInvalid},
		{"undeployed_commander", PVE, func(d *Draft) { d.Squads[0].CommanderInstanceID = 3 }, ErrInvalid},
		{"same_flagship_unit", Sandtable, func(d *Draft) { d.Squads = append(d.Squads, Squad{Members: []Selection{{GeneralInstanceID: 1}}}) }, ErrInvalid},
		{"same_instance_across_teams", Sandtable, func(d *Draft) {
			d.Squads[0].Members[0].StratagemInstanceID = 100
			d.Squads = append(d.Squads, Squad{Members: []Selection{{GeneralInstanceID: 3, StratagemInstanceID: 100}}})
		}, ErrInvalid},
		{"distinct_same_template", Sandtable, func(d *Draft) {
			d.Squads[0].Members[0].StratagemInstanceID = 100
			d.Squads = append(d.Squads, Squad{Members: []Selection{{GeneralInstanceID: 3, StratagemInstanceID: 101}}})
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			draft := mainTeam(2)
			tc.change(&draft)
			_, err := s.Save(ctx, role, SaveRequest{RequestID: tc.name, Mode: tc.mode, Draft: draft})
			if !errors.Is(err, tc.want) {
				t.Fatalf("save error = %v; want %v", err, tc.want)
			}
		})
	}
}

func TestArenaDefenseVersionDirtyReloadAndDetach(t *testing.T) {
	s, memory, role := formationFixture(t)
	ctx := context.Background()
	small, err := s.Save(ctx, role, SaveRequest{RequestID: "one", Mode: Arena, Draft: mainTeam(1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PublishArena(ctx, role, PublishRequest{RequestID: "too-small", Version: small.Version}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("partial defense = %v", err)
	}
	full, err := s.Save(ctx, role, SaveRequest{RequestID: "six", Mode: Arena, Version: small.Version, Draft: mainTeam(6)})
	if err != nil {
		t.Fatal(err)
	}
	published, err := s.PublishArena(ctx, role, PublishRequest{RequestID: "publish", Version: full.Version})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := s.Defense(ctx, role, Arena)
	if err != nil || initial.ID != published.Version || len(initial.Squads[0].Units) != 6 {
		t.Fatalf("defense = %+v %v", initial, err)
	}
	if _, err = s.Save(ctx, role, SaveRequest{RequestID: "draft", Mode: Arena, Version: full.Version, Draft: Draft{}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Capture(ctx, role, Arena); !errors.Is(err, ErrNotReady) {
		t.Fatalf("empty departure = %v", err)
	}
	current, err := s.Defense(ctx, role, Arena)
	if err != nil || current.ID != initial.ID {
		t.Fatalf("draft changed defense = %+v %v", current, err)
	}
	old := memory.state.heroes[1]
	old.Level = 2
	memory.state.heroes[1] = old
	if err = s.MarkGrowthDirty(ctx, role); err != nil {
		t.Fatal(err)
	}
	refreshed, err := s.Defense(ctx, role, Arena)
	if err != nil || refreshed.ID == initial.ID || refreshed.PresetVersion != initial.PresetVersion {
		t.Fatalf("refresh = %+v %v", refreshed, err)
	}
	initialHP := initial.Squads[0].Units[0].Stats[battle.StatHP]
	if refreshed.Squads[0].Units[0].Stats[battle.StatHP] <= initialHP {
		t.Fatal("growth refresh did not update stats")
	}
	stage, err := refreshed.BattleUnits(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	stage[0].Stats[battle.StatHP] = 0
	if refreshed.Squads[0].Units[0].Stats[battle.StatHP] == 0 || refreshed.Squads[0].Units[0].Side == 1 {
		t.Fatal("battle altered stored snapshot")
	}
}

func TestConcurrentFormationUpdate(t *testing.T) {
	s, _, role := formationFixture(t)
	ctx := context.Background()
	var accepted atomic.Int64
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Save(ctx, role, SaveRequest{Mode: PVE, RequestID: fmt.Sprintf("race-%v", i), Draft: mainTeam(1)})
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrStale) {
				t.Errorf("concurrent save error %v", err)
			}
		}()
	}
	wg.Wait()
	if got := accepted.Load(); got != 1 {
		t.Fatalf("accepted %d writes", got)
	}
}

func TestFormationHTTP(t *testing.T) {
	s, _, role := formationFixture(t)
	mux := http.NewServeMux()
	NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer role" {
				r = r.WithContext(gamehttp.WithRole(r.Context(), role))
			}
			next(w, r)
		}
	})
	for _, test := range []struct {
		name, body string
		status     int
		auth       bool
	}{
		{"formation.list", "{}", http.StatusUnauthorized, false},
		{"formation.list", "{}", http.StatusOK, true},
		{"formation.owned", "{}", http.StatusUnauthorized, false},
		{"formation.owned", "{}", http.StatusOK, true},
		{"formation.save", `{"request_id":"http","mode":"pve","version":0,"draft":{"squads":[]},"role_id":600}`, http.StatusBadRequest, true},
		{"formation.save", `{"request_id":"http","mode":"pve","version":0,"draft":{"squads":[]}}`, http.StatusOK, true},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/game/v1/"+test.name, strings.NewReader(test.body))
		if test.auth {
			req.Header.Set("Authorization", "Bearer role")
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		if !json.Valid(out.Body.Bytes()) || out.Code != test.status {
			t.Errorf("%s got %d: %s", test.name, out.Code, out.Body)
		}
	}
}

func TestCaptureCacheDetachesAndKeepsRolledBackRevisionIsolated(t *testing.T) {
	s, repo, role := formationFixture(t)
	ctx := context.Background()
	if _, err := s.Save(ctx, role, SaveRequest{RequestID: "ordinary", Mode: PVE, Draft: mainTeam(1)}); err != nil {
		t.Fatal(err)
	}
	first, err := s.Capture(ctx, role, PVE)
	if err != nil {
		t.Fatal(err)
	}
	reads := repo.growthReads
	startingHP := first.Squads[0].Units[0].Stats[battle.StatHP]
	first.Squads[0].Units[0].Stats[battle.StatHP] = 0
	second, err := s.Capture(ctx, role, PVE)
	if err != nil || second.ID == first.ID || second.Squads[0].Units[0].Stats[battle.StatHP] != startingHP || repo.growthReads != reads {
		t.Fatalf("cache miss or alias: snap=%+v reads=%d err=%v", second, repo.growthReads, err)
	}
	rollback := errors.New("simulated rollback")
	err = repo.Within(ctx, func(tx context.Context) error {
		hero := repo.state.heroes[1]
		hero.Level = 10
		repo.state.heroes[1] = hero
		if err := s.MarkGrowthDirty(tx, role); err != nil {
			return err
		}
		changed, err := s.Capture(tx, role, PVE)
		if err != nil {
			return err
		}
		if changed.Squads[0].Units[0].Stats[battle.StatHP] <= startingHP {
			t.Error("bake did not observe the new revision")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := s.MarkGrowthDirty(ctx, role); err != nil {
		t.Fatal(err)
	}
	reloaded, err := s.Capture(ctx, role, PVE)
	if err != nil || reloaded.Squads[0].Units[0].Stats[battle.StatHP] != startingHP {
		t.Fatalf("rolled-back snapshot survived a later revision: snap=%+v err=%v", reloaded, err)
	}
}
