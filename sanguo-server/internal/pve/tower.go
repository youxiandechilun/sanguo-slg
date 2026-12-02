package pve

import (
	"context"
	"fmt"
	"math"

	"sanguo-server/internal/inventory"
)

const towerMode = "tower"

type towerRules struct {
	Floors    int     `json:"max_floors"`
	Power     int64   `json:"base_power"`
	Growth    float64 `json:"growth_per_floor"`
	BossEvery int     `json:"boss_interval"`
	BossGold  int64   `json:"boss_first_clear_gold"`
	Copper    struct {
		Base int64
		Step int64 `json:"per_floor"`
	} `json:"floor_copper"`
	Normal        []inventory.Delta `json:"per_floor"`
	Boss          []inventory.Delta `json:"boss_extra"`
	Sweeps        int               `json:"sweep_daily"`
	Offset        int               `json:"sweep_floor_offset"`
	Cycle         []string          `json:"formation_cycle"`
	BossEncounter string            `json:"boss_encounter_id"`
}

type towerFloor struct {
	Power       int64
	Copper      int64
	TotalCopper int64
	Encounter   string
	Boss        bool
}

type towerProgress struct {
	Highest   int `json:"highest"`
	Day       int `json:"day"`
	PriorPeak int `json:"prior_peak"`
	SweepUsed int `json:"sweep_used"`
}

type towerModeRules struct {
	deps    Dependencies
	battles *campaignTables
	rules   towerRules
	unlock  int
	floors  []towerFloor
}

type towerEntry struct {
	Highest        int   `json:"highest_floor"`
	SweepTarget    int   `json:"sweep_target"`
	SweepRemaining int   `json:"sweep_remaining"`
	NextFloor      int   `json:"next_floor,omitempty"`
	NextPower      int64 `json:"next_recommended_power,omitempty"`
	PreviewFloor   int   `json:"preview_floor,omitempty"`
	PreviewPower   int64 `json:"preview_power,omitempty"`
	PreviewBoss    bool  `json:"preview_boss,omitempty"`
	Unlocked       bool  `json:"unlocked"`
	Won            bool  `json:"won,omitempty"`
}

func LoadTower(dir string, deps Dependencies) (DungeonMode, error) {
	var data struct{ Tower towerRules }
	if err := readRoutineJSON(dir, "pve_dungeons", &data); err != nil {
		return nil, err
	}
	var accountHome struct {
		Features map[string]struct{ Level int } `json:"feature_gates"`
	}
	if err := readRoutineJSON(dir, "account_home", &accountHome); err != nil {
		return nil, err
	}
	r := data.Tower
	unlock := accountHome.Features[towerMode].Level
	if unlock <= 0 || r.Floors <= 0 || r.Power <= 0 || r.Growth <= 1 || r.BossEvery <= 0 || r.BossGold <= 0 || r.Copper.Base <= 0 ||
		r.Copper.Step <= 0 || len(r.Normal) == 0 || len(r.Boss) == 0 || len(r.Cycle) == 0 || r.BossEncounter == "" ||
		r.Sweeps <= 0 || r.Offset < 0 || r.Floors <= r.Offset {
		return nil, fmt.Errorf("invalid Tower configuration")
	}
	gold := int64(0)
	for _, row := range r.Boss {
		if row.Asset == inventory.Gold {
			gold += row.Amount
		}
	}
	if gold != r.BossGold {
		return nil, fmt.Errorf("Tower first-clear boss gold does not match reward rows")
	}
	battles, err := loadCampaignTables(dir)
	if err != nil {
		return nil, err
	}
	m := &towerModeRules{deps: deps, battles: battles, rules: r, unlock: unlock, floors: make([]towerFloor, r.Floors)}
	var sum int64
	for i := range m.floors {
		floor := i + 1
		power := math.Round(float64(r.Power) * math.Pow(r.Growth, float64(i)))
		if power >= float64(math.MaxInt64) || int64(floor) > (math.MaxInt64-r.Copper.Base)/r.Copper.Step {
			return nil, fmt.Errorf("Tower floor %d resource or power is outside int64", floor)
		}
		copper := r.Copper.Base + r.Copper.Step*int64(floor)
		if copper > math.MaxInt64-sum {
			return nil, fmt.Errorf("Tower cumulative copper overflow")
		}
		sum += copper
		key := r.Cycle[i%len(r.Cycle)]
		boss := floor%r.BossEvery == 0
		if boss {
			key = r.BossEncounter
		}
		m.floors[i] = towerFloor{Power: int64(power), Copper: copper, TotalCopper: sum, Encounter: key, Boss: boss}
	}
	for _, id := range append(append([]string{}, r.Cycle...), r.BossEncounter) {
		if _, err := battles.npcs(id, 1, 0, r.Power, 1, false); err != nil {
			return nil, err
		}
	}
	for _, rows := range [][]inventory.Delta{r.Normal, r.Boss} {
		for _, row := range rows {
			if row.Asset == "" || row.Amount <= 0 {
				return nil, fmt.Errorf("invalid Tower reward")
			}
		}
	}
	return m, nil
}

func (*towerModeRules) ID() string                  { return towerMode }
func (*towerModeRules) ReadOnly(action string) bool { return action == "status" }

func (m *towerModeRules) load(ctx context.Context, p Player) (towerProgress, error) {
	s, _, err := LoadState[towerProgress](ctx, m.deps.State, p.Role, m.ID(), "progress")
	if err != nil {
		return s, err
	}
	if s.Highest < 0 || s.Highest > len(m.floors) || s.PriorPeak < 0 || s.PriorPeak > s.Highest || s.SweepUsed < 0 || s.SweepUsed > m.rules.Sweeps {
		return s, ErrConflict
	}
	day := routineDay(p.Now)
	if day > s.Day {
		s.Day, s.PriorPeak, s.SweepUsed = day, s.Highest, 0
	}
	return s, nil
}

func (m *towerModeRules) sweepTarget(s towerProgress) int { return max(0, s.PriorPeak-m.rules.Offset) }

func (m *towerModeRules) Validate(ctx context.Context, p Player, c Command) error {
	if c.Stage < 0 || c.Stage > len(m.floors) || c.Count < 0 || c.Count > 1 {
		return ErrInvalid
	}
	if c.Action == "status" {
		return nil
	}
	if p.Level < m.unlock {
		return ErrLocked
	}
	s, err := m.load(ctx, p)
	if err != nil {
		return err
	}
	switch c.Action {
	case "challenge":
		if c.Stage == 0 {
			return ErrInvalid
		}
		if c.Stage != s.Highest+1 {
			return ErrLocked
		}
	case "sweep":
		if c.Stage != 0 {
			return ErrInvalid
		}
		if s.SweepUsed >= m.rules.Sweeps || m.sweepTarget(s) == 0 {
			return ErrConflict
		}
	default:
		return ErrInvalid
	}
	return nil
}

func (m *towerModeRules) BuildEncounter(_ context.Context, _ Player, c Command) (*Encounter, error) {
	if c.Action != "challenge" {
		return nil, nil
	}
	if c.Stage < 1 || c.Stage > len(m.floors) {
		return nil, ErrInvalid
	}
	row := m.floors[c.Stage-1]
	units, err := m.battles.npcs(row.Encounter, 1, 0, row.Power, 1, row.Boss)
	if err != nil {
		return nil, err
	}
	return &Encounter{Scene: "pve_tower", Power: row.Power, Defenders: units}, nil
}

func (m *towerModeRules) SettleRewards(ctx context.Context, p Player, c Command, o *Outcome) (Result, error) {
	s, err := m.load(ctx, p)
	if err != nil {
		return Result{}, err
	}
	var rewards []inventory.Delta
	switch c.Action {
	case "status":
		return ResultData(m.entry(p, s, c.Stage, false))
	case "challenge":
		if o == nil {
			return Result{}, ErrConflict
		}
		if !o.Won {
			result, err := ResultData(m.entry(p, s, c.Stage, false))
			attachRoutineReplay(&result, o)
			result.recordProgress("tower_challenge", 1)
			return result, err
		}
		if c.Stage <= 0 || c.Stage > len(m.floors) || c.Stage != s.Highest+1 {
			return Result{}, ErrConflict
		}
		floor := m.floors[c.Stage-1]
		rewards, err = routineRewards([]inventory.Delta{{Asset: inventory.Copper, Amount: floor.Copper}}, m.rules.Normal, 1)
		if err != nil {
			return Result{}, err
		}
		if floor.Boss {
			rewards, err = routineRewards(rewards, m.rules.Boss, 1)
			if err != nil {
				return Result{}, err
			}
		}
		s.Highest = c.Stage
	case "sweep":
		target := m.sweepTarget(s)
		if target == 0 || s.SweepUsed >= m.rules.Sweeps {
			return Result{}, ErrConflict
		}
		rewards, err = routineRewards([]inventory.Delta{{Asset: inventory.Copper, Amount: m.floors[target-1].TotalCopper}}, m.rules.Normal, int64(target))
		if err != nil {
			return Result{}, err
		}
		s.SweepUsed++
	default:
		return Result{}, ErrInvalid
	}
	if err := m.deps.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "reward"), "pve.tower.reward", rewards); err != nil {
		return Result{}, err
	}
	if err := SaveState(ctx, m.deps.State, p.Role, m.ID(), "progress", s); err != nil {
		return Result{}, err
	}
	result, err := ResultData(m.entry(p, s, c.Stage, true))
	result.Rewards = rewards
	attachRoutineReplay(&result, o)
	if c.Action == "sweep" {
		result.recordProgress("tower_sweep_claim", 1)
	} else {
		result.recordProgress("tower_challenge", 1)
	}
	result.recordProgress("tower_highest_floor", int64(s.Highest))
	return result, err
}

func (m *towerModeRules) entry(p Player, s towerProgress, stage int, won bool) towerEntry {
	result := towerEntry{Highest: s.Highest, SweepTarget: m.sweepTarget(s), SweepRemaining: max(0, m.rules.Sweeps-s.SweepUsed), Unlocked: p.Level >= m.unlock, Won: won}
	if s.Highest < len(m.floors) {
		result.NextFloor, result.NextPower = s.Highest+1, m.floors[s.Highest].Power
	}
	if stage > 0 && stage <= len(m.floors) {
		floor := m.floors[stage-1]
		result.PreviewFloor, result.PreviewPower, result.PreviewBoss = stage, floor.Power, floor.Boss
	}
	return result
}
