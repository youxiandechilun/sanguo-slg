package sandtable

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"sanguo-server/internal/battle"
)

type stageRule struct {
	Hour  int
	State Phase
	Mult  int64 `json:"score_multiplier"`
}
type aiRule struct {
	ID          string
	Weight, Cap int
	Min         float64 `json:"min_multiplier"`
	Max         float64 `json:"max_multiplier"`
	Priority    []string
}
type banditRule struct {
	ID                   string
	Max                  int
	Power                float64 `json:"power_ratio"`
	Grain, Tokens, Score int64
}
type terrainRule struct {
	ID       string
	Tokens   int64 `json:"token_cost"`
	Terrain  []string
	Weather  []string
	Duration int64 `json:"duration_seconds"`
	Expires  int64 `json:"expires_seconds"`
	Wind     int   `json:"wind_extra_nodes"`
	MapLoss  int64 `json:"map_hp_loss_per_minute_bp"`
	Charge   int64 `json:"charge_seconds"`
	Vision   int   `json:"visibility_edges"`
	Guard    struct {
		Stratagem int `json:"stratagem_id"`
		Uses      int `json:"guard_uses_per_camp"`
	} `json:"camp_impact"`
}
type rankRule struct {
	Min, Max int
	Merit    int64 `json:"sandtable_merit"`
	Badge    int64 `json:"merit_badge"`
}
type scrollParam struct {
	L1  float64 `json:"lv1"`
	Max float64 `json:"max"`
}
type scrollKey struct {
	ID            int
	Effect, Param string
}
type npcCatalog struct {
	Generals []int                           `json:"general_ids"`
	Troops   []battle.TroopType              `json:"troops"`
	Slots    []int                           `json:"grid_slots"`
	Budget   [3]float64                      `json:"-"`
	Scale    map[battle.TroopType][3]float64 `json:"-"`
}

type Rules struct {
	Graph                   Graph
	Nodes                   [NodeCount]Node
	Flood                   [NodeCount][]uint8
	Spawns                  []uint8
	mapID                   string
	open, close, start, end time.Duration
	stages                  []stageRule
	config                  sandConfig
	tactics                 map[string]terrainRule
	scrolls                 map[scrollKey]scrollParam
	npc                     npcCatalog
	hold, capture           [len(kindNames)]int64
	vipMarchSpeedBP         []int
}

type sandConfig struct {
	MapID  string `json:"map_id"`
	Unlock int    `json:"unlock_level"`
	Window struct {
		Registration []string
		Start, End   string
		Duration     int `json:"duration_hours"`
	}
	Stages       []stageRule
	Registration struct {
		Min   int `json:"min_humans"`
		Max   int `json:"max_humans_per_map"`
		Seats int `json:"total_seats"`
	}
	AI struct {
		Interval int64 `json:"decision_seconds"`
		Profiles []aiRule
	}
	Orders struct {
		Scout struct {
			Cost   int64 `json:"cost_grain"`
			Max    int   `json:"max_range_edges"`
			Reveal int64 `json:"reveal_seconds"`
			Cool   int64 `json:"cooldown_seconds"`
		}
		Occupy struct {
			Channel int64 `json:"neutral_channel_seconds"`
		}
		Camp struct {
			Cost    int64    `json:"grain_cost"`
			Channel int64    `json:"channel_seconds"`
			Max     int      `json:"max_per_player"`
			Kinds   []string `json:"allowed_kinds"`
		} `json:"build_camp"`
	}
	Movement struct {
		Teams           int
		Units           int     `json:"max_units_per_team"`
		Base            int     `json:"base_seconds_per_edge"`
		Min             int     `json:"min_seconds_per_edge"`
		Flood           float64 `json:"flood_time_multiplier"`
		PerEdge         int64   `json:"grain_per_edge"`
		Start           int64   `json:"grain_start"`
		Cap             int64   `json:"grain_cap"`
		Regen           int64   `json:"grain_per_minute"`
		Refund          int64   `json:"recall_untraveled_refund_bp"`
		RestoreGrain    int64   `json:"restore_army_grain"`
		RestorePct      int64   `json:"restore_army_pct"`
		RestoreCooldown int64   `json:"restore_cooldown_seconds"`
	}
	Exile struct {
		Before  int64 `json:"before_hour"`
		Max     int   `json:"max_uses"`
		Protect int64 `json:"protection_minutes"`
		Restore int64 `json:"restore_army_percent"`
		Warn    int64 `json:"evacuation_warning_minutes"`
		Loss    int64 `json:"abandoned_node_max_hp_loss_per_minute_bp"`
	}
	Bandits struct {
		Refresh  int64 `json:"refresh_minutes"`
		Max      int   `json:"max_total"`
		Daily    int   `json:"max_rewarded_token_victories_per_daily_reset"`
		Profiles []banditRule
		Extra    struct {
			Base      float64 `json:"base_probability"`
			Qty       int64   `json:"quantity"`
			Stratagem int     `json:"stratagem_id"`
			Effect    string
		} `json:"extra_token_roll"`
	}
	Weather struct {
		Period   int64 `json:"period_hours"`
		Forecast int64 `json:"forecast_hours"`
		Cycle    []string
	}
	Tactics []terrainRule
	Score   struct {
		HoldSeconds int64            `json:"hold_tick_seconds"`
		Hold        map[string]int64 `json:"hold_score_by_kind"`
		Capture     map[string]int64 `json:"first_capture_by_kind"`
		Defeat      struct {
			Human, AI int64
			Limit     uint8 `json:"same_victim_daily_scoring_limit"`
		} `json:"defeat_enemy_team"`
		Assist struct {
			Cut                 int64 `json:"cut_supply"`
			Fire, Flood, Ambush int64
			Dedup               bool `json:"unique_enemy_per_15_minutes"`
		} `json:"tactic_assist"`
		Minimum     int64      `json:"participation_min_score"`
		Ranks       []rankRule `json:"rank_rewards"`
		BanditMerit int64      `json:"bandit_merit_per_rewarded_victory"`
	}
}

func readJSON[T any](dir, name string, dest *T) error {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	if err = json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("decode %s: %w", name, err)
	}
	return nil
}

func LoadRules(dir string) (*Rules, error) {
	r := &Rules{tactics: make(map[string]terrainRule), scrolls: make(map[scrollKey]scrollParam)}
	if err := readJSON(dir, "sandtable_rules", &r.config); err != nil {
		return nil, err
	}
	c := r.config
	if len(c.Window.Registration) != 2 || c.Registration.Seats != SeatCount || c.Registration.Min < 1 || c.Registration.Max >= SeatCount || c.Registration.Max < c.Registration.Min || c.Unlock < 1 || c.Movement.Teams != TeamCount || c.Movement.Units != UnitsPerTeam || c.Movement.Base <= 0 || c.Movement.Min <= 0 || c.Movement.Min > c.Movement.Base || c.Movement.Flood < 1 || c.Movement.PerEdge <= 0 || c.Movement.Regen <= 0 || c.Movement.Cap < c.Movement.Start || c.Movement.RestoreCooldown <= 0 || c.Score.HoldSeconds <= 0 || c.AI.Interval <= 0 || c.Bandits.Refresh <= 0 || c.Weather.Period <= 0 || len(c.Weather.Cycle) == 0 || c.Weather.Forecast <= 0 {
		return nil, fmt.Errorf("invalid sandtable timing or roster limits")
	}
	for i, raw := range [...]string{c.Window.Registration[0], c.Window.Registration[1], c.Window.Start, c.Window.End} {
		at, err := weekOffset(raw)
		if err != nil {
			return nil, err
		}
		switch i {
		case 0:
			r.open = at
		case 1:
			r.close = at
		case 2:
			r.start = at
		case 3:
			r.end = at
		}
	}
	if r.open > r.close || r.close > r.start || r.end-r.start != time.Duration(c.Window.Duration)*time.Hour || len(c.Stages) != 6 {
		return nil, fmt.Errorf("invalid sandtable phase progression")
	}
	for i, want := range [...]Phase{Frontier, OddAbandoned, OuterAbandoned, LastLife, FinalRush, Finished} {
		if c.Stages[i].State != want || (i > 0 && c.Stages[i].Hour <= c.Stages[i-1].Hour) || c.Stages[i].Mult < 0 {
			return nil, fmt.Errorf("invalid sandtable stage %d", i)
		}
	}
	if c.Stages[0].Hour != 0 || c.Stages[len(c.Stages)-1].Hour != c.Window.Duration {
		return nil, fmt.Errorf("invalid sandtable duration")
	}
	r.stages = c.Stages
	if err := r.loadMap(dir); err != nil {
		return nil, err
	}
	for i := range kindNames {
		if i > 0 {
			r.hold[i] = c.Score.Hold[kindNames[i]]
			r.capture[i] = c.Score.Capture[kindNames[i]]
		}
	}
	if len(c.AI.Profiles) != 4 || len(c.Bandits.Profiles) != 3 {
		return nil, fmt.Errorf("invalid sandtable AI/bandit profiles")
	}
	var weights, bandits int
	for _, p := range c.AI.Profiles {
		if p.Weight <= 0 || p.Min <= 0 || p.Max < p.Min || p.Cap < 0 {
			return nil, fmt.Errorf("invalid sandtable AI %q", p.ID)
		}
		weights += p.Weight
	}
	for _, p := range c.Bandits.Profiles {
		if p.Max <= 0 || p.Power <= 0 || p.Score <= 0 || p.Grain <= 0 || p.Tokens <= 0 {
			return nil, fmt.Errorf("invalid sandtable bandit %q", p.ID)
		}
		bandits += p.Max
	}
	if weights != 100 || bandits != c.Bandits.Max {
		return nil, fmt.Errorf("invalid sandtable profile totals")
	}
	for _, t := range c.Tactics {
		if t.ID == "" || r.tactics[t.ID].ID != "" || t.Tokens < 0 {
			return nil, fmt.Errorf("invalid sandtable tactic %q", t.ID)
		}
		r.tactics[t.ID] = t
	}
	for _, key := range [...]string{"fire", "flood", "ambush", "cut_supply"} {
		if r.tactics[key].ID == "" {
			return nil, fmt.Errorf("missing sandtable tactic %q", key)
		}
	}
	if err := r.loadBattleRefs(dir); err != nil {
		return nil, err
	}
	var commercial struct {
		Levels []struct {
			VIP     int
			Unlocks struct {
				MarchSpeedBP int `json:"sandtable_speed_bonus_bp"`
			}
		} `json:"vip_levels"`
	}
	if err := readJSON(dir, "vip_commercial", &commercial); err != nil {
		return nil, err
	}
	if len(commercial.Levels) == 0 {
		return nil, fmt.Errorf("missing sandtable VIP tiers")
	}
	r.vipMarchSpeedBP = make([]int, len(commercial.Levels))
	var bonus int
	for i, tier := range commercial.Levels {
		speed := tier.Unlocks.MarchSpeedBP
		if tier.VIP != i || speed < 0 || speed > 10000 {
			return nil, fmt.Errorf("invalid sandtable march speed at VIP%d", i)
		}
		bonus = max(bonus, speed)
		r.vipMarchSpeedBP[i] = bonus
	}
	return r, nil
}

func weekOffset(s string) (time.Duration, error) {
	day, raw, found := strings.Cut(s, " ")
	if !found {
		return 0, fmt.Errorf("invalid sandtable calendar value %q", s)
	}
	i := -1
	for j, name := range [...]string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"} {
		if name == day {
			i = j
			break
		}
	}
	at, err := time.Parse("15:04", raw)
	if i < 0 || err != nil {
		return 0, fmt.Errorf("invalid sandtable calendar value %q", s)
	}
	return time.Duration(i*24+at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute, nil
}

func (r *Rules) loadMap(dir string) error {
	var data struct {
		ID    string `json:"map_id"`
		Nodes []struct {
			ID               int
			Kind, Ring, Name string
			X, Y             int
		}
		Edges [][2]int `json:"undirected_edges"`
		Flood []struct {
			Dam        int
			Downstream []uint8
		} `json:"flood_routes"`
	}
	if err := readJSON(dir, "sandtable_map", &data); err != nil {
		return err
	}
	if data.ID != r.config.MapID || len(data.Nodes) != NodeCount {
		return fmt.Errorf("wrong sandtable map")
	}
	r.mapID = data.ID
	for _, row := range data.Nodes {
		if row.ID < 1 || row.ID > NodeCount || r.Nodes[row.ID-1].ID != 0 {
			return fmt.Errorf("duplicate or invalid sandtable node %d", row.ID)
		}
		var k Kind
		for i, kind := range kindNames {
			if i > 0 && row.Kind == kind {
				k = Kind(i)
				break
			}
		}
		if k == 0 {
			return fmt.Errorf("unknown sandtable node kind %q", row.Kind)
		}
		r.Nodes[row.ID-1] = Node{ID: uint8(row.ID), Kind: k, Ring: row.Ring, Name: row.Name, X: row.X, Y: row.Y}
		if k == Spawn {
			r.Spawns = append(r.Spawns, uint8(row.ID))
		}
	}
	if len(r.Spawns) != SeatCount {
		return fmt.Errorf("wrong sandtable spawn count")
	}
	sort.Slice(r.Spawns, func(i, j int) bool { return r.Spawns[i] < r.Spawns[j] })
	for _, edge := range data.Edges {
		if err := r.Graph.add(edge[0], edge[1]); err != nil {
			return err
		}
	}
	r.Graph.sort()
	for _, flow := range data.Flood {
		if flow.Dam < 1 || flow.Dam > NodeCount || r.Nodes[flow.Dam-1].Kind != Dam || len(flow.Downstream) < 3 || len(flow.Downstream) > 5 || r.Flood[flow.Dam-1] != nil {
			return fmt.Errorf("invalid sandtable flood route %d", flow.Dam)
		}
		var visited [NodeCount]bool
		for _, id := range flow.Downstream {
			if id == 0 || id > NodeCount || id == uint8(flow.Dam) || visited[id-1] {
				return fmt.Errorf("invalid downstream node %d", id)
			}
			visited[id-1] = true
		}
		r.Flood[flow.Dam-1] = flow.Downstream
	}
	for i, row := range r.Nodes {
		if row.Kind == Dam && len(r.Flood[i]) == 0 {
			return fmt.Errorf("missing flood route %d", row.ID)
		}
	}
	return nil
}

func (r *Rules) loadBattleRefs(dir string) error {
	var scrolls []struct {
		ID    int
		Rules []struct {
			Effect     string
			Parameters map[string]scrollParam
		}
	}
	if err := readJSON(dir, "stratagems", &scrolls); err != nil {
		return err
	}
	for _, scroll := range scrolls {
		for _, rule := range scroll.Rules {
			for name, value := range rule.Parameters {
				r.scrolls[scrollKey{scroll.ID, rule.Effect, name}] = value
			}
		}
	}
	var campaign struct {
		Encounters []struct {
			ID string
			npcCatalog
		}
		Scale struct {
			Budget struct {
				HP  float64 `json:"hp_per_power"`
				ATK float64 `json:"atk_per_power"`
				DEF float64 `json:"def_per_power"`
			} `json:"budget_by_stat"`
			Troops map[battle.TroopType][3]float64 `json:"scale_by_troop"`
		} `json:"power_scaling"`
	}
	if err := readJSON(dir, "campaign", &campaign); err != nil {
		return err
	}
	for _, row := range campaign.Encounters {
		if row.ID == "vanguard" {
			r.npc = row.npcCatalog
			break
		}
	}
	r.npc.Budget = [3]float64{campaign.Scale.Budget.HP, campaign.Scale.Budget.ATK, campaign.Scale.Budget.DEF}
	r.npc.Scale = campaign.Scale.Troops
	if len(r.npc.Generals) == 0 || len(r.npc.Generals) != len(r.npc.Troops) || len(r.npc.Generals) != len(r.npc.Slots) || r.npc.Budget[0] <= 0 || r.npc.Budget[1] <= 0 || r.npc.Budget[2] <= 0 {
		return fmt.Errorf("invalid sandtable NPC formation")
	}
	return nil
}

func (r *Rules) scroll(id int, effect, param string, level int) float64 {
	if level <= 0 {
		return 0
	}
	row := r.scrolls[scrollKey{id, effect, param}]
	return row.L1 + (row.Max-row.L1)*float64(min(10, level)-1)/9
}
