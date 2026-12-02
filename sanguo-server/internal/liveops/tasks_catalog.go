package liveops

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

type taskGoal struct {
	ID       string
	Name     string
	Label    string
	OpensDay int `json:"opens_day"`
	Metric   TaskMetric
	Target   int64
	Points   int
	Grants   []inventory.Delta
}

type taskPrize struct {
	Points    int
	Completed int
	Grants    []inventory.Delta
}

type taskRoute struct {
	To         TaskMetric
	Multiplier int64
}

type TaskRules struct {
	Timezone      string
	Daily         []taskGoal  `json:"daily_tasks"`
	Chests        []taskPrize `json:"daily_chests"`
	Opening       []taskGoal  `json:"opening_tasks"`
	Milestones    []taskPrize `json:"opening_milestones"`
	Achievements  []taskGoal
	OpeningWindow struct {
		UnlockDays int `json:"unlock_days"`
		EndDay     int `json:"end_exclusive_day"`
		Count      int `json:"event_count"`
	} `json:"opening_window"`
	Alternatives  map[TaskMetric][]TaskMetric                   `json:"metric_alternatives"`
	Weights       map[TaskMetric]map[TaskMetric]json.RawMessage `json:"weighted_metric_units"`
	OpeningRoutes map[TaskMetric]string                         `json:"opening_metric_permanent_route"`
	ChapterSize   int                                           `json:"-"`
	routes        map[TaskMetric][]taskRoute
	goals         map[string]taskGoal
	achievements  map[string]taskGoal
	dailyByMetric map[TaskMetric][]taskGoal
	openByMetric  map[TaskMetric][]taskGoal
	achByMetric   map[TaskMetric][]taskGoal
	gauge         map[TaskMetric]bool
	generals      map[string]bool
	stratagems    map[string]bool
	dots          redPointCatalog
}

func readTaskJSON[T any](dir, name string, out *T) error {
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err == nil {
		err = json.Unmarshal(raw, out)
	}
	if err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	return nil
}

func LoadTaskRules(dir string) (*TaskRules, error) {
	r := &TaskRules{
		routes: make(map[TaskMetric][]taskRoute), goals: make(map[string]taskGoal), achievements: make(map[string]taskGoal),
		dailyByMetric: make(map[TaskMetric][]taskGoal), gauge: make(map[TaskMetric]bool),
		openByMetric: make(map[TaskMetric][]taskGoal), achByMetric: make(map[TaskMetric][]taskGoal),
	}
	if err := readTaskJSON(dir, "tasks_rewards", r); err != nil {
		return nil, err
	}
	if r.Timezone != clock.Location().String() || len(r.Daily) != 10 || len(r.Chests) != 5 || r.OpeningWindow.Count != 100 ||
		len(r.Opening) != r.OpeningWindow.Count || len(r.Milestones) != 5 || len(r.Achievements) != 53 ||
		r.OpeningWindow.UnlockDays != 7 || r.OpeningWindow.EndDay != 15 {
		return nil, fmt.Errorf("invalid task configuration counts or calendar")
	}
	var pve struct {
		Main struct {
			Stages int `json:"stages_per_chapter"`
		} `json:"main_campaign"`
	}
	if err := readTaskJSON(dir, "pve_dungeons", &pve); err != nil {
		return nil, err
	}
	if pve.Main.Stages <= 0 {
		return nil, fmt.Errorf("tasks require campaign chapter size")
	}
	r.ChapterSize = pve.Main.Stages
	if err := r.index(); err != nil {
		return nil, err
	}
	var err error
	r.generals, err = taskConfigIDs(dir, "generals")
	if err != nil {
		return nil, err
	}
	r.stratagems, err = taskConfigIDs(dir, "stratagems")
	if err != nil {
		return nil, err
	}
	r.dots, err = loadRedPointCatalog(dir)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *TaskRules) index() error {
	points := 0
	seen := make(map[string]bool)
	for _, list := range [][]taskGoal{r.Daily, r.Opening, r.Achievements} {
		for _, g := range list {
			if g.ID == "" || g.Metric == "" || g.Target <= 0 || seen[g.ID] || !validTaskGrants(g.Grants) {
				return fmt.Errorf("invalid task goal %q", g.ID)
			}
			seen[g.ID] = true
			r.addRoute(g.Metric, g.Metric, 1)
		}
	}
	for _, g := range r.Daily {
		if g.Points <= 0 {
			return fmt.Errorf("invalid daily task points")
		}
		points += g.Points
		r.dailyByMetric[g.Metric] = append(r.dailyByMetric[g.Metric], g)
	}
	for _, g := range r.Opening {
		if g.OpensDay < 1 || g.OpensDay > r.OpeningWindow.UnlockDays || r.OpeningRoutes[g.Metric] == "" || len(g.Grants) == 0 {
			return fmt.Errorf("invalid opening goal route %q", g.ID)
		}
		r.goals[g.ID] = g
		r.openByMetric[g.Metric] = append(r.openByMetric[g.Metric], g)
	}
	for _, g := range r.Achievements {
		if len(g.Grants) == 0 {
			return fmt.Errorf("achievement %q has no rewards", g.ID)
		}
		r.achievements[g.ID] = g
		r.achByMetric[g.Metric] = append(r.achByMetric[g.Metric], g)
	}
	var gold int64
	last := 0
	for _, award := range r.Chests {
		if award.Points <= last || award.Points > points || len(award.Grants) == 0 || !validTaskGrants(award.Grants) {
			return fmt.Errorf("invalid daily chest threshold")
		}
		for _, g := range award.Grants {
			if g.Asset == "gold" {
				if g.Amount > 500-gold {
					return fmt.Errorf("daily task gold exceeds 500")
				}
				gold += g.Amount
			}
		}
		last = award.Points
	}
	if points != 100 || gold != 500 || last != points {
		return fmt.Errorf("invalid daily task production")
	}
	last = 0
	for _, award := range r.Milestones {
		if award.Completed <= last || award.Completed > len(r.Opening) || len(award.Grants) == 0 || !validTaskGrants(award.Grants) {
			return fmt.Errorf("invalid opening milestone")
		}
		last = award.Completed
	}
	if last != len(r.Opening) {
		return fmt.Errorf("missing final opening milestone")
	}
	for target, alternatives := range r.Alternatives {
		for _, source := range alternatives {
			multiplier := int64(1)
			if w := r.Weights[target][source]; len(w) > 0 && string(w) != "\"credited_quantity\"" {
				if err := json.Unmarshal(w, &multiplier); err != nil || multiplier < 1 {
					return fmt.Errorf("invalid weighted task metric %s/%s", target, source)
				}
			}
			r.addRoute(source, target, multiplier)
		}
	}
	aliases := map[TaskMetric]TaskMetric{
		"afk_claim": "afk_claims", "dungeon_clear": "dungeon_clears", "elite_clear": "elite_clears",
		"general_level_up": "general_level_ups", "equipment_upgrade": "equipment_upgrades",
		"barrack_upgrade": "barrack_upgrades", "meal_claim": "meal_claims", "formation_battle": "formation_battles",
		"earn_general_shards": "earned_general_shards",
	}
	for source, target := range aliases {
		r.addRoute(source, target, 1)
	}
	for _, metric := range []TaskMetric{"account_level", "main_stages", "chapters_cleared", "highest_general_level",
		"highest_skill_level", "tower_highest_floor", "owned_generals", "owned_stratagems", "equipped_slots"} {
		r.gauge[metric] = true
	}
	// Subject-based observations are counted once across receipts.
	for _, metric := range []TaskMetric{"first_obtain_general", "first_equip_stratagem_per_general", "observe_owned_stratagem", "city_hold_seconds", "first_equip_slot"} {
		if _, ok := r.routes[metric]; !ok {
			r.routes[metric] = nil
		}
	}
	return nil
}

func (r *TaskRules) addRoute(source, target TaskMetric, multiplier int64) {
	next := taskRoute{To: target, Multiplier: multiplier}
	if !slices.Contains(r.routes[source], next) {
		r.routes[source] = append(r.routes[source], next)
	}
}

func validTaskGrants(grants []inventory.Delta) bool {
	for _, row := range grants {
		if row.Asset == "" || row.Amount <= 0 {
			return false
		}
	}
	return true
}

func taskConfigIDs(dir, name string) (map[string]bool, error) {
	var rows []struct{ ID int }
	if err := readTaskJSON(dir, name, &rows); err != nil {
		return nil, err
	}
	valid := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.ID > 0 {
			valid[strconv.Itoa(row.ID)] = true
		}
	}
	if len(valid) == 0 {
		return nil, fmt.Errorf("empty %s IDs for task events", name)
	}
	return valid, nil
}
