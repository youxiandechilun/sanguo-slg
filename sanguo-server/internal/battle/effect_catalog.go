package battle

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
)

type abilityParameter struct {
	Unit     string
	Lv1, Max float64
}
type abilityRule struct {
	Event, Target, Effect string
	Parameters            map[string]abilityParameter
}
type heroAbility struct {
	ID            int
	Name, Quality string
	PassiveName   string  `json:"passive_name"`
	UltName       string  `json:"ult_name"`
	WeaponName    string  `json:"weapon_name"`
	UltLow        float64 `json:"ult_ratio_lv1"`
	UltMax        float64 `json:"ult_ratio_max"`
}
type heroBinding struct {
	GeneralID                 int `json:"general_id"`
	Passive, Ultimate, Weapon string
}
type scrollAbility struct {
	ID       int
	Name     string
	MaxLevel int `json:"max_level"`
	Rules    []abilityRule
}
type statusDefinition struct {
	ID, Kind, Name, Refresh string
	Dispellable             bool
	Limit                   int  `json:"max_stacks"`
	BlockedByArmor          bool `json:"blocked_by_bati"`
}
type terrainTactic struct {
	ID         string
	FireBPS    int `json:"battle_hp_loss_per_second_bp"`
	DefBP      int `json:"defense_modifier_bp"`
	AtkBP      int `json:"attack_modifier_bp"`
	SpeedBP    int `json:"attack_speed_modifier_bp"`
	PenResBP   int `json:"armor_resist_modifier_bp"`
	FinalBP    int `json:"final_dr_modifier_bp"`
	AmbushRage int `json:"initial_rage"`
	PanicSec   int `json:"panic_seconds"`
	PanicDefBP int `json:"panic_defense_modifier_bp"`
	FireModBP  int `json:"fire_damage_modifier_bp"`
	MarchBP    int `json:"march_speed_modifier_bp"`
}

type RuleSet struct {
	Loop       LoopRules
	heroes     map[int]heroAbility
	binds      map[int]heroBinding
	profiles   map[string][]abilityRule
	scrolls    map[int]scrollAbility
	statuses   map[string]statusDefinition
	weaponRank map[string]int
	weaponCap  map[string]int
	bounds     [2]float64
	terrain    map[string]terrainTactic
	statusText map[string]*statusReplayText
}

func readRuleFile(dir, file string, dst any) error {
	b, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("decode %s: %w", file, err)
	}
	return nil
}
func LoadRules(dir string) (*RuleSet, error) {
	lr, err := LoadLoopRules(dir)
	if err != nil {
		return nil, err
	}
	r := &RuleSet{Loop: lr, heroes: make(map[int]heroAbility), binds: make(map[int]heroBinding), scrolls: make(map[int]scrollAbility), statuses: make(map[string]statusDefinition), terrain: make(map[string]terrainTactic)}
	var skills struct {
		Profiles   map[string][]abilityRule
		Bindings   []heroBinding
		WeaponRank map[string]int `json:"weapon_trait_rank"`
	}
	var heroGrowth struct {
		Artifacts struct {
			ExclusiveCaps map[string]int `json:"exclusive_caps"`
		}
	}
	var combat struct {
		Statuses  []statusDefinition
		Bounds    [2]float64        `json:"status_apply_clamp"`
		Selectors map[string]string `json:"target_selectors"`
		Events    map[string]string `json:"trigger_events"`
	}
	var heroes []heroAbility
	var scrolls []scrollAbility
	var world struct{ Tactics []terrainTactic }
	for _, in := range []struct {
		file string
		to   any
	}{{"generals.json", &heroes}, {"general_skills.json", &skills}, {"hero_growth.json", &heroGrowth},
		{"stratagems.json", &scrolls}, {"combat_rules.json", &combat}, {"sandtable_rules.json", &world}} {
		if err := readRuleFile(dir, in.file, in.to); err != nil {
			return nil, err
		}
	}
	r.profiles, r.weaponRank, r.bounds = skills.Profiles, skills.WeaponRank, combat.Bounds
	r.weaponCap = heroGrowth.Artifacts.ExclusiveCaps
	if r.bounds[0] < 0 || r.bounds[1] > 1 || r.bounds[0] >= r.bounds[1] {
		return nil, fmt.Errorf("invalid status probability limits")
	}
	for _, s := range combat.Statuses {
		if s.ID == "" || s.Limit < 1 || r.statuses[s.ID].ID != "" {
			return nil, fmt.Errorf("invalid status %s", s.ID)
		}
		r.statuses[s.ID] = s
	}
	for i := 1; i <= 14; i++ {
		id := fmt.Sprintf("S%02d", i)
		if _, ok := r.statuses[id]; !ok {
			return nil, fmt.Errorf("missing status %s", id)
		}
	}
	for _, t := range world.Tactics {
		r.terrain[t.ID] = t
	}
	for _, id := range []string{"fire", "flood", "cut_supply", "ambush"} {
		if _, ok := r.terrain[id]; !ok {
			return nil, fmt.Errorf("missing terrain tactic %s", id)
		}
	}
	for _, h := range heroes {
		if h.ID <= 0 || h.UltLow <= 0 || h.UltMax < h.UltLow || r.heroes[h.ID].ID != 0 {
			return nil, fmt.Errorf("invalid general %d", h.ID)
		}
		r.heroes[h.ID] = h
	}
	for _, b := range skills.Bindings {
		h, ok := r.heroes[b.GeneralID]
		if !ok || r.binds[b.GeneralID].GeneralID != 0 {
			return nil, fmt.Errorf("invalid general binding %d", b.GeneralID)
		}
		for _, ref := range []string{b.Passive, b.Ultimate} {
			if len(r.profiles[ref]) == 0 {
				return nil, fmt.Errorf("missing profile %s", ref)
			}
		}
		if b.Weapon != "" {
			if len(r.profiles[b.Weapon]) == 0 {
				return nil, fmt.Errorf("missing weapon %s", b.Weapon)
			}
			if rank := r.weaponRank[h.Quality]; rank <= 0 || rank > r.weaponCap[h.Quality] {
				return nil, fmt.Errorf("invalid exclusive weapon limits for quality %s", h.Quality)
			}
		}
		r.binds[b.GeneralID] = b
	}
	if len(r.heroes) != len(r.binds) || len(r.heroes) == 0 {
		return nil, fmt.Errorf("incomplete general bindings")
	}
	check := func(key string, rows []abilityRule) error {
		for _, row := range rows {
			if row.Effect == "" || combat.Events[row.Event] == "" || combat.Selectors[row.Target] == "" {
				return fmt.Errorf("%s: invalid event/target/effect %s/%s/%s", key, row.Event, row.Target, row.Effect)
			}
			if !supportsRule(key, row) {
				return fmt.Errorf("%s: no executor for %s/%s", key, row.Event, row.Effect)
			}
			for k, p := range row.Parameters {
				if !slices.Contains([]string{"ticks", "count", "ratio", "rage", "distance", "hp", "hours"}, p.Unit) || p.Lv1 < 0 || p.Max < 0 {
					return fmt.Errorf("%s: invalid parameter %s", key, k)
				}
			}
		}
		return nil
	}
	for key, rows := range r.profiles {
		if err := check(key, rows); err != nil {
			return nil, err
		}
	}
	for _, s := range scrolls {
		if s.ID <= 0 || s.MaxLevel != 10 || len(s.Rules) == 0 || r.scrolls[s.ID].ID != 0 {
			return nil, fmt.Errorf("invalid stratagem %d", s.ID)
		}
		if err := check(fmt.Sprintf("s.%d", s.ID), s.Rules); err != nil {
			return nil, err
		}
		r.scrolls[s.ID] = s
	}
	r.prepareStatusText()
	return r, nil
}
func (r *RuleSet) ValidateSquad(u SquadUnit) error {
	h, ok := r.heroes[u.GeneralID]
	if !ok {
		return fmt.Errorf("unknown general %d", u.GeneralID)
	}
	if u.UltLevel < 0 || u.UltLevel > 15 || u.PassiveLevel < 0 || u.PassiveLevel > 15 || u.StratagemLevel < 0 || u.StratagemLevel > 10 {
		return fmt.Errorf("invalid skill level for general %d", h.ID)
	}
	if u.WeaponRank < 0 || u.WeaponRank > r.weaponCap[h.Quality] {
		return fmt.Errorf("invalid exclusive weapon level for general %d", h.ID)
	}
	if u.StratagemID != 0 {
		if _, ok := r.scrolls[u.StratagemID]; !ok {
			return fmt.Errorf("unknown stratagem %d", u.StratagemID)
		}
	}
	b := r.binds[h.ID]
	refs := []string{b.Passive, b.Ultimate}
	if b.Weapon != "" && u.WeaponRank >= r.weaponRank[h.Quality] {
		refs = append(refs, b.Weapon)
	}
	for _, ref := range refs {
		for _, rule := range r.profiles[ref] {
			if !supportsRule(ref, rule) {
				return fmt.Errorf("general %d: unsupported effect %s/%s", u.GeneralID, ref, rule.Effect)
			}
		}
	}
	if sc, ok := r.scrolls[u.StratagemID]; ok {
		for _, rule := range sc.Rules {
			if !supportsRule(fmt.Sprintf("s.%d", sc.ID), rule) {
				return fmt.Errorf("stratagem %d: unsupported effect %s", sc.ID, rule.Effect)
			}
		}
	}
	return nil
}

type equippedRule struct {
	abilityRule
	profile, label string
	level, limit   int
	triggerKey     string
	hitCountKey    string
	apply          func(effectUse)
}

func (r equippedRule) val(key string) float64 {
	p, ok := r.Parameters[key]
	if !ok {
		return 0
	}
	f := 0.
	if r.limit > 1 {
		f = float64(max(1, r.level)-1) / float64(r.limit-1)
	}
	v := p.Lv1 + (p.Max-p.Lv1)*f
	if p.Unit != "ratio" {
		return math.Round(v)
	}
	return v
}
func (r *RuleSet) equipped(u SquadUnit) []equippedRule {
	b := r.binds[u.GeneralID]
	h := r.heroes[u.GeneralID]
	var out []equippedRule
	add := func(key, label string, level, maxLevel int, rs []abilityRule) {
		for _, rule := range rs {
			bound := equippedRule{abilityRule: rule, profile: key, label: label, level: level, limit: maxLevel,
				triggerKey: key + "/" + rule.Event + "/" + rule.Effect,
				apply:      uniqueEffects[key+":"+rule.Effect]}
			if bound.apply == nil {
				bound.apply = uniqueEffects[rule.Effect]
			}
			if rule.Event == "own_basic_hit" && bound.val("hits") > 1 {
				bound.hitCountKey = bound.triggerKey + ".hits"
			}
			out = append(out, bound)
		}
	}
	add(b.Passive, h.PassiveName, u.PassiveLevel, 15, r.profiles[b.Passive])
	add(b.Ultimate, h.UltName, u.UltLevel, 15, r.profiles[b.Ultimate])
	if b.Weapon != "" && u.WeaponRank >= r.weaponRank[h.Quality] {
		add(b.Weapon, h.WeaponName, 1, 1, r.profiles[b.Weapon])
	}
	if s, ok := r.scrolls[u.StratagemID]; ok {
		add(fmt.Sprintf("s.%d", s.ID), s.Name, u.StratagemLevel, 10, s.Rules)
	}
	return out
}
