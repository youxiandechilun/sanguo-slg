package pve

import (
	"context"
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/pkg/clock"
)

func TestAFKSegmentsCapAndRemainder(t *testing.T) {
	rules, err := loadAFKRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 2, 8, 0, 0, 0, clock.Location())
	var state afkClock
	if err = rules.advance(start, &state, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err = rules.advance(start.Add(time.Hour), &state, 1, 0); err != nil {
		t.Fatal(err)
	}
	if gained, xp := afkPayout(state.Credits); len(gained) != 0 || xp != 0 || state.Seconds != 0 {
		t.Fatal("payout before first clear")
	}
	if err = rules.advance(start.Add(90*time.Minute), &state, 2, 0); err != nil {
		t.Fatal(err)
	}
	if err = rules.advance(start.Add(150*time.Minute), &state, 2, 0); err != nil {
		t.Fatal(err)
	}
	gains, xp := afkPayout(state.Credits)
	if gains[0].Amount != 3830 || gains[1].Amount != 458 || xp != 40 || state.Seconds != 5400 {
		t.Fatalf("mixed stage segments %+v, exp=%d seconds=%d", gains, xp, state.Seconds)
	}
	if err = rules.advance(start.Add(3*24*time.Hour), &state, 2, 0); err != nil {
		t.Fatal(err)
	}
	if state.Seconds != 24*3600 {
		t.Fatalf("AFK cap %d", state.Seconds)
	}
	capped := state.Credits
	if err = rules.advance(start.Add(4*24*time.Hour), &state, 2, 0); err != nil {
		t.Fatal(err)
	}
	if capped != state.Credits {
		t.Fatal("AFK accrued beyond cap")
	}
	var remainder afkClock
	for seconds := 0; seconds <= 3600; seconds++ {
		if err = rules.advance(start.Add(time.Duration(seconds)*time.Second), &remainder, 1, 0); err != nil {
			t.Fatal(err)
		}
		whole, xp := afkPayout(remainder.Credits)
		if seconds == 3600 && (len(whole) == 0 || xp != 1) {
			t.Fatalf("last fractional increment %v exp=%d", whole, xp)
		}
		for i, value := range remainder.Credits {
			remainder.Credits[i] = value % afkUnits
		}
	}
	if remainder.Credits != [3]int64{} {
		t.Fatalf("fractional residues %+v", remainder.Credits)
	}
}

func TestQuickAFKFreeVIPAndMidnight(t *testing.T) {
	service, store, now, role := campaignFixture(t)
	ctx := context.Background()
	quick := Command{Mode: afkMode, Action: "quick", RequestID: "q1"}
	if _, err := service.Execute(ctx, role, quick); !errors.Is(err, ErrLocked) {
		t.Fatalf("pre-unlock quick AFK = %v", err)
	}
	store.state.MainClears = 8
	initial := afkClock{Stage: 8, LastSecond: now.Add(-time.Hour).Unix(), Seconds: 23}
	if err := SaveState(ctx, store, role, afkMode, afkClockKey, initial); err != nil {
		t.Fatal(err)
	}
	first, err := service.Execute(ctx, role, quick)
	if err != nil {
		t.Fatal(err)
	}
	payout := campaignDecode[afkResult](t, first)
	if payout.Seconds != 7200 || payout.GoldSpent != 0 || payout.AccountExperience != 104 || store.assets["gold"] != 200 {
		t.Fatalf("first quick AFK %+v assets=%+v", payout, store.assets)
	}
	quickAfter, _, err := LoadState[afkClock](ctx, store, role, afkMode, afkClockKey)
	if err != nil || quickAfter.Seconds != initial.Seconds || quickAfter.LastSecond != initial.LastSecond || quickAfter.Credits != initial.Credits {
		t.Fatalf("quick changed offline clock: %+v %v", quickAfter, err)
	}
	if again, err := service.Execute(ctx, role, quick); err != nil || string(again.Data) != string(first.Data) || store.xp != 104 {
		t.Fatalf("quick retry = %+v exp %d err=%v", again, store.xp, err)
	}
	quick.RequestID = "q2"
	if _, err = service.Execute(ctx, role, quick); !errors.Is(err, ErrLocked) {
		t.Fatalf("second VIP0 quick AFK = %v", err)
	}
	store.state.VIP = 1
	second, err := service.Execute(ctx, role, quick)
	if err != nil {
		t.Fatal(err)
	}
	if result := campaignDecode[afkResult](t, second); result.GoldSpent != 50 || result.AccountExperience != 109 || store.assets["gold"] != 150 {
		t.Fatalf("VIP1 second quick AFK %+v ledger=%+v", result, store.assets)
	}
	*now = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, clock.Location())
	quick.RequestID = "new-day"
	out, err := service.Execute(ctx, role, quick)
	if err != nil || campaignDecode[afkResult](t, out).GoldSpent != 0 {
		t.Fatalf("midnight reset %v %v", out, err)
	}
}
