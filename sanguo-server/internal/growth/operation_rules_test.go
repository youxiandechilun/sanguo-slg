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
		{OperationRequest{ModuleID: 7, Action: "forge", Slot: "weapon"}, inventory.Delta{Asset: "equip_stone", Amount: -10}, false},
		{OperationRequest{ModuleID: 8, GeneralID: 3401, Slot: "helm"}, inventory.Delta{Asset: "refine_iron", Amount: -8}, false},
		{OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm"}, inventory.Delta{Asset: "wash_stone", Amount: -10}, false},
		{OperationRequest{ModuleID: 10, Action: "synthesize", ItemID: "gem_ruby_12"}, inventory.Delta{Asset: "gem_polish_dust", Amount: -8}, false},
		{OperationRequest{ModuleID: 11, Action: "forge", Key: "jian"}, inventory.Delta{Asset: "forge_stone", Amount: -12}, false},
		{OperationRequest{ModuleID: 12, Action: "forge", Key: "vajra"}, inventory.Delta{Asset: "seal_shard", Amount: -20}, false},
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
	s.Hero.Equipment = map[string]Piece{"helm": {InstanceID: "mine", Quality: "purple"}}
	s.Items = map[string]PhysicalItem{"mine": {ID: "mine", Kind: "equipment", ItemID: "purple_equip_helm", GeneralID: 3401, Slot: "helm",
		Piece: Piece{InstanceID: "mine", Quality: "purple", Affixes: []Affix{{Stat: "HP", Tier: 1}}}}}
	s.Ranks[idKey(9, "mine")] = 99
	plan, err := r.Plan(&s, OperationRequest{ModuleID: 9, GeneralID: 3401, Action: "wash", Slot: "helm", KeepSlots: []int{1}})
	if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "wash_stone", Amount: -15}) {
		t.Fatalf("wash = %+v, %v", plan, err)
	}
	pending := s.PendingAffixes["mine"]
	if len(pending) != 4 || pending[0].Stat != "HP" || pending[1].Tier != 5 || s.Ranks[idKey(9, "mine")] != 0 {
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

func TestNamedArtifactCanOnlyBeIssuedOnceAndHeroKeepsItsRank(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.Hero.GeneralID = 6401
	s.NewInstanceID = "named"
	load := OperationRequest{ModuleID: 11, GeneralID: 6401, Action: "equip", Key: "exclusive"}
	if _, err := r.Plan(&s, load); err != nil {
		t.Fatal(err)
	}
	if s.Items["named"].BoundGeneralID != 6401 {
		t.Fatal("named artifact was not bound")
	}
	upgrade := OperationRequest{ModuleID: 11, GeneralID: 6401, Action: "upgrade", TargetRank: 30}
	if _, err := r.Plan(&s, upgrade); err != nil {
		t.Fatal(err)
	}
	s.Items["generic"] = PhysicalItem{ID: "generic", Kind: "hero_artifact", ItemID: "jian"}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 11, GeneralID: 6401, Action: "switch", InstanceID: "generic"}); err != nil {
		t.Fatal(err)
	}
	if s.Hero.WeaponRank != 30 || s.Hero.WeaponForm != "jian" || s.Items["named"].GeneralID != 0 {
		t.Fatalf("switch lost the hero rank or old artifact: %+v, %+v", s.Hero, s.Items)
	}
	if _, err := r.Plan(&s, OperationRequest{ModuleID: 11, GeneralID: 6401, Action: "unequip"}); err != nil {
		t.Fatal(err)
	}
	bagItem := s.Items["named"]
	delete(s.Items, "named")
	s.NewInstanceID = "second-mint"
	if _, err := r.Plan(&s, load); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("unloaded named artifact was reissued: %v", err)
	}
	s.Items["named"] = bagItem
	if _, err := r.Plan(&s, load); err != nil {
		t.Fatal(err)
	}
	if s.Hero.WeaponInstanceID != "named" || s.Hero.WeaponRank != 30 || s.Items["second-mint"].ID != "" {
		t.Fatalf("expected exact recovered named item and retained hero rank: %+v, %+v", s.Hero, s.Items)
	}
}

func TestSealBoxStackBecomesOwnedInstanceAndRespectsSameRankFodder(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.NewInstanceID = "main"
	equip := OperationRequest{ModuleID: 12, GeneralID: 3401, Action: "equip", ItemID: "seal_vajra"}
	plan, err := r.Plan(&s, equip)
	if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "seal_vajra", Amount: -1}) ||
		s.Items["main"].Rank != 1 || s.Hero.SealInstanceID != "main" {
		t.Fatalf("stack equip: %+v, %+v, %v", plan, s.Hero, err)
	}
	upgrade := OperationRequest{ModuleID: 12, GeneralID: 3401, Action: "upgrade", ItemID: "seal_vajra"}
	plan, err = r.Plan(&s, upgrade)
	if err != nil || !containsCost(plan.Costs, inventory.Delta{Asset: "seal_vajra", Amount: -1}) ||
		!containsCost(plan.Costs, inventory.Delta{Asset: "jade_powder", Amount: -20}) || s.Hero.SealRank != 2 {
		t.Fatalf("rank one stack fodder: %+v, %+v, %v", plan, s.Hero, err)
	}
	if _, err = r.Plan(&s, upgrade); !errors.Is(err, ErrOperationInvalid) {
		t.Fatalf("rank two accepted rank one input: %v", err)
	}
	s.Items["different"] = PhysicalItem{ID: "different", Kind: "seal", ItemID: "seal_tiger", Rank: 2}
	upgrade.ItemID = "different"
	if _, err = r.Plan(&s, upgrade); !errors.Is(err, ErrOperationInvalid) {
		t.Fatalf("different template accepted: %v", err)
	}
	s.Items["same"] = PhysicalItem{ID: "same", Kind: "seal", ItemID: "seal_vajra", Rank: 2}
	upgrade.ItemID = "same"
	if _, err = r.Plan(&s, upgrade); err != nil || s.Hero.SealRank != 3 || s.Items["same"].ID != "" {
		t.Fatalf("exact physical fodder did not settle: %+v, %v", s.Hero, err)
	}
}
