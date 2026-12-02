package sheji

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

const basis = 10000

type dayScale struct {
	Day      int
	Multiple int64
}
type powerAnchor struct {
	Day   int
	Power int64 `json:"f2p"`
}
type rankRule struct {
	Min, Max int
	Coins    int64 `json:"sheji_coins"`
	Gold     int64
	Merit    int64 `json:"merit_badge"`
}
type Rules struct {
	Level            int        `json:"unlock_level"`
	MaxCities        int        `json:"max_cities_per_owner"`
	InitialOrders    int64      `json:"initial_orders"`
	OrderCap         int64      `json:"order_cap"`
	RegenMinutes     int64      `json:"regen_order_minutes"`
	VIP5Cap          int64      `json:"vip5_order_cap_bonus"`
	Cost             int64      `json:"capture_order_cost"`
	TrialCost        int64      `json:"first_neutral_normal_order_cost"`
	FatigueStratagem int        `json:"fatigue_delay_stratagem_id"`
	FatigueExtra     int        `json:"fatigue_extra_hours"`
	Scales           []dayScale `json:"resource_scale"`
	RareHours        int64      `json:"rare_drop_interval_hours"`
	CoinRatio        int64      `json:"score_to_sheji_coins"`
	Ranks            []rankRule `json:"weekly_rank_rewards"`
	TieOrder         []string   `json:"tie_order"`
	cities           []cityRule
	power            []powerAnchor
	vipBonus         []int64
	monthlyBonus     int64
	neutral          map[string]neutralFormation
}

func readJSON[T any](dir, name string, target *T) error {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err == nil {
		err = json.Unmarshal(data, target)
	}
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	return nil
}

func LoadRules(dir string) (*Rules, error) {
	var seasons struct{ Sheji Rules }
	if err := readJSON(dir, "pvp_seasons", &seasons); err != nil {
		return nil, err
	}
	r := &seasons.Sheji
	var groups []struct {
		Tier       string
		Count      int
		Start      int              `json:"id_start"`
		End        int              `json:"id_end"`
		Ratio      float64          `json:"npc_power_ratio"`
		Copper     int64            `json:"resource_per_hour"`
		Material   int64            `json:"grain_wood_iron_each_per_hour"`
		Score      int              `json:"score_per_hour"`
		Shield     int              `json:"shield_minutes"`
		HasFatigue bool             `json:"fatigue_enabled"`
		Fatigue    int              `json:"fatigue_start_hours"`
		DefStep    float64          `json:"fatigue_def_drop_per_hour"`
		DefCap     float64          `json:"fatigue_def_drop_cap"`
		DRStep     float64          `json:"fatigue_final_dr_drop_per_hour"`
		DRCap      float64          `json:"fatigue_final_dr_drop_cap"`
		Rare       map[string]int64 `json:"rare_items_per_cycle"`
		Names      []string         `json:"names_by_id"`
	}
	if err := readJSON(dir, "cities_sheji", &groups); err != nil {
		return nil, err
	}
	for _, g := range groups {
		if g.Start != len(r.cities)+1 || g.End-g.Start+1 != g.Count || len(g.Names) != g.Count ||
			g.Tier == "" || g.Ratio <= 0 || g.Copper <= 0 || g.Material <= 0 || g.Score <= 0 || g.Shield <= 0 ||
			g.HasFatigue && (g.Fatigue <= 0 || g.DefStep <= 0 || g.DefCap < g.DefStep || g.DRStep <= 0 || g.DRCap < g.DRStep) {
			return nil, fmt.Errorf("invalid sheji city tier %q", g.Tier)
		}
		rare := make([]inventory.Delta, 0, len(g.Rare))
		for id, v := range g.Rare {
			if id == "" || v <= 0 {
				return nil, fmt.Errorf("invalid rare output for %s", g.Tier)
			}
			rare = append(rare, inventory.Delta{Asset: id, Amount: v})
		}
		slices.SortFunc(rare, func(a, b inventory.Delta) int {
			if a.Asset < b.Asset {
				return -1
			}
			if a.Asset > b.Asset {
				return 1
			}
			return 0
		})
		fatigue := time.Duration(0)
		if g.HasFatigue {
			fatigue = time.Duration(g.Fatigue) * time.Hour
		}
		for id := g.Start; id <= g.End; id++ {
			r.cities = append(r.cities, cityRule{Tier: g.Tier, ID: id, Name: g.Names[id-g.Start], Score: g.Score, Ratio: g.Ratio,
				Copper: g.Copper, Material: g.Material, Shield: time.Duration(g.Shield) * time.Minute, Fatigue: fatigue,
				DefStep: g.DefStep, DefCap: g.DefCap, DRStep: g.DRStep, DRCap: g.DRCap, Rare: rare})
		}
	}
	if len(groups) != 5 || len(r.cities) != 100 || r.Level <= 0 || r.MaxCities != 1 || r.Cost <= 0 ||
		r.InitialOrders <= 0 || r.InitialOrders > r.OrderCap || r.RegenMinutes <= 0 || r.VIP5Cap < 0 ||
		r.RareHours <= 0 || r.CoinRatio <= 0 || r.FatigueExtra <= 0 || r.FatigueStratagem <= 0 ||
		!slices.Equal(r.TieOrder, []string{"score_desc", "first_reached_at_asc", "player_id_asc"}) {
		return nil, fmt.Errorf("invalid sheji gameplay rules")
	}
	for i, row := range r.Scales {
		if row.Day < 1 || row.Multiple <= 0 || (i > 0 && row.Day <= r.Scales[i-1].Day) {
			return nil, fmt.Errorf("invalid sheji resource scale")
		}
	}
	if len(r.Scales) == 0 || r.Scales[0].Day != 1 || len(r.Ranks) == 0 || r.Ranks[len(r.Ranks)-1].Max != 0 {
		return nil, fmt.Errorf("missing sheji scale or rank range")
	}
	for i, row := range r.Ranks {
		if row.Min < 1 || row.Max != 0 && row.Max < row.Min || row.Coins < 0 || row.Gold < 0 || row.Merit < 0 ||
			i == 0 && row.Min != 1 || i > 0 && row.Min != r.Ranks[i-1].Max+1 {
			return nil, fmt.Errorf("invalid sheji weekly reward range")
		}
	}
	var growth struct {
		Milestones []powerAnchor `json:"milestones_team_power"`
	}
	if err := readJSON(dir, "growth_system", &growth); err != nil {
		return nil, err
	}
	r.power = growth.Milestones
	if len(r.power) == 0 {
		return nil, fmt.Errorf("missing sheji NPC power anchors")
	}
	for i, row := range r.power {
		if row.Day < 1 || row.Power <= 0 || (i > 0 && row.Day <= r.power[i-1].Day) {
			return nil, fmt.Errorf("invalid sheji NPC power anchor")
		}
	}
	var vip struct {
		Levels []struct {
			VIP     int
			Unlocks struct {
				BP int64 `json:"city_resource_bonus_bp"`
			}
		} `json:"vip_levels"`
		Products []struct {
			ID     string `json:"sku_id"`
			Effect struct {
				BP int64 `json:"city_resources_bp"`
			} `json:"active_effect"`
		}
	}
	if err := readJSON(dir, "vip_commercial", &vip); err != nil {
		return nil, err
	}
	var bonus int64
	for i, row := range vip.Levels {
		if i != row.VIP || row.Unlocks.BP < 0 {
			return nil, fmt.Errorf("invalid sheji VIP tier")
		}
		bonus = max(bonus, row.Unlocks.BP)
		r.vipBonus = append(r.vipBonus, bonus)
	}
	for _, product := range vip.Products {
		if product.ID == "supreme_card" {
			r.monthlyBonus = product.Effect.BP
		}
	}
	if len(r.vipBonus) == 0 || r.monthlyBonus <= 0 {
		return nil, fmt.Errorf("missing sheji commercial bonus rules")
	}
	patterns, err := loadNeutralFormations(dir)
	if err != nil {
		return nil, err
	}
	r.neutral = patterns
	return r, nil
}

func dateKey(t time.Time) int {
	y, m, d := t.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func openingDay(now, open time.Time) int {
	return max(1, int(clock.DayStart(now).Sub(clock.DayStart(open))/(24*time.Hour))+1)
}

func (r *Rules) currentWeek(now time.Time) int { return dateKey(clock.WeekStart(now)) }

func weekStart(week int) (time.Time, error) {
	d, err := time.ParseInLocation("20060102", fmt.Sprint(week), clock.Location())
	if err != nil || d.Weekday() != time.Monday {
		return time.Time{}, ErrInvalid
	}
	return d, nil
}

func (r *Rules) resourceScale(day int) int64 {
	for i := len(r.Scales) - 1; i >= 0; i-- {
		if day >= r.Scales[i].Day {
			return r.Scales[i].Multiple
		}
	}
	return r.Scales[0].Multiple
}

func (r *Rules) neutralPower(rule cityRule, day int) int64 {
	first, last := r.power[0], r.power[len(r.power)-1]
	n := float64(first.Power)
	if day >= last.Day {
		n = float64(last.Power)
	}
	for i, next := range r.power[1:] {
		if day >= next.Day {
			continue
		}
		before := r.power[i]
		if day > before.Day {
			p := float64(day-before.Day) / float64(next.Day-before.Day)
			n = math.Exp(math.Log(float64(before.Power))*(1-p) + math.Log(float64(next.Power))*p)
		}
		break
	}
	return int64(math.Round(n * rule.Ratio))
}

func (r *Rules) orderCap(vip int) int64 {
	if vip >= 5 {
		return r.OrderCap + r.VIP5Cap
	}
	return r.OrderCap
}

func (r *Rules) recoverOrders(o Orders, now time.Time, vip int) Orders {
	capacity := r.orderCap(vip)
	if o.Quantity >= capacity {
		o.ResumeAt = 0
		return o
	}
	second := now.Unix()
	if o.ResumeAt == 0 {
		o.ResumeAt = second
		return o
	}
	step := r.RegenMinutes * 60
	if second > o.ResumeAt {
		gain := min((second-o.ResumeAt)/step, capacity-o.Quantity)
		o.Quantity += gain
		o.ResumeAt += gain * step
	}
	if o.Quantity >= capacity {
		o.ResumeAt = 0
	}
	return o
}

func fatigue(rule cityRule, city City, now time.Time) (int64, float64, float64) {
	if city.Fatigue.IsZero() || now.Before(city.Fatigue) {
		return 0, 0, 0
	}
	stacks := int64(now.Sub(city.Fatigue) / time.Hour)
	shown := stacks
	if rule.DefStep > 0 && rule.DRStep > 0 {
		shown = min(stacks, int64(math.Round(max(rule.DefCap/rule.DefStep, rule.DRCap/rule.DRStep))))
	}
	return shown, min(rule.DefCap, float64(stacks)*rule.DefStep), min(rule.DRCap, float64(stacks)*rule.DRStep)
}

func grantsForRank(rules []rankRule, rank int) []inventory.Delta {
	for _, row := range rules {
		if rank >= row.Min && (row.Max == 0 || rank <= row.Max) {
			return []inventory.Delta{{Asset: "sheji_coins", Amount: row.Coins}, {Asset: "gold", Amount: row.Gold}, {Asset: "merit_badge", Amount: row.Merit}}
		}
	}
	return nil
}
