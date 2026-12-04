package account

import (
	"context"
	"sort"
	"sync"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type devRoleRow struct {
	accountID string
	key       string
	state     State
}

// MemoryRepo is a thread-safe in-memory Repository & Assets implementation for local auth/login dev servers.
type MemoryRepo struct {
	mu       sync.Mutex
	servers  map[int64]Server
	roles    map[int64]devRoleRow
	sessions map[[32]byte]Session
	commands map[string]commandReceipt
}

func NewMemoryRepo(servers []Server) *MemoryRepo {
	m := make(map[int64]Server, len(servers))
	for _, s := range servers {
		m[s.ID] = s
	}
	return &MemoryRepo{
		servers:  m,
		roles:    make(map[int64]devRoleRow),
		sessions: make(map[[32]byte]Session),
		commands: make(map[string]commandReceipt),
	}
}

func (r *MemoryRepo) Within(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func (r *MemoryRepo) Servers(_ context.Context) ([]Server, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Server, 0, len(r.servers))
	for _, s := range r.servers {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepo) Server(_ context.Context, id int64) (Server, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.servers[id]
	if !ok {
		return Server{}, ErrNotFound
	}
	return s, nil
}

func (r *MemoryRepo) Roles(_ context.Context, accountID string) ([]RoleCard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RoleCard, 0)
	for _, row := range r.roles {
		if row.accountID == accountID {
			out = append(out, row.state.RoleCard)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OriginServerID < out[j].OriginServerID })
	return out, nil
}

func (r *MemoryRepo) Role(_ context.Context, accountID string, originID int64) (RoleCard, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.roles {
		if row.accountID == accountID && row.state.OriginServerID == originID {
			return row.state.RoleCard, row.key, nil
		}
	}
	return RoleCard{}, "", ErrNotFound
}

func (r *MemoryRepo) CreateRole(_ context.Context, accountID, key string, state State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.roles {
		if row.state.OriginServerID == state.OriginServerID && (row.accountID == accountID || row.key == key) {
			return ErrRoleConflict
		}
	}
	r.roles[state.RoleID] = devRoleRow{accountID: accountID, key: key, state: state}
	return nil
}

func (r *MemoryRepo) PutSession(_ context.Context, s Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[s.Digest] = s
	return nil
}

func (r *MemoryRepo) SessionRole(_ context.Context, digest [32]byte, now time.Time) (model.Role, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[digest]
	if !ok || !s.ExpiresAt.After(now) {
		return model.Role{}, ErrUnauthorized
	}
	return s.Role, nil
}

func (r *MemoryRepo) State(_ context.Context, role model.Role) (State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.roles[role.RoleID]
	if !ok {
		return State{}, ErrNotFound
	}
	return row.state, nil
}

func (r *MemoryRepo) LockState(ctx context.Context, role model.Role) (State, error) { return r.State(ctx, role) }

func (r *MemoryRepo) SaveState(_ context.Context, state State) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.roles[state.RoleID]
	if !ok {
		return ErrNotFound
	}
	row.state = state
	r.roles[state.RoleID] = row
	return nil
}

func (r *MemoryRepo) Command(_ context.Context, role model.Role, requestID string) (commandReceipt, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.commands[requestID]
	return rec, ok, nil
}

func (r *MemoryRepo) PutCommand(_ context.Context, role model.Role, requestID string, receipt commandReceipt) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands[requestID] = receipt
	return nil
}

func (r *MemoryRepo) ApplyWithReason(_ context.Context, _ model.Role, _, _ string, _ []inventory.Delta) error {
	return nil
}

func (r *MemoryRepo) Balance(_ context.Context, _ model.Role, _ string) (int64, error) {
	return 999999, nil
}
