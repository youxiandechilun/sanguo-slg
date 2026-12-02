package growth

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type operationTestState struct {
	Meta     growthMeta
	Account  Account
	Heroes   map[int]Hero
	Items    map[string]PhysicalItem
	Receipts map[string]growthReceipt
	Spends   map[int][]inventory.Delta
	Balances map[string]int64
	Dirty    int
}

type operationTestRepo struct {
	mu        sync.Mutex
	data      operationTestState
	seq       int64
	failDirty bool
}

var errDirtyInjected = errors.New("snapshot invalidation failed")

func cloneTestState(in operationTestState) (operationTestState, error) {
	data, err := json.Marshal(in)
	if err != nil {
		return operationTestState{}, err
	}
	var out operationTestState
	err = json.Unmarshal(data, &out)
	out.Meta.ID, out.Meta.Version = in.Meta.ID, in.Meta.Version
	return out, err
}

func (m *operationTestRepo) Next() (int64, error) { m.seq++; return m.seq, nil }

func (m *operationTestRepo) Transact(ctx context.Context, _ model.Role, fn func(context.Context, roleState) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	before, err := cloneTestState(m.data)
	if err != nil {
		return err
	}
	err = fn(ctx, roleState{Account: m.data.Account, OpenedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		m.data = before
	}
	return err
}

func (m *operationTestRepo) LoadMeta(context.Context, model.Role) (growthMeta, error) {
	return m.data.Meta, nil
}
func (m *operationTestRepo) SaveMeta(_ context.Context, _ model.Role, state growthMeta, _ bool) error {
	m.data.Meta = state
	return nil
}
func (m *operationTestRepo) LoadHeroes(_ context.Context, _ model.Role, a, b int) (one, two *Hero, err error) {
	if found, ok := m.data.Heroes[a]; ok {
		one = &found
	}
	if found, ok := m.data.Heroes[b]; ok {
		two = &found
	}
	return
}
func (m *operationTestRepo) LoadCollection(context.Context, model.Role, *Account) error { return nil }
func (m *operationTestRepo) SaveAccount(_ context.Context, _ model.Role, account Account) error {
	m.data.Account = account
	return nil
}
func (m *operationTestRepo) SaveHero(_ context.Context, _ model.Role, hero Hero) error {
	m.data.Heroes[hero.GeneralID] = hero
	return nil
}
func (m *operationTestRepo) LoadItems(context.Context, model.Role, OperationRequest) (map[string]PhysicalItem, error) {
	return maps.Clone(m.data.Items), nil
}
func (m *operationTestRepo) ListBag(context.Context, model.Role, int64, int) (GrowthItemPage, error) {
	return GrowthItemPage{}, nil
}
func (m *operationTestRepo) SaveItems(_ context.Context, _ model.Role, items map[string]PhysicalItem, _ map[string]bool, _ GrowthIDGenerator) error {
	m.data.Items = items
	return nil
}
func (m *operationTestRepo) FindReceipt(_ context.Context, _ model.Role, id string) (growthReceipt, bool, error) {
	r, ok := m.data.Receipts[id]
	return r, ok, nil
}
func (m *operationTestRepo) SaveReceipt(_ context.Context, _ model.Role, key string, r growthReceipt) error {
	m.data.Receipts[key] = r
	return nil
}
func (m *operationTestRepo) RecordSpend(_ context.Context, _ model.Role, _ int64, id int, paid []inventory.Delta) error {
	m.data.Spends[id] = append(m.data.Spends[id], paid...)
	return nil
}
func (m *operationTestRepo) Refundable(_ context.Context, _ model.Role, id int) ([]inventory.Delta, error) {
	var out []inventory.Delta
	for _, x := range m.data.Spends[id] {
		if x.Amount < 0 {
			out = append(out, inventory.Delta{Asset: x.Asset, Amount: -x.Amount})
		}
	}
	return out, nil
}
func (m *operationTestRepo) CloseSpends(_ context.Context, _ model.Role, id int, _ int64) error {
	delete(m.data.Spends, id)
	return nil
}
func (m *operationTestRepo) TransferSpends(_ context.Context, _ model.Role, source, target int) error {
	m.data.Spends[target] = append(m.data.Spends[target], m.data.Spends[source]...)
	delete(m.data.Spends, source)
	return nil
}
func (m *operationTestRepo) ApplyWithReason(_ context.Context, _ model.Role, _ string, _ string, moves []inventory.Delta) error {
	for _, x := range moves {
		after := m.data.Balances[x.Asset] + x.Amount
		if after < 0 {
			return inventory.ErrInsufficient
		}
		m.data.Balances[x.Asset] = after
	}
	return nil
}
func (m *operationTestRepo) RecordGeneralStars(context.Context, model.Role, string, int, int, int) error {
	return nil
}
func (m *operationTestRepo) List(context.Context, model.Role, int64) (inventory.Bag, error) {
	return inventory.Bag{}, nil
}
func (m *operationTestRepo) MarkGrowthDirty(context.Context, model.Role) error {
	if m.failDirty {
		return errDirtyInjected
	}
	m.data.Dirty++
	return nil
}

type operationTestPlanner func(*OperationState, OperationRequest) (OperationPlan, error)

func (fn operationTestPlanner) Plan(s *OperationState, req OperationRequest) (OperationPlan, error) {
	return fn(s, req)
}

func newOperationTest() (*Service, *operationTestRepo, model.Role) {
	m := &operationTestRepo{data: operationTestState{
		Account: Account{Level: 20}, Heroes: map[int]Hero{
			3101: {GeneralID: 3101, UnitID: "g1", Level: 1, Stars: 3, PassiveLevel: 1, UltimateLevel: 1},
			3102: {GeneralID: 3102, UnitID: "g2", Level: 1, Stars: 2, PassiveLevel: 1, UltimateLevel: 1},
		}, Items: make(map[string]PhysicalItem), Receipts: make(map[string]growthReceipt), Spends: make(map[int][]inventory.Delta),
		Balances: map[string]int64{"expbook": 150, "copper": 2200, "general_shard_3101": 20},
	}}
	p := operationTestPlanner(func(s *OperationState, req OperationRequest) (OperationPlan, error) {
		if req.TargetRank < 2 || req.TargetRank > min(s.Account.Level, 200) {
			return OperationPlan{}, ErrOperationLocked
		}
		s.Hero.Level = req.TargetRank
		return OperationPlan{Costs: []inventory.Delta{{Asset: "expbook", Amount: -150}, {Asset: "copper", Amount: -734}}, Refundable: true}, nil
	})
	clock := func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }
	return NewService(p, m, m, m, m, clock), m, model.Role{RoleID: 1, OriginServerID: 1001, ServerID: 1001}
}

func TestGrowthVersionRetryAndAtomicDirty(t *testing.T) {
	s, m, role := newOperationTest()
	ctx := context.Background()
	req := OperationRequest{RequestID: "train", Action: "upgrade", GeneralID: 3101, ModuleID: 1, TargetRank: 2}
	m.failDirty = true
	if _, err := s.Execute(ctx, role, req); !errors.Is(err, errDirtyInjected) {
		t.Fatalf("dirty failure: %v", err)
	}
	if m.data.Heroes[3101].Level != 1 || m.data.Balances["expbook"] != 150 || len(m.data.Spends) != 0 || len(m.data.Receipts) != 0 {
		t.Fatalf("transaction leaked state: %+v", m.data)
	}
	m.failDirty = false
	const requests = 12
	var group sync.WaitGroup
	for i := 0; i < requests; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			got, err := s.Execute(ctx, role, req)
			if err != nil || got.Version != 1 || got.Hero.Level != 2 {
				t.Errorf("retry got %+v, %v", got, err)
			}
		}()
	}
	group.Wait()
	if m.data.Dirty != 1 || m.data.Balances["expbook"] != 0 || len(m.data.Receipts) != 1 {
		t.Fatalf("concurrent settlement repeated: %+v", m.data)
	}
	changed := req
	changed.TargetRank = 3
	if _, err := s.Execute(ctx, role, changed); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("changed duplicate: %v", err)
	}
	changed.RequestID = "new"
	if _, err := s.Execute(ctx, role, changed); !errors.Is(err, ErrGrowthVersion) {
		t.Fatalf("stale revision: %v", err)
	}
}

func TestGrowthRebirthReturnsOnlyPaidResetTracks(t *testing.T) {
	s, m, role := newOperationTest()
	ctx := context.Background()
	upgrade := OperationRequest{RequestID: "advance", Action: "upgrade", GeneralID: 3101, ModuleID: 1, TargetRank: 2}
	if _, err := s.Execute(ctx, role, upgrade); err != nil {
		t.Fatal(err)
	}
	m.data.Items["axe"] = PhysicalItem{ID: "axe", Kind: "equipment", ItemID: "blue_equip_weapon", Slot: "weapon", GeneralID: 3101, Piece: Piece{Enhance: 10}}
	preview, err := s.PreviewRebirth(ctx, role, 3101)
	if err != nil || preview.Version != 1 || len(preview.Refunds) != 2 || !reflect.DeepEqual(preview.Detached, []string{"axe"}) {
		t.Fatalf("preview %+v, %v", preview, err)
	}
	req := OperationRequest{RequestID: "rebirth", Action: "rebirth", GeneralID: 3101, ExpectedVersion: preview.Version}
	got, err := s.Execute(ctx, role, req)
	if err != nil || got.Hero.Level != 1 || got.Hero.Stars != 3 || got.Version != 2 {
		t.Fatalf("rebirth %+v, %v", got, err)
	}
	if m.data.Balances["expbook"] != 150 || m.data.Balances["copper"] != 2200 || m.data.Balances["general_shard_3101"] != 20 || m.data.Items["axe"].Piece.Enhance != 10 || m.data.Items["axe"].GeneralID != 0 {
		t.Fatalf("wrong refund or original asset: %+v", m.data)
	}
	if retry, err := s.Execute(ctx, role, req); err != nil || !reflect.DeepEqual(got, retry) {
		t.Fatalf("rebirth retry %+v, %v", retry, err)
	}
	req.RequestID = "new-rebirth"
	req.ExpectedVersion = 2
	if next, err := s.Execute(ctx, role, req); err != nil || len(next.Changes) != 0 {
		t.Fatalf("fresh empty rebirth %+v, %v", next, err)
	}
}

func TestGrowthInheritanceKeepsStarsAndMovesActualSpends(t *testing.T) {
	s, m, role := newOperationTest()
	ctx := context.Background()
	upgrade := OperationRequest{RequestID: "advance", Action: "upgrade", GeneralID: 3101, ModuleID: 1, TargetRank: 2}
	if _, err := s.Execute(ctx, role, upgrade); err != nil {
		t.Fatal(err)
	}
	req := OperationRequest{RequestID: "inherit", Action: "inherit", GeneralID: 3101, TargetGeneralID: 3102, ExpectedVersion: 1}
	got, err := s.Execute(ctx, role, req)
	if err != nil || got.Hero.Level != 1 || got.Hero.Stars != 3 || got.TargetHero.Level != 2 || got.TargetHero.Stars != 2 || got.TargetHero.GeneralID != 3102 {
		t.Fatalf("inherit %+v, %v", got, err)
	}
	if len(m.data.Spends[3101]) != 0 || len(m.data.Spends[3102]) != 2 || m.data.Balances["expbook"] != 0 {
		t.Fatalf("inherit spent assets again: %+v", m.data)
	}
	preview, err := s.PreviewRebirth(ctx, role, 3102)
	if err != nil || len(preview.Refunds) != 2 || preview.Refunds[1].Amount != 734 {
		t.Fatalf("inherited paid costs %+v, %v", preview, err)
	}
	unowned := req
	unowned.RequestID = "unowned"
	unowned.TargetGeneralID = 6202
	unowned.ExpectedVersion = 2
	if _, err := s.Execute(ctx, role, unowned); !errors.Is(err, ErrGrowthOwner) {
		t.Fatalf("unowned receiver: %v", err)
	}
}
