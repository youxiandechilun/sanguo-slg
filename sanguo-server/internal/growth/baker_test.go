package growth

import (
	"math"
	"path/filepath"
	"sanguo-server/internal/battle"
	"testing"
)

func testBaker(t *testing.T) *Baker {
	t.Helper()
	b, err := Load(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func sample(id int) Formation {
	return Formation{Heroes: []Hero{{UnitID: "source/A", GeneralID: id, Level: 1, Stars: 1, Slot: 3}}}
}
func panelOf(t *testing.T, b *Baker, a Account, f Formation) battle.SquadUnit {
	t.Helper()
	units, err := b.BakeTeam(a, f)
	if err != nil {
		t.Fatal(err)
	}
	return units[0]
}
func closeTo(t *testing.T, v, w float64) {
	t.Helper()
	if math.Abs(v-w) > 1e-8 {
		t.Fatalf("got %g, want %g", v, w)
	}
}
func TestLevelGrowthMatchesPublishedExamples(t *testing.T) {
	b := testBaker(t)
	for _, test := range []struct {
		id       int
		expected [4]float64
	}{{1101, [4]float64{888, 173, 85, 111}}, {6202, [4]float64{16304, 3300, 1553, 184}}} {
		f := sample(test.id)
		f.Heroes[0].Level = 2
		u := panelOf(t, b, Account{Level: 2}, f)
		for i, n := range test.expected {
			closeTo(t, u.Stats[i], n)
		}
		if u.Row != 0 || u.Col != 3 || u.UnitID != "source/A" {
			t.Fatal("lost deployed identity")
		}
	}
}

func TestStoredCommanderAndLegacyFallback(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 100, AdvisorID: 12, AdvisorRank: 10}
	f := sample(1101)
	f.Heroes = append(f.Heroes, Hero{UnitID: "B", GeneralID: 1102, Stars: 1, Level: 1, Slot: 0})
	f.VanguardGeneralID = 1102
	f.CommanderGeneralID = 1101
	units, err := b.BakeTeam(a, f)
	if err != nil || !units[0].IsCommander || units[1].IsCommander {
		t.Fatalf("explicit commander: %v, %v", units, err)
	}
	if units[0].Modifiers["first_ult_pen"] <= 0 || units[1].Modifiers["first_ult_pen"] != 0 {
		t.Fatal("commander-only advisor stat leaked to other member")
	}
	f.CommanderGeneralID = 0
	units, err = b.BakeTeam(a, f)
	if err != nil || units[0].IsCommander || !units[1].IsCommander {
		t.Fatalf("legacy lowest occupied slot: %v, %v", units, err)
	}
	f.CommanderGeneralID = 6202
	if _, err = b.BakeTeam(a, f); err == nil {
		t.Fatal("non-deployed commander accepted")
	}
}
func TestLordEquipmentBannerSoulAndCollections(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 200, ClearedStage: 400, LordEquipment: map[string]LordPiece{}}
	for _, slot := range b.lord.Equipment.Slots {
		a.LordEquipment[slot.ID] = LordPiece{Enhance: 100, Refine: 20, GemID: "red_jasper", GemLevel: 10, InscriptionID: "march", InscriptionLevel: 10}
	}
	a.BannerStars = 5
	a.SoulLevel = 100
	a.Artifacts = map[string]int{"lord_artifact_001": 60}
	a.Antiques = map[string]int{"lord_antique_001": 60}
	f := sample(1101)
	u := panelOf(t, b, a, f)
	closeTo(t, u.Stats[battle.StatATK], math.Round(143*(1+.0896+.036+.01+.02+.001301)))
	closeTo(t, u.Stats[battle.StatCritRate], .002+.000478)
	closeTo(t, u.Stats[battle.StatArmorPen], .002+.012)
	// Adding another unbonded unit must not multiply global stacks.
	f.Heroes = append(f.Heroes, Hero{GeneralID: 1102, UnitID: "B", Level: 1, Stars: 1, Slot: 7})
	u2 := panelOf(t, b, a, f)
	closeTo(t, u.Stats[battle.StatATK], u2.Stats[battle.StatATK])
}
func TestGemsAndNamedRelicsDoNotDoubleCount(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 100}
	f := sample(1101)
	f.Heroes[0].Gems = []string{"gem_ruby_1", "gem_ruby_1"}
	u := panelOf(t, b, a, f)
	closeTo(t, u.Stats[battle.StatATK], 143+36)
	f.Heroes[0].Gems = nil
	a.TreasureRank = 200
	a.Treasures = []string{"antique_001"}
	f.TreasureID = "antique_001"
	u = panelOf(t, b, a, f)
	closeTo(t, u.Stats[battle.StatFinalDmgUp], .15)
	closeTo(t, u.Stats[battle.StatFinalDmgDown], .15)
	closeTo(t, u.Stats[battle.StatATK], math.Round(143*1.061))
}
func TestBondTargetsPositionAndNonCombat(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 100, OwnedStars: map[int]int{3201: 3, 3203: 4, 3204: 4, 3403: 1}}
	f := Formation{}
	for i, id := range []int{3201, 3203, 3403, 3204} {
		f.Heroes = append(f.Heroes, Hero{UnitID: string(rune('a' + i)), GeneralID: id, Stars: a.OwnedStars[id], Slot: i, Level: 1})
	}
	if err := b.validateRoster(a, f); err != nil {
		t.Fatal(err)
	}
	var bonuses panel
	b.applyHeroBonds(a, f, f.Heroes[0], &bonuses)
	want := values{"HP": .044, "FinalDmgDown": .006, "CritRate": .005, "ArmorPen": .004}
	for i, stat := range keys {
		closeTo(t, bonuses.flat[i]+bonuses.ratio[i], want[stat])
	}
	f = sample(1101)
	a = Account{Level: 100, Formations: map[int]int{1: 60}, Technology: map[string]string{"economy_1": "250000000000000000000000000000000000000"}}
	f.FormationID = 1
	front := panelOf(t, b, a, f)
	f.Heroes[0].Slot = 0
	rear := panelOf(t, b, a, f)
	closeTo(t, front.Stats[battle.StatBlockRate], .15)
	closeTo(t, rear.Stats[battle.StatBlockRate], 0)
	closeTo(t, rear.Stats[battle.StatATK], 143)
	if len(rear.Modifiers) != 0 {
		t.Fatalf("income leaked: %v", rear.Modifiers)
	}
}

func TestDetachedArtifactRetainsRankWithoutCombatBonus(t *testing.T) {
	b := testBaker(t)
	f := sample(3401)
	a := Account{Level: 40}
	base := panelOf(t, b, a, f)
	f.Heroes[0].WeaponRank = b.hero.Artifacts.GenericCap
	detached := panelOf(t, b, a, f)
	if detached.Stats != base.Stats || detached.WeaponRank != 0 {
		t.Fatal("unequipped artifact contributes to combat")
	}
}
func TestInvalidSnapshotRejectedBeforeBattle(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 40}
	cases := []func(*Formation){func(f *Formation) { f.Heroes[0].Stars = 9 }, func(f *Formation) { f.Heroes[0].Divine = 5 }, func(f *Formation) { f.Heroes[0].Gems = []string{"gem_ruby_1", "gem_ruby_1", "gem_ruby_1"} }, func(f *Formation) { f.Heroes[0].WeaponForm = "exclusive" }, func(f *Formation) { f.Heroes = append(f.Heroes, f.Heroes[0]) }, func(f *Formation) {
		f.Heroes[0].Equipment = map[string]Piece{"weapon": {Quality: "white", Affixes: []Affix{{Stat: "ATK", Tier: 5, Roll: 1000000}}}}
	}, func(f *Formation) { f.Heroes[0].Talents = map[string][]int{"pojun": {0, 5}} }}
	for i, change := range cases {
		f := sample(1101)
		change(&f)
		if _, err := b.BakeTeam(a, f); err == nil {
			t.Errorf("accepted invalid case %d", i)
		}
	}
	a.Antiques = map[string]int{"antique_001": 60}
	if _, err := b.BakeTeam(a, sample(1101)); err == nil {
		t.Fatal("legacy treasure ID accepted as new antique")
	}
}
func TestCurrentStarsAwakeningDivineAndConditionalEffects(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 100}
	f := sample(1101)
	h := &f.Heroes[0]
	h.Level = 30
	h.Divine = 3
	h.Awakening = 5
	h.Potential = 8
	h.Stars = 5
	h.Talents = map[string][]int{"pojun": {3, 3, 3, 3, 5}}
	r, err := b.BakeDetailed(a, f)
	if err != nil {
		t.Fatal(err)
	}
	closeTo(t, r.Units[0].Stats[battle.StatRageInit], 50)
	closeTo(t, r.Conditional[h.UnitID]["damage_vs_below_30pct_hp"], .15)
	closeTo(t, r.Units[0].Modifiers["damage_vs_below_30pct_hp"], .15)
	if r.Units[0].Stats[battle.StatSkillDmgUp] <= 0 {
		t.Fatal("missing star skill bonus")
	}
	if r.Units[0].WeaponRank != 0 {
		t.Fatal("nonexclusive weapon activated")
	}
}
