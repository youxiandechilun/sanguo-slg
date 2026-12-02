package inventory

import (
	"context"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/model"
)

type inventoryFactRecorder struct{ event model.GameEvent }

func (r *inventoryFactRecorder) RecordGameEvent(_ context.Context, _ model.Role, event model.GameEvent) error {
	r.event = event
	return nil
}

func TestInventoryActivityFactsCountGrantsAndSpendsOnce(t *testing.T) {
	recorder := &inventoryFactRecorder{}
	s := Service{events: recorder}
	ctx, now := context.Background(), time.Now()
	assertFacts := func(reason string, lines []LedgerLine, expected []model.ActivityFact) {
		t.Helper()
		recorder.event = model.GameEvent{}
		if err := s.recordInventoryFacts(ctx, Role{}, "assets", reason, now, lines); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(recorder.event.Activities, expected) {
			t.Fatalf("activity facts for %q = %+v, want %+v", reason, recorder.event.Activities, expected)
		}
	}
	assertFacts("fixture.reward", []LedgerLine{
		{Asset: Gold, Scope: scopeWallet, Amount: -20},
		{Asset: Gold, Scope: scopeWallet, Amount: -5},
		{Asset: "refine_stone", Scope: scopeWallet, Amount: 2},
		{Asset: "refine_stone", Scope: scopeOverflow, Amount: 8},
	}, []model.ActivityFact{{Metric: "asset_spent", Amount: 25, Subject: Gold}, {Metric: "asset_gained", Amount: 10, Subject: "refine_stone"}})
	assertFacts("inventory.claim_overflow", []LedgerLine{
		{Asset: "refine_stone", Scope: scopeOverflow, Amount: -8},
		{Asset: "refine_stone", Scope: scopeWallet, Amount: 8},
	}, nil)
	assertFacts("growth.equip", []LedgerLine{{Asset: "stratagem_101", Scope: scopeWallet, Amount: -1}}, nil)
	assertFacts("growth.rebirth", []LedgerLine{{Asset: Copper, Scope: scopeWallet, Amount: 1}}, nil)
	assertFacts("inventory.general_grant", []LedgerLine{{Asset: "general_3401", Scope: scopeRoster, Amount: 1}}, []model.ActivityFact{
		{Metric: "asset_gained", Amount: 1, Subject: "general_3401"},
	})
}

func TestInventoryFactsSumMultipleGeneralShardKinds(t *testing.T) {
	recorder := &inventoryFactRecorder{}
	s := Service{events: recorder}
	err := s.recordInventoryFacts(context.Background(), Role{}, "shards", "fixture.grant", time.Now(), []LedgerLine{
		{Asset: "general_shard_3401", Scope: scopeWallet, Amount: 37},
		{Asset: "general_shard_3402", Scope: scopeWallet, Amount: 63},
		{Asset: "general_shard_3403", Scope: scopeWallet, Amount: -1},
	})
	if err != nil {
		t.Fatal(err)
	}
	progress := recorder.event.Progress
	if len(progress) != 1 || progress[0].Metric != "earned_general_shards" || progress[0].Amount != 100 {
		t.Fatalf("earned shard progress = %v", progress)
	}
}
