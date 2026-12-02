package pve

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

const baguaMode = "bagua_maze"

type baguaRules struct {
	Level       int    `json:"unlock_acc_lv"`
	Day         int    `json:"unlock_day"`
	Reset       string `json:"reset_schedule"`
	Floors      int    `json:"total_floors"`
	Choices     int    `json:"choices_per_floor"`
	Persist     bool   `json:"hp_persist_across_floors"`
	Reserves    bool   `json:"full_roster_substitution"`
	FreeRevive  int    `json:"weekly_free_revive_fountain"`
	ExtraRevive int    `json:"extra_revive_limit"`
	ExtraGold   int64  `json:"extra_revive_gold"`
	Power       struct {
		Base  float64 `json:"base"`
		Step  float64 `json:"per_floor_step"`
		Elite float64 `json:"elite_bonus"`
	} `json:"floor_power_factor"`
	Nodes   []baguaNode                  `json:"node_types"`
	Relics  []baguaRelic                 `json:"relic_buffs"`
	Rewards map[string][]inventory.Delta `json:"normal_floor_rewards"`
	Bosses  []baguaBoss                  `json:"boss_floors"`
}

type baguaNode struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Weight   int     `json:"weight"`
	Rewards  float64 `json:"reward_mul,omitempty"`
	Quality  string  `json:"relic_quality,omitempty"`
	Heal     float64 `json:"heal_pct,omitempty"`
	Revive   int     `json:"revive_count,omitempty"`
	Discount float64 `json:"discount_pct,omitempty"`
}

type baguaRelic struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Quality string `json:"quality"`
	Effect  string `json:"effect"`
	values  [2]int
}

type baguaBoss struct {
	Floor     int               `json:"floor"`
	Name      string            `json:"gate_name"`
	Encounter string            `json:"encounter_id"`
	Rewards   []inventory.Delta `json:"grants"`
	GeneralID int               `json:"-"`
}

type baguaOffer struct {
	ID     string            `json:"offer_id"`
	Price  []inventory.Delta `json:"price"`
	Grants []inventory.Delta `json:"grants"`
	MinDay int               `json:"min_server_day,omitempty"`
	MinVIP int               `json:"-"`
}

var baguaRelicAmounts = regexp.MustCompile(`[0-9]+`)

func loadBaguaConfig(dir string) (baguaRules, error) {
	var config struct {
		Bagua baguaRules `json:"bagua_maze"`
	}
	if err := readRoutineJSON(dir, "pve_dungeons", &config); err != nil {
		return baguaRules{}, err
	}
	cfg := config.Bagua
	if cfg.Level < 1 || cfg.Day < 1 || cfg.Reset != "MON 00:00" || cfg.Floors < 1 || cfg.Choices != 3 || !cfg.Persist || !cfg.Reserves || cfg.FreeRevive < 1 || cfg.ExtraRevive < 0 || cfg.ExtraGold <= 0 || cfg.Power.Base <= 0 || cfg.Power.Step < 0 || cfg.Power.Elite < 0 {
		return baguaRules{}, fmt.Errorf("invalid bagua rules")
	}
	if len(cfg.Nodes) != 4 || len(cfg.Relics) != 12 {
		return baguaRules{}, fmt.Errorf("incomplete bagua node or relic tables")
	}
	names := make(map[string]bool, len(cfg.Nodes))
	for _, node := range cfg.Nodes {
		if node.Weight <= 0 || names[node.ID] || node.Name == "" {
			return baguaRules{}, fmt.Errorf("invalid bagua node %q", node.ID)
		}
		names[node.ID] = true
		switch node.ID {
		case "guard", "elite":
			if node.Rewards < 1 || node.Quality != "epic" && node.Quality != "legend" {
				return baguaRules{}, fmt.Errorf("invalid bagua battle node %q", node.ID)
			}
		case "fountain":
			if node.Heal <= 0 || node.Heal > 1 || node.Revive != 1 {
				return baguaRules{}, fmt.Errorf("invalid bagua fountain")
			}
		case "merchant":
			if node.Discount <= 0 || node.Discount >= 1 {
				return baguaRules{}, fmt.Errorf("invalid bagua merchant")
			}
		default:
			return baguaRules{}, fmt.Errorf("unknown bagua node %q", node.ID)
		}
	}
	names = make(map[string]bool, len(cfg.Relics))
	for i := range cfg.Relics {
		relic := &cfg.Relics[i]
		if names[relic.ID] || relic.Name == "" || relic.Quality != "epic" && relic.Quality != "rare" && relic.Quality != "legend" {
			return baguaRules{}, fmt.Errorf("invalid bagua relic %q", relic.ID)
		}
		names[relic.ID] = true
		count := 1
		switch relic.ID {
		case "maze_pen", "maze_crit", "maze_guard", "maze_speed", "maze_anti_cc":
			count = 2
		case "maze_fire", "maze_shield", "maze_rage", "maze_heal", "maze_thunder", "maze_vamp", "maze_counter":
		default:
			return baguaRules{}, fmt.Errorf("unknown bagua relic %q", relic.ID)
		}
		matches := baguaRelicAmounts.FindAllString(relic.Effect, -1)
		if len(matches) != count {
			return baguaRules{}, fmt.Errorf("missing bagua relic numeric values for %q", relic.ID)
		}
		for j, raw := range matches {
			value, err := strconv.Atoi(raw)
			if err != nil || value <= 0 {
				return baguaRules{}, fmt.Errorf("invalid bagua relic numeric value %q", raw)
			}
			relic.values[j] = value
		}
	}
	return cfg, nil
}

func loadBaguaOffers(dir string, discount float64) ([]baguaOffer, error) {
	var config struct {
		Shops []struct {
			VIP    int          `json:"min_vip"`
			Offers []baguaOffer `json:"offers"`
		} `json:"shops"`
	}
	if err := readRoutineJSON(dir, "shops", &config); err != nil {
		return nil, err
	}
	var offers []baguaOffer
	priceFactor := int64(math.Round((1 - discount) * basisPoints))
	for _, shop := range config.Shops {
		for _, o := range shop.Offers {
			if o.ID == "" || !validSpecialRewards(o.Price) || !validSpecialRewards(o.Grants) {
				continue
			}
			eligible := true
			for _, g := range o.Grants {
				if g.Asset != "tiger_tally" && g.Asset != "seal_shard" && !strings.HasSuffix(g.Asset, "_stratagem_shard_choice") && !strings.HasPrefix(g.Asset, "gem_choice_") {
					eligible = false
					break
				}
			}
			if !eligible {
				continue
			}
			for i := range o.Price {
				o.Price[i].Amount = multiplySpecial(o.Price[i].Amount, priceFactor, false)
				if o.Price[i].Amount == 0 {
					eligible = false
				}
			}
			if eligible {
				o.MinVIP = shop.VIP
				offers = append(offers, o)
			}
		}
	}
	return offers, nil
}
