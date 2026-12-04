package liveops

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type commerceMemory struct {
	CommercialRepository
	source   account.State
	profile  commercialProfile
	buckets  map[string]map[string]int64
	orders   map[[2]string]paymentRow
	stacks   map[string]int64
	generals map[int]int64
	facts    []commercialMetric
	merged   []MergeWindow
	receipt  map[string]commerceReceipt
}

type commerceReceipt struct {
	Hash   [32]byte
	Result CommercialResult
}

func (m *commerceMemory) Within(ctx context.Context, body func(context.Context) error) error {
	return body(ctx)
}
func (m *commerceMemory) CurrentRole(_ context.Context, _, _ int64) (model.Role, error) {
	return m.source.Role, nil
}
func (m *commerceMemory) LockRole(context.Context, model.Role) error { return nil }
func (m *commerceMemory) Progress(context.Context, model.Role) (account.State, error) {
	return m.source, nil
}
func (m *commerceMemory) UpdateVIP(_ context.Context, _ model.Role, _ string, level int) (account.MutationResult, error) {
	m.source.VIP = max(m.source.VIP, level)
	return account.MutationResult{}, nil
}
func (m *commerceMemory) Profile(context.Context, model.Role) (commercialProfile, error) {
	return m.profile, nil
}
func (m *commerceMemory) SaveProfile(_ context.Context, _ model.Role, p commercialProfile) error {
	m.profile = p
	return nil
}
func (m *commerceMemory) Order(_ context.Context, channel, id string) (paymentRow, bool, error) {
	row, ok := m.orders[[2]string{channel, id}]
	return row, ok, nil
}
func (m *commerceMemory) InsertOrder(_ context.Context, p paymentRow) error {
	m.orders[[2]string{p.Channel, p.Order}] = p
	return nil
}
func (m *commerceMemory) RefundOrder(ctx context.Context, p paymentRow) error {
	return m.InsertOrder(ctx, p)
}

func (m *commerceMemory) PaidEntitlements(_ context.Context, role model.Role, start, end time.Time) (map[string]bool, error) {
	active := make(map[string]bool)
	for _, order := range m.orders {
		if order.Role.OriginServerID != role.OriginServerID || order.Role.RoleID != role.RoleID || order.RefundMicros != 0 {
			continue
		}
		if order.SKU == "growth_fund" || isPassSKU(order.SKU) && order.PaidMicros >= start.UnixMicro() && order.PaidMicros < end.UnixMicro() {
			active[order.SKU] = true
		}
	}
	return active, nil
}
func (m *commerceMemory) CardOrders(context.Context, model.Role) ([]paymentRow, error) {
	var rows []paymentRow
	for _, p := range m.orders {
		if p.SKU == "silver_card" || p.SKU == "supreme_card" {
			rows = append(rows, p)
		}
	}
	slices.SortFunc(rows, func(a, b paymentRow) int {
		if a.PaidMicros < b.PaidMicros {
			return -1
		}
		if a.PaidMicros > b.PaidMicros {
			return 1
		}
		return 0
	})
	return rows, nil
}
func (m *commerceMemory) ServerOpened(context.Context, int64) (time.Time, error) {
	return m.source.OpenedAt, nil
}
func (m *commerceMemory) HasMetric(_ context.Context, _ int64, metric string, start, end time.Time) (bool, error) {
	return slices.ContainsFunc(m.facts, func(r commercialMetric) bool {
		return r.Metric == metric && r.At >= start.UnixMicro() && r.At < end.UnixMicro()
	}), nil
}
func (m *commerceMemory) RecordMetric(_ context.Context, r commercialMetric) error {
	m.facts = append(m.facts, r)
	return nil
}
func (m *commerceMemory) MergeWindows(context.Context, int64) ([]MergeWindow, error) {
	return m.merged, nil
}
func (m *commerceMemory) InsertMergeWindow(_ context.Context, _ int64, window MergeWindow) error {
	m.merged = append(m.merged, window)
	return nil
}
func (m *commerceMemory) LockSettlement(context.Context, int64, string) (bool, error) {
	return false, nil
}
func (m *commerceMemory) FrozenRanking(context.Context, int64, string) ([]rechargeRow, bool, error) {
	return nil, false, nil
}
func (m *commerceMemory) Ranking(context.Context, rechargeWindow, int, int) ([]rechargeRow, error) {
	return nil, nil
}
func (m *commerceMemory) Bucket(_ context.Context, _ model.Role, period, key string) (int64, error) {
	return m.buckets[period][key], nil
}
func (m *commerceMemory) PutBucket(_ context.Context, _ model.Role, period, key string, amount int64) error {
	if m.buckets[period] == nil {
		m.buckets[period] = make(map[string]int64)
	}
	m.buckets[period][key] = amount
	return nil
}
func (m *commerceMemory) Buckets(_ context.Context, _ model.Role, period string) (map[string]int64, error) {
	return m.buckets[period], nil
}
func (m *commerceMemory) Receipt(_ context.Context, _ model.Role, key string) ([32]byte, CommercialResult, bool, error) {
	v, ok := m.receipt[key]
	return v.Hash, v.Result, ok, nil
}
func (m *commerceMemory) SaveReceipt(_ context.Context, _ model.Role, key string, hash [32]byte, result CommercialResult) error {
	m.receipt[key] = commerceReceipt{hash, result}
	return nil
}
func (m *commerceMemory) ApplyWithReason(_ context.Context, _ model.Role, _, _ string, rows []inventory.Delta) error {
	for _, r := range rows {
		if m.stacks[r.Asset]+r.Amount < 0 {
			return inventory.ErrInsufficient
		}
	}
	for _, r := range rows {
		m.stacks[r.Asset] += r.Amount
	}
	return nil
}
func (m *commerceMemory) GrantGenerals(_ context.Context, _ model.Role, _ string, id int, count int64) error {
	m.generals[id] += count
	return nil
}
func (m *commerceMemory) EnqueueRanked(ctx context.Context, role model.Role, key, subject string, rows []inventory.Delta) error {
	return m.Enqueue(ctx, role, key, subject, rows)
}

func (m *commerceMemory) EnqueuePurchase(ctx context.Context, role model.Role, key, subject string, rows []inventory.Delta) error {
	return m.Enqueue(ctx, role, key, subject, rows)
}

func (m *commerceMemory) Enqueue(ctx context.Context, role model.Role, key, _ string, rows []inventory.Delta) error {
	return m.ApplyWithReason(ctx, role, key, "fixture", rows)
}

var testPaymentKey = []byte("synthetic-fixture-only-never-use-in-prod")

func commerceFixture(t *testing.T) (*Commercial, *commerceMemory, *time.Time) {
	t.Helper()
	r, err := LoadCommercialRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, clock.Location())
	p := model.Role{ServerID: 1001, OriginServerID: 1001, RoleID: 101}
	m := &commerceMemory{source: account.State{RoleCard: account.RoleCard{Role: p, Level: 40}, OpenedAt: now.AddDate(0, 0, -1)},
		stacks: map[string]int64{inventory.Gold: 10000}, orders: make(map[[2]string]paymentRow), generals: make(map[int]int64),
		buckets: make(map[string]map[string]int64), receipt: make(map[string]commerceReceipt)}
	s := NewCommercial(r, m, m, m, m, m, testPaymentKey, func() time.Time { return now })
	return s, m, &now
}

func paymentPayload(t *testing.T, n PaymentNotice) ([]byte, string) {
	t.Helper()
	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, testPaymentKey)
	if _, err := mac.Write(append([]byte("sanguo-payment-v1\n"), raw...)); err != nil {
		t.Fatal(err)
	}
	return raw, "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func payFixture(t *testing.T, s *Commercial, m *commerceMemory, now time.Time, id, sku string) PaymentNotice {
	t.Helper()
	n := PaymentNotice{Event: "paid", Channel: "fixture", Order: id, SKU: sku, Role: m.source.Role, PaidFen: s.rules.products[sku].Price, PaidAt: now, IssuedAt: now}
	raw, sig := paymentPayload(t, n)
	if _, err := s.HandlePayment(context.Background(), raw, sig); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCommercialSignedPaymentReplayRefundAndVIPFloor(t *testing.T) {
	s, m, now := commerceFixture(t)
	var activities commercialActivityCollector
	s.WithGameEvents(&activities)
	ctx := context.Background()
	n := payFixture(t, s, m, *now, "purchase", "jade_6")
	for range 2 {
		raw, sig := paymentPayload(t, n)
		if _, err := s.HandlePayment(ctx, raw, sig); err != nil {
			t.Fatal(err)
		}
	}
	if m.profile.PaidFen != 600 || m.source.VIP != 1 || m.stacks[inventory.DragonJade] != 60 {
		t.Fatalf("unexpected balance or VIP: %+v %v", m.profile, m.stacks)
	}
	raw, sig := paymentPayload(t, n)
	raw = append(raw, ' ')
	if _, err := s.HandlePayment(ctx, raw, sig); !errors.Is(err, ErrPaymentSignature) {
		t.Fatalf("mutated payload %v", err)
	}
	n.SKU = "jade_30"
	raw, sig = paymentPayload(t, n)
	if _, err := s.HandlePayment(ctx, raw, sig); !errors.Is(err, ErrCommercialConflict) {
		t.Fatalf("changed existing order %v", err)
	}
	n.SKU, n.Event = "jade_6", "refunded"
	*now = now.AddDate(0, 0, 1)
	n.IssuedAt = *now
	n.RefundAt = now
	raw, sig = paymentPayload(t, n)
	for range 2 {
		if _, err := s.HandlePayment(ctx, raw, sig); err != nil {
			t.Fatal(err)
		}
	}
	if len(activities) != 2 || activities[0].ID == activities[1].ID || !activities[0].At.Equal(n.PaidAt) || !activities[1].At.Equal(n.PaidAt) ||
		!slices.Equal(activities[0].Activities, []model.ActivityFact{{Metric: "recharge_fen", Amount: 600, Subject: "jade_6"}, {Metric: "recharge_orders", Amount: 1, Subject: "jade_6"}}) ||
		!slices.Equal(activities[1].Activities, []model.ActivityFact{{Metric: "recharge_fen", Amount: -600, Subject: "jade_6"}}) {
		t.Fatalf("payment events %+v", activities)
	}
	if m.profile.PaidFen != 0 || m.source.VIP != 1 || m.profile.Debt[inventory.DragonJade] != 60 {
		t.Fatalf("refund state %+v VIP %d", m.profile, m.source.VIP)
	}
	payFixture(t, s, m, *now, "replacement", "jade_6")
	if m.stacks[inventory.DragonJade] != 60 || m.profile.Debt[inventory.DragonJade] != 0 || m.profile.PaidFen != 600 {
		t.Fatalf("debt repayment %+v %v", m.profile, m.stacks)
	}
}

type commercialActivityCollector []model.GameEvent

func (r *commercialActivityCollector) RecordGameEvent(_ context.Context, _ model.Role, event model.GameEvent) error {
	if len(event.Activities) > 0 {
		*r = append(*r, event)
	}
	return nil
}

func TestDoubleMonthlyFirstRewardsAndPassUpgrade(t *testing.T) {
	s, m, now := commerceFixture(t)
	ctx := context.Background()
	role := m.source.Role
	payFixture(t, s, m, *now, "silver", "silver_card")
	payFixture(t, s, m, *now, "supreme", "supreme_card")
	payFixture(t, s, m, *now, "renew", "supreme_card")
	for _, sku := range []string{"silver_card", "supreme_card"} {
		cmd := CommercialCommand{Action: "claim", RequestID: sku, Kind: "card", Key: sku}
		if _, err := s.Execute(ctx, role, cmd); err != nil {
			t.Fatal(err)
		}
		cmd.RequestID += ".other"
		if _, err := s.Execute(ctx, role, cmd); !errors.Is(err, ErrCommercialConflict) {
			t.Fatalf("extra daily claim %v", err)
		}
	}
	if m.stacks[inventory.Gold] != 10800 || m.stacks["advanced_recruit_token"] != 2 {
		t.Fatalf("both card rewards %+v", m.stacks)
	}
	spans, err := s.MonthlyWindows(ctx, role, now.Add(-time.Hour), now.AddDate(0, 0, 90))
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 1 || spans[0].BonusBP != 2000 || !spans[0].Start.Equal(*now) ||
		!spans[0].End.Equal(clock.DayStart(*now).AddDate(0, 0, 60)) {
		t.Fatalf("card owned span %+v", spans)
	}
	for tier, id := range []int{4201, 4301, 5204} {
		cmd := CommercialCommand{Action: "claim", Kind: "first", Tier: tier + 1, RequestID: "first." + string(rune('1'+tier))}
		if _, err := s.Execute(ctx, role, cmd); err != nil || m.generals[id] != 1 {
			t.Fatalf("first tier %d, %v", tier+1, err)
		}
	}
	payFixture(t, s, m, *now, "pass", "season_pass_base")
	if err := s.CreditActivity(ctx, role, *now, "day-points", 100); err != nil {
		t.Fatal(err)
	}
	before, err := s.PassRedPoint(ctx, m.source, *now)
	if err != nil || before < 2 {
		t.Fatalf("unclaimed free and premium badges %d, %v", before, err)
	}
	cmd := CommercialCommand{Action: "claim", Kind: "pass", Tier: 1, Key: "premium", RequestID: "premium"}
	if _, err := s.Execute(ctx, role, cmd); err != nil {
		t.Fatal(err)
	}
	if count, err := s.PassRedPoint(ctx, m.source, *now); err != nil || count != before-1 {
		t.Fatalf("premium claim badge %d, %v", count, err)
	}
	payFixture(t, s, m, *now, "upgrade", "season_pass_upgrade")
	if count, err := s.PassRedPoint(ctx, m.source, *now); err != nil || count <= before-1 {
		t.Fatalf("upgrade did not expose plus badge %d, %v", count, err)
	}
	cmd.Key, cmd.RequestID = "plus", "plus"
	if _, err := s.Execute(ctx, role, cmd); err != nil || m.stacks["forge_stone"] != 15 {
		t.Fatalf("upgrade track %v %v", err, m.stacks)
	}
}

func TestMonthlyLookupWithNoAccruedTime(t *testing.T) {
	var service Commercial
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	windows, err := service.MonthlyWindows(context.Background(), model.Role{}, at, at)
	if err != nil || len(windows) != 0 {
		t.Fatalf("empty entitlement interval: %v %v", windows, err)
	}
}

func TestRefundedPassAndFundStopUnclaimedPaidRewards(t *testing.T) {
	s, repo, now := commerceFixture(t)
	ctx := context.Background()
	role := repo.source.Role
	repo.source.Level = 100
	base := payFixture(t, s, repo, *now, "pass-base", "season_pass_base")
	upgrade := payFixture(t, s, repo, *now, "pass-upgrade", "season_pass_upgrade")
	fund := payFixture(t, s, repo, *now, "fund", "growth_fund")
	if err := s.CreditActivity(ctx, role, *now, "start", 300); err != nil {
		t.Fatal(err)
	}
	refund := func(order PaymentNotice) {
		t.Helper()
		order.Event, order.RefundAt = "refunded", now
		raw, sig := paymentPayload(t, order)
		if _, err := s.HandlePayment(ctx, raw, sig); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(kind, track string, tier int, requestID string, want error) CommercialResult {
		t.Helper()
		result, err := s.Execute(ctx, role, CommercialCommand{Action: "claim", Kind: kind, Key: track, Tier: tier, RequestID: requestID})
		if !errors.Is(err, want) {
			t.Fatalf("%s %s tier %d: %v, want %v", kind, track, tier, err, want)
		}
		return result
	}
	firstFund := claim("fund", "", 20, "fund-twenty", nil)
	firstPlus := claim("pass", "plus", 1, "plus-one", nil)
	refund(upgrade)
	claim("pass", "plus", 2, "plus-two", ErrCommercialLocked)
	claim("pass", "premium", 1, "premium-one", nil)
	refund(base)
	claim("pass", "premium", 2, "premium-two", ErrCommercialLocked)
	claim("pass", "free", 1, "free-one", nil)
	refund(fund)
	claim("fund", "", 30, "fund-thirty", ErrCommercialLocked)
	if replay := claim("fund", "", 20, "fund-twenty", nil); !slices.Equal(firstFund.Data, replay.Data) {
		t.Fatal("fund refund changed the historical claim receipt")
	}
	if replay := claim("pass", "plus", 1, "plus-one", nil); !slices.Equal(firstPlus.Data, replay.Data) {
		t.Fatal("pass refund changed the historical claim receipt")
	}
	period, pass, err := s.paidPassState(ctx, repo.source, *now)
	if premium, plus := passAccess(pass); err != nil || premium || plus || repo.buckets[period]["sku:season_pass_base"] != 1 {
		t.Fatalf("refunded pass stayed active or purchase history changed: %v %v %v", premium, plus, err)
	}
}
