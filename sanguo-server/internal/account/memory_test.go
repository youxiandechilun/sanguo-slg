package account

import (
	"context"
	"maps"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type memoryRole struct {
	accountID string
	key       string
	state     State
}
type roleAsset struct {
	roleID int64
	asset  string
}
type roleRequest struct {
	originID  int64
	roleID    int64
	requestID string
}
type memoryData struct {
	roles         map[int64]memoryRole
	sessions      map[string]Session
	commands      map[roleRequest]commandReceipt
	balances      map[roleAsset]int64
	assetRequests map[roleRequest]bool
}

type accountMemory struct {
	mu      sync.Mutex
	servers map[int64]Server
	data    memoryData
}

type accountMemoryTx struct{}

func (m *accountMemory) Within(ctx context.Context, f func(context.Context) error) error {
	if _, exists := ctx.Value(accountMemoryTx{}).(*memoryData); exists {
		return f(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := memoryData{
		roles: maps.Clone(m.data.roles), sessions: maps.Clone(m.data.sessions),
		commands: maps.Clone(m.data.commands), balances: maps.Clone(m.data.balances),
		assetRequests: maps.Clone(m.data.assetRequests),
	}
	if err := f(context.WithValue(ctx, accountMemoryTx{}, &d)); err != nil {
		return err
	}
	m.data = d
	return nil
}

func (m *accountMemory) read(ctx context.Context) (*memoryData, func()) {
	if d, ok := ctx.Value(accountMemoryTx{}).(*memoryData); ok {
		return d, func() {}
	}
	m.mu.Lock()
	return &m.data, m.mu.Unlock
}

func (m *accountMemory) Servers(_ context.Context) ([]Server, error) {
	out := make([]Server, 0, len(m.servers))
	for _, server := range m.servers {
		out = append(out, server)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (m *accountMemory) Server(_ context.Context, id int64) (Server, error) {
	server, ok := m.servers[id]
	if !ok {
		return Server{}, ErrNotFound
	}
	return server, nil
}
func (m *accountMemory) Roles(ctx context.Context, accountID string) ([]RoleCard, error) {
	data, done := m.read(ctx)
	defer done()
	var roles []RoleCard
	for _, row := range data.roles {
		if row.accountID == accountID {
			roles = append(roles, row.state.RoleCard)
		}
	}
	return roles, nil
}
func (m *accountMemory) Role(ctx context.Context, accountID string, origin int64) (RoleCard, string, error) {
	data, done := m.read(ctx)
	defer done()
	for _, row := range data.roles {
		if row.accountID == accountID && row.state.OriginServerID == origin {
			return row.state.RoleCard, row.key, nil
		}
	}
	return RoleCard{}, "", ErrNotFound
}
func (m *accountMemory) CreateRole(ctx context.Context, accountID, key string, state State) error {
	data, done := m.read(ctx)
	defer done()
	for _, row := range data.roles {
		if (row.accountID == accountID && row.state.OriginServerID == state.OriginServerID) ||
			(row.key == key && row.state.ServerID == state.ServerID) {
			return ErrRoleConflict
		}
	}
	state.OpenedAt = m.servers[state.OriginServerID].OpenedAt
	data.roles[state.RoleID] = memoryRole{accountID, key, state}
	return nil
}
func (m *accountMemory) PutSession(ctx context.Context, session Session) error {
	data, done := m.read(ctx)
	defer done()
	data.sessions[session.AccountID] = session
	return nil
}
func (m *accountMemory) SessionRole(ctx context.Context, hash [32]byte, now time.Time) (model.Role, error) {
	data, done := m.read(ctx)
	defer done()
	for _, session := range data.sessions {
		if session.Digest == hash && session.ExpiresAt.After(now) {
			return data.roles[session.Role.RoleID].state.Role, nil
		}
	}
	return model.Role{}, ErrUnauthorized
}
func (m *accountMemory) State(ctx context.Context, role model.Role) (State, error) {
	data, done := m.read(ctx)
	defer done()
	row, ok := data.roles[role.RoleID]
	if !ok || row.state.Role != role {
		return State{}, ErrNotFound
	}
	return row.state, nil
}
func (m *accountMemory) LockState(ctx context.Context, role model.Role) (State, error) {
	return m.State(ctx, role)
}
func (m *accountMemory) SaveState(ctx context.Context, state State) error {
	data, done := m.read(ctx)
	defer done()
	row := data.roles[state.RoleID]
	row.state = state
	data.roles[state.RoleID] = row
	return nil
}
func (m *accountMemory) Command(ctx context.Context, role model.Role, requestID string) (commandReceipt, bool, error) {
	data, done := m.read(ctx)
	defer done()
	receipt, ok := data.commands[roleRequest{role.OriginServerID, role.RoleID, requestID}]
	return receipt, ok, nil
}
func (m *accountMemory) PutCommand(ctx context.Context, role model.Role, requestID string, receipt commandReceipt) error {
	data, done := m.read(ctx)
	defer done()
	data.commands[roleRequest{role.OriginServerID, role.RoleID, requestID}] = receipt
	return nil
}
func (m *accountMemory) Balance(ctx context.Context, role model.Role, asset string) (int64, error) {
	data, done := m.read(ctx)
	defer done()
	return data.balances[roleAsset{role.RoleID, asset}], nil
}
func (m *accountMemory) Apply(ctx context.Context, role model.Role, requestID string, deltas []inventory.Delta) error {
	data, done := m.read(ctx)
	defer done()
	key := roleRequest{role.OriginServerID, role.RoleID, requestID}
	if data.assetRequests[key] {
		return inventory.ErrConflict
	}
	for _, delta := range deltas {
		item := roleAsset{role.RoleID, delta.Asset}
		balance := data.balances[item]
		if delta.Amount < -balance {
			return inventory.ErrInsufficient
		}
		if delta.Amount > math.MaxInt64-balance {
			return inventory.ErrOverflow
		}
		data.balances[item] = balance + delta.Amount
	}
	data.assetRequests[key] = true
	return nil
}

func (m *accountMemory) ApplyWithReason(ctx context.Context, role model.Role, requestID, _ string, deltas []inventory.Delta) error {
	return m.Apply(ctx, role, requestID, deltas)
}

type counter struct{ next atomic.Int64 }

func (c *counter) Next() (int64, error) { return c.next.Add(1), nil }

type testProvider struct{ expiresAt time.Time }

func (p testProvider) Verify(_ context.Context, credential string) (Identity, error) {
	if credential == "" {
		return Identity{}, ErrQualification
	}
	return Identity{AccountID: credential, ExpiresAt: p.expiresAt}, nil
}

func testRules(t *testing.T) *Rules {
	t.Helper()
	rules, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func fixture(t *testing.T) (*Service, *accountMemory, *time.Time, model.Role) {
	t.Helper()
	rules := testRules(t)
	now := time.Date(2026, 12, 2, 12, 30, 0, 0, clock.Location())
	memory := &accountMemory{
		servers: map[int64]Server{1001: {ID: 1001, Status: ServerOpen, OpenedAt: now.Add(-time.Hour)}},
		data: memoryData{
			roles: make(map[int64]memoryRole), sessions: make(map[string]Session), commands: make(map[roleRequest]commandReceipt),
			balances: make(map[roleAsset]int64), assetRequests: make(map[roleRequest]bool),
		},
	}
	service := NewService(memory, memory, testProvider{now.AddDate(0, 0, 2)}, &counter{}, func() time.Time { return now }, rules)
	role, err := service.CreateRole(context.Background(), "fixture-account", 1001, "测试账号", "create")
	if err != nil {
		t.Fatal(err)
	}
	return service, memory, &now, role.Role
}
