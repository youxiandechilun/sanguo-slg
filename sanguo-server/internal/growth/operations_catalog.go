package growth

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

type opCost struct {
	Asset  string `json:"item_id"`
	Amount int64  `json:"quantity"`
}

type opRank struct {
	Rank      int      `json:"rank"`
	HeroLevel int      `json:"hero_level_min"`
	Cost      []opCost `json:"cost"`
}

type opModule struct {
	ID    int `json:"module_id"`
	Start int `json:"start_rank"`
	Cap   int `json:"max_rank"`
	Costs []struct {
		Asset   string  `json:"item_id"`
		Amounts []int64 `json:"quantities"`
	} `json:"costs"`
	Day  int
	Hero bool
}

type opGeneral struct {
	ID      int
	Troop   string
	Quality string
}

type opItem struct {
	ID   string `json:"item_id"`
	Kind string
	Slot string
	Tier string
}

type AppearanceTier struct {
	Tier       int    `json:"tier"`
	Quality    string `json:"quality,omitempty"`
	MinLevel   int    `json:"min_level,omitempty"`
	MaxLevel   int    `json:"max_level,omitempty"`
	MinRank    int    `json:"min_rank,omitempty"`
	MaxRank    int    `json:"max_rank,omitempty"`
	Name       string `json:"name"`
	IconSuffix string `json:"icon_suffix"`
	FrameStyle string `json:"frame_style,omitempty"`
	VfxTier    int    `json:"vfx_tier"`
}

type opEquipmentPromoteCost struct {
	From      string   `json:"from"`
	To        string   `json:"to"`
	MinRefine int      `json:"min_refine"`
	Cost      []opCost `json:"cost"`
}

type opHeroCatalog struct {
	Potential struct {
		Rows []opRank `json:"rank_rows"`
	}
	Divine    struct{ Rows []opRank }
	Awakening struct {
		Rows     []opRank
		Exchange struct{ Input, Output opCost } `json:"free_exchange"`
	}
	Stars struct {
		Rows []struct {
			Rank int `json:"star"`
			Cost int64
		} `json:"rank_rows"`
		Pattern string `json:"shard_item_pattern"`
	}
	Artifacts struct {
		GenericCap          int                       `json:"generic_cap"`
		ExclusiveCaps       map[string]int            `json:"exclusive_caps"`
		DefaultShapeByTroop map[string]string         `json:"default_shape_by_troop"`
		AppearanceTiers     []AppearanceTier          `json:"appearance_tiers"`
		Shapes              []struct{ ID string }     `json:"generic_shapes"`
		Forge               struct{ Create []opCost } `json:"generic_forge"`
		Rows                []opRank                  `json:"rank_costs"`
	}
}

type opDetailCatalog struct {
	TalentEffects map[string][]values `json:"talent_effects"`
	Equipment     struct {
		Slots           map[string]values
		Qualities       []string
		PromoteCosts    []opEquipmentPromoteCost `json:"promote_costs"`
		AppearanceTiers []AppearanceTier         `json:"appearance_tiers"`
		Forge           struct {
			ItemID    string `json:"item_id"`
			WhiteCost int64  `json:"white_cost"`
		}
	}
	Affix struct {
		Slots   int
		Keep    int                  `json:"keep_max"`
		Extra   int64                `json:"extra_wash_stones_per_kept_slot"`
		Weights []int                `json:"rarity_weights"`
		Factors []float64            `json:"strength_factor"`
		Scale   int                  `json:"weights_scale"`
		Step    float64              `json:"range_step"`
		Ranges  map[string][]float64 `json:"max_tier_ranges"`
	} `json:"affix_roll"`
	Elites    []struct{ Base, Name string } `json:"elite_troops"`
	Seals     []struct{ ID string }
	SealRules struct {
		DefaultByTroop  map[string]string `json:"default_by_troop"`
		AppearanceTiers []AppearanceTier  `json:"appearance_tiers"`
	} `json:"seal_rules"`
	Tack struct {
		Cap      int    `json:"max_level"`
		Asset    string `json:"cost_item_id"`
		Quantity int64  `json:"quantity_per_target_level"`
	} `json:"mount_tack"`
}

type gemSocketRules struct {
	MaximumPerType   int      `json:"max_per_type"`
	DefaultSlotTypes []string `json:"default_slot_types"`
	Capacity         []struct {
		Level int `json:"min_account_level"`
		Slots int
	} `json:"free_capacity_by_account_level"`
}

const maxGemSlots = 18

func (rules gemSocketRules) capacity(accountLevel, legacyFloor int) int {
	capacity := legacyFloor
	for _, row := range rules.Capacity {
		if accountLevel >= row.Level {
			capacity = max(capacity, row.Slots)
		}
	}
	return min(capacity, maxGemSlots)
}

type opGemCatalog struct {
	Sockets         gemSocketRules   `json:"socket_rules"`
	AppearanceTiers []AppearanceTier `json:"appearance_tiers"`
	Types           []struct {
		ID      string `json:"type_id"`
		Pattern string `json:"item_template"`
		Levels  []struct{ Level int }
	}
	Upgrades []struct {
		Source int   `json:"source_level"`
		Target int   `json:"target_level"`
		Input  int64 `json:"same_type_input_count"`
		Output int64 `json:"output_same_type_count"`
		Dust   int64
		Copper int64
	}
	UpgradeRules struct {
		Dust string `json:"dust_item_id"`
	} `json:"upgrade_rules"`
}

type opStratagem struct {
	ID      int
	Quality string
	Cap     int `json:"max_level"`
}

type operationRule func(*OperationState, OperationRequest, opModule) (OperationPlan, error)

// OperationRules holds an immutable snapshot of configuration for progression writes.
type OperationRules struct {
	modules            map[int]opModule
	registry           map[int]operationRule
	generals           map[int]opGeneral
	items              map[string]opItem
	cap                int
	washVIP            []washPrivileges
	hero               opHeroCatalog
	detail             opDetailCatalog
	gems               opGemCatalog
	gemIDs             map[string]gemIdentity
	stratagems         map[int]opStratagem
	stratagemShards    map[string]int64
	affixStats         []string
	formations         map[int]bool
	siege              map[string]bool
	lord               opLordCatalog
	collections        opCollectionCatalog
	mount              opMountCatalog
	treasure, nobility opXPTable
	advisors           opAdvisorCatalog
	residences         opResidenceCatalog
	academy            opAcademyCatalog
}

type gemIdentity struct {
	Type, Pattern string
	Level         int
}

func LoadOperationRules(dir string) (*OperationRules, error) {
	r := &OperationRules{modules: map[int]opModule{}, generals: map[int]opGeneral{}, items: map[string]opItem{},
		gemIDs: map[string]gemIdentity{}, formations: map[int]bool{}, siege: map[string]bool{}, stratagems: map[int]opStratagem{}}
	var growthSystem struct {
		Levels struct {
			Cap int `json:"max_level"`
		} `json:"account_level_system"`
		Modules []struct {
			ID  int
			Dim string
			Day int `json:"unlock_day"`
		}
	}
	var upgrades struct{ Modules []opModule }
	var generals []opGeneral
	var spells []opStratagem
	var items struct {
		Items           []opItem
		StratagemShards map[string]int64 `json:"stratagem_shard_recipe_by_quality"`
	}
	var formation struct{ Formations []struct{ ID int } }
	var imperial struct {
		Final struct {
			Engines []struct{ ID string } `json:"equipment"`
		}
	}
	var pve struct {
		Stamina struct {
			Cap int64 `json:"max_cap"`
		}
	}
	var vip struct {
		Levels []struct {
			Rank    int            `json:"vip"`
			Unlocks washPrivileges `json:"unlocks"`
		} `json:"vip_levels"`
	}
	tables := []struct {
		Name   string
		Target any
	}{
		{"growth_system", &growthSystem}, {"growth_upgrades", &upgrades}, {"generals", &generals}, {"items", &items},
		{"hero_growth", &r.hero}, {"growth_details", &r.detail}, {"gem_catalog", &r.gems}, {"stratagems", &spells},
		{"formation_rules", &formation}, {"imperial_rules", &imperial}, {"lord_equipment", &r.lord}, {"lord_collections", &r.collections},
		{"mount_catalog", &r.mount}, {"treasure_catalog", &r.treasure}, {"nobility_catalog", &r.nobility},
		{"advisors_catalog", &r.advisors}, {"residence_catalog", &r.residences}, {"academy_rules", &r.academy}, {"pve_dungeons", &pve},
		{"vip_commercial", &vip},
	}
	for _, table := range tables {
		if err := loadJSON(dir, table.Name, table.Target); err != nil {
			return nil, err
		}
	}
	r.cap = growthSystem.Levels.Cap
	for _, row := range upgrades.Modules {
		if row.ID <= 0 || r.modules[row.ID].ID != 0 || row.Start < 0 || row.Cap != 0 && row.Cap < row.Start {
			return nil, fmt.Errorf("invalid growth upgrade row %d", row.ID)
		}
		for _, cost := range row.Costs {
			if cost.Asset == "" || len(cost.Amounts) != row.Cap-row.Start {
				return nil, fmt.Errorf("invalid growth cost series %d/%s", row.ID, cost.Asset)
			}
			for _, amount := range cost.Amounts {
				if amount < 0 {
					return nil, fmt.Errorf("negative growth cost %d/%s", row.ID, cost.Asset)
				}
			}
		}
		r.modules[row.ID] = row
	}
	var perks washPrivileges
	if len(vip.Levels) == 0 {
		return nil, fmt.Errorf("missing VIP wash privileges")
	}
	for i, row := range vip.Levels {
		next := row.Unlocks
		if row.Rank != i || next.Pity < 0 || next.Pity > r.modules[9].Cap || next.TwoLockDiscount < 0 || next.TwoLockDiscount > 10000 ||
			next.Batch < 0 || next.Batch > r.modules[9].Cap {
			return nil, fmt.Errorf("invalid VIP wash privileges at tier %d", i)
		}
		perks.TwoLockDiscount = max(perks.TwoLockDiscount, next.TwoLockDiscount)
		perks.Batch = max(perks.Batch, next.Batch)
		if next.Pity > 0 {
			if perks.Pity == 0 {
				perks.Pity = next.Pity
			} else {
				perks.Pity = min(perks.Pity, next.Pity)
			}
		}
		r.washVIP = append(r.washVIP, perks)
	}
	for _, definition := range growthSystem.Modules {
		row, ok := r.modules[definition.ID]
		if !ok || row.Day != 0 || definition.Day < 1 || definition.Dim != "hero" && definition.Dim != "lord" {
			return nil, fmt.Errorf("invalid growth module %d", definition.ID)
		}
		row.Day, row.Hero = definition.Day, definition.Dim == "hero"
		r.modules[row.ID] = row
	}
	for _, row := range generals {
		r.generals[row.ID] = row
	}
	for _, row := range items.Items {
		r.items[row.ID] = row
	}
	for _, row := range spells {
		r.stratagems[row.ID] = row
	}
	r.stratagemShards = items.StratagemShards
	if len(r.detail.Affix.Factors) != len(r.detail.Affix.Weights) {
		return nil, fmt.Errorf("affix rarity factors do not match weights")
	}
	for stat := range r.detail.Affix.Ranges {
		r.affixStats = append(r.affixStats, stat)
	}
	slices.Sort(r.affixStats)
	for _, row := range r.gems.Types {
		for _, level := range row.Levels {
			id := strings.ReplaceAll(row.Pattern, "{level}", strconv.Itoa(level.Level))
			r.gemIDs[id] = gemIdentity{Type: row.ID, Pattern: row.Pattern, Level: level.Level}
		}
	}
	for _, row := range formation.Formations {
		r.formations[row.ID] = true
	}
	for _, row := range imperial.Final.Engines {
		r.siege[row.ID] = true
	}
	if err := r.academy.prepare(); err != nil {
		return nil, err
	}
	r.academy.staminaCap = pve.Stamina.Cap
	r.registry = r.operationRegistry()
	if len(r.registry) != len(r.modules) || r.cap < 1 {
		return nil, fmt.Errorf("growth operation registry does not match configuration: %d/%d", len(r.registry), len(r.modules))
	}
	for id := range r.registry {
		if r.modules[id].Day == 0 {
			return nil, fmt.Errorf("growth operation %d has no configured unlock", id)
		}
	}
	if err := r.validateOperationCatalog(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *OperationRules) validateOperationCatalog() error {
	for id, mod := range r.modules {
		for _, row := range mod.Costs {
			if r.items[row.Asset].ID == "" {
				return fmt.Errorf("unknown growth asset %s for module %d", row.Asset, id)
			}
		}
	}
	for _, pair := range []struct {
		id   int
		rows []opRank
	}{
		{2, r.hero.Divine.Rows}, {3, r.hero.Awakening.Rows}, {11, r.hero.Artifacts.Rows}, {25, r.hero.Potential.Rows},
	} {
		if len(pair.rows) != r.modules[pair.id].Cap {
			return fmt.Errorf("invalid growth rank length %d", pair.id)
		}
		for i, row := range pair.rows {
			if row.Rank != i+1 {
				return fmt.Errorf("invalid growth rank %d/%d", pair.id, row.Rank)
			}
			for _, c := range row.Cost {
				if c.Amount <= 0 || r.items[c.Asset].ID == "" {
					return fmt.Errorf("invalid growth rank cost %d/%q", pair.id, c.Asset)
				}
			}
		}
	}
	if len(r.gems.Upgrades)+1 != r.modules[10].Cap || len(r.siege) == 0 || len(r.affixStats) == 0 {
		return fmt.Errorf("missing growth catalog entries for gems, siege or affixes")
	}
	return r.validateResidence()
}

type canonicalDecimal string

func (d canonicalDecimal) integer() (*big.Int, bool) {
	if d == "" || d[0] == '0' && len(d) != 1 {
		return nil, false
	}
	for i := range d {
		if d[i] < '0' || d[i] > '9' {
			return nil, false
		}
	}
	return new(big.Int).SetString(string(d), 10)
}
