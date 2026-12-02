package sheji

import (
	"math"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func testRules(t *testing.T) *Rules {
	t.Helper()
	r, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rewardAmount(rewards []inventory.Delta, code string) int64 {
	var amount int64
	for _, row := range rewards {
		if row.Asset == code {
			amount += row.Amount
		}
	}
	return amount
}

func TestHundredCityRulesAndPowerInterpolation(t *testing.T) {
	r := testRules(t)
	for _, tc := range []struct {
		id         int
		name, tier string
	}{
		{1, "洛阳", "mythic"}, {4, "许昌", "legend"}, {11, "襄阳", "epic"}, {26, "晋阳", "rare"}, {51, "阳翟", "normal"}, {100, "东武", "normal"},
	} {
		if got := r.cities[tc.id-1]; got.ID != tc.id || got.Name != tc.name || got.Tier != tc.tier || got.Shield != 30*time.Minute {
			t.Fatalf("city at %d %+v", tc.id, got)
		}
	}
	rule := r.cities[50]
	if got := r.neutralPower(rule, 1); got != 87500 {
		t.Fatalf("day 1 NPC power = %d", got)
	}
	if got := r.neutralPower(rule, 4); got != int64(math.Round(math.Sqrt(250000*18000000)*.35)) {
		t.Fatalf("interpolate at midpoint = %d", got)
	}
	if got := r.neutralPower(rule, 300); got != 42000000000 {
		t.Fatalf("post-tail NPC power = %d", got)
	}
}

func TestOrderRecoveryAndFatigueBoundaries(t *testing.T) {
	r := testRules(t)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, clock.Location())
	before := Orders{Quantity: 5, ResumeAt: now.Unix()}
	for _, tc := range []struct {
		since        time.Duration
		vip          int
		want, anchor int64
	}{
		{119 * time.Minute, 0, 5, now.Unix()}, {2 * time.Hour, 0, 6, 0}, {7 * time.Hour, 5, 8, now.Add(6 * time.Hour).Unix()},
		{10 * time.Hour, 5, 9, 0},
	} {
		state := r.recoverOrders(before, now.Add(tc.since), tc.vip)
		if state.Quantity != tc.want || state.ResumeAt != tc.anchor {
			t.Fatalf("%+v: orders=%+v", tc, state)
		}
	}
	for _, tc := range []struct {
		delay, elapsed time.Duration
		stacks         int64
		def, dr        float64
	}{
		{4 * time.Hour, 4 * time.Hour, 0, 0, 0}, {4 * time.Hour, 5 * time.Hour, 1, .04, .025},
		{4 * time.Hour, 16 * time.Hour, 12, .48, .30}, {6 * time.Hour, 6 * time.Hour, 0, 0, 0},
		{6 * time.Hour, 7 * time.Hour, 1, .04, .025}, {6 * time.Hour, 30 * time.Hour, 12, .48, .30},
	} {
		stack, def, dr := fatigue(r.cities[0], City{Fatigue: now.Add(tc.delay)}, now.Add(tc.elapsed))
		if stack != tc.stacks || math.Abs(def-tc.def) > 1e-10 || math.Abs(dr-tc.dr) > 1e-10 {
			t.Fatalf("fatigue %+v: %d %f %f", tc, stack, def, dr)
		}
	}
}

func TestPayoutRemainderRareCycleAndBonuses(t *testing.T) {
	r := testRules(t)
	open := time.Date(2026, 12, 1, 0, 0, 0, 0, clock.Location())
	city := City{ID: 51, Owner: model.Role{ServerID: 1, OriginServerID: 1, RoleID: 1}, Occupied: open, LastPaid: open}
	total := map[string]int64{}
	for i := 1; i <= 48; i++ {
		out, err := r.payout(&city, open.Add(time.Duration(i)*30*time.Minute), open, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, grant := range out.Rewards {
			total[grant.Asset] += grant.Amount
		}
	}
	if total["sheji_coins"] != 240 || total["copper_chest"] != 6 || total["copper"] != 960000 ||
		total["grain"] != 8400 || total["wood"] != 8400 || total["iron"] != 8400 {
		t.Fatalf("24-hour baseline %+v", total)
	}
	from := open.AddDate(0, 0, 7).Add(-time.Hour)
	city = City{ID: 51, Owner: city.Owner, Occupied: from, LastPaid: from}
	out, err := r.payout(&city, from.Add(2*time.Hour), open, 11,
		[]MonthlyWindow{{From: from.Add(45 * time.Minute), Until: from.Add(90 * time.Minute)},
			{From: from.Add(time.Hour), Until: from.Add(2 * time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	// Day 7 gives 46,000 + 2,000; day 8 gives 92,000 + 16,000.
	if rewardAmount(out.Rewards, "copper") != 156000 || out.Score != 20 ||
		out.Reached != from.Add(2*time.Hour).Unix() || rewardAmount(out.Rewards, "sheji_coins") != 20 ||
		rewardAmount(out.Rewards, "copper_chest") != 0 {
		t.Fatalf("segmented VIP and monthly bonus %+v", out)
	}
}
