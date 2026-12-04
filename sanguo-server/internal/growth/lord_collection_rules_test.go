package growth

import (
	"path/filepath"
	"testing"

	"sanguo-server/internal/battle"
)

func TestCodexPointThresholdsAndLevelCap(t *testing.T) {
	baker := testBaker(t)
	ids := sorted(baker.heroes)
	for _, test := range []struct {
		name      string
		cards     int
		oneRank   int
		wholePeak int
		want      float64
	}{
		{name: "98 points", cards: 9, oneRank: 4},
		{name: "100 points", cards: 9, oneRank: 5, want: .015},
		{name: "10000 points", cards: 250, wholePeak: 15, want: 1.5},
		{name: "11200 points capped", cards: 280, wholePeak: 15, want: 1.5},
	} {
		t.Run(test.name, func(t *testing.T) {
			account := Account{Level: 1, ServerDay: 1, OwnedStars: make(map[int]int), PeakAwakening: make(map[int]int)}
			for _, id := range ids[:test.cards] {
				account.OwnedStars[id] = 1
				account.PeakAwakening[id] = test.wholePeak
			}
			if test.oneRank > 0 {
				account.PeakAwakening[ids[0]] = test.oneRank
			}
			bonuses, err := baker.lordPanel(account, Formation{})
			if err != nil {
				t.Fatal(err)
			}
			for _, stat := range []battle.StatIndex{battle.StatHP, battle.StatATK, battle.StatDEF} {
				closeTo(t, bonuses.ratio[stat], test.want)
			}
		})
	}
}

func TestLordChroniclesRequireEveryGroupAndSecondDay(t *testing.T) {
	baker := testBaker(t)
	var catalog struct {
		Bonds []struct {
			ID     string  `json:"id"`
			Groups [][]int `json:"one_from_each"`
		} `json:"bonds"`
	}
	if err := loadJSON(filepath.Join("..", "..", "configs"), "growth_details", &catalog); err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]float64{
		"five_tigers":     {"ATK": .15, "CritDmg": .20},
		"five_elites":     {"DEF": .18, "BlockRate": .12},
		"four_commanders": {"SkillDmgUp": .20, "fire_damage": .25},
		"three_kings":     {"FinalDmgUp": .08, "FinalDmgDown": .08},
		"flying_general":  {"ATK": .18, "ArmorPen": .15},
	}
	if len(catalog.Bonds) != len(want) {
		t.Fatalf("got %d chronicles, want %d", len(catalog.Bonds), len(want))
	}
	for _, bond := range catalog.Bonds {
		t.Run(bond.ID, func(t *testing.T) {
			check := func(day, omitted int, effects map[string]float64) {
				t.Helper()
				account := Account{Level: 1, ServerDay: day, OwnedStars: make(map[int]int)}
				for i, variants := range bond.Groups {
					if i != omitted {
						account.OwnedStars[variants[len(variants)-1]] = 1
					}
				}
				bonuses, err := baker.lordPanel(account, Formation{})
				if err != nil {
					t.Fatal(err)
				}
				for i, stat := range keys {
					closeTo(t, bonuses.ratio[i]+bonuses.flat[i], effects[stat])
				}
				closeTo(t, bonuses.extra.get("fire_damage"), effects["fire_damage"])
			}
			effects, found := want[bond.ID]
			if !found {
				t.Fatalf("unexpected chronicle %q", bond.ID)
			}
			delete(want, bond.ID)
			check(1, -1, nil)
			check(2, -1, effects)
			for missing := range bond.Groups {
				check(2, missing, nil)
			}
		})
	}
}
