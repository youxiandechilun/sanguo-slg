package mail

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type mailOrigin struct{ server, role int64 }
type mailRequest struct {
	mailOrigin
	key string
}
type mailBalance struct {
	mailOrigin
	asset string
}
type memoryLetter struct {
	owner       mailOrigin
	fingerprint [32]byte
	letter      Letter
}
type memoryLedgerEvent struct {
	requestID, reason string
	owner             mailOrigin
}
type mailTxKey struct{}

type mailMemory struct {
	mu                    sync.Mutex
	ids                   atomic.Int64
	rows                  map[int64]memoryLetter
	requests              map[mailRequest]int64
	coordinates           map[mailOrigin]int64
	balances              map[mailBalance]int64
	events                []memoryLedgerEvent
	failLedger, failClaim bool
	full                  bool
}

var errMailInjected = errors.New("mail fixture failure")

func mailOwner(role model.Role) mailOrigin { return mailOrigin{role.OriginServerID, role.RoleID} }

func (m *mailMemory) Next() (int64, error) { return m.ids.Add(1), nil }

func (m *mailMemory) UnreadCount(_ context.Context, role model.Role, now time.Time, ranked bool) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, row := range m.rows {
		if row.owner == mailOwner(role) && row.letter.ClaimedAt == nil && row.letter.Ranked == ranked && testActive(row.letter, now) {
			count++
		}
	}
	return count, nil
}

func testActive(letter Letter, now time.Time) bool {
	return letter.ExpiresAt == nil || letter.ExpiresAt.After(now) || letter.pendingProtected()
}

func (m *mailMemory) Enqueue(_ context.Context, role model.Role, incoming delivery) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	owner := mailOwner(role)
	request := mailRequest{owner, incoming.Key}
	ranked := incoming.Category == CategoryRankReward
	if past := m.requests[request]; past != 0 {
		row := m.rows[past]
		if row.fingerprint != incoming.Hash {
			return ErrConflict
		}
		update, err := refineCategory(row.letter.Category, row.letter.Ranked, incoming.Category)
		if err != nil {
			return err
		}
		if update {
			row.letter.Category, row.letter.Ranked = incoming.Category, ranked
			m.rows[past] = row
		}
		return nil
	}
	letter := Letter{ID: incoming.ID, Subject: incoming.Subject, CreatedAt: incoming.Created,
		Category: incoming.Category, ExpiresAt: &incoming.Expiry, Ranked: ranked}
	if err := json.Unmarshal(incoming.Payload, &letter.Grants); err != nil {
		return err
	}
	m.requests[request] = incoming.ID
	m.rows[incoming.ID] = memoryLetter{owner, incoming.Hash, letter}
	return nil
}

func (m *mailMemory) Within(ctx context.Context, role model.Role, fn func(context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.coordinates[mailOwner(role)] != role.ServerID {
		return ErrNotFound
	}
	rows, balance, eventCount := maps.Clone(m.rows), maps.Clone(m.balances), len(m.events)
	if err := fn(context.WithValue(ctx, mailTxKey{}, m)); err != nil {
		m.rows, m.balances, m.events = rows, balance, m.events[:eventCount]
		return err
	}
	return nil
}

func (m *mailMemory) List(_ context.Context, role model.Role, now time.Time, before int64, count int) ([]Letter, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var found []Letter
	for id, row := range m.rows {
		if row.owner == mailOwner(role) && (before == 0 || id < before) && testActive(row.letter, now) {
			found = append(found, row.letter)
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].ID > found[j].ID })
	return found[:min(len(found), count)], nil
}

func (m *mailMemory) Lock(ctx context.Context, role model.Role, now time.Time, id int64) (Letter, error) {
	if ctx.Value(mailTxKey{}) != m {
		return Letter{}, errMailInjected
	}
	row, exists := m.rows[id]
	if !exists || row.owner != mailOwner(role) || !testActive(row.letter, now) {
		return Letter{}, ErrNotFound
	}
	return row.letter, nil
}

func (m *mailMemory) SetClaimed(ctx context.Context, role model.Role, id int64, at time.Time) error {
	if m.failClaim {
		return errMailInjected
	}
	letter, err := m.Lock(ctx, role, at, id)
	if err != nil {
		return err
	}
	if letter.ClaimedAt != nil {
		return ErrConflict
	}
	letter.ClaimedAt = &at
	row := m.rows[id]
	row.letter = letter
	m.rows[id] = row
	return nil
}

func (m *mailMemory) ApplyWithReason(ctx context.Context, role model.Role, requestID, reason string, grants []inventory.Delta) error {
	if ctx.Value(mailTxKey{}) != m {
		return errMailInjected
	}
	owner := mailOwner(role)
	m.events = append(m.events, memoryLedgerEvent{requestID, reason, owner})
	for _, grant := range grants {
		m.balances[mailBalance{owner, grant.Asset}] += grant.Amount
	}
	if m.failLedger {
		return errMailInjected
	}
	return nil
}

func (m *mailMemory) ApplyWithoutOverflow(ctx context.Context, role model.Role, requestID, reason string, grants []inventory.Delta) error {
	if m.full {
		return inventory.ErrOverflow
	}
	return m.ApplyWithReason(ctx, role, requestID, reason, grants)
}

func newMailTest() (*Service, *mailMemory, model.Role) {
	role := model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 22}
	state := &mailMemory{rows: make(map[int64]memoryLetter), requests: make(map[mailRequest]int64), balances: make(map[mailBalance]int64),
		coordinates: map[mailOrigin]int64{mailOwner(role): role.ServerID}}
	clock := func() time.Time { return time.Date(2026, 12, 2, 12, 8, 0, 123456789, time.UTC) }
	return NewService(state, state, state, clock), state, role
}

func TestEnqueueScopesExactRequestKeyAndPayload(t *testing.T) {
	ctx := context.Background()
	s, m, role := newMailTest()
	grants := []inventory.Delta{{Asset: inventory.Gold, Amount: 25}}
	const key = "pve.rank:20261202"
	for i := 0; i < 2; i++ {
		if err := s.Enqueue(ctx, role, key, "日榜", grants); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Enqueue(ctx, role, key, "另一个标题", grants); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused request with changed subject: %v", err)
	}
	if err := s.Enqueue(ctx, role, key, "日榜", []inventory.Delta{{Asset: inventory.Gold, Amount: 26}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused request with changed reward: %v", err)
	}
	if err := s.Enqueue(ctx, role, "Pve.rank:20261202", "日榜", grants); err != nil {
		t.Fatalf("case-distinct key: %v", err)
	}
	page, err := s.List(ctx, role, 0)
	if err != nil || len(page.Letters) != 2 || len(m.requests) != 2 || page.Letters[1].ID != 1 || page.Letters[1].Grants[0].Amount != 25 {
		t.Fatalf("exact request settlement %+v, %v", page, err)
	}
}

func TestNotificationOnlyIsAcknowledgedWithoutLedger(t *testing.T) {
	ctx := context.Background()
	s, state, role := newMailTest()
	if err := s.Enqueue(ctx, role, "sandtable:notice:1", "报名人数不足", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Enqueue(ctx, role, "sandtable:notice:1", "报名人数不足", []inventory.Delta{}); err != nil {
		t.Fatal(err)
	}
	if count, err := s.UnreadCount(ctx, role); err != nil || count != 1 {
		t.Fatalf("duplicate notification count %d, %v", count, err)
	}
	letter, err := s.Claim(ctx, role, 1)
	if err != nil || letter.ClaimedAt == nil || len(state.events) != 0 || len(state.requests) != 1 {
		t.Fatalf("notice claim: %+v (err=%v, ledger entries=%d)", letter, err, len(state.events))
	}
	if count, err := s.UnreadCount(ctx, role); err != nil || count != 0 {
		t.Fatalf("acknowledged notification count %d, %v", count, err)
	}
}

func TestRankMailCountsAndKeepsTheOriginalReceipt(t *testing.T) {
	ctx := context.Background()
	s, m, role := newMailTest()
	const request = "old-rank-reward"
	reward := []inventory.Delta{{Asset: inventory.Gold, Amount: 25}}
	if err := s.Enqueue(ctx, role, request, "排名奖励", reward); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.EnqueueRanked(ctx, role, request, "排名奖励", reward); err != nil {
			t.Fatal(err)
		}
	}
	if generic, _ := s.UnreadCount(ctx, role); generic != 0 {
		t.Fatalf("ranked reward counted in the generic inbox: %d", generic)
	}
	if ranked, _ := s.RankUnreadCount(ctx, role); ranked != 1 {
		t.Fatalf("unexpected ranked rewards: %d", ranked)
	}
	letter, err := s.Claim(ctx, role, 1)
	if err != nil || !letter.Ranked || len(m.events) != 1 || len(m.rows) != 1 {
		t.Fatalf("original receipt %+v, ledger writes %d, mail %d: %v", letter, len(m.events), len(m.rows), err)
	}
	if ranked, _ := s.RankUnreadCount(ctx, role); ranked != 0 {
		t.Fatalf("claimed mail still counted in rank badge: %d", ranked)
	}
}

func TestClaimAtomicRetryAndOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	s, m, role := newMailTest()
	grants := []inventory.Delta{{Asset: inventory.Gold, Amount: 25}}
	if err := s.Enqueue(ctx, role, "source:1", "日榜", grants); err != nil {
		t.Fatal(err)
	}
	for _, other := range []model.Role{{ServerID: 1001, OriginServerID: 1001, RoleID: 23}, {ServerID: 1001, OriginServerID: 999, RoleID: 22}} {
		m.coordinates[mailOwner(other)] = other.ServerID
		if page, err := s.List(ctx, other, 0); err != nil || len(page.Letters) != 0 {
			t.Fatalf("other role lists mail %+v, %v", page, err)
		}
		if _, err := s.Claim(ctx, other, 1); !errors.Is(err, ErrNotFound) {
			t.Fatalf("other role claims mail: %v", err)
		}
	}
	const callers = 10
	var group sync.WaitGroup
	for i := 0; i < callers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			letter, err := s.Claim(ctx, role, 1)
			if err != nil || letter.ID != 1 || letter.ClaimedAt == nil || letter.ClaimedAt.Nanosecond() != 123000000 {
				t.Errorf("claim returned %+v, %v", letter, err)
			}
		}()
	}
	group.Wait()
	if len(m.events) != 1 || m.events[0] != (memoryLedgerEvent{"mail:1", "mail.claim", mailOwner(role)}) || m.balances[mailBalance{mailOwner(role), inventory.Gold}] != 25 {
		t.Fatalf("wrong ledger entries %+v %+v", m.events, m.balances)
	}
}

func TestClaimFailureRollsBackAssetsAndMark(t *testing.T) {
	ctx := context.Background()
	s, m, role := newMailTest()
	if err := s.Enqueue(ctx, role, "source:2", "待领取", []inventory.Delta{{Asset: inventory.Copper, Amount: 2100}}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"ledger", "mark"} {
		t.Run(phase, func(t *testing.T) {
			m.failLedger, m.failClaim = phase == "ledger", phase == "mark"
			if _, err := s.Claim(ctx, role, 1); !errors.Is(err, errMailInjected) {
				t.Fatalf("missing injected failure: %v", err)
			}
			if m.rows[1].letter.ClaimedAt != nil || len(m.events) != 0 || len(m.balances) != 0 {
				t.Fatalf("partial commit %+v %+v %+v", m.rows, m.events, m.balances)
			}
		})
	}
	m.failLedger, m.failClaim = false, false
	if letter, err := s.Claim(ctx, role, 1); err != nil || letter.ClaimedAt == nil || len(m.events) != 1 || m.balances[mailBalance{mailOwner(role), inventory.Copper}] != 2100 {
		t.Fatalf("recoverable claim %+v, %v", letter, err)
	}
}
