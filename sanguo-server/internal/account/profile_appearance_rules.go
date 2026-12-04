package account

import (
	"fmt"
	"strconv"
)

const defaultProfileFrame = "bronze"

type appearanceRule struct {
	ID, Name, Condition string
	rank, vip           int
	source              string
}

type AppearanceRules struct {
	frames []appearanceRule
	titles []appearanceRule
}

func LoadAppearanceRules(dir string) (*AppearanceRules, error) {
	var home struct {
		Character struct {
			Frames []struct{ ID, Name, Unlock string } `json:"avatar_frames"`
		}
	}
	var nobility struct {
		Regular []struct {
			Rank     int
			ID, Name string
		}
		Special []struct {
			ID, Name string
			Unlock   struct {
				Metric  string
				AtLeast int `json:"at_least"`
			}
		}
		Metrics []struct{ ID, Basis string } `json:"metric_definitions"`
	}
	var vip struct {
		Levels []struct {
			VIP     int
			Unlocks struct{ Title string }
		} `json:"vip_levels"`
	}
	var items struct {
		Rows []struct {
			ID   string `json:"item_id"`
			Name string
			Kind string
		} `json:"items"`
	}
	for _, table := range []struct {
		name string
		out  any
	}{{"account_home.json", &home}, {"nobility_catalog.json", &nobility}, {"vip_commercial.json", &vip}, {"items.json", &items}} {
		if err := readRules(dir, table.name, table.out); err != nil {
			return nil, err
		}
	}
	rules := &AppearanceRules{}
	seen := make(map[string]bool)
	add := func(set *[]appearanceRule, rule appearanceRule) error {
		if !validRequest(rule.ID) || len(rule.ID) > 32 || rule.Name == "" || rule.Condition == "" || seen[rule.ID] {
			return fmt.Errorf("invalid profile appearance option %q", rule.ID)
		}
		seen[rule.ID] = true
		*set = append(*set, rule)
		return nil
	}
	for _, row := range home.Character.Frames {
		switch row.ID {
		case defaultProfileFrame, "campaign", "imperial":
		default:
			return nil, fmt.Errorf("unsupported profile frame %q", row.ID)
		}
		if err := add(&rules.frames, appearanceRule{ID: row.ID, Name: row.Name, Condition: row.Unlock}); err != nil {
			return nil, err
		}
	}
	if len(rules.frames) != 3 {
		return nil, fmt.Errorf("profile appearance expects the three defined avatar frames")
	}
	for _, row := range nobility.Regular {
		if row.Rank <= 0 {
			return nil, fmt.Errorf("invalid regular nobility rank %d", row.Rank)
		}
		condition := fmt.Sprintf("官爵达到第 %d 阶", row.Rank)
		if err := add(&rules.titles, appearanceRule{ID: row.ID, Name: row.Name, Condition: condition, rank: row.Rank}); err != nil {
			return nil, err
		}
	}
	metrics := make(map[string]string, len(nobility.Metrics))
	for _, row := range nobility.Metrics {
		metrics[row.ID] = row.Basis
	}
	for _, row := range nobility.Special {
		metric := metrics[row.Unlock.Metric]
		if metric == "" || row.Unlock.AtLeast <= 0 {
			return nil, fmt.Errorf("unknown honor condition for %s", row.ID)
		}
		condition := fmt.Sprintf("%s达到 %d 并获授爵位", metric, row.Unlock.AtLeast)
		if err := add(&rules.titles, appearanceRule{ID: row.ID, Name: row.Name, Condition: condition, source: "honor"}); err != nil {
			return nil, err
		}
	}
	for _, row := range items.Rows {
		if row.Kind != "title" {
			continue
		}
		condition := "领取开服充值榜对应名次奖励"
		if err := add(&rules.titles, appearanceRule{ID: row.ID, Name: row.Name, Condition: condition, source: "item"}); err != nil {
			return nil, err
		}
	}
	for _, row := range vip.Levels {
		if row.Unlocks.Title == "" {
			continue
		}
		if row.VIP <= 0 {
			return nil, fmt.Errorf("invalid VIP profile title level %d", row.VIP)
		}
		level := strconv.Itoa(row.VIP)
		if err := add(&rules.titles, appearanceRule{ID: "vip_" + level, Name: row.Unlocks.Title, Condition: "达到 VIP " + level, vip: row.VIP}); err != nil {
			return nil, err
		}
	}
	return rules, nil
}
