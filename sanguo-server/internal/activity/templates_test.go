package activity

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func fixtureTemplate(t *testing.T, decode TemplateDecoder, raw string) Template {
	t.Helper()
	template, err := decode(json.RawMessage(raw), func(asset string) bool {
		return asset == inventory.Copper || asset == inventory.Gold || asset == "training_order"
	})
	if err != nil {
		t.Fatal(err)
	}
	return template
}

func fixtureTemplateRun(now time.Time) *Run {
	return &Run{Now: now, CycleStart: clock.WeekStart(now), state: &playerState{}, eval: &evaluation{ctx: context.Background()}}
}

func TestTaskLadderSignInIsLimitedByShanghaiDay(t *testing.T) {
	template := fixtureTemplate(t, decodeTaskLadder, `{"sign_in":true}`)
	run := fixtureTemplateRun(time.Date(2026, 12, 1, 15, 59, 59, 0, time.UTC))
	command := Command{Action: "check_in", ActivityID: "opening"}
	for day := 0; day < 2; day++ {
		result, err := template.Execute(run, command)
		want := []model.ActivityFact{{Metric: "sign_in", Amount: 1, Subject: "opening"}}
		if err != nil || !slices.Equal(result.Facts, want) {
			t.Fatalf("check-in on day %d = %+v, %v", day, result, err)
		}
		if _, err := template.Execute(run, command); !errors.Is(err, ErrConflict) {
			t.Fatalf("second check-in on day %d = %v", day, err)
		}
		run.Now = run.Now.Add(time.Second)
	}
}

func TestOnlineRewardCreditsOnlyServerTimeAndCapsGaps(t *testing.T) {
	template := fixtureTemplate(t, decodeOnlineReward, `{
		"max_step_seconds":30,
		"tiers":[{"id":"six", "seconds":6, "rewards":[{"item_id":"copper","quantity":5}]}]
	}`)
	base := time.Date(2026, 12, 1, 15, 50, 0, 0, time.UTC)
	run := fixtureTemplateRun(base)
	view, err := template.View(run)
	if err != nil || view.Data.(onlineView).MaxStepSeconds != 30 {
		t.Fatalf("online reward view omits the heartbeat cap: %+v, %v", view, err)
	}
	for _, step := range []struct {
		offset   time.Duration
		credited int64
		total    int64
	}{
		{0, 0, 0},
		{600 * time.Millisecond, 0, 0},
		{1300 * time.Millisecond, 1, 1},
		{2*time.Minute + 900*time.Millisecond, 30, 31},
		{2*time.Minute + 1500*time.Millisecond, 0, 31},
		{10*time.Minute + 5*time.Second, 5, 5},
	} {
		run.Now = base.Add(step.offset)
		result, err := template.Execute(run, Command{Action: "heartbeat", ActivityID: "online"})
		if err != nil || result.Data != (onlineHeartbeat{Seconds: step.total, Credited: step.credited}) {
			t.Fatalf("heartbeat at %s = %+v, %v", step.offset, result, err)
		}
		if step.credited > 0 {
			want := []model.ActivityFact{{Metric: "online_seconds", Amount: step.credited, Subject: "online"}}
			if !slices.Equal(result.Facts, want) {
				t.Fatalf("facts at %s = %+v, want %+v", step.offset, result.Facts, want)
			}
		} else if len(result.Facts) != 0 {
			t.Fatalf("zero credited time published facts %+v", result.Facts)
		}
		if step.total == 31 && step.credited == 30 {
			claim, err := template.Execute(run, Command{Action: "claim", Key: "six"})
			if err != nil || !slices.Equal(claim.Grants, []inventory.Delta{{Asset: inventory.Copper, Amount: 5}}) {
				t.Fatalf("online reward = %+v, %v", claim, err)
			}
		}
	}
	if _, err := template.Execute(run, Command{Action: "heartbeat", Quantity: 1000}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("client-reported time = %v", err)
	}
	if _, err := template.Execute(run, Command{Action: "claim", Key: "six"}); !errors.Is(err, ErrLocked) {
		t.Fatalf("previous day's claim after midnight = %v", err)
	}
}

func TestWheelPityFreeQuotaAndMilestone(t *testing.T) {
	template := fixtureTemplate(t, decodeWheel, `{
		"daily_free":2, "cost":{"item_id":"copper","quantity":5},
		"pool":[
			{"weight":1,"rewards":[{"item_id":"copper","quantity":2}]},
			{"weight":2,"rewards":[{"item_id":"training_order","quantity":1}]}
		],
		"pity_every":4, "pity_pool":[{"weight":5,"rewards":[{"item_id":"gold","quantity":3}]}],
		"milestones":[{"id":"ten","draws":10,"rewards":[{"item_id":"copper","quantity":9}]}]
	}`)
	run := fixtureTemplateRun(time.Date(2026, 12, 1, 15, 59, 59, 0, time.UTC))
	var upperBounds []int64
	run.random = func(upper int64) (int64, error) {
		upperBounds = append(upperBounds, upper)
		return upper - 1, nil
	}
	claim := Command{Action: "claim", Key: "ten"}
	if _, err := template.Execute(run, claim); !errors.Is(err, ErrLocked) {
		t.Fatalf("unlock before milestone = %v", err)
	}
	result, err := template.Execute(run, Command{Action: "draw", Quantity: 10})
	if err != nil {
		t.Fatal(err)
	}
	data := result.Data.(wheelDrawResult)
	if data.Draws != 10 || data.FreeRemaining != 0 || len(data.Outcomes) != 10 ||
		!slices.Equal(upperBounds, []int64{3, 3, 3, 5, 3, 3, 3, 5, 3, 3}) ||
		!slices.Equal(result.Costs, []inventory.Delta{{Asset: inventory.Copper, Amount: 40}}) ||
		!slices.Equal(result.Grants, []inventory.Delta{{Asset: "training_order", Amount: 8}, {Asset: inventory.Gold, Amount: 6}}) {
		t.Fatalf("ten draws = %+v, bounds %v", result, upperBounds)
	}
	for index, outcome := range data.Outcomes {
		if outcome.Pity != (index == 3 || index == 7) || outcome.Draw != int64(index+1) {
			t.Fatalf("draw %d = %+v", index+1, outcome)
		}
	}
	if view, err := template.View(run); err != nil || view.ClaimableCount != 1 {
		t.Fatalf("milestone view = %+v, %v", view, err)
	}
	if result, err := template.Execute(run, claim); err != nil ||
		!slices.Equal(result.Grants, []inventory.Delta{{Asset: inventory.Copper, Amount: 9}}) {
		t.Fatalf("milestone reward = %+v, %v", result, err)
	}
	if _, err := template.Execute(run, claim); !errors.Is(err, ErrConflict) {
		t.Fatalf("repeat milestone = %v", err)
	}
	run.Now = run.Now.Add(time.Second)
	if result, err := template.Execute(run, Command{Action: "draw"}); err != nil || len(result.Costs) != 0 ||
		result.Data.(wheelDrawResult).Draws != 11 {
		t.Fatalf("new-day draw = %+v, %v", result, err)
	}
}

func TestExchangeUsesRealStateConditionAndCycleLimit(t *testing.T) {
	template := fixtureTemplate(t, decodeExchangeShop, `{"offers":[{
		"id":"conditional", "limit":3,
		"require":{"rule":{"operator":"state","metric":"stock","subject":"copper","target":6}},
		"costs":[{"item_id":"copper","quantity":3}],
		"rewards":[{"item_id":"gold","quantity":2}]
	}]}`)
	var balance int64 = 5
	registry := &StateRegistry{}
	if err := registry.Register("stock", func(_ context.Context, _ model.Role, asset string) (int64, error) {
		if asset != inventory.Copper {
			t.Fatalf("unexpected balance asset %q", asset)
		}
		return balance, nil
	}); err != nil {
		t.Fatal(err)
	}
	run := fixtureTemplateRun(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	run.eval.registry = registry
	command := Command{Action: "exchange", Key: "conditional", Quantity: 2}
	if _, err := template.Execute(run, command); !errors.Is(err, ErrLocked) || len(run.state.Data) != 0 {
		t.Fatalf("locked purchase = %v, state = %s", err, run.state.Data)
	}
	balance = 6
	run.eval.cache = nil
	result, err := template.Execute(run, command)
	if err != nil || !slices.Equal(result.Costs, []inventory.Delta{{Asset: inventory.Copper, Amount: 6}}) ||
		!slices.Equal(result.Grants, []inventory.Delta{{Asset: inventory.Gold, Amount: 4}}) {
		t.Fatalf("exchange = %+v, %v", result, err)
	}
	if _, err := template.Execute(run, command); !errors.Is(err, ErrConflict) {
		t.Fatalf("purchase beyond cycle limit = %v", err)
	}
	view, err := template.View(run)
	if err != nil || view.Data.(exchangeView).Offers[0].Remaining != 1 {
		t.Fatalf("remaining purchase quota = %+v, %v", view, err)
	}
}
