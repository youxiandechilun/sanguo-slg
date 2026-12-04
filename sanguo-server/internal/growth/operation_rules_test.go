package growth

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"sanguo-server/internal/inventory"
)

func productionOperationRules(t *testing.T) *OperationRules {
	t.Helper()
	r, err := LoadOperationRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func testOperationState() OperationState {
	return OperationState{
		Account: Account{Level: 100, ServerDay: 30, ClearedStage: 100},
		Hero:    &Hero{GeneralID: 3401, Level: 20, Stars: 1, PassiveLevel: 1, UltimateLevel: 1},
		Ranks:   make(map[string]int), Numbers: make(map[string]int64), Balances: make(map[string]int64),
		Roll: func(int) (int, error) { return 0, nil }, NewInstanceID: "fresh-instance",
	}
}

func TestAllConfiguredModulesExposeAuthoritativeOperations(t *testing.T) {
	r := productionOperationRules(t)
	rows := []struct {
		req     OperationRequest
		cost    inventory.Delta
		inspect bool
	}{
		{OperationRequest{ModuleID: 1, GeneralID: 3401}, inventory.Delta{Asset: "expbook", Amount: -r.modules[1].Costs[0].Amounts[19]}, false},
		{OperationRequest{ModuleID: 2, GeneralID: 3401}, inventory.Delta{Asset: "break_pill", Amount: -50}, false},
		{OperationRequest{ModuleID: 3, GeneralID: 3401}, inventory.Delta{Asset: "wushuang_stone", Amount: -1}, false},
		{OperationRequest{ModuleID: 4, GeneralID: 3401, Key: "passive"}, inventory.Delta{Asset: "skill_book", Amount: -15}, false},
		{OperationRequest{ModuleID: 5, GeneralID: 3401, Key: "pojun", Slot: "1"}, inventory.Delta{Asset: "talent_stone", Amount: -10}, false},
		{OperationRequest{ModuleID: 6, Action: "synthesize", Key: "101"}, inventory.Delta{Asset: "stratagem_shard_101", Amount: -40}, false},
		{OperationRequest{ModuleID: 7, GeneralID: 3401, Action: "upgrade", Slot: "weapon"}, inventory.Delta{Asset: "equip_stone", Amount: -15}, false},
		{OperationRequest{ModuleID: 8, GeneralID: 3401, Slot: "helm"}, inventory.Delta{Asset: "refine_iron", Amount: -8}, false},
		{OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm"}, inventory.Delta{Asset: "wash_stone", Amount: -10}, false},
		{OperationRequest{ModuleID: 10, GeneralID: 3401, Action: "upgrade", Slot: "1"}, inventory.Delta{Asset: "gem_polish_dust", Amount: -2}, false},
		{OperationRequest{ModuleID: 11, GeneralID: 3401, Action: "upgrade"}, inventory.Delta{Asset: "forge_stone", Amount: -10}, false},
		{OperationRequest{ModuleID: 12, GeneralID: 3401, Action: "upgrade"}, inventory.Delta{Asset: "seal_shard", Amount: -20}, false},
		{OperationRequest{ModuleID: 13, Key: "spear"}, inventory.Delta{Asset: "training_order", Amount: -1}, false},
		{OperationRequest{ModuleID: 14, Key: r.detail.Elites[0].Name}, inventory.Delta{Asset: "tiger_tally", Amount: -8}, false},
		{OperationRequest{ModuleID: 15, Key: "ram"}, inventory.Delta{Asset: "siege_blueprint", Amount: -10}, false},
		{OperationRequest{ModuleID: 16, Key: "1"}, inventory.Delta{Asset: "formation_scroll", Amount: -13}, false},
		{OperationRequest{ModuleID: 17, Action: "feed", Ingredients: []Ingredient{{Asset: "horse_token", Quantity: 4}}}, inventory.Delta{Asset: "horse_token", Amount: -4}, false},
		{OperationRequest{ModuleID: 18, Action: "feed", Ingredients: []Ingredient{{Asset: "treasure_jade", Quantity: 12}}}, inventory.Delta{Asset: "treasure_jade", Amount: -12}, false},
		{OperationRequest{ModuleID: 19, Action: "unlock", Key: "1"}, inventory.Delta{Asset: "advisor_book", Amount: -25}, false},
		{OperationRequest{ModuleID: 20, Action: "unlock", Key: "1"}, inventory.Delta{Asset: r.residences.Characters[0].Shard, Amount: -100}, false},
		{OperationRequest{ModuleID: 21, Action: "inspect"}, inventory.Delta{}, true},
		{OperationRequest{ModuleID: 22, Action: "inspect"}, inventory.Delta{}, true},
		{OperationRequest{ModuleID: 23, Action: "feed", Ingredients: []Ingredient{{Asset: "merit_badge", Quantity: 2}}}, inventory.Delta{Asset: "merit_badge", Amount: -2}, false},
		{OperationRequest{ModuleID: 24, Action: "deposit", Key: "economy_1", Ingredients: []Ingredient{{Asset: "copper", Quantity: 1}}}, inventory.Delta{Asset: "copper", Amount: -1}, false},
		{OperationRequest{ModuleID: 25, GeneralID: 3401}, inventory.Delta{Asset: "training_order", Amount: -6}, false},
		{OperationRequest{ModuleID: 26, GeneralID: 3401}, inventory.Delta{Asset: "general_shard_3401", Amount: -40}, false},
		{OperationRequest{ModuleID: 27, GeneralID: 3401, Action: "inspect"}, inventory.Delta{}, true},
		{OperationRequest{ModuleID: 28, Key: "strengthen", Slot: "crown"}, inventory.Delta{Asset: "equip_stone", Amount: -7}, false},
		{OperationRequest{ModuleID: 29}, inventory.Delta{Asset: "flag_thread", Amount: -100}, false},
		{OperationRequest{ModuleID: 30, Action: "preview", Ingredients: []Ingredient{{Asset: "general_shard_3401", Quantity: 6}}}, inventory.Delta{Asset: "general_shard_3401", Amount: -6}, true},
		{OperationRequest{ModuleID: 31, Action: "unlock", Key: "lord_artifact_001"}, inventory.Delta{Asset: "lord_artifact_shard_001", Amount: -40}, false},
		{OperationRequest{ModuleID: 32, Action: "unlock", Key: "lord_antique_001"}, inventory.Delta{Asset: "antique_shard_001", Amount: -40}, false},
	}
	if len(rows) != len(r.registry) || len(rows) != 32 {
		t.Fatalf("coverage %d/%d", len(rows), len(r.registry))
	}
	for i, tt := range rows {
		if tt.req.ModuleID != i+1 {
			t.Fatalf("missing module %d", i+1)
		}
		t.Run(idKey(tt.req.ModuleID, "plan"), func(t *testing.T) {
			s := testOperationState()
			s.Hero.Equipment = map[string]Piece{"helm": {Quality: "purple"}}
			s.Balances["general_shard_3401"] = 2_000
			plan, err := r.Plan(&s, tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Inspect != tt.inspect || !containsCost(plan.Costs, tt.cost) {
				t.Fatalf("plan = %+v, expected inspect %t and cost %+v", plan, tt.inspect, tt.cost)
			}
			s.Account.ServerDay = r.modules[tt.req.ModuleID].Day - 1
			if _, err := r.Plan(&s, tt.req); !errors.Is(err, ErrOperationLocked) {
				t.Fatalf("pre-unlock error = %v", err)
			}
		})
	}
}

func containsCost(costs []inventory.Delta, wanted inventory.Delta) bool {
	if wanted.Amount == 0 {
		return len(costs) == 0
	}
	for _, row := range costs {
		if row == wanted {
			return true
		}
	}
	return false
}

func TestGrowthCapsAndAffixPity(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.Account.Level = 20
	for _, req := range []OperationRequest{
		{ModuleID: 1, GeneralID: 3401, TargetRank: 21},
		{ModuleID: 26, GeneralID: 3401, TargetRank: 6},
		{ModuleID: 5, GeneralID: 3401, Key: "pojun", Slot: "2"},
		{ModuleID: 28, Key: "strengthen", Slot: "crown", TargetRank: 21},
	} {
		if _, err := r.Plan(&s, req); err == nil {
			t.Fatalf("invalid target accepted: %+v", req)
		}
	}
	affixID := innateEquipmentAffixKey(3401, "helm")
	s.Hero.Equipment = map[string]Piece{"helm": {Quality: "purple", Affixes: []Affix{{Stat: "HP", Tier: 1}}}}
	s.Ranks[idKey(9, affixID)] = 99
	plan, err := r.Plan(&s, OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm", KeepSlots: []int{1}})
	if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "wash_stone", Amount: -15}) {
		t.Fatalf("wash = %+v, %v", plan, err)
	}
	pending := s.PendingAffixes[affixID]
	if len(pending) != 4 || pending[0].Stat != "HP" || pending[1].Tier != 5 || s.Ranks[idKey(9, affixID)] != 0 {
		t.Fatalf("pity roll = %+v", pending)
	}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "accept", Slot: "helm"}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Hero.Equipment["helm"].Affixes, pending) {
		t.Fatal("accepted affixes were not attached")
	}
}

func TestGrowthSoulQuoteAndAcademyInstallments(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.Account.OwnedStars = map[int]int{3401: 1}
	s.Balances["general_shard_3401"] = 430
	soul := OperationRequest{ModuleID: 30, Action: "preview", Ingredients: []Ingredient{{Asset: "general_shard_3401", Quantity: 10}}}
	quote, err := r.Plan(&s, soul)
	if err != nil || quote.Quote == "" || !quote.Inspect || s.Account.SoulLevel != 0 {
		t.Fatalf("soul quote = %+v %v", quote, err)
	}
	soul.Action, soul.Quote = "refine", quote.Quote
	s.Balances["general_shard_3401"]++
	if _, err := r.Plan(&s, soul); !errors.Is(err, ErrGrowthVersion) {
		t.Fatalf("changed inventory confirmation = %v", err)
	}
	s.Balances["general_shard_3401"]--
	if _, err := r.Plan(&s, soul); err != nil || s.Account.SoulLevel != 1 {
		t.Fatalf("soul commit: level %d, %v", s.Account.SoulLevel, err)
	}
	s.Account.Technology = map[string]string{"economy_1": "20"}
	req := OperationRequest{ModuleID: 24, Key: "economy_1", Action: "deposit", Ingredients: []Ingredient{{Asset: "copper", Quantity: 2_611_349}}}
	if _, err := r.Plan(&s, req); err != nil || s.Account.Technology["economy_1"] != "20" {
		t.Fatalf("academy initial deposit: %v", err)
	}
	project := s.AcademyProjects["economy_1"]
	if project.Quoted["copper"] != "2611349" || project.Quoted["grain"] != "1052" || project.Paid["grain"] != "0" {
		t.Fatalf("academy quote = %+v", project)
	}
	req.Ingredients = []Ingredient{{Asset: "grain", Quantity: 1052}, {Asset: "wood", Quantity: 1052}, {Asset: "iron", Quantity: 1052}}
	if _, err := r.Plan(&s, req); err != nil || s.Account.Technology["economy_1"] != "21" {
		t.Fatalf("academy completion: %v", err)
	}
	s.Account.Technology["economy_1"] = "1000000000000000000000000000"
	req.Ingredients = []Ingredient{{Asset: "copper", Quantity: math.MaxInt64}}
	if _, err := r.Plan(&s, req); err != nil || s.AcademyProjects["economy_1"].Paid["copper"] != "9223372036854775807" {
		t.Fatalf("large academy installment: %v", err)
	}
}

func TestInnateGearGemsWeaponSealUpgradeAndEvolveAppearanceWithoutCollectibles(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.Account.Level = 200
	s.Hero.GeneralID = 6401 // 彩金武将：全部自带模块上限 36 阶 × 10 级 = 360 级

	// 1. 拒绝装备/灵玉/神器/将印的旧穿脱或锻造实体操作
	for _, forbidden := range []OperationRequest{
		{ModuleID: 7, GeneralID: 6401, Action: "forge", Slot: "weapon"},
		{ModuleID: 7, GeneralID: 6401, Action: "equip", Slot: "weapon", ItemID: "white_equip_weapon"},
		{ModuleID: 10, GeneralID: 6401, Action: "equip", Slot: "1", ItemID: "gem_ruby_1"},
		{ModuleID: 10, GeneralID: 6401, Action: "synthesize", ItemID: "gem_ruby_1"},
		{ModuleID: 11, GeneralID: 6401, Action: "equip", Key: "exclusive"},
		{ModuleID: 12, GeneralID: 6401, Action: "equip", ItemID: "seal_vajra"},
	} {
		if _, err := r.Plan(&s, forbidden); err == nil {
			t.Fatalf("forbidden collectible equip action accepted: %+v", forbidden)
		}
	}

	// 2. 初始全部为 1 阶外观
	beforeApp := r.ResolveHeroAppearance(s.Account.Level, *s.Hero)
	if beforeApp.Equipment["weapon"].Tier != 1 || beforeApp.Weapon.Tier != 1 || beforeApp.Gems[1].Tier != 1 || beforeApp.Seal.Tier != 1 {
		t.Fatalf("unexpected initial appearance tiers: %+v", beforeApp)
	}

	// 3. 自带装备直接强化至 36 阶 10 级（Lv.360），外观同步演进至 36 阶；超 360 拒绝
	plan, err := r.Plan(&s, OperationRequest{ModuleID: 7, GeneralID: 6401, Action: "upgrade", Slot: "weapon", TargetRank: 360})
	if err != nil || !plan.Refundable || s.Hero.Equipment["weapon"].Enhance != 360 {
		t.Fatalf("innate weapon enhance 360: %+v, %+v, %v", plan, s.Hero.Equipment["weapon"], err)
	}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 7, GeneralID: 6401, Action: "upgrade", Slot: "weapon", TargetRank: 361}); err == nil {
		t.Fatal("accepted enhance above 360")
	}

	// 4. 自带灵玉槽直耗研磨砂+铜钱升至 36 阶 10 级（Lv.360），且可免费切换流派保留等级
	plan, err = r.Plan(&s, OperationRequest{ModuleID: 10, GeneralID: 6401, Action: "upgrade", Slot: "1", TargetRank: 360})
	if err != nil || !plan.Refundable {
		t.Fatalf("innate jade upgrade 360: %+v, %v", plan, err)
	}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 10, GeneralID: 6401, Action: "switch", Slot: "1", Key: "amber"}); err != nil {
		t.Fatalf("innate jade switch failed: %v", err)
	}
	if s.Hero.GemSlots[0].ItemID != "gem_amber_360" {
		t.Fatalf("switched jade lost level: %+v", s.Hero.GemSlots[0])
	}

	// 5. 自带本命专武直接升级至 36 阶 10 级（Lv.360）
	plan, err = r.Plan(&s, OperationRequest{ModuleID: 11, GeneralID: 6401, Action: "upgrade", TargetRank: 360})
	if err != nil || !plan.Refundable || s.Hero.WeaponForm != "exclusive" || s.Hero.WeaponRank != 360 {
		t.Fatalf("innate weapon upgrade 360: %+v, %+v, %v", plan, s.Hero, err)
	}

	// 6. 自带将印直接升级至 36 阶 10 级（Lv.360）并支持免费切换形态保留等级
	plan, err = r.Plan(&s, OperationRequest{ModuleID: 12, GeneralID: 6401, Action: "upgrade", TargetRank: 360})
	if err != nil || !plan.Refundable || s.Hero.SealRank != 360 {
		t.Fatalf("innate seal upgrade 360: %+v, %+v, %v", plan, s.Hero, err)
	}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 12, GeneralID: 6401, Action: "switch", Key: "jade"}); err != nil || s.Hero.SealID != "jade" || s.Hero.SealRank != 360 {
		t.Fatalf("innate seal switch failed: %+v, %v", s.Hero, err)
	}

	// 7. 校验全部四大自带模块外观演进至第 36 阶，且阶层换算精确
	st, sub := InnateStageAndSubLevel(360)
	if st != 36 || sub != 10 {
		t.Fatalf("expected 36阶10级, got %d阶%d级", st, sub)
	}
	afterApp := r.ResolveHeroAppearance(s.Account.Level, *s.Hero)
	if afterApp.Equipment["weapon"].Tier != 36 || afterApp.Gems[1].Tier != 36 || afterApp.Weapon.Tier != 36 || afterApp.Seal.Tier != 36 {
		t.Fatalf("appearance tiers did not reach 36: %+v", afterApp)
	}
}
