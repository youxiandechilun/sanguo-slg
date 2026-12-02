package arena

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"sanguo-server/internal/pkg/clock"
)

type milestone struct {
	Rank int
	Gold int64
}
type dailyPrize struct {
	Min, Max int
	Gold     int64
}

type arenaConfig struct {
	Level      int    `json:"unlock_level"`
	DefenseRef string `json:"ranked_defense_min_ref"`
	Practice   struct {
		Minimum  int  `json:"min_owned_deployed_squads"`
		Attempts bool `json:"spend_attempts"`
		Ranking  bool `json:"update_rank"`
		Rewards  bool `json:"rank_rewards"`
	} `json:"unranked_practice"`
	Reset        string       `json:"daily_reset"`
	Freeze       string       `json:"snapshot_time"`
	Attempts     int          `json:"free_attempts"`
	Refresh      int          `json:"refresh_seconds"`
	Entry        string       `json:"entry_rank"`
	Percent      []int        `json:"candidate_percent_ahead"`
	History      []milestone  `json:"history_milestones"`
	Rewards      []dailyPrize `json:"rank_rewards"`
	Policy       string       `json:"rank_policy"`
	PracticeGold int64        `json:"unranked_daily_gold"`
}

type Rules struct {
	arenaConfig
	defenseMin               int
	cutoffHour, cutoffMinute int
	topRank                  int
}

func readConfig[T any](dir, file string, out *T) error {
	raw, err := os.ReadFile(filepath.Join(dir, file+".json"))
	if err != nil {
		return fmt.Errorf("load %s: %w", file, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s: %w", file, err)
	}
	return nil
}

func LoadRules(dir string) (*Rules, error) {
	var data struct {
		Timezone string
		Arena    arenaConfig
	}
	var form struct {
		Validation struct {
			Minimum int `json:"arena_defense_min_squads"`
		}
	}
	if err := readConfig(dir, "pvp_seasons", &data); err != nil {
		return nil, err
	}
	if err := readConfig(dir, "formation_rules", &form); err != nil {
		return nil, err
	}
	cfg := data.Arena
	freeze, err := time.Parse("15:04", cfg.Freeze)
	if err != nil || data.Timezone != "Asia/Shanghai" || cfg.Reset != "00:00" || cfg.Level <= 0 || cfg.Attempts <= 0 ||
		cfg.Refresh <= 0 || cfg.Entry != "last" || cfg.Policy != "swap_if_victory_and_challenger_lower" ||
		cfg.DefenseRef != "formation_rules.validation.arena_defense_min_squads" || form.Validation.Minimum <= 0 ||
		cfg.Practice.Minimum <= 0 || cfg.Practice.Attempts || cfg.Practice.Ranking || cfg.Practice.Rewards ||
		cfg.PracticeGold != 0 || len(cfg.Percent) == 0 || len(cfg.Percent) > 10 || len(cfg.Rewards) == 0 {
		return nil, fmt.Errorf("invalid Arena settings")
	}
	r := &Rules{arenaConfig: cfg, defenseMin: form.Validation.Minimum, cutoffHour: freeze.Hour(), cutoffMinute: freeze.Minute()}
	for _, p := range cfg.Percent {
		if p <= 0 || p > 100 {
			return nil, fmt.Errorf("invalid Arena candidate percentile")
		}
	}
	var total int64
	seen := make(map[int]bool)
	for _, row := range cfg.History {
		if row.Rank <= 0 || row.Gold <= 0 || seen[row.Rank] || row.Gold > math.MaxInt64-total {
			return nil, fmt.Errorf("invalid Arena milestone")
		}
		seen[row.Rank] = true
		total += row.Gold
	}
	for _, row := range cfg.Rewards {
		if row.Min != r.topRank+1 || row.Max < row.Min || row.Gold <= 0 {
			return nil, fmt.Errorf("invalid Arena day reward band")
		}
		r.topRank = row.Max
	}
	return r, nil
}

func (r *Rules) candidateRanks(rank, tail int) []int {
	if rank < 1 || rank > tail {
		return nil
	}
	n := len(r.Percent)
	ranks := make([]int, 0, n)
	add := func(x int) {
		if x > 0 && x <= tail && x != rank && !slices.Contains(ranks, x) {
			ranks = append(ranks, x)
		}
	}
	if rank > 1 {
		for _, pct := range r.Percent {
			diff := max(1, int((int64(rank)*int64(pct)+99)/100))
			add(max(1, rank-diff))
		}
		for next := rank - 1; next > 0 && len(ranks) < n; next-- {
			add(next)
		}
	} else {
		for next := 2; next <= tail && len(ranks) < n; next++ {
			add(next)
		}
	}
	return ranks
}

func (r *Rules) historyReward(previous, rank int) int64 {
	var gold int64
	for _, row := range r.History {
		if rank > 0 && rank <= row.Rank && (previous <= 0 || previous > row.Rank) {
			gold += row.Gold
		}
	}
	return gold
}

func (r *Rules) dailyReward(rank int) int64 {
	for _, row := range r.Rewards {
		if rank >= row.Min && rank <= row.Max {
			return row.Gold
		}
	}
	return 0
}

func arenaDate(now time.Time) int {
	y, m, d := now.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func (r *Rules) cutoff(now time.Time) time.Time {
	y, m, d := now.In(clock.Location()).Date()
	return time.Date(y, m, d, r.cutoffHour, r.cutoffMinute, 0, 0, clock.Location())
}

func (r *Rules) mostRecentCutoff(now time.Time) time.Time {
	at := r.cutoff(now)
	if now.Before(at) {
		return at.AddDate(0, 0, -1)
	}
	return at
}

func arenaUTCFromDate(day int) time.Time {
	return time.Date(day/10000, time.Month(day/100%100), day%100, 0, 0, 0, 0, clock.Location())
}

func refreshDay(s Seat, now time.Time) Seat {
	if d := arenaDate(now); d > s.Day {
		s.Day, s.Used = d, 0
	}
	return s
}
