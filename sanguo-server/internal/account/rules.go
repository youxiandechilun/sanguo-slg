package account

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type grant struct {
	ItemID   string `json:"item_id"`
	Quantity int64  `json:"quantity"`
}

type characterRules struct {
	RolesPerOrigin int     `json:"roles_per_origin_server"`
	Level          int     `json:"start_level"`
	Clears         int     `json:"start_main_clears"`
	StartGrants    []grant `json:"start_grants"`
	NameChars      [2]int  `json:"name_chars"`
	Avatar         string  `json:"default_avatar"`
	RenameCost     grant   `json:"rename_cost"`
}

type featureGate struct {
	Level         int    `json:"level"`
	Stage         int    `json:"clear_stage"`
	Campaign      int    `json:"campaign_clear"`
	Chapter       int    `json:"complete_chapter"`
	LevelRef      string `json:"level_ref"`
	OpenDayRef    string `json:"open_day_ref"`
	RequireLegion bool   `json:"require_legion"`
	RequireEvent  bool   `json:"require_event_open"`
	ShowOnce      bool   `json:"show_once"`
	day           int
}

type buildingRule struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Level        int      `json:"min_level"`
	Stage        int      `json:"clear_stage"`
	Destinations []string `json:"destinations"`
}

type tutorialRule struct {
	ID      string `json:"id"`
	After   string `json:"after"`
	Trigger string `json:"trigger"`
}

type staminaRules struct {
	BaseCap     int64       `json:"base_cap"`
	MaxCap      int64       `json:"max_cap"`
	RegenMinute int         `json:"regen_minutes_per_point"`
	MealBonus   []int64     `json:"daily_meal_bonus"`
	MealTimes   [][2]string `json:"meal_times"`
	BuyAmount   int64       `json:"buy_amount"`
	BuyGold     []int64     `json:"buy_gold_tiers"`
	Tail        string      `json:"purchase_tail"`
	CapGrowth   struct {
		Levels int   `json:"levels_per_step"`
		Points int64 `json:"points_per_step"`
	} `json:"cap_growth"`
}

type pveGate struct {
	Level int `json:"unlock_acc_lv"`
	Day   int `json:"unlock_day"`
}

type pveRules struct {
	Stamina       staminaRules `json:"stamina"`
	LevelExpenses []int64      `json:"account_exp_to_next"`
	Main          struct {
		StagesPerChapter int   `json:"stages_per_chapter"`
		TotalStages      int   `json:"total_stages"`
		FirstStamina     int64 `json:"first_clear_stamina"`
		RepeatStamina    int64 `json:"stamina_per_stage"`
		RepeatExperience int64 `json:"repeat_exp_per_stamina"`
		TutorialLoan     struct {
			Stage int `json:"stage_id"`
		} `json:"tutorial_loan"`
	} `json:"main_campaign"`
	Elite struct {
		Stamina    int64 `json:"stamina_per_challenge"`
		Experience int64 `json:"exp_per_stamina"`
	} `json:"elite_campaign"`
	DemonBoss pveGate `json:"demon_boss"`
	BaguaMaze pveGate `json:"bagua_maze"`
}

type Rules struct {
	character    characterRules
	buildings    []buildingRule
	features     map[string]featureGate
	tutorials    []tutorialRule
	pve          pveRules
	thresholds   []int64 // Index 0 represents level 1.
	mealWindows  [][2]time.Duration
	vipBuys      []int
	startGrants  []inventory.Delta
	deployTarget int
	homeTarget   int
	cityTarget   int
}

func readRules(dir, name string, output any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err == nil {
		err = json.Unmarshal(b, output)
	}
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	return nil
}

func LoadRules(dir string) (*Rules, error) {
	var home struct {
		Clock struct {
			Timezone string `json:"timezone"`
		} `json:"clock"`
		Character characterRules         `json:"character"`
		Buildings []buildingRule         `json:"home"`
		Features  map[string]featureGate `json:"feature_gates"`
		Tutorials []tutorialRule         `json:"ftue"`
	}
	if err := readRules(dir, "account_home.json", &home); err != nil {
		return nil, err
	}
	var pve pveRules
	if err := readRules(dir, "pve_dungeons.json", &pve); err != nil {
		return nil, err
	}
	var pvp struct {
		Arena struct {
			Level int `json:"unlock_level"`
		} `json:"arena"`
	}
	if err := readRules(dir, "pvp_seasons.json", &pvp); err != nil {
		return nil, err
	}
	var vip struct {
		Levels []struct {
			Level       int `json:"vip"`
			StaminaBuys int `json:"stamina_buys"`
		} `json:"vip_levels"`
	}
	if err := readRules(dir, "vip_commercial.json", &vip); err != nil {
		return nil, err
	}
	r := &Rules{character: home.Character, buildings: home.Buildings, features: home.Features, tutorials: home.Tutorials, pve: pve}
	if home.Clock.Timezone != clock.Location().String() {
		return nil, fmt.Errorf("account_home.json: unsupported business timezone %q", home.Clock.Timezone)
	}
	if home.Character.RenameCost.ItemID != "rename_card" || home.Character.RenameCost.Quantity != 1 {
		return nil, fmt.Errorf("account_home.json: invalid role rename cost")
	}
	for key, gate := range r.features {
		switch gate.LevelRef {
		case "":
		case "pvp_seasons.arena.unlock_level":
			gate.Level = pvp.Arena.Level
		case "pve_dungeons.demon_boss.unlock_acc_lv":
			gate.Level = pve.DemonBoss.Level
		case "pve_dungeons.bagua_maze.unlock_acc_lv":
			gate.Level = pve.BaguaMaze.Level
		default:
			return nil, fmt.Errorf("account_home.json: unsupported level reference %q", gate.LevelRef)
		}
		switch gate.OpenDayRef {
		case "", "growth_system.modules.unlock_day": // Individual growth modules enforce their own opening days.
		case "pve_dungeons.demon_boss.unlock_day":
			gate.day = pve.DemonBoss.Day
		case "pve_dungeons.bagua_maze.unlock_day":
			gate.day = pve.BaguaMaze.Day
		default:
			return nil, fmt.Errorf("account_home.json: unsupported opening day reference %q", gate.OpenDayRef)
		}
		r.features[key] = gate
	}
	for index, row := range vip.Levels {
		if row.Level != index || row.StaminaBuys <= 0 {
			return nil, fmt.Errorf("vip_commercial.json: invalid stamina tier %d", index)
		}
		r.vipBuys = append(r.vipBuys, row.StaminaBuys)
	}
	return r, r.prepare()
}

func (r *Rules) prepare() error {
	s := r.pve.Stamina
	if len(r.pve.LevelExpenses) != 199 || r.character.Level < 1 || r.character.Level > 200 ||
		r.character.RolesPerOrigin != 1 || r.character.NameChars[0] < 1 || r.character.NameChars[1] < r.character.NameChars[0] ||
		len(r.buildings) != 8 || len(r.vipBuys) != 19 || r.pve.Main.StagesPerChapter <= 0 || r.pve.Main.TotalStages <= 0 ||
		r.pve.Main.RepeatStamina <= 0 || r.pve.Main.RepeatExperience <= 0 || r.pve.Elite.Stamina <= 0 || r.pve.Elite.Experience <= 0 ||
		r.pve.Main.TutorialLoan.Stage <= 0 || s.CapGrowth.Levels <= 0 || s.CapGrowth.Points <= 0 ||
		s.BaseCap <= 0 || s.MaxCap < s.BaseCap || s.RegenMinute <= 0 || s.BuyAmount <= 0 ||
		len(s.BuyGold) == 0 || s.Tail != "repeat_last" ||
		len(s.MealTimes) == 0 || len(s.MealTimes) > 8 || len(s.MealTimes) != len(s.MealBonus) {
		return fmt.Errorf("invalid account, stamina or progression configuration")
	}
	r.thresholds = make([]int64, len(r.pve.LevelExpenses)+1)
	for i, cost := range r.pve.LevelExpenses {
		if cost <= 0 || cost > math.MaxInt64-r.thresholds[i] {
			return fmt.Errorf("invalid account experience threshold at level %d", i+1)
		}
		r.thresholds[i+1] = r.thresholds[i] + cost
	}
	for _, cost := range s.BuyGold {
		if cost <= 0 {
			return fmt.Errorf("invalid stamina price")
		}
	}
	for i, window := range s.MealTimes {
		start, err := parseMealTime(window[0])
		if err != nil {
			return err
		}
		end, err := parseMealTime(window[1])
		if err != nil || end <= start || s.MealBonus[i] <= 0 {
			return fmt.Errorf("invalid meal window %d", i)
		}
		r.mealWindows = append(r.mealWindows, [2]time.Duration{start, end})
	}
	for _, g := range r.character.StartGrants {
		if g.ItemID == "" || g.Quantity <= 0 {
			return fmt.Errorf("invalid starting grant")
		}
		r.startGrants = append(r.startGrants, inventory.Delta{Asset: g.ItemID, Amount: g.Quantity})
	}
	expected := [...]string{"trial", "first_draw", "deploy", "ten_draw", "terrain", "home", "city"}
	if len(r.tutorials) != len(expected) {
		return fmt.Errorf("invalid tutorial sequence")
	}
	for i, step := range r.tutorials {
		if step.ID != expected[i] || (i == 0 && step.After != "") || (i > 0 && step.After != expected[i-1]) {
			return fmt.Errorf("invalid tutorial sequence at %q", step.ID)
		}
	}
	var err error
	if r.deployTarget, err = tutorialNumber(r.tutorials[3].Trigger, "main_stage_", "_clear"); err != nil {
		return err
	}
	if stage, err := tutorialNumber(r.tutorials[4].Trigger, "main_stage_", "_enter"); err != nil || stage != r.pve.Main.TutorialLoan.Stage {
		return fmt.Errorf("terrain tutorial stage does not match the campaign")
	}
	if r.homeTarget, err = tutorialNumber(r.tutorials[5].Trigger, "main_stage_", "_clear"); err != nil {
		return err
	}
	if r.cityTarget, err = tutorialNumber(r.tutorials[6].Trigger, "account_level_", ""); err != nil {
		return err
	}
	return nil
}

func tutorialNumber(trigger, prefix, suffix string) (int, error) {
	withoutPrefix, ok := strings.CutPrefix(trigger, prefix)
	number, okSuffix := strings.CutSuffix(withoutPrefix, suffix)
	value, err := strconv.Atoi(number)
	if !ok || !okSuffix || err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid tutorial trigger %q", trigger)
	}
	return value, nil
}

func parseMealTime(value string) (time.Duration, error) {
	t, err := time.Parse("15:04", value)
	if err != nil {
		return 0, fmt.Errorf("invalid meal time %q: %w", value, err)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute, nil
}

func (r *Rules) nickname(raw string) (nickname, key string, err error) {
	nickname = strings.TrimSpace(raw)
	key = norm.NFC.String(cases.Fold().String(strings.TrimSpace(width.Fold.String(nickname))))
	n := utf8.RuneCountInString(key)
	if !utf8.ValidString(nickname) || n < r.character.NameChars[0] || n > r.character.NameChars[1] {
		return "", "", ErrInvalid
	}
	for _, rn := range nickname {
		if unicode.IsControl(rn) || unicode.In(rn, unicode.Cf) {
			return "", "", ErrInvalid
		}
	}
	return nickname, key, nil
}

func (r *Rules) addExperience(progress *State, value int64) {
	maximum := r.thresholds[len(r.thresholds)-1]
	if value > maximum-progress.Experience {
		progress.Experience = maximum
	} else {
		progress.Experience += value
	}
	progress.Level = sort.Search(len(r.thresholds), func(i int) bool { return r.thresholds[i] > progress.Experience })
}

func (r *Rules) staminaCap(level int, bonus int64) int64 {
	s := r.pve.Stamina
	return min(s.MaxCap, s.BaseCap+int64(level/s.CapGrowth.Levels)*s.CapGrowth.Points) + bonus
}

func (r *Rules) staminaPrice(purchases int, vip int) (int64, bool) {
	if vip < 0 || vip >= len(r.vipBuys) || purchases < 0 || purchases >= r.vipBuys[vip] {
		return 0, false
	}
	return r.pve.Stamina.BuyGold[min(len(r.pve.Stamina.BuyGold)-1, purchases)], true
}

func businessDay(t time.Time) int {
	y, m, d := t.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func openingDay(openedAt, now time.Time) int {
	if openedAt.IsZero() || now.Before(openedAt) {
		return 0
	}
	y1, m1, d1 := openedAt.In(clock.Location()).Date()
	y2, m2, d2 := now.In(clock.Location()).Date()
	first := time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)
	today := time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)
	return int((today.Unix()-first.Unix())/86400) + 1
}
