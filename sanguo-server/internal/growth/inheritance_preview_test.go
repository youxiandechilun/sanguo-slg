package growth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"sanguo-server/internal/inventory"
)

func TestInheritancePreviewProjectsExactCommitWithoutWriting(t *testing.T) {
	service, repo, role := newOperationTest()
	service.rules = productionOperationRules(t)
	const sourceID, targetID = 3101, 3102
	source, target := repo.data.Heroes[sourceID], repo.data.Heroes[targetID]
	source.Level, source.Awakening, source.StratagemID = 12, 3, 101
	source.StratagemInstanceID, source.StratagemLevel = "scroll", 2
	repo.data.Heroes[sourceID] = source
	repo.data.Items["scroll"] = PhysicalItem{ID: "scroll", Kind: "stratagem", ItemID: "stratagem_101", GeneralID: sourceID, Level: 2}
	repo.data.Account.PeakAwakening = map[int]int{sourceID: 1}
	repo.data.Spends[sourceID] = []inventory.Delta{{Asset: "copper", Amount: -800}}
	repo.data.Meta.Version = 6
	before, err := cloneTestState(repo.data)
	if err != nil {
		t.Fatal(err)
	}
	sequence := repo.seq
	preview, err := service.PreviewInheritance(context.Background(), role, sourceID, targetID)
	if err != nil || !preview.CanSubmit || preview.Version != 6 || preview.Reason != "" ||
		!reflect.DeepEqual(preview.Source, &source) || !reflect.DeepEqual(preview.Target, &target) {
		t.Fatalf("bad preflight snapshots: %+v, %v", preview, err)
	}
	if preview.SourceAfter.Level != 1 || preview.SourceAfter.Stars != source.Stars ||
		preview.TargetAfter.Level != 12 || preview.TargetAfter.Awakening != 3 || preview.TargetAfter.Stars != target.Stars ||
		!reflect.DeepEqual(preview.TransferredStratagemInstances, []string{"scroll"}) {
		t.Fatalf("wrong inheritance projection: %+v", preview)
	}
	if !reflect.DeepEqual(before, repo.data) || repo.seq != sequence {
		t.Fatal("inheritance preview changed the state, paid ledger, or ID sequence")
	}
	committed, err := service.Execute(context.Background(), role, OperationRequest{
		RequestID: "commit", Action: "inherit", GeneralID: sourceID, TargetGeneralID: targetID, ExpectedVersion: preview.Version,
	})
	if err != nil || !reflect.DeepEqual(committed.Hero, preview.SourceAfter) ||
		!reflect.DeepEqual(committed.TargetHero, preview.TargetAfter) || committed.Version != preview.Version+1 ||
		repo.data.Items["scroll"].GeneralID != targetID || len(repo.data.Spends[sourceID]) != 0 {
		t.Fatalf("inheritance commit differs from preview: %+v, %v", committed, err)
	}
}

func TestInheritancePreviewAndCommitShareBusinessRejections(t *testing.T) {
	for _, test := range []struct {
		name, reason string
		change       func(*operationTestState)
		want         error
	}{
		{"exclusive source", "专属神器", func(state *operationTestState) {
			hero := state.Heroes[3101]
			hero.WeaponForm = "exclusive"
			state.Heroes[3101] = hero
		}, ErrOperationLocked},
		{"gem capacity", "灵玉槽位", func(state *operationTestState) {
			hero := state.Heroes[3101]
			hero.LegacyGemFloor = 11
			hero.GemSlots = []GemSlot{{Slot: 11}}
			state.Heroes[3101] = hero
		}, ErrOperationLocked},
		{"unverified source wash", "来源武将的历史洗练投入", func(state *operationTestState) {
			hero := state.Heroes[3101]
			hero.Equipment = map[string]Piece{"weapon": {Affixes: []Affix{{Stat: "attack_pct", Tier: 1}}}}
			state.Heroes[3101] = hero
		}, ErrGrowthRefundUnverified},
		{"unverified target spend", "目标武将的历史投入", func(state *operationTestState) {
			hero := state.Heroes[3102]
			hero.Level = 2
			state.Heroes[3102] = hero
		}, ErrGrowthRefundUnverified},
		{"already trained target", "目标武将已有养成", func(state *operationTestState) {
			hero := state.Heroes[3102]
			hero.StratagemID = 101
			state.Heroes[3102] = hero
		}, ErrOperationConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, repo, role := newOperationTest()
			service.rules = productionOperationRules(t)
			test.change(&repo.data)
			preview, err := service.PreviewInheritance(context.Background(), role, 3101, 3102)
			if err != nil || preview.CanSubmit || !strings.Contains(preview.Reason, test.reason) ||
				preview.Source == nil || preview.Target == nil || preview.SourceAfter != nil || preview.TargetAfter != nil {
				t.Fatalf("preflight should return a blocking reason without projections: %+v, %v", preview, err)
			}
			_, err = service.Execute(context.Background(), role, OperationRequest{
				RequestID: "reject", Action: "inherit", GeneralID: 3101, TargetGeneralID: 3102, ExpectedVersion: preview.Version,
			})
			if !errors.Is(err, test.want) {
				t.Fatalf("commit rejected for a different reason: %v", err)
			}
		})
	}
}
