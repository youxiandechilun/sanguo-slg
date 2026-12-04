package recruit

import (
	"context"
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type fakeIDs struct{ seq atomic.Int64 }

func (ids *fakeIDs) Next() (int64, error) { return ids.seq.Add(1), nil }

type testRoleKey struct{ origin, id int64 }

type testReceiptKey struct {
	scope requestScope
	id    string
}

type testRole struct {
	legacy     int
	rooms      map[HallID]HallState
	receipts   map[testReceiptKey]Receipt
	roster     map[int]OwnedGeneral
	assets     map[string]int64
	ownership  map[int]int
	starGrants map[int]int
	allowed    map[string]bool
	completed  map[string]int
	writes     int
}

type fakeDomain struct {
	mu         sync.Mutex
	roles      map[testRoleKey]*testRole
	failAudit  bool
	failCommit bool
}

var errInjected = errors.New("injected transaction failure")

func (f *fakeDomain) lookup(role model.Role) *testRole {
	key := testRoleKey{role.OriginServerID, role.RoleID}
	if existing := f.roles[key]; existing != nil {
		return existing
	}
	owner := &testRole{
		rooms: make(map[HallID]HallState), receipts: make(map[testReceiptKey]Receipt), roster: make(map[int]OwnedGeneral),
		assets: make(map[string]int64), ownership: make(map[int]int), starGrants: make(map[int]int),
		allowed: make(map[string]bool), completed: make(map[string]int),
	}
	f.roles[key] = owner
	return owner
}

func (f *fakeDomain) Transact(ctx context.Context, role model.Role, run func(context.Context, int) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.lookup(role)
	snapshot := &testRole{
		legacy: p.legacy, rooms: maps.Clone(p.rooms), receipts: maps.Clone(p.receipts), roster: maps.Clone(p.roster),
		assets: maps.Clone(p.assets), ownership: maps.Clone(p.ownership), starGrants: maps.Clone(p.starGrants),
		allowed: maps.Clone(p.allowed), completed: maps.Clone(p.completed), writes: p.writes,
	}
	err := run(ctx, p.legacy)
	if err == nil && f.failCommit {
		err = errInjected
	}
	if err != nil {
		f.roles[testRoleKey{role.OriginServerID, role.RoleID}] = snapshot
	}
	return err
}

func (f *fakeDomain) FindReceipt(_ context.Context, role model.Role, scope requestScope, requestID string) (Receipt, bool, error) {
	receipt, found := f.lookup(role).receipts[testReceiptKey{scope, requestID}]
	return receipt, found, nil
}

func (f *fakeDomain) FindTutorialReceipt(_ context.Context, role model.Role, hall HallID, tutorial string) (Receipt, bool, error) {
	for _, receipt := range f.lookup(role).receipts {
		if receipt.HallID == hall && receipt.Tutorial == tutorial {
			return receipt, true, nil
		}
	}
	return Receipt{}, false, nil
}

func (f *fakeDomain) SaveReceipt(_ context.Context, role model.Role, receipt Receipt) error {
	f.lookup(role).receipts[testReceiptKey{receipt.Scope, receipt.RequestID}] = receipt
	return nil
}

func (f *fakeDomain) LoadHall(_ context.Context, role model.Role, hall HallID) (HallState, error) {
	return f.lookup(role).rooms[hall], nil
}

func (f *fakeDomain) SaveHall(_ context.Context, role model.Role, hall HallID, state HallState, first bool) error {
	p := f.lookup(role)
	if (p.rooms[hall].ID == 0) != first {
		return ErrConflict
	}
	p.rooms[hall] = state
	return nil
}

func (f *fakeDomain) FindOwned(_ context.Context, role model.Role, generalIDs []int) (map[int]OwnedGeneral, error) {
	result := make(map[int]OwnedGeneral, len(generalIDs))
	for _, id := range generalIDs {
		if g, ok := f.lookup(role).roster[id]; ok {
			result[id] = g
		}
	}
	return result, nil
}

func (f *fakeDomain) InsertGenerals(_ context.Context, role model.Role, generals []OwnedGeneral) error {
	p := f.lookup(role)
	for _, g := range generals {
		if p.roster[g.GeneralID].InstanceID != 0 {
			return ErrConflict
		}
		p.roster[g.GeneralID] = g
	}
	return nil
}

func (f *fakeDomain) UpdateStars(_ context.Context, role model.Role, id, previous, target int) error {
	p := f.lookup(role)
	g := p.roster[id]
	if g.Star != previous {
		return ErrConflict
	}
	g.Star = target
	p.roster[id] = g
	return nil
}

func (f *fakeDomain) Apply(_ context.Context, role model.Role, _ string, deltas []inventory.Delta) error {
	p := f.lookup(role)
	for _, delta := range deltas {
		after := p.assets[delta.Asset] + delta.Amount
		if after < 0 {
			return inventory.ErrInsufficient
		}
		p.assets[delta.Asset] = after
	}
	p.writes++
	return nil
}

func (f *fakeDomain) Balance(_ context.Context, role model.Role, asset string) (int64, error) {
	return f.lookup(role).assets[asset], nil
}

func (f *fakeDomain) RecordGeneralGrants(_ context.Context, role model.Role, _ string, ids []int) error {
	p := f.lookup(role)
	for _, id := range ids {
		p.ownership[id]++
	}
	if f.failAudit {
		return errInjected
	}
	return nil
}

func (f *fakeDomain) RecordGeneralStars(_ context.Context, role model.Role, _ string, id, delta, target int) error {
	p := f.lookup(role)
	if target != p.roster[id].Star {
		return ErrConflict
	}
	p.starGrants[id] += delta
	return nil
}

func (f *fakeDomain) CheckRecruitTutorial(_ context.Context, role model.Role, trigger string) error {
	if !f.lookup(role).allowed[trigger] {
		return ErrTutorial
	}
	return nil
}

func (f *fakeDomain) CompleteRecruitTutorial(_ context.Context, role model.Role, trigger string) error {
	f.lookup(role).completed[trigger]++
	return nil
}

func newTestService(t *testing.T) (*Service, *fakeDomain, model.Role) {
	t.Helper()
	domain := &fakeDomain{roles: make(map[testRoleKey]*testRole)}
	role := model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 11}
	s := NewService(loadTestRules(t), domain, domain, &fakeIDs{}, time.Now, domain)
	s.entropy = func(int) (int, error) { return 0, nil }
	return s, domain, role
}
