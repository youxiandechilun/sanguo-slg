package growth

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"sanguo-server/internal/battle"
)

func maxAccountForTest(b *Baker) Account {
	a := Account{Level: 200, ServerDay: 200, ClearedStage: 400, VIP: 18, Titles: []string{"launch_emperor", "launch_warlord", "launch_general"}, Barracks: map[string]int{}, Formations: map[int]int{1: 60, 2: 60, 3: 60, 4: 60}, Siege: map[string]int{"ram": 10, "catapult": 10, "siege_tower": 10, "crossbow_cart": 10}, OwnedStars: map[int]int{}, PeakAwakening: map[int]int{}, MountRank: 200, TreasureRank: 200, NobilityRank: 200, Residence: map[int]int{}, AdvisorID: 1, AdvisorRank: 10, BannerStars: 5, SoulLevel: 100, LordEquipment: map[string]LordPiece{}, Artifacts: map[string]int{}, Antiques: map[string]int{}, Technology: map[string]string{}, MountTack: map[string]int{}}
	for _, g := range b.heroes {
		a.OwnedStars[g.ID] = 5
		a.PeakAwakening[g.ID] = 15
		a.Barracks[g.Troop] = 200
	}
	for _, m := range b.mount.Specials {
		a.Mounts = append(a.Mounts, m.ID)
	}
	for _, r := range b.treasure.Special {
		a.Treasures = append(a.Treasures, r.ID)
	}
	for _, r := range b.nobility.Special {
		a.Honors = append(a.Honors, r.ID)
	}
	for _, n := range b.residence.Characters {
		a.Residence[n.ID] = 100
	}
	for _, s := range b.lord.Equipment.Slots {
		a.LordEquipment[s.ID] = LordPiece{Enhance: 100, Refine: 20, GemID: "red_jasper", GemLevel: 10, InscriptionID: "march", InscriptionLevel: 10}
	}
	for id := range b.collection["lord_artifact"] {
		a.Artifacts[id] = 60
	}
	for id := range b.collection["antique"] {
		a.Antiques[id] = 60
	}
	for _, id := range b.mount.Legacy.Tack.Slots {
		a.MountTack[id] = 10
	}
	for id := range b.technology {
		a.Technology[id] = "1" + strings.Repeat("0", 100)
	}
	return a
}

// Exercise arithmetic after baking too, including multihit, healing, shields, kills and triggered passives.
func TestLateGameBattleUsesPositiveInt64Results(t *testing.T) {
	b := testBaker(t)
	a := maxAccountForTest(b)
	team := func(side int, ids ...int) []battle.SquadUnit {
		f := Formation{Side: side, FormationID: 2, CommanderGeneralID: ids[0]}
		for i, id := range ids {
			h := Hero{UnitID: fmt.Sprintf("%d/%d", side, id), GeneralID: id, Slot: i, Level: 200, Stars: 5, Potential: 20, Divine: 18, Awakening: 15, PassiveLevel: 15, UltimateLevel: 15, WeaponForm: "exclusive", WeaponRank: 360, Gems: []string{"gem_ruby_360", "gem_ruby_360", "gem_emerald_360", "gem_emerald_360"}, Equipment: map[string]Piece{}}
			for slot := range b.detail.Equipment.Slots {
				h.Equipment[slot] = Piece{Quality: "mythic", Enhance: 360, Refine: 360}
			}
			f.Heroes = append(f.Heroes, h)
		}
		s, err := b.BakeTeam(a, f)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	rules, err := battle.LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	req := battle.BattleRequest{Seed: 64, SceneType: "sandtable", Terrain: "flood", Weather: "rain", Attackers: team(0, 6401, 6402, 6403, 6404, 6405, 6406), Defenders: team(1, 6101, 6102, 6103, 6104, 6105, 6106)}
	result := battle.SimulateWithRules(req, rules)
	if len(result.FinalUnits) != 12 || len(result.Events) == 0 {
		t.Fatal("battle did not settle the original twelve squads")
	}
	var peak int64
	for _, event := range result.Events {
		if event.Damage < 0 || event.RemainHP < 0 || event.Heal < 0 {
			t.Fatalf("out-of-range battlefield event: %+v", event)
		}
		peak = max(peak, event.Damage)
	}
	if peak < 1_000_000_000 {
		t.Fatalf("fixture did not reach the large-number path: %d", peak)
	}
	t.Logf("max actual HP loss in 12-hero late-game replay: %d", peak)
}
func TestMaximalProgressionAcrossAllGenerals(t *testing.T) {
	b := testBaker(t)
	a := maxAccountForTest(b)
	peakHP, peakATK := 0., 0.
	var peakPower int64
	for _, objective := range []string{"ATK", "HP"} {
		for _, gid := range sorted(b.heroes) {
			g := b.heroes[gid]
			f := sample(gid)
			h := &f.Heroes[0]
			h.Level = 200
			h.Stars = 5
			h.Potential = 20
			h.Divine = 18
			h.Awakening = 15
			h.WeaponForm = "jian"
			h.WeaponRank = 360
			if cap := b.hero.Artifacts.Caps[g.Quality]; cap > 0 {
				h.WeaponRank = cap
				h.WeaponForm = "exclusive"
			}
			f.FormationID = 2
			f.TreasureID = "antique_001"
			f.MountTrait = 1001
			h.Equipment = map[string]Piece{}
			for slot := range b.detail.Equipment.Slots {
				piece := Piece{Quality: "mythic", Enhance: 360, Refine: 360}
				for i := 0; i < 4; i++ {
					piece.Affixes = append(piece.Affixes, Affix{Stat: objective, Tier: 5, Roll: 50})
				}
				h.Equipment[slot] = piece
			}
			for _, color := range []string{"ruby", "emerald", "sapphire", "sun", "iron", "violet", "amber", "quartz", "moonstone"} {
				h.Gems = append(h.Gems, "gem_"+color+"_360", "gem_"+color+"_360")
			}
			h.Talents = map[string][]int{"pojun": {5, 5, 5, 5, 5}, "tiebi": {5, 5, 5, 5, 5}, "qimou": {5, 5, 5, 5, 5}}
			h.SealID = "vajra"
			h.SealRank = 360
			for _, v := range b.detail.Elites {
				if v.Base == g.Troop {
					h.EliteTroop = v.Name
					h.EliteRank = 10
					break
				}
			}
			u := panelOf(t, b, a, f)
			peakHP = max(peakHP, u.Stats[battle.StatHP])
			peakATK = max(peakATK, u.Stats[battle.StatATK])
			power := battle.CalcUnitPower(u.Stats, 15, 15)
			if power <= 0 || power >= math.MaxInt64/6 {
				t.Fatalf("unsafe aggregate team power %d on general %d", power, gid)
			}
			peakPower = max(peakPower, power)
			for i, n := range u.Stats {
				if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) || n >= float64(math.MaxInt64) {
					t.Fatalf("unsafe stat %d for %d: %g", i, gid, n)
				}
			}
		}
	}
	t.Logf("280 heroes × 2 late-game loadouts: HP %.0f, ATK %.0f, individual power %d", peakHP, peakATK, peakPower)
}
func TestExtremeInputsAndGlobalGate(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 100}
	trials := []func(*Account, *Formation){
		func(a *Account, f *Formation) {
			f.Heroes[0].Equipment = map[string]Piece{"weapon": {Quality: "mythic", Affixes: []Affix{{Stat: "ATK", Tier: 5, Roll: math.MaxInt}}}}
		},
		func(a *Account, f *Formation) { f.VanguardGeneralID = 99999 },
		func(a *Account, f *Formation) { a.Mounts = []int{1001, 1001} },
		func(a *Account, f *Formation) {
			a.Technology = map[string]string{"economy_7": "1" + strings.Repeat("0", 5000)}
		},
		func(a *Account, f *Formation) { a.Titles = []string{"launch_emperor", "launch_emperor"} },
		func(a *Account, f *Formation) { a.ServerDay = 1; f.Heroes[0].Gems = []string{"gem_ruby_1"} },
		func(a *Account, f *Formation) { f.Heroes[0].Slot = math.MaxInt },
	}
	for i, change := range trials {
		x := a
		f := sample(1101)
		change(&x, &f)
		if _, err := b.BakeDetailed(x, f); err == nil {
			t.Error(fmt.Sprintf("accepted invalid case %d", i))
		}
	}
	f := sample(1101)
	f.Heroes[0].EliteRank = 10
	f.Heroes[0].EliteTroop = "无当长槊"
	u := panelOf(t, b, a, f)
	f.Heroes[0].Slot = 0
	rear := panelOf(t, b, a, f)
	if u.Stats[battle.StatDEF] <= rear.Stats[battle.StatDEF] {
		t.Fatal("conditional front DEF never applied")
	}
	if _, leaked := u.Modifiers["front_DEF"]; leaked {
		t.Fatal("front DEF applied twice")
	}
}

func TestPhysicalSlotsAndAuthoritativeRoster(t *testing.T) {
	b := testBaker(t)
	a := Account{Level: 40, OwnedStars: map[int]int{1101: 1, 1102: 1}}
	f := sample(1101)
	f.Heroes = append(f.Heroes, Hero{UnitID: "another", GeneralID: 1102, Level: 1, Stars: 1, Slot: 1})
	for i := range f.Heroes {
		f.Heroes[i].GemSlots = []GemSlot{{Slot: 2, InstanceID: fmt.Sprintf("physical/%d", i), ItemID: "gem_ruby_1"}}
	}
	if _, err := b.BakeTeam(a, f); err != nil {
		t.Fatal(err)
	}
	if len(f.Heroes[0].Gems) != 0 {
		t.Fatal("baker mutated stored loadout")
	}
	f.Heroes[1].GemSlots[0].InstanceID = f.Heroes[0].GemSlots[0].InstanceID
	if _, err := b.BakeTeam(a, f); err == nil {
		t.Fatal("same physical gem equipped twice")
	}
	f.Heroes[1].GemSlots = nil
	f.Heroes[0].GemSlots[0].Slot = 13
	if _, err := b.BakeTeam(a, f); err == nil {
		t.Fatal("rank40 locked slot accepted")
	}
	f.Heroes[0].GemSlots = nil
	delete(a.OwnedStars, 1102)
	if _, err := b.BakeTeam(a, f); err == nil {
		t.Fatal("unknown hero accepted in complete roster")
	}
}
