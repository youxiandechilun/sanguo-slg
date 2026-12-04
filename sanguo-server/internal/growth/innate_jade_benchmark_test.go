package growth

import (
	"strconv"
	"testing"

	"sanguo-server/internal/battle"
)

func BenchmarkInnateJadeFormationPanel(b *testing.B) {
	baker, err := Load("../../configs")
	if err != nil {
		b.Fatal(err)
	}
	formation := Formation{CommanderGeneralID: 1101}
	for i, id := range []int{1101, 1102, 1103, 1104, 1105, 1106} {
		formation.Heroes = append(formation.Heroes, Hero{UnitID: strconv.Itoa(id), GeneralID: id, Stars: 1, Level: 50, Slot: i})
	}
	for _, sample := range []struct {
		name string
		day  int
	}{{"before_opening", 3}, {"18_default_slots", 4}} {
		b.Run(sample.name, func(b *testing.B) {
			account := Account{Level: 100, ServerDay: sample.day}
			var units [6]battle.SquadUnit
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if n, err := baker.BakeInto(account, formation, &units); err != nil || n != len(units) {
					b.Fatalf("baked %d units: %v", n, err)
				}
			}
			panelBenchmarkResult = units[0].Stats
		})
	}
}
