package pve

import (
	"context"
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestTowerPowerAndFirstClearNextDaySweep(t *testing.T) {
	ctx := context.Background()
	deps, assets, _, p := newRoutineTest()
	mode, err := LoadTower(routineConfigs, deps)
	if err != nil {
		t.Fatal(err)
	}
	m := mode.(*towerModeRules)
	if len(m.floors) != 500 || m.floors[0].Power != 80000 || m.floors[499].Power < 3_000_000_000_000 ||
		!m.floors[499].Boss || m.floors[499].Encounter != "command" {
		t.Fatal("invalid Tower floor formula or encounter")
	}
	for floor := range m.floors {
		row := m.floors[floor]
		if row.Boss != ((floor+1)%10 == 0) {
			t.Fatalf("unexpected boss floor %d", floor+1)
		}
	}
	p.Level = 19
	if err := m.Validate(ctx, p, Command{Action: "challenge", Stage: 1}); !errors.Is(err, ErrLocked) {
		t.Fatalf("level gate %v", err)
	}
	p.Level = 20
	if err := SaveState(ctx, deps.State, p.Role, m.ID(), "progress", towerProgress{Highest: 9, Day: routineDay(p.Now)}); err != nil {
		t.Fatal(err)
	}
	attempt := Command{Action: "challenge", Stage: 10, RequestID: "first10"}
	result := runRoutine(t, m, p, attempt, routineVictory())
	out := unpackRoutine[towerEntry](t, result)
	if out.Highest != 10 || out.SweepTarget != 0 || dailyReward(result.Rewards, inventory.Gold) != 100 ||
		dailyReward(result.Rewards, "normal_recruit_token") != 2 || dailyReward(result.Rewards, "formation_scroll") != 20 {
		t.Fatalf("boss first clear %+v, rewards %+v", out, result.Rewards)
	}
	if err := m.Validate(ctx, p, attempt); !errors.Is(err, ErrLocked) {
		t.Fatalf("historical floor can be cleared again %v", err)
	}
	sweep := Command{Action: "sweep", RequestID: "sweep"}
	if err := m.Validate(ctx, p, sweep); !errors.Is(err, ErrConflict) {
		t.Fatalf("same day floor affected sweep %v", err)
	}
	p.Now = p.Now.Add(2 * time.Minute)
	result = runRoutine(t, m, p, sweep, nil)
	out = unpackRoutine[towerEntry](t, result)
	if out.SweepTarget != 5 || out.SweepRemaining != 0 || dailyReward(result.Rewards, "talent_stone") != 50 ||
		dailyReward(result.Rewards, inventory.Gold) != 0 || dailyReward(result.Rewards, inventory.Copper) != 12_000 ||
		assets.values[inventory.Gold] != 2100 {
		t.Fatalf("next day sweep %+v, rewards %+v", out, result.Rewards)
	}
	if err := m.Validate(ctx, p, sweep); !errors.Is(err, ErrConflict) {
		t.Fatalf("second same day sweep %v", err)
	}
}
