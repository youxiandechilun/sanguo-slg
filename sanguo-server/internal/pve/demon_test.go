package pve

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type specialStateKey struct {
	role      model.Role
	mode, key string
}
type specialStore map[specialStateKey][]byte

func (s specialStore) Get(_ context.Context, r model.Role, mode, key string) ([]byte, error) {
	return s[specialStateKey{r, mode, key}], nil
}
func (s specialStore) Put(_ context.Context, r model.Role, mode, key string, value []byte) error {
	s[specialStateKey{r, mode, key}] = value
	return nil
}

type specialWallet map[model.Role]map[string]int64

func (w specialWallet) purchase(r model.Role) map[string]int64 {
	if w[r] == nil {
		w[r] = make(map[string]int64)
	}
	return w[r]
}
func (w specialWallet) ApplyWithReason(_ context.Context, r model.Role, _, _ string, rows []inventory.Delta) error {
	balance := w.purchase(r)
	for _, row := range rows {
		if balance[row.Asset]+row.Amount < 0 {
			return inventory.ErrInsufficient
		}
		balance[row.Asset] += row.Amount
	}
	return nil
}
func (w specialWallet) Balance(_ context.Context, r model.Role, item string) (int64, error) {
	return w.purchase(r)[item], nil
}

type testDemonRanks struct {
	scores    []int64
	lastDay   int
	pending   []int
	rows      []DemonRank
	delivered map[int64]bool
	sealed    int
	completed int
}

type testDemonMail map[model.Role]string

func (m testDemonMail) EnqueueRanked(_ context.Context, role model.Role, _ string, subject string, grants []inventory.Delta) error {
	if _, sent := m[role]; sent || len(grants) != 0 {
		return errors.New("duplicate or asset-bearing demon rank notification")
	}
	m[role] = subject
	return nil
}

func (r *testDemonRanks) Score(_ context.Context, _ model.Role, _ int, damage int64, _ time.Time) error {
	r.scores = append(r.scores, damage)
	return nil
}
func (r *testDemonRanks) Rankings(context.Context, int64, int, int) ([]DemonRank, error) {
	return r.rows, nil
}
func (r *testDemonRanks) PendingDays(_ context.Context, _ int64, day int) ([]int, error) {
	r.lastDay = day
	return r.pending, nil
}
func (r *testDemonRanks) Seal(context.Context, int64, int) error { r.sealed++; return nil }
func (r *testDemonRanks) Unpaid(context.Context, int64, int, int) ([]DemonRank, error) {
	return r.rows, nil
}
func (r *testDemonRanks) Deliver(ctx context.Context, row DemonRank, deliver func(context.Context, model.Role, int) error) error {
	if r.delivered[row.ID] {
		return nil
	}
	if err := deliver(ctx, row.Role, row.Position); err != nil {
		return err
	}
	r.delivered[row.ID] = true
	return nil
}
func (r *testDemonRanks) Complete(context.Context, int64, int) error {
	r.completed++
	r.pending = nil
	return nil
}

func specialTestPlayer(at time.Time) Player {
	return Player{State: account.State{RoleCard: account.RoleCard{Role: model.Role{RoleID: 22, ServerID: 101, OriginServerID: 101}, Level: 40},
		OpenedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, clock.Location())}, Now: at}
}

func specialDir() string { return filepath.Join("..", "..", "configs") }

func TestDemonRotationAndFixedEncounter(t *testing.T) {
	mode, err := LoadDemon(specialDir(), Dependencies{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 30, 12, 0, 0, 0, clock.Location())
	expected := []string{"boss_dongzhuo", "boss_zhouyu", "boss_lvbu", "boss_dongzhuo", "boss_zhouyu", "boss_lvbu", "boss_lvbu"}
	for i, id := range expected {
		p := specialTestPlayer(monday.AddDate(0, 0, i))
		enc, err := mode.BuildEncounter(context.Background(), p, Command{Action: "challenge"})
		if err != nil || enc == nil || !enc.InfiniteHealth || enc.DurationSeconds != 60 || enc.Mechanic != id || len(enc.DefenderUnits) != 1 || enc.DefenderUnits[0].UnitID != id {
			t.Fatalf("weekday %d: %+v, %v", i, enc, err)
		}
	}
}

func TestDemonQuotaMilestonesAndDailyCutoff(t *testing.T) {
	ctx := context.Background()
	store, wallet := make(specialStore), make(specialWallet)
	rank := &testDemonRanks{}
	mode, err := LoadDemon(specialDir(), Dependencies{State: store, Assets: wallet}, rank)
	if err != nil {
		t.Fatal(err)
	}
	p := specialTestPlayer(time.Date(2026, 12, 2, 21, 59, 0, 0, clock.Location()))
	wallet.purchase(p.Role)[inventory.Gold] = 300
	run := func(c Command, o *Outcome) error {
		if err := mode.Validate(ctx, p, c); err != nil {
			return err
		}
		_, err := mode.SettleRewards(ctx, p, c, o)
		return err
	}
	for i, key := range []string{"buy-first", "buy-second", "buy-third"} {
		err := run(Command{Action: "buy", RequestID: key}, nil)
		if i < 2 && err != nil || i == 2 && !errors.Is(err, ErrLocked) {
			t.Fatalf("purchase %d: %v", i, err)
		}
	}
	if got := wallet.purchase(p.Role)[inventory.Gold]; got != 0 {
		t.Fatalf("wrong cumulative extra attempt price: %d", got)
	}
	for i, dmg := range []int64{300000, 250000, 200000, 250000, 1000} {
		if i == 1 {
			p.Now = p.Now.Add(time.Minute)
		}
		if err := run(Command{Action: "challenge"}, &Outcome{Damage: dmg}); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(Command{Action: "challenge"}, &Outcome{Damage: 1}); !errors.Is(err, ErrLocked) {
		t.Fatalf("sixth attempt: %v", err)
	}
	if len(rank.scores) != 1 || rank.scores[0] != 300000 {
		t.Fatalf("after-close attempt changed rank: %v", rank.scores)
	}
	if err := run(Command{Action: "claim", Stage: 1, RequestID: "first-milestone"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := run(Command{Action: "claim", Stage: 1, RequestID: "second-milestone"}, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("second milestone claim: %v", err)
	}
	if err := run(Command{Action: "claim", Stage: 2}, nil); !errors.Is(err, ErrLocked) {
		t.Fatalf("second-tier unavailable: %v", err)
	}
	if got := wallet.purchase(p.Role)["silk"]; got != 10 {
		t.Fatalf("wrong milestone grant: %d", got)
	}
	p.Now = clock.DayStart(p.Now).AddDate(0, 0, 1)
	if state, err := mode.load(ctx, p); err != nil || state.Used != 0 || state.Total != 0 || state.Claimed != 0 {
		t.Fatalf("daily reset %+v, %v", state, err)
	}
}

func TestDemonDailyRankPayoutAndCatchup(t *testing.T) {
	ctx := context.Background()
	wallet := make(specialWallet)
	a := model.Role{ServerID: 103, OriginServerID: 101, RoleID: 10101}
	b := model.Role{ServerID: 103, OriginServerID: 102, RoleID: 10102}
	rank := &testDemonRanks{pending: []int{20261201}, rows: []DemonRank{{ID: 1, Role: a, Position: 1}, {ID: 2, Role: b, Position: 31}}, delivered: make(map[int64]bool)}
	mode, err := LoadDemon(specialDir(), Dependencies{Assets: wallet}, rank)
	if err != nil {
		t.Fatal(err)
	}
	mail := make(testDemonMail)
	mode.WithRankedMailbox(mail)
	now := time.Date(2026, 12, 2, 20, 0, 0, 0, clock.Location())
	for i := 0; i < 2; i++ {
		if err := mode.SettleDue(ctx, 103, now); err != nil {
			t.Fatal(err)
		}
	}
	if rank.lastDay != 20261201 || rank.sealed != 1 || rank.completed != 1 {
		t.Fatalf("wrong cutoff or retry: %+v", rank)
	}
	if wallet.purchase(a)["weapon_soul"] != 5 || wallet.purchase(a)["wushuang_stone"] != 25 || wallet.purchase(b)["weapon_soul"] != 0 || wallet.purchase(b)["wushuang_stone"] != 3 {
		t.Fatalf("wrong rank grants: %+v", wallet)
	}
	if mail[a] != "魔将讨伐第1名，奖励已发放" || mail[b] != "魔将讨伐第31名，奖励已发放" {
		t.Fatalf("wrong rank notices: %+v", mail)
	}
}
