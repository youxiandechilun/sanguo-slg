package pve

import (
	"context"
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestDailyResourcesCoverNineTimesTwelveAndNoFreeWeaponSoul(t *testing.T) {
	deps, _, _, p := newRoutineTest()
	mode, err := LoadDaily(routineConfigs, deps)
	if err != nil {
		t.Fatal(err)
	}
	out := unpackRoutine[[]dailyEntry](t, runRoutine(t, mode, p, Command{Action: "list"}, nil))
	if len(out) != 9 {
		t.Fatalf("dungeons %d", len(out))
	}
	for _, d := range out {
		if len(d.Tiers) != 12 || d.Tiers[11].Power != 1_500_000_000_000 {
			t.Fatalf("invalid difficulty catalog %+v", d)
		}
		for _, tier := range d.Tiers {
			for _, row := range tier.Drops {
				if row.Asset == "weapon_soul" {
					t.Fatalf("forbidden reward %s tier %d", d.Key, tier.Tier)
				}
			}
		}
	}
	m := mode.(*dailyModeRules)
	if got := dailyReward(m.tiers[2].Drops["forge"], "equip_stone"); got != 110 {
		t.Fatalf("forge tier 3 first item %d", got)
	}
	if got := dailyReward(m.tiers[2].Drops["training"], "tiger_tally"); got != 3 {
		t.Fatalf("configured training bonus %d", got)
	}
	if dailyReward(m.tiers[3].Drops["weapon_tomb"], "wushuang_stone") != 0 ||
		dailyReward(m.tiers[4].Drops["weapon_tomb"], "wushuang_stone") != 2 {
		t.Fatal("weapon tomb drop red line at tier 5")
	}
	p.OpenedAt = p.Now
	if err := m.Validate(context.Background(), p, Command{Action: "challenge", Key: "soul_foundry", Difficulty: 1}); !errors.Is(err, ErrLocked) {
		t.Fatalf("day 1 soul foundry %v", err)
	}
}

func TestDailyAttemptsPurchaseTailAndVIPAllSweep(t *testing.T) {
	ctx := context.Background()
	deps, assets, _, p := newRoutineTest()
	m, err := LoadDaily(routineConfigs, deps)
	if err != nil {
		t.Fatal(err)
	}
	forge := Command{Action: "challenge", Key: "forge", Difficulty: 3, RequestID: "clear"}
	sweep := Command{Action: "sweep", Key: "forge", Difficulty: 3, RequestID: "single"}
	all := Command{Action: "sweep_all", RequestID: "all"}
	buy := Command{Action: "buy", Key: "forge", Count: 5, RequestID: "buy"}
	for _, req := range []Command{sweep, all, buy} {
		if err := m.Validate(ctx, p, req); !errors.Is(err, ErrLocked) {
			t.Fatalf("unexpected early command %+v: %v", req, err)
		}
	}
	runRoutine(t, m, p, forge, &Outcome{})
	if assets.values["equip_stone"] != 0 {
		t.Fatal("failed run paid rewards")
	}
	runRoutine(t, m, p, forge, routineVictory())
	if assets.values["equip_stone"] != 110 {
		t.Fatalf("forge reward %d", assets.values["equip_stone"])
	}
	p.VIP = 18
	bought := unpackRoutine[dailyEntry](t, runRoutine(t, m, p, buy, nil))
	if bought.Bought != 5 || bought.Remaining != 6 || bought.NextPrice != 180 || assets.values[inventory.Gold] != 1390 {
		t.Fatalf("staircase buy %+v, gold %d", bought, assets.values[inventory.Gold])
	}
	purchaseLimit := buy
	purchaseLimit.Count = 6
	if err := m.Validate(ctx, p, purchaseLimit); !errors.Is(err, ErrConflict) {
		t.Fatalf("buy cap %v", err)
	}
	training := Command{Action: "challenge", Key: "training", Difficulty: 1, RequestID: "training"}
	runRoutine(t, m, p, training, routineVictory())
	result := runRoutine(t, m, p, all, nil)
	rows := unpackRoutine[[]dailyEntry](t, result)
	if len(rows) != 2 || dailyReward(result.Rewards, "equip_stone") != 660 || dailyReward(result.Rewards, "training_order") != 5 {
		t.Fatalf("priority sweep rows %+v, rewards %+v", rows, result.Rewards)
	}
	if err := m.Validate(ctx, p, all); !errors.Is(err, ErrConflict) {
		t.Fatalf("repeated all sweep %v", err)
	}
	p.Now = p.Now.Add(2 * time.Minute)
	reset := unpackRoutine[[]dailyEntry](t, runRoutine(t, m, p, Command{Action: "list", Key: "forge"}, nil))[0]
	if reset.Remaining != 2 || reset.Bought != 0 || reset.HighestSweep != 3 {
		t.Fatalf("daily reset lost completion %+v", reset)
	}
}

func dailyReward(rows []inventory.Delta, asset string) int64 {
	for _, row := range rows {
		if row.Asset == asset {
			return row.Amount
		}
	}
	return 0
}
