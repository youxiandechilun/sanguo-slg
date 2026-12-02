package battle

import (
	"slices"
	"testing"

	"sanguo-server/internal/model"
)

func TestBattleActivityFactsKeepPerspectiveAndExcludePreviouslyDefeated(t *testing.T) {
	replay := BattleReplay{WinnerSide: 1, FinalUnits: []UnitResult{
		{Side: 0, CarryState: CarryState{HP: 0}},
		{Side: 0, CarryState: CarryState{HP: 0}},
		{Side: 1, CarryState: CarryState{HP: 50}},
		{Side: 1, CarryState: CarryState{HP: 0}},
	}}
	if attacker, defender := replay.DefeatedEnemies(0), replay.DefeatedEnemies(1); attacker != 1 || defender != 2 {
		t.Fatalf("raw defeated enemies %d, %d", attacker, defender)
	}
	var facts [4]model.ActivityFact
	got := replay.AppendActivityFacts(facts[:0], "sandtable", 1, true, 1)
	want := []model.ActivityFact{
		{Metric: "battle_finish", Amount: 1, Subject: "sandtable"},
		{Metric: "battle_win", Amount: 1, Subject: "sandtable"},
		{Metric: "pvp_battle_win", Amount: 1, Subject: "sandtable"},
		{Metric: "enemies_killed", Amount: 1, Subject: "sandtable"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("defender facts %+v", got)
	}
}
