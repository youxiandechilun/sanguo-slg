package imperial

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sanguo-server/internal/pkg/clock"
)

type phase [2]string
type itemMap map[string]int64

type legionRules struct {
	CreateLevel    int   `json:"create_level"`
	CreateGold     int64 `json:"create_gold"`
	DiscountVIP    int   `json:"create_vip_discount_level"`
	DiscountGold   int64 `json:"discounted_create_gold"`
	Capacity       int   `json:"pre_merge_capacity"`
	MergedCapacity int   `json:"post_merge_capacity"`
	Cooldown       int   `json:"leave_cooldown_hours"`
	Inactive       int   `json:"leader_inactive_hours"`
	Deputies       int
	Checkin        struct {
		Limit int `json:"daily_limit"`
		Tiers []struct {
			Currency       string
			Cost, Progress int64
		}
		Chests []struct {
			Progress int64
			Items    itemMap
		} `json:"daily_chests"`
	}
	Research struct {
		Max      int `json:"max_level"`
		Branches []struct {
			ID, Stat string
			BP       int64 `json:"basis_points_per_level"`
		}
		Cost       int64   `json:"donation_copper_per_point"`
		PerDay     int64   `json:"max_daily_points_per_member"`
		Thresholds []int64 `json:"required_points_by_next_level"`
	}
	Boss struct {
		Window        phase
		Attempts      int     `json:"daily_attempts"`
		HP            int64   `json:"max_hp_per_active_member_power"`
		MinimumHits   int     `json:"contribution_qualifier_hits"`
		Participation itemMap `json:"participation_items"`
		Clear         itemMap `json:"clear_items"`
	}
}

type schedule struct {
	Registration, Qualifier, Semifinal, Predict, Auction phase
	Freeze                                               phase  `json:"membership_freeze"`
	Gate                                                 string `json:"gate_start"`
	Hall                                                 string `json:"hall_start"`
	End                                                  string
}

type qualifierScore struct {
	Tick                  int64 `json:"hold_seconds_per_tick"`
	Outpost, Supply, Gate int64
	First                 int64 `json:"first_capture"`
	Defeat                int64 `json:"enemy_team_defeat"`
	Repeat                int   `json:"repeat_opponent_scoring_cap"`
}

type finalRules struct {
	Map struct {
		Nodes []struct{ ID, Kind string }
		Edges [][2]string
	}
	Teams            int   `json:"max_teams_per_member"`
	Tokens           int   `json:"tokens_per_legion"`
	Edge             int64 `json:"seconds_per_edge"`
	GateHP           int64 `json:"gate_hp"`
	GateHit          int64 `json:"base_gate_hit"`
	GateAction       int64 `json:"gate_action_seconds"`
	GateBreak        int64 `json:"first_gate_open_contribution"`
	HallClaim        int64 `json:"hall_claim_seconds"`
	HallPoints       int64 `json:"hall_points_per_second"`
	Win              int64 `json:"early_win_points"`
	Respawn          int64 `json:"respawn_seconds"`
	Accelerated      int64 `json:"accelerated_respawn_seconds"`
	Accelerations    int   `json:"accelerations_per_member_per_match"`
	AccelerationCost int64 `json:"acceleration_copper"`
	Durability       int   `json:"equipment_durability"`
	Attacks          int   `json:"attacks_per_wear"`
	Wear             int   `json:"wear_points"`
	Repair           int64 `json:"repair_seconds"`
	Wood             int64 `json:"repair_wood"`
	Equipment        []equipment
	Contribution     struct {
		GateHit      int64 `json:"gate_hit"`
		GateFraction int64 `json:"gate_hp_fraction_bp_for_credit"`
		HallSeconds  int64 `json:"hall_seconds_per_point"`
		Cut          int64 `json:"successful_supply_cut"`
		Defense      int64 `json:"successful_defense"`
		Rescue       int64 `json:"rescue_ally"`
		Cooldown     int64 `json:"same_target_cooldown_seconds"`
		Minimum      int64 `json:"min_points_for_reward"`
	}
}

type equipment struct {
	ID       string
	Ram      []float64 `json:"gate_damage_multiplier"`
	Catapult []int64   `json:"opening_defender_hp_loss_bp"`
	Tower    []int64   `json:"ignore_wall_defense_bp"`
	Crossbow []int64   `json:"damage_to_ram_or_raider_bp"`
}

type rankReward struct {
	ID       string
	Min, Max int
	Seal     int64 `json:"imperial_seal"`
	Gold     int64
	Merit    int64 `json:"merit_badge"`
}

type prediction struct {
	Tickets     int64 `json:"free_tickets"`
	Cap         int64 `json:"max_ticket_per_vote"`
	Low         int64 `json:"min_odds_bp"`
	High        int64 `json:"max_odds_bp"`
	Virtual     int64 `json:"virtual_tickets_each"`
	Numerator   int64 `json:"seal_per_winning_ticket_numerator"`
	Denominator int64 `json:"seal_per_winning_ticket_denominator"`
}

type lotRule struct {
	ID       string
	Item     string `json:"item_id"`
	Quantity int64  `json:"qty"`
	Start    int64  `json:"start_gold"`
	Buyout   int64  `json:"buyout_gold"`
}

type auctionRules struct {
	Currency   string              `json:"bid_currency"`
	Tax        int64               `json:"tax_bp"`
	Top        int                 `json:"top_contributor_count"`
	TopWeight  int64               `json:"top_weight"`
	BaseWeight int64               `json:"base_weight"`
	Raise      int64               `json:"min_raise_bp"`
	Lots       []lotRule           `json:"lot_profiles"`
	ByGroup    map[string][]string `json:"lots_by_group"`
}

type tournamentRules struct {
	Schedule      schedule
	Qualification struct {
		RoomCapacity int   `json:"room_capacity"`
		CampTimeout  int64 `json:"camp_selection_timeout_seconds"`
		Transfer     int   `json:"member_transfer_limit_per_week"`
	}
	Bracket struct {
		Members   int `json:"min_registered_members"`
		Legions   int `json:"min_legions_for_ranked"`
		Final     int `json:"final_size"`
		Semifinal int `json:"semifinal_size"`
		Secondary int `json:"secondary_size"`
		Seeds     []struct {
			Min, Max int
			Tokens   int `json:"extra_tokens"`
			Ram      int `json:"bonus_ram_rank"`
		} `json:"seeded_ranks_bonus"`
		Score qualifierScore `json:"qualifier_score"`
	}
	Final      finalRules
	Settlement struct {
		Rewards    []rankReward `json:"rank_rewards"`
		Prediction prediction
	}
	Auction auctionRules
}

type Rules struct {
	legion          legionRules
	war             tournamentRules
	windows         map[string][2]time.Duration
	gate, hall, end time.Duration
	nodes           map[string]string
	edges           map[[2]string]bool
	lot             map[string]lotRule
}

func loadConfig[T any](dir, name string, value *T) error {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	return nil
}

func LoadRules(dir string) (*Rules, error) {
	var l struct{ Legion legionRules }
	r := &Rules{windows: make(map[string][2]time.Duration), nodes: make(map[string]string), edges: make(map[[2]string]bool), lot: make(map[string]lotRule)}
	if err := loadConfig(dir, "legion_operations", &l); err != nil {
		return nil, err
	}
	if err := loadConfig(dir, "imperial_rules", &r.war); err != nil {
		return nil, err
	}
	r.legion = l.Legion
	if r.legion.CreateLevel <= 0 || r.legion.Capacity <= 0 || r.legion.MergedCapacity < r.legion.Capacity ||
		r.legion.Research.Max != len(r.legion.Research.Thresholds) || r.war.Bracket.Final <= 0 || r.war.Bracket.Secondary <= 0 ||
		r.war.Final.GateHP <= 0 || r.war.Final.GateHit <= 0 || r.war.Auction.Currency != "gold" {
		return nil, fmt.Errorf("invalid Imperial configuration")
	}
	cfg := r.war.Schedule
	for name, source := range map[string]phase{"registration": cfg.Registration, "qualification": cfg.Qualifier, "semifinal": cfg.Semifinal,
		"prediction": cfg.Predict, "freeze": cfg.Freeze, "auction": cfg.Auction} {
		start, err := parseWeekTime(source[0])
		if err != nil {
			return nil, err
		}
		end, err := parseWeekTime(source[1])
		if err != nil || end <= start {
			return nil, fmt.Errorf("invalid window %s", name)
		}
		r.windows[name] = [2]time.Duration{start, end}
	}
	var err error
	if r.gate, err = parseWeekTime(cfg.Gate); err != nil {
		return nil, err
	}
	if r.hall, err = parseWeekTime(cfg.Hall); err != nil {
		return nil, err
	}
	if r.end, err = parseWeekTime(cfg.End); err != nil {
		return nil, err
	}
	if r.gate >= r.hall || r.hall >= r.end || r.end >= r.windows["auction"][0] {
		return nil, fmt.Errorf("invalid Imperial final times")
	}
	for _, node := range r.war.Final.Map.Nodes {
		r.nodes[node.ID] = node.Kind
	}
	for _, m := range r.war.Final.Equipment {
		for _, bypass := range m.Tower {
			if bypass < 0 || bypass > 10000 {
				return nil, fmt.Errorf("invalid Imperial tower penetration for %q", m.ID)
			}
		}
	}
	for _, edge := range r.war.Final.Map.Edges {
		if r.nodes[edge[0]] == "" || r.nodes[edge[1]] == "" {
			return nil, fmt.Errorf("unknown Imperial edge %v", edge)
		}
		r.edges[edge], r.edges[[2]string{edge[1], edge[0]}] = true, true
	}
	for _, lot := range r.war.Auction.Lots {
		if lot.ID == "" || lot.Item == "" || lot.Quantity <= 0 || lot.Start <= 0 || lot.Buyout < lot.Start {
			return nil, fmt.Errorf("invalid Imperial lot %q", lot.ID)
		}
		r.lot[lot.ID] = lot
	}
	for _, ids := range r.war.Auction.ByGroup {
		for _, id := range ids {
			if r.lot[id].ID == "" {
				return nil, fmt.Errorf("unknown Imperial lot %q", id)
			}
		}
	}
	return r, nil
}

func parseWeekTime(value string) (time.Duration, error) {
	day, at, ok := strings.Cut(value, " ")
	if !ok {
		return 0, fmt.Errorf("invalid Imperial window %q", value)
	}
	i := strings.Index(",MON,TUE,WED,THU,FRI,SAT,SUN,", ","+day+",")
	if len(day) != 3 || i < 0 {
		return 0, fmt.Errorf("invalid Imperial day %q", day)
	}
	t, err := time.Parse("15:04", at)
	if err != nil {
		return 0, err
	}
	return time.Duration(i/4)*24*time.Hour + time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

func weekStart(t time.Time) time.Time {
	day := clock.DayStart(t)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func (r *Rules) during(now time.Time, key string) bool {
	window := r.windows[key]
	offset := now.Sub(weekStart(now))
	return offset >= window[0] && offset < window[1]
}

func gameDay(now time.Time) int {
	y, m, d := now.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}
