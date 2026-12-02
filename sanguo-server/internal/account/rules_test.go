package account

import (
	"context"
	"math"
	"testing"
	"time"

	"sanguo-server/internal/pkg/clock"
)

func TestMealRedPointUsesCurrentBusinessDayAndWindow(t *testing.T) {
	s := Service{rules: testRules(t)}
	open := time.Date(2026, 12, 3, 12, 0, 0, 0, clock.Location())
	yesterday := State{StaminaDay: businessDay(open.AddDate(0, 0, -1)), MealBits: 1}
	claimed := State{StaminaDay: businessDay(open), MealBits: 1}
	for _, test := range []struct {
		at    time.Time
		state State
		want  int
	}{
		{open.Add(-time.Second), yesterday, 0},
		{open, yesterday, 1},
		{open, claimed, 0},
		{open.Add(2 * time.Hour), yesterday, 0},
	} {
		count, err := s.MealRedPoint(context.Background(), test.state, test.at)
		if err != nil || count != test.want {
			t.Fatalf("at %v with meal state %+v: count %d, err %v", test.at, test.state, count, err)
		}
	}
}

func TestAccountLevelTable(t *testing.T) {
	rules := testRules(t)
	tests := []struct {
		name string
		exp  int64
		want int
	}{
		{"below first threshold", 144, 1},
		{"exact first threshold", 145, 2},
		{"main stage 15 benchmark", 41_458, 18},
		{"main stage 30 benchmark", 167_511, 30},
		{"huge reward clamps", math.MaxInt64, 200},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := State{RoleCard: RoleCard{Level: 1}}
			rules.addExperience(&state, test.exp)
			if state.Level != test.want || state.Experience > rules.thresholds[len(rules.thresholds)-1] {
				t.Fatalf("progress = %+v; want level %d", state, test.want)
			}
		})
	}
}

func TestRoleNameNormalizesWidthAndCase(t *testing.T) {
	rules := testRules(t)
	for _, test := range []struct{ input, canonical string }{
		{"　Ａb云　", "ab云"},
		{" ab云 ", "ab云"},
		{"ｶﾞﾝ", "ガン"},
		{"ガン", "ガン"},
	} {
		if _, key, err := rules.nickname(test.input); err != nil || key != test.canonical {
			t.Errorf("nickname %q normalized to %q, %v", test.input, key, err)
		}
	}
	for _, input := range []string{"字", "四\n君", "abcdefghijklmn", "舞\u200d将", string([]byte{0xff, 'a'})} {
		if _, _, err := rules.nickname(input); err == nil {
			t.Errorf("accepted invalid nickname %q", input)
		}
	}
}

func TestShanghaiBusinessClockAndPurchases(t *testing.T) {
	rules := testRules(t)
	open := time.Date(2026, 12, 2, 15, 59, 0, 0, time.UTC)
	if got := openingDay(open, open.Add(time.Minute)); got != 2 {
		t.Fatalf("opening day after Shanghai midnight = %d", got)
	}
	now := time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC)
	state := State{StaminaDay: businessDay(now)}
	for _, test := range []struct {
		offset    time.Duration
		available bool
	}{
		{-time.Second, false},
		{0, true},
		{2*time.Hour - time.Second, true},
		{2 * time.Hour, false},
	} {
		meal, _ := rules.meal(now.Add(test.offset), state, 0)
		if meal.Available != test.available {
			t.Errorf("at %v, available = %t", test.offset, meal.Available)
		}
	}
	for _, test := range []struct {
		vip, buys int
		cost      int64
	}{
		{0, 0, 50}, {0, 1, 50}, {0, 2, 0},
		{15, 4, 120}, {15, 7, 180}, {15, 10, 250}, {15, 14, 250}, {15, 15, 0},
		{18, 19, 250}, {18, 20, 0},
	} {
		cost, available := rules.staminaPrice(test.buys, test.vip)
		if cost != test.cost || available != (test.cost > 0) {
			t.Errorf("VIP%d after %d: %d, %t", test.vip, test.buys, cost, available)
		}
	}
	for _, test := range []struct {
		level int
		cap   int64
	}{{1, 120}, {5, 122}, {199, 198}, {200, 200}} {
		if got := rules.staminaCap(test.level, 0); got != test.cap {
			t.Errorf("level %d stamina cap = %d", test.level, got)
		}
	}
}

func TestHomeFeatureGates(t *testing.T) {
	rules := testRules(t)
	opened := time.Date(2026, 12, 2, 8, 0, 0, 0, clock.Location())
	for _, test := range []struct {
		name               string
		level, clears, day int
		legion             int64
		imperial           bool
		enabled            map[string]bool
	}{
		{"initial", 1, 0, 1, 0, false, map[string]bool{"normal_recruit": true, "daily_dungeons": false, "elite": false}},
		{"after tutorial stage", 15, 8, 1, 0, false, map[string]bool{"afk": true, "daily_dungeons": true, "elite": false, "arena": false}},
		{"arena opens separately", 18, 15, 1, 0, false, map[string]bool{"elite": true, "arena": true, "tower": false}},
		{"day one boss locked", 40, 23, 1, 50, false, map[string]bool{"demon_boss": false, "bagua_maze": false, "imperial": false}},
		{"day two boss open", 40, 23, 2, 0, true, map[string]bool{"demon_boss": true, "bagua_maze": false, "imperial": false}},
		{"day four maze open", 40, 23, 4, 50, true, map[string]bool{"demon_boss": true, "bagua_maze": true, "imperial": true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			status := rules.status(opened.AddDate(0, 0, test.day-1), State{RoleCard: RoleCard{Level: test.level}, MainClears: test.clears, LegionID: test.legion, OpenedAt: opened}, 120, test.imperial)
			if len(status.Home) != 8 {
				t.Fatalf("building count = %d", len(status.Home))
			}
			for _, building := range status.Home {
				for _, entry := range building.Destinations {
					if want, ok := test.enabled[entry.ID]; ok && want != entry.Unlocked {
						t.Errorf("%s = %t; want %t", entry.ID, entry.Unlocked, want)
					}
				}
			}
		})
	}
}
