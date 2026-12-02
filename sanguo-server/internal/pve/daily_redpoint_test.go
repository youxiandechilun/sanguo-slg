package pve

import (
	"context"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

type dailyReadCounter struct {
	StateStore
	reads int
}

func (c *dailyReadCounter) Get(ctx context.Context, role model.Role, mode, key string) ([]byte, error) {
	c.reads++
	return c.StateStore.Get(ctx, role, mode, key)
}

func TestDailyAttemptsUsesOneStateReadForUnlockedDungeons(t *testing.T) {
	ctx := context.Background()
	deps, _, _, player := newRoutineTest()
	stateStore := &dailyReadCounter{StateStore: deps.State}
	deps.State = stateStore
	mode, err := LoadDaily(routineConfigs, deps)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(nil, nil, nil, nil, mode)
	if err != nil {
		t.Fatal(err)
	}
	progress := dailyProgress{Day: routineDay(player.Now), Dungeons: map[string]dailyDungeonProgress{
		"treasury":     {Bought: 2, Used: 1},
		"training":     {Used: 2},
		"library":      {Bought: 1, Used: 1},
		"soul_foundry": {Used: 1},
		"pasture":      {Bought: 1},
		"relic_vault":  {Bought: 1},
	}}
	if err := SaveState(ctx, stateStore, player.Role, dailyMode, "progress", progress); err != nil {
		t.Fatal(err)
	}
	locked := player.State
	locked.Level = 14
	partial := player.State
	partial.Level = 40
	partial.VIP = 18
	partial.OpenedAt = player.Now.AddDate(0, 0, -2)
	newDay := player.Now.Add(time.Minute)
	for _, test := range []struct {
		name  string
		state account.State
		at    time.Time
		want  int
		reads int
	}{
		{name: "level locked", state: locked, at: player.Now},
		{name: "purchased and used attempts", state: partial, at: player.Now, want: 10, reads: 1},
		{name: "Shanghai midnight reset", state: partial, at: newDay, want: 12, reads: 1},
		{name: "all nine dungeons", state: player.State, at: newDay, want: 18, reads: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			previous := stateStore.reads
			got, err := service.DailyAttempts(ctx, test.state, test.at)
			if err != nil || got != test.want {
				t.Fatalf("DailyAttempts = %d, %v, want %d", got, err, test.want)
			}
			if reads := stateStore.reads - previous; reads != test.reads {
				t.Fatalf("read progress %d times, want %d", reads, test.reads)
			}
		})
	}
}
