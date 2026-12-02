package pve

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamedata"
)

type campaignStage struct {
	ID        int               `json:"id"`
	Chapter   int               `json:"chapter_id"`
	Ordinal   int               `json:"ordinal"`
	Name      string            `json:"name"`
	Terrain   string            `json:"terrain"`
	Encounter string            `json:"encounter_id"`
	Mechanic  string            `json:"mechanic_id"`
	Commander int               `json:"commander_general_id"`
	Recommend int64             `json:"rec_power"`
	Budget    float64           `json:"budget_multiplier"`
	First     []inventory.Delta `json:"first_clear"`
	Repeat    []inventory.Delta `json:"repeat"`
}

type campaignChapter struct {
	ID       int
	Name     string
	Location string
}

type campaignTable struct {
	Troops   []battle.TroopType
	Slots    []int `json:"grid_slots"`
	Generals []int `json:"general_ids"`
	ID       string
}

type campaignScaling struct {
	Budget struct {
		HP  float64 `json:"hp_per_power"`
		ATK float64 `json:"atk_per_power"`
		DEF float64 `json:"def_per_power"`
	} `json:"budget_by_stat"`
	Troop map[battle.TroopType][3]float64 `json:"scale_by_troop"`
}

type campaignTables struct {
	Chapters   []campaignChapter
	Encounters []campaignTable
	Mechanics  []struct{ ID string }
	Stages     []campaignStage
	Scaling    campaignScaling `json:"power_scaling"`
	generals   map[int]gamedata.GeneralCfg
	templates  map[string]campaignTable
}

type campaignMainRules struct {
	Chapters         int
	StagesPerChapter int   `json:"stages_per_chapter"`
	TotalStages      int   `json:"total_stages"`
	Stamina          int64 `json:"stamina_per_stage"`
	FirstStamina     int64 `json:"first_clear_stamina"`
	FailedStamina    int64 `json:"failed_attempt_stamina"`
	RepeatExperience int64 `json:"repeat_exp_per_stamina"`
	SweepStars       int   `json:"sweep_stars"`
	Stars            struct{ One, Two, Three string }
	Tutorial         struct {
		Stage     int      `json:"stage_id"`
		Mechanic  string   `json:"mechanic_id"`
		Stratagem int      `json:"stratagem_id"`
		Level     int      `json:"level"`
		Actions   []string `json:"action_options"`
	} `json:"tutorial_loan"`
}

type campaignHome struct {
	Tutorial []struct {
		ID     string
		Action string
	} `json:"ftue"`
	Features struct {
		AFK struct {
			ClearStage int `json:"clear_stage"`
		}
	} `json:"feature_gates"`
}

func loadCampaignTables(dir string) (*campaignTables, error) {
	var c campaignTables
	if err := readRoutineJSON(dir, "campaign", &c); err != nil {
		return nil, err
	}
	var generals []gamedata.GeneralCfg
	if err := readRoutineJSON(dir, "generals", &generals); err != nil {
		return nil, err
	}
	c.generals = make(map[int]gamedata.GeneralCfg, len(generals))
	c.templates = make(map[string]campaignTable, len(c.Encounters))
	for _, g := range generals {
		c.generals[g.ID] = g
	}
	for _, row := range c.Encounters {
		if row.ID == "" || c.templates[row.ID].ID != "" || len(row.Slots) == 0 || len(row.Slots) > 6 ||
			len(row.Slots) != len(row.Generals) || len(row.Slots) != len(row.Troops) {
			return nil, fmt.Errorf("invalid campaign encounter %q", row.ID)
		}
		var occupied [12]bool
		for i, slot := range row.Slots {
			factor, ok := c.Scaling.Troop[row.Troops[i]]
			if slot < 0 || slot >= len(occupied) || occupied[slot] || c.generals[row.Generals[i]].ID == 0 ||
				!ok || factor[0] <= 0 || factor[1] <= 0 || factor[2] <= 0 {
				return nil, fmt.Errorf("invalid campaign encounter %q slot %d", row.ID, slot)
			}
			occupied[slot] = true
		}
		c.templates[row.ID] = row
	}
	if c.Scaling.Budget.HP <= 0 || c.Scaling.Budget.ATK <= 0 || c.Scaling.Budget.DEF <= 0 {
		return nil, fmt.Errorf("campaign budget coefficients must be positive")
	}
	return &c, nil
}

func (c *campaignTables) npcs(id string, chapter, commander int, nominal int64, multiplier float64, weighted bool) ([]NPC, error) {
	t, ok := c.templates[id]
	if !ok || chapter <= 0 || nominal <= 0 || multiplier <= 0 {
		return nil, ErrInvalid
	}
	divisor := len(t.Slots)
	if weighted {
		divisor++
	}
	cost := float64(nominal) * multiplier / float64(divisor)
	out := make([]NPC, len(t.Slots))
	for i, slot := range t.Slots {
		general := c.generals[t.Generals[i]]
		troop := t.Troops[i]
		last := i == len(t.Slots)-1
		power := cost
		if last && weighted {
			power *= 2
			if commander != 0 {
				general = c.generals[commander]
				troop = battle.TroopType(general.Troop)
			}
		}
		factor, ok := c.Scaling.Troop[troop]
		if !ok || general.ID == 0 {
			return nil, ErrInvalid
		}
		budget := c.Scaling.Budget
		stats := battle.StatBlock{
			battle.StatHP:      max(1, math.Round(power*budget.HP*factor[0])),
			battle.StatATK:     max(1, math.Round(power*budget.ATK*factor[1])),
			battle.StatDEF:     max(1, math.Round(power*budget.DEF*factor[2])),
			battle.StatSPD:     general.BaseSPD,
			battle.StatCritDmg: 1.5,
		}
		if stats[battle.StatHP] >= float64(math.MaxInt64) || stats[battle.StatATK] >= float64(math.MaxInt64) ||
			stats[battle.StatDEF] >= float64(math.MaxInt64) {
			return nil, fmt.Errorf("campaign NPC attributes overflow: %w", ErrInvalid)
		}
		// Campaign power_scaling.boss_display fixes skill level progression per chapter.
		skill := min(15, 1+(chapter-1)/3)
		out[i] = NPC{GeneralID: general.ID, Level: skill, Row: slot / 4, Col: slot % 4, Troop: troop,
			Commander: last && weighted, PassiveLevel: skill, UltimateLevel: skill, Stats: stats}
	}
	return out, nil
}

var (
	campaignTwoStars   = regexp.MustCompile(`^win_and_casualties_le_([0-9]+)$`)
	campaignThreeStars = regexp.MustCompile(`^win_and_zero_casualties_and_time_le_([0-9]+)s$`)
	campaignTrialID    = regexp.MustCompile(`[0-9]+`)
)

func campaignRuleNumber(pattern *regexp.Regexp, text string) (int, error) {
	match := pattern.FindStringSubmatch(text)
	if len(match) != 2 {
		return 0, fmt.Errorf("unsupported campaign condition %q", text)
	}
	value, err := strconv.Atoi(match[1])
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid campaign condition %q", text)
	}
	return value, nil
}

func campaignTrialSetup(dir string, tables *campaignTables, home campaignHome, stagesPerChapter int) ([]battle.SquadUnit, int, error) {
	var ids []string
	for _, step := range home.Tutorial {
		if step.ID == "trial" {
			ids = campaignTrialID.FindAllString(step.Action, -1)
			break
		}
	}
	if len(ids) != 2 {
		return nil, 0, fmt.Errorf("account_home trial needs two loan generals")
	}
	stage := 0
	for _, row := range tables.Chapters {
		if strings.Contains(row.Location, "虎牢关") {
			stage = row.ID * stagesPerChapter
			break
		}
	}
	if stage < 1 || stage > len(tables.Stages) {
		return nil, 0, fmt.Errorf("missing Hulao campaign chapter")
	}
	var growthData struct {
		Artifacts struct {
			Caps map[string]int `json:"exclusive_caps"`
		}
	}
	if err := readRoutineJSON(dir, "hero_growth", &growthData); err != nil {
		return nil, 0, err
	}
	var upgrade struct {
		Modules []struct {
			ID      int `json:"module_id"`
			MaxRank int `json:"max_rank"`
		}
	}
	if err := readRoutineJSON(dir, "growth_upgrades", &upgrade); err != nil {
		return nil, 0, err
	}
	var passive, ultimate int
	for _, row := range upgrade.Modules {
		switch row.ID {
		case 3:
			passive = row.MaxRank
		case 4:
			ultimate = row.MaxRank
		}
	}
	if passive <= 0 || ultimate <= 0 {
		return nil, 0, fmt.Errorf("missing trial skill caps")
	}
	formation := growth.Formation{Side: 0, Heroes: make([]growth.Hero, 0, len(ids))}
	account := growth.Account{OwnedStars: make(map[int]int)}
	for i, raw := range ids {
		id, err := strconv.Atoi(raw)
		if err != nil {
			return nil, 0, err
		}
		g := tables.generals[id]
		weapon := growthData.Artifacts.Caps[g.Quality]
		if g.ID == 0 || weapon == 0 {
			return nil, 0, fmt.Errorf("invalid trial general %d", id)
		}
		if i == 0 {
			formation.CommanderGeneralID = id
		}
		account.Level = max(account.Level, g.MaxLevel)
		account.OwnedStars[id] = 1
		formation.Heroes = append(formation.Heroes, growth.Hero{UnitID: "trial-" + raw, GeneralID: id,
			Slot: 4 + i, Level: g.MaxLevel, Stars: 1, Awakening: g.MaxCultivation, PassiveLevel: passive, UltimateLevel: ultimate,
			WeaponForm: "exclusive", WeaponRank: weapon})
	}
	baker, err := growth.Load(dir)
	if err != nil {
		return nil, 0, err
	}
	units, err := baker.BakeTeam(account, formation)
	return units, stage, err
}
