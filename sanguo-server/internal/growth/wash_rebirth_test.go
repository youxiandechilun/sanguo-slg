package growth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/model"
)

func newWashRebirthTest(t *testing.T) (*Service, *operationTestRepo, model.Role) {
	t.Helper()
	s, repo, role := newOperationTest()
	s.rules = productionOperationRules(t)
	s.now = func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }
	repo.data.Balances["wash_stone"] = 100
	return s, repo, role
}

func TestRebirthRefundsActualWashDebitsAndClearsOnlyOneHerosWashState(t *testing.T) {
	s, repo, role := newWashRebirthTest(t)
	ctx := context.Background()
	apply := func(action string, hero int, slot string) OperationResult {
		t.Helper()
		result, err := s.Execute(ctx, role, OperationRequest{
			RequestID: action + "-" + idKey(hero, slot), Action: action, ModuleID: 9,
			GeneralID: hero, Slot: slot, ExpectedVersion: repo.data.Meta.Version,
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	apply("wash", 3102, "helm")
	apply("wash", 3101, "helm")
	apply("accept", 3101, "helm")
	apply("wash", 3101, "armor")
	preview, err := s.PreviewRebirth(ctx, role, 3101)
	if err != nil || len(preview.Refunds) != 2 || preview.Refunds[0].Amount != 10 || preview.Refunds[1].Amount != 10 {
		t.Fatalf("wash preview %+v, %v", preview, err)
	}
	otherKey := innateEquipmentAffixKey(3102, "helm")
	otherPending := append([]Affix(nil), repo.data.Meta.PendingAffixes[otherKey]...)
	otherPity := repo.data.Meta.Ranks[idKey(9, otherKey)]
	req := OperationRequest{RequestID: "wash-rebirth", Action: "rebirth", GeneralID: 3101, ExpectedVersion: preview.Version}
	repo.failDirty = true
	if _, err := s.Execute(ctx, role, req); !errors.Is(err, errDirtyInjected) {
		t.Fatalf("late rebirth failure: %v", err)
	}
	if repo.data.Balances["wash_stone"] != 70 || len(repo.data.Meta.PendingAffixes[innateEquipmentAffixKey(3101, "armor")]) == 0 ||
		len(repo.data.Heroes[3101].Equipment["helm"].Affixes) == 0 {
		t.Fatal("failed rebirth changed paid wash state")
	}
	repo.failDirty = false
	result, err := s.Execute(ctx, role, req)
	if err != nil || repo.data.Balances["wash_stone"] != 90 || len(result.Hero.Equipment) != 0 {
		t.Fatalf("paid rebirth %+v, balance=%d, error=%v", result, repo.data.Balances["wash_stone"], err)
	}
	for _, slot := range washEquipmentSlots {
		key := innateEquipmentAffixKey(3101, slot)
		if _, exists := repo.data.Meta.Ranks[idKey(9, key)]; exists || len(repo.data.Meta.PendingAffixes[key]) > 0 {
			t.Fatalf("rebirth kept wash state for %s", slot)
		}
	}
	if !reflect.DeepEqual(repo.data.Meta.PendingAffixes[otherKey], otherPending) || repo.data.Meta.Ranks[idKey(9, otherKey)] != otherPity ||
		repo.data.Meta.Numbers[washReceiptKey(3101)] != 0 || repo.data.Meta.Numbers[washReceiptKey(3102)] != 1 {
		t.Fatal("rebirth did not isolate the target hero's wash state")
	}
	replay, err := s.Execute(ctx, role, req)
	if err != nil || !reflect.DeepEqual(result, replay) || repo.data.Balances["wash_stone"] != 90 {
		t.Fatalf("wash rebirth replay %+v, %v", replay, err)
	}
	second, err := s.PreviewRebirth(ctx, role, 3101)
	if err != nil || len(second.Refunds) != 0 {
		t.Fatalf("already returned wash payment %+v, %v", second, err)
	}
}

func TestRebirthRejectsLegacyWashEvenAfterANewPaidWash(t *testing.T) {
	s, repo, role := newWashRebirthTest(t)
	ctx := context.Background()
	legacyKey := innateEquipmentAffixKey(3101, "helm")
	// The old code leaves a zero-valued pity entry after a red roll is discarded.
	repo.data.Meta.Ranks = map[string]int{idKey(9, legacyKey): 0}
	if _, err := s.PreviewRebirth(ctx, role, 3101); !errors.Is(err, ErrGrowthRefundUnverified) {
		t.Fatalf("legacy zero-pity wash: %v", err)
	}
	if _, err := s.PreviewRebirth(ctx, role, 3102); err != nil {
		t.Fatalf("legacy wash blocked an unaffected hero: %v", err)
	}
	paid, err := s.Execute(ctx, role, OperationRequest{Action: "wash", RequestID: "new-wash", ModuleID: 9, GeneralID: 3101, Slot: "armor"})
	if err != nil || len(repo.data.Spends[3101]) != 1 || repo.data.Balances["wash_stone"] != 90 {
		t.Fatalf("new wash on existing hero %+v, %v", paid, err)
	}
	if _, err := s.Execute(ctx, role, OperationRequest{Action: "rebirth", RequestID: "legacy-rebirth", GeneralID: 3101, ExpectedVersion: paid.Version}); !errors.Is(err, ErrGrowthRefundUnverified) {
		t.Fatalf("new payment verified an old, unrelated wash: %v", err)
	}
	if repo.data.Meta.Version != paid.Version || repo.data.Balances["wash_stone"] != 90 || repo.data.Meta.Numbers[washReceiptKey(3101)] != 0 {
		t.Fatal("rejected legacy rebirth changed state")
	}
}

func TestInheritanceMovesVerifiedWashDebitsAndPendingResultTogether(t *testing.T) {
	s, repo, role := newWashRebirthTest(t)
	ctx := context.Background()
	paid, err := s.Execute(ctx, role, OperationRequest{Action: "wash", RequestID: "wash", ModuleID: 9, GeneralID: 3101, Slot: "helm"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, role, OperationRequest{Action: "inherit", RequestID: "inherit", GeneralID: 3101, TargetGeneralID: 3102, ExpectedVersion: paid.Version}); err != nil {
		t.Fatal(err)
	}
	if len(repo.data.Meta.PendingAffixes[innateEquipmentAffixKey(3101, "helm")]) != 0 || len(repo.data.Meta.PendingAffixes[innateEquipmentAffixKey(3102, "helm")]) == 0 {
		t.Fatal("pending wash did not follow the paid investment")
	}
	from, fromErr := s.PreviewRebirth(ctx, role, 3101)
	to, toErr := s.PreviewRebirth(ctx, role, 3102)
	if fromErr != nil || toErr != nil || len(from.Refunds) != 0 || len(to.Refunds) != 1 || to.Refunds[0].Amount != 10 {
		t.Fatalf("wash investment after inheritance: source=%+v/%v target=%+v/%v", from, fromErr, to, toErr)
	}
}
