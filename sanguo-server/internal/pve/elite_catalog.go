package pve

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type routineVIPConfig struct {
	Rank    int `json:"vip"`
	Buys    int `json:"dungeon_buys"`
	Unlocks struct {
		EliteReset int  `json:"elite_free_reset"`
		EliteSweep bool `json:"elite_batch_sweep"`
		DailySweep bool `json:"dungeon_batch_sweep"`
	}
}

func readRoutineJSON[T any](dir, name string, out *T) error {
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func loadRoutineVIP(dir string) ([]routineVIPConfig, error) {
	var data struct {
		Rows []routineVIPConfig `json:"vip_levels"`
	}
	if err := readRoutineJSON(dir, "vip_commercial", &data); err != nil {
		return nil, err
	}
	if len(data.Rows) == 0 {
		return nil, fmt.Errorf("missing PVE VIP settings")
	}
	for i := range data.Rows {
		row := &data.Rows[i]
		if row.Rank != i || row.Buys < 0 || row.Unlocks.EliteReset < 0 {
			return nil, fmt.Errorf("invalid PVE VIP tier %d", i)
		}
		if i > 0 {
			prior := data.Rows[i-1].Unlocks
			row.Unlocks.EliteReset = max(row.Unlocks.EliteReset, prior.EliteReset)
			row.Unlocks.EliteSweep = row.Unlocks.EliteSweep || prior.EliteSweep
			row.Unlocks.DailySweep = row.Unlocks.DailySweep || prior.DailySweep
		}
	}
	return data.Rows, nil
}

type routineCampaign struct {
	Elite    []eliteStage
	Chapters []struct {
		ID      int
		Terrain string
	}
}

func routineDay(now time.Time) int {
	y, m, d := now.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func routineCount(count int) (int, error) {
	if count < 0 {
		return 0, ErrInvalid
	}
	if count == 0 {
		return 1, nil
	}
	return count, nil
}

func routineRewards(dst []inventory.Delta, rows []inventory.Delta, multiplier int64) ([]inventory.Delta, error) {
	for _, row := range rows {
		if row.Amount < 0 || multiplier <= 0 || row.Amount > math.MaxInt64/multiplier {
			return nil, ErrInvalid
		}
		amount := row.Amount * multiplier
		if amount == 0 {
			continue
		}
		added := false
		for i := range dst {
			if dst[i].Asset != row.Asset {
				continue
			}
			if dst[i].Amount > math.MaxInt64-amount {
				return nil, ErrInvalid
			}
			dst[i].Amount += amount
			added = true
			break
		}
		if !added {
			dst = append(dst, inventory.Delta{Asset: row.Asset, Amount: amount})
		}
	}
	return dst, nil
}

func attachRoutineReplay(r *Result, o *Outcome) {
	if o != nil {
		r.Replay = &o.Replay
	}
}
