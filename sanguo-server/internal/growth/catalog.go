package growth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"sanguo-server/internal/battle"
)

type values map[string]float64
type general struct {
	ID                   int
	Name, Quality, Troop string
	Aptitude             int
	HP                   float64 `json:"base_hp"`
	ATK                  float64 `json:"base_atk"`
	DEF                  float64 `json:"base_def"`
	SPD                  float64 `json:"base_spd"`
}
type quality struct {
	Native int       `json:"native_aptitude"`
	Step   values    `json:"first_level_step"`
	Awaken []float64 `json:"awakening_multipliers"`
}
type heroRules struct {
	Qualities map[string]quality
	Troops    map[string]values `json:"troop_level_factors"`
	Level     struct {
		Scale float64   `json:"curve_scale"`
		Curve []float64 `json:"level_curve_millionths"`
	}
	Stars struct {
		Rows []struct {
			Star  int
			Base  int `json:"personal_base_bp"`
			Skill int `json:"skill_damage_bp"`
		} `json:"rank_rows"`
	}
	Divine struct {
		Rows []struct {
			Min       int `json:"hero_level_min"`
			Bonus     int `json:"added_stat_bp"`
			Milestone values
		}
	}
	Artifacts struct {
		GenericCap int `json:"generic_cap"`
		Shapes     []struct {
			ID     string
			Unique values `json:"max_unique"`
		} `json:"generic_shapes"`
		Caps map[string]int `json:"exclusive_caps"`
	}
	Bonds struct {
		Profiles  map[string]map[string][]float64 `json:"profiles_bp"`
		Caps      values                          `json:"personal_cap_bp"`
		Variants  map[string][]int                `json:"subject_variants"`
		Relations []struct {
			Profile  string
			Subjects []string
		}
	}
}
type lordSlot struct {
	ID        string
	Primary   string `json:"primary_stat"`
	Secondary string `json:"refine_stat"`
	Min       int    `json:"account_level_min"`
	Stage     int    `json:"stage_first_clear"`
}
type choice struct {
	ID, Stat string
	BP       int `json:"bp_per_level"`
}
type lordRules struct {
	Equipment struct {
		Slots []lordSlot
		Stats struct {
			Base    int `json:"base_primary_bp"`
			Enhance int `json:"primary_per_enhance_bp"`
			Refine  int `json:"secondary_per_refine_bp"`
		} `json:"slot_stats"`
		Gem         struct{ Choices []choice }
		Inscription struct{ Scripts []choice }
	}
	Banner struct {
		Stages []struct {
			Stars int
			Stats values `json:"army_bonus_bp"`
		}
	}
	Soul struct {
		Curve struct {
			Levels []struct {
				Level int
				Stats values `json:"army_bonus_bp"`
			}
		} `json:"level_curve"`
	}
}
type entityEffects struct {
	ID      string
	Effects map[string]struct {
		Base float64 `json:"base_ppm"`
		Step float64 `json:"per_level_ppm"`
	}
}
type collectionRules struct {
	Collections map[string]struct{ Entries []entityEffects }
}
type details struct {
	Equipment struct {
		Slots     map[string]values
		Qualities []string
		Factors   []float64   `json:"base_factors"`
		HP        []float64   `json:"set_hp_2pc"`
		ATK       []float64   `json:"set_atk_4pc"`
		Mythic    values      `json:"mythic_4pc"`
		Resonance [][]float64 `json:"refine_milestones"`
	}
	Affix struct {
		Factors []float64            `json:"strength_factor"`
		Step    float64              `json:"range_step"`
		Ranges  map[string][]float64 `json:"max_tier_ranges"`
	} `json:"affix_roll"`
	Talents map[string][]values `json:"talent_effects"`
	Seals   []struct {
		ID, Stat, Aura string
		Per            []float64 `json:"per_tier"`
		AuraStep       float64   `json:"aura_per_tier"`
	}
	Elites []struct {
		Base, Name string
		Max        eliteValues `json:"max_effect_values"`
	} `json:"elite_troops"`
	Bonds []struct {
		Groups  [][]int `json:"one_from_each"`
		Effects values
	}
	Tack struct {
		Stats []string  `json:"stat"`
		Steps []float64 `json:"per_level"`
		Max   int       `json:"max_level"`
	} `json:"mount_tack"`
}
type mountRule struct {
	ID    int
	Stats values `json:"permanent_stats"`
}
type mountTable struct {
	Forms []struct {
		Rank  int
		Stats values `json:"army_stats"`
	} `json:"regular_forms"`
	Specials []mountRule `json:"special_mounts"`
	Legacy   struct {
		Tack struct {
			Slots []string `json:"slot_item_ids"`
		} `json:"gear"`
		Rides []struct {
			ID      int `json:"special_id"`
			Scope   string
			Effects []struct {
				Stat string
				Max  float64
				Min  int `json:"min_normal_rank"`
			}
		} `json:"famous_rides"`
	}
}
type progress struct {
	Regular []struct {
		Rank     int
		Treasure values `json:"team_effect_bp"`
		Honor    values `json:"army_bonus_bp"`
		Band     int    `json:"pvp_band"`
	}
	Special []struct {
		ID    string
		Stats values `json:"permanent_bonus_bp"`
		Extra values `json:"legacy_equipped_effect_at_full"`
	}
}
type catalogNPC struct {
	ID  int
	Max values `json:"max_effect_values"`
}
type residenceTable struct {
	Characters []catalogNPC
	Passive    struct {
		Bounds map[string]struct {
			Cap int `json:"combined_cap_bp"`
		}
	}
}
type tech struct {
	ID, Effect, Curve, Apply string
	Rate                     struct {
		N string `json:"numerator"`
		D string `json:"denominator"`
	} `json:"legacy_rate"`
	K            int `json:"half_width"`
	Prerequisite string
	Previous     int `json:"prerequisite_level"`
}
type gemType struct {
	ID      string                        `json:"type_id"`
	Columns []struct{ Stat, Unit string } `json:"effect_columns"`
	Levels  []struct {
		Level  int
		Values []float64
	}
}
type gem struct {
	Type      string
	TypeIndex int
	Effects   []gemEffect
}
type gemEffect struct {
	stat              battle.StatIndex
	flat, basisPoints float64
}
type defaultGemBonus struct {
	flat, basisPoints battle.StatBlock
}
type Baker struct {
	heroes             map[int]general
	hero               heroRules
	lord               lordRules
	detail             details
	mount              mountTable
	treasure, nobility progress
	residence          residenceTable
	formations         map[int]formationRule
	advisors           map[int]catalogNPC
	advisorEffects     map[string]advisorEffect
	collection         map[string]map[string]entityEffects
	technology         map[string]tech
	gems               map[string]gem
	gemSockets         gemSocketRules
	defaultGemIDs      [maxGemSlots]string
	defaultGemBonuses  [maxGemSlots + 1]defaultGemBonus
	stratagems         map[int]bool
	unlockDay          map[int]int
	titleBP            map[string]int
	vip                []vipRank
	contributors       []Contributor
	bondCaps           battle.StatBlock
	bonds              []bondRelation
	bondRefs           map[int][]bondRef
}
type vipRank struct {
	VIP     int
	Unlocks struct {
		Base  int `json:"army_base_stat_bonus_bp"`
		Final int `json:"final_damage_up_and_down_bp"`
	}
}
type advisorEffect struct {
	Unit, Event, Curve, Target string
	Start                      int `json:"rank_start"`
}
type formationRule struct {
	ID          int
	Lanes, Cols []int
	Cap         values
}

func loadJSON(dir, name string, dest any) error {
	data, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
func Load(dir string, contributors ...Contributor) (*Baker, error) {
	var generals []general
	var l collectionRules
	var f struct{ Formations []formationRule }
	var a struct {
		Advisors []catalogNPC
		Effects  map[string]advisorEffect
	}
	var t struct{ Technologies []tech }
	var g struct {
		Types   []gemType
		Sockets gemSocketRules `json:"socket_rules"`
	}
	var spells []struct{ ID int }
	b := &Baker{
		heroes: make(map[int]general), formations: make(map[int]formationRule),
		advisors: make(map[int]catalogNPC), collection: make(map[string]map[string]entityEffects),
		technology: make(map[string]tech), gems: make(map[string]gem), stratagems: make(map[int]bool),
		contributors: append([]Contributor(nil), contributors...),
	}
	for _, contribute := range b.contributors {
		if contribute == nil {
			return nil, fmt.Errorf("growth contributor is nil")
		}
	}
	for _, x := range []struct {
		name string
		out  any
	}{
		{"generals", &generals}, {"hero_growth", &b.hero}, {"growth_details", &b.detail},
		{"lord_equipment", &b.lord}, {"lord_collections", &l}, {"mount_catalog", &b.mount},
		{"treasure_catalog", &b.treasure}, {"nobility_catalog", &b.nobility}, {"residence_catalog", &b.residence},
		{"formation_rules", &f}, {"advisors_catalog", &a}, {"academy_rules", &t},
		{"gem_catalog", &g}, {"stratagems", &spells},
	} {
		if err := loadJSON(dir, x.name, x.out); err != nil {
			return nil, err
		}
	}
	for _, v := range generals {
		if _, exists := b.heroes[v.ID]; exists {
			return nil, fmt.Errorf("duplicate general %d", v.ID)
		}
		b.heroes[v.ID] = v
	}
	for _, v := range f.Formations {
		b.formations[v.ID] = v
	}
	for _, v := range a.Advisors {
		b.advisors[v.ID] = v
	}
	b.advisorEffects = a.Effects
	for _, v := range t.Technologies {
		b.technology[v.ID] = v
	}
	for _, v := range spells {
		b.stratagems[v.ID] = true
	}
	for family, group := range l.Collections {
		b.collection[family] = map[string]entityEffects{}
		for _, v := range group.Entries {
			b.collection[family][v.ID] = v
		}
	}
	if len(g.Types) > maxGemSlots {
		return nil, fmt.Errorf("too many jade types")
	}
	for typeIndex, v := range g.Types {
		for _, row := range v.Levels {
			effects, err := loadGemEffects(v, row.Values)
			if err != nil {
				return nil, err
			}
			b.gems[fmt.Sprintf("gem_%s_%d", v.ID, row.Level)] = gem{Type: v.ID, TypeIndex: typeIndex, Effects: effects}
		}
	}
	if len(g.Sockets.DefaultSlotTypes) != maxGemSlots || g.Sockets.MaximumPerType <= 0 || len(g.Sockets.Capacity) == 0 {
		return nil, fmt.Errorf("invalid default jade slots")
	}
	b.gemSockets = g.Sockets
	var defaultCounts [maxGemSlots]int
	var defaults PanelAccumulator
	for slot, gemType := range g.Sockets.DefaultSlotTypes {
		id := "gem_" + gemType + "_1"
		jade, ok := b.gems[id]
		if !ok {
			return nil, invalid("default jade template", id)
		}
		defaultCounts[jade.TypeIndex]++
		if defaultCounts[jade.TypeIndex] > b.gemSockets.MaximumPerType {
			return nil, invalid("default jade type maximum", jade.Type)
		}
		b.defaultGemIDs[slot] = id
		jade.addTo(&defaults)
		b.defaultGemBonuses[slot+1] = defaultGemBonus{flat: defaults.special, basisPoints: defaults.specialBP}
	}
	if err := b.loadAvailability(dir); err != nil {
		return nil, err
	}
	if err := b.validateTables(); err != nil {
		return nil, err
	}
	slices.SortFunc(b.lord.Equipment.Slots, func(left, right lordSlot) int { return strings.Compare(left.ID, right.ID) })
	if err := b.compileBonds(); err != nil {
		return nil, err
	}
	return b, nil
}
