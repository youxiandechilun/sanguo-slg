package inventory

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var testRole = Role{ServerID: 1001, OriginServerID: 1001, RoleID: 400000000000}

func testService(t *testing.T) (*Service, *testRepo) {
	t.Helper()
	catalog, err := LoadCatalog(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	repo := &testRepo{state: testState{roles: map[[2]int64]testBag{}}}
	for _, role := range []Role{testRole, {ServerID: 1001, OriginServerID: 1001, RoleID: testRole.RoleID + 1}} {
		repo.state.roles[scope(role)] = testBag{
			stacks: map[string]int64{}, receipts: map[string][32]byte{}, parcels: map[int64]Parcel{},
		}
	}
	s := NewService(repo, catalog)
	s.now = func() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }
	return s, repo
}

func assertBalance(t *testing.T, service *Service, asset string, want int64) {
	t.Helper()
	value, err := service.Balance(context.Background(), testRole, asset)
	if err != nil || value != want {
		t.Fatalf("%s balance %d, err %v, want %d", asset, value, err, want)
	}
}

func TestExactCreditDoesNotCreateOverflowOrConsumeItsReceiptWhenFull(t *testing.T) {
	service, repo := testService(t)
	ctx := context.Background()
	const asset = "expbook"
	capacity := service.catalog.stackLimit
	if err := service.Apply(ctx, testRole, "fill-stack", []Delta{{asset, capacity - 1}}); err != nil {
		t.Fatal(err)
	}
	grants := []Delta{{Gold, 50}, {asset, 2}}
	const key = "protected-mail:1"
	if err := service.ApplyWithoutOverflow(ctx, testRole, key, "mail.claim", grants); !errors.Is(err, ErrOverflow) {
		t.Fatalf("mixed grant with full bag: %v", err)
	}
	assertBalance(t, service, Gold, 0)
	assertBalance(t, service, asset, capacity-1)
	state := repo.state.roles[scope(testRole)]
	if len(state.parcels) != 0 || len(state.ledger) != 1 {
		t.Fatalf("capacity refusal stored inventory effects: parcels=%d ledger=%d", len(state.parcels), len(state.ledger))
	}
	if _, exists := state.receipts[key]; exists {
		t.Fatal("capacity refusal spent its idempotency key")
	}
	if err := service.Apply(ctx, testRole, "free-space", []Delta{{asset, -1}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := service.ApplyWithoutOverflow(ctx, testRole, key, "mail.claim", grants); err != nil {
			t.Fatal(err)
		}
	}
	assertBalance(t, service, Gold, 50)
	assertBalance(t, service, asset, capacity)
}

func TestConcurrentRetriesBilledOnceAndPreserveMergeScope(t *testing.T) {
	service, repo := testService(t)
	ctx := context.Background()
	req := []Delta{{Gold, 9_999_999_999_999}, {Copper, 1 << 52}, {"normal_recruit_token", 10}}
	const requests = 32
	errs := make(chan error, requests)
	var group sync.WaitGroup
	for i := 0; i < requests; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			errs <- service.Apply(ctx, testRole, "event:one", req)
		}()
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := len(repo.state.roles[scope(testRole)].ledger); got != len(req) {
		t.Fatalf("ledger count %d, want %d", got, len(req))
	}
	for _, delta := range req {
		assertBalance(t, service, delta.Asset, delta.Amount)
	}
	merged := testRole
	merged.ServerID = 2004
	if err := service.Apply(ctx, merged, "event:one", req); err != nil {
		t.Fatalf("replay across current server route: %v", err)
	}
	if err := service.Apply(ctx, merged, "event:one", []Delta{{Gold, 1}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed payload error %v", err)
	}
	other := testRole
	other.RoleID++
	if err := service.Apply(ctx, other, "event:one", []Delta{{Gold, 1}}); err != nil {
		t.Fatalf("separate role receipts: %v", err)
	}
}

func TestMovementBoundsAndAtomicFailure(t *testing.T) {
	tests := []struct {
		name     string
		deltas   []Delta
		expected error
	}{
		{"unknown asset", []Delta{{"not_configured", 1}}, ErrInvalid},
		{"zero", []Delta{{Gold, 0}}, ErrInvalid},
		{"cannot grant unverified ownership", []Delta{{"general_6401", 1}}, ErrInvalid},
		{"cannot overdraw", []Delta{{Gold, 9}, {Copper, -1}}, ErrInsufficient},
		{"min int debit", []Delta{{Gold, math.MinInt64}}, ErrInsufficient},
		{"wallet overflow atomically rejects", []Delta{{Gold, math.MaxInt64}, {Gold, 1}}, ErrOverflow},
		{"debit order matters", []Delta{{Gold, -1}, {Gold, 1}}, ErrInsufficient},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, repo := testService(t)
			err := s.Apply(context.Background(), testRole, "limits", tt.deltas)
			if !errors.Is(err, tt.expected) {
				t.Fatalf("error %v, want %v", err, tt.expected)
			}
			if got := repo.state.roles[scope(testRole)]; len(got.ledger) != 0 || len(got.receipts) != 0 {
				t.Fatalf("unexpected writes: %+v", got)
			}
			assertBalance(t, s, Gold, 0)
		})
	}
}

func TestOpenAndExchangeAuthoritativeCatalog(t *testing.T) {
	s, _ := testService(t)
	ctx := context.Background()
	err := s.Apply(ctx, testRole, "init", []Delta{
		{DragonJade, 90}, {"copper_chest", 3}, {"stamina_pill", 1}, {"gem_choice_1", 2}, {"counter_stratagem_max_choice", 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	requests := []struct {
		key  string
		req  OpenRequest
		want error
	}{
		{"bad-gem", OpenRequest{"gem_choice_1", 1, "gem_ruby_2"}, ErrInvalid},
		{"copper", OpenRequest{"copper_chest", 3, ""}, nil},
		{"stamina", OpenRequest{"stamina_pill", 1, ""}, nil},
		{"gems", OpenRequest{"gem_choice_1", 2, "gem_ruby_1"}, nil},
		{"bad-stratagem", OpenRequest{"counter_stratagem_max_choice", 1, "stratagem_101"}, ErrInvalid},
		{"stratagem", OpenRequest{"counter_stratagem_max_choice", 1, "stratagem_102"}, nil},
	}
	for _, r := range requests {
		if err := s.Open(ctx, testRole, r.key, r.req); !errors.Is(err, r.want) {
			t.Fatalf("%s got %v, want %v", r.key, err, r.want)
		}
	}
	if err := s.Open(ctx, testRole, "copper", requests[1].req); err != nil {
		t.Fatal(err)
	}
	if err := s.Exchange(ctx, testRole, "jade", ExchangeRequest{DragonJade, Gold, 65}); err != nil {
		t.Fatal(err)
	}
	if err := s.Exchange(ctx, testRole, "reverse", ExchangeRequest{Gold, DragonJade, 1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("reverse exchange should fail: %v", err)
	}
	for _, row := range []Balance{
		{Gold, 65}, {DragonJade, 25}, {Copper, 150_000}, {Stamina, 60},
		{"gem_ruby_1", 2}, {"gem_choice_1", 0}, {"stratagem_102@10", 1}, {"stratagem_102", 0},
	} {
		assertBalance(t, s, row.Asset, row.Amount)
	}
}

func TestOverflowRetentionPartialClaimAndExpiry(t *testing.T) {
	s, repo := testService(t)
	ctx := context.Background()
	const asset = "expbook"
	limit := s.catalog.stackLimit
	if err := s.Apply(ctx, testRole, "overflow", []Delta{{asset, limit + 17}}); err != nil {
		t.Fatal(err)
	}
	bag, err := s.List(ctx, testRole, 0)
	if err != nil || len(bag.Overflow) != 1 {
		t.Fatalf("overflow list: %+v, err %v", bag, err)
	}
	parcel := bag.Overflow[0]
	if parcel.Amount != 17 || !parcel.ExpiresAt.Equal(s.now().Add(s.catalog.mailDuration)) {
		t.Fatalf("unexpected parcel: %+v", parcel)
	}
	if err := s.ClaimOverflow(ctx, testRole, "full", parcel.ID); !errors.Is(err, ErrOverflow) {
		t.Fatalf("expected a full inventory error, got %v", err)
	}
	if err := s.Apply(ctx, testRole, "use", []Delta{{asset, -7}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.ClaimOverflow(ctx, testRole, "claim", parcel.ID); err != nil {
			t.Fatal(err)
		}
	}
	assertBalance(t, s, asset, limit)
	remaining := repo.state.roles[scope(testRole)].parcels[parcel.ID]
	if remaining.Amount != 10 || remaining.ExpiresAt != parcel.ExpiresAt {
		t.Fatalf("incorrect remaining parcel: %+v", remaining)
	}
	other := testRole
	other.RoleID++
	if err := s.ClaimOverflow(ctx, other, "claim", parcel.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other role could read the parcel: %v", err)
	}
	s.now = func() time.Time { return parcel.ExpiresAt }
	if err := s.ClaimOverflow(ctx, testRole, "expired", parcel.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired claim error = %v", err)
	}
}

type testGranter struct {
	service   *Service
	fail      bool
	duplicate bool
}

func (g *testGranter) GrantGenerals(ctx context.Context, role Role, requestID string, generalID int, quantity int64) error {
	if g.duplicate {
		return g.service.Apply(ctx, role, requestID, []Delta{{"general_shard_3101", quantity * 100}})
	}
	if err := g.service.RecordGeneralGrant(ctx, role, requestID, generalID); err != nil {
		return err
	}
	if g.fail {
		return ErrUnavailable
	}
	return nil
}

func (g *testGranter) GrantGeneralStars(ctx context.Context, role Role, requestID string, generalID, targetStar int) error {
	return g.service.RecordGeneralStars(ctx, role, requestID, generalID, targetStar-1, targetStar)
}

func TestWholeGeneralBoxUsesOneTransaction(t *testing.T) {
	service, repo := testService(t)
	granter := &testGranter{service: service, fail: true}
	service.WithGeneralGranter(granter)
	ctx := context.Background()
	const box = "blue_general_choice"
	if err := service.Apply(ctx, testRole, "setup", []Delta{{box, 1}}); err != nil {
		t.Fatal(err)
	}
	req := OpenRequest{box, 1, "general_3101"}
	if err := service.Open(ctx, testRole, "blue", req); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected callback error, got %v", err)
	}
	assertBalance(t, service, box, 1)
	if ledger := repo.state.roles[scope(testRole)].ledger; len(ledger) != 1 {
		t.Fatalf("failed callback did not roll back: %+v", ledger)
	}
	granter.fail = false
	for i := 0; i < 2; i++ {
		if err := service.Open(ctx, testRole, "blue", req); err != nil {
			t.Fatal(err)
		}
	}
	assertBalance(t, service, box, 0)
	ledger := repo.state.roles[scope(testRole)].ledger
	if len(ledger) != 3 || ledger[1].Amount != -1 || ledger[2].Scope != scopeRoster || ledger[2].Asset != "general_3101" {
		t.Fatalf("unexpected ledger: %+v", ledger)
	}
}

func TestMixedBundleAndDuplicateGeneralBothCreditTheShardStack(t *testing.T) {
	service, _ := testService(t)
	service.WithGeneralGranter(&testGranter{service: service, duplicate: true})
	ctx := context.Background()
	const box = "test_mixed_bundle"
	service.catalog.items[box] = item{ID: box, Kind: "bundle", Grants: []Delta{{"general_3101", 1}, {"general_shard_3101", 7}}}
	if err := service.Apply(ctx, testRole, "give-mixed", []Delta{{box, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := service.Open(ctx, testRole, "open-mixed", OpenRequest{Asset: box, Quantity: 1}); err != nil {
		t.Fatal(err)
	}
	assertBalance(t, service, "general_shard_3101", 107)
}

type testStaminaRefresh func(context.Context, Role) error

func (sync testStaminaRefresh) SyncStamina(ctx context.Context, role Role) error {
	return sync(ctx, role)
}

func TestStaminaPotionIncludesPendingRecoveryAndReplaysOnce(t *testing.T) {
	service, _ := testService(t)
	ctx := context.Background()
	var refreshes int
	service.WithStaminaRefresh(testStaminaRefresh(func(ctx context.Context, role Role) error {
		refreshes++
		return service.Apply(ctx, role, "recover:tick", []Delta{{Stamina, 3}})
	}))
	if err := service.Apply(ctx, testRole, "prepare-potion", []Delta{{"stamina_pill", 1}, {Stamina, 55}}); err != nil {
		t.Fatal(err)
	}
	req := OpenRequest{Asset: "stamina_pill", Quantity: 1}
	for i := 0; i < 2; i++ {
		if err := service.Open(ctx, testRole, "open-potion", req); err != nil {
			t.Fatal(err)
		}
	}
	assertBalance(t, service, Stamina, 118)
	if refreshes != 1 {
		t.Fatalf("refresh ran %d times", refreshes)
	}
}
