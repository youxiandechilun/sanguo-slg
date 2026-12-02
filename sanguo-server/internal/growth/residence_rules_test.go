package growth

import (
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/pkg/clock"
)

func TestResidenceVisitsAndCommissionsUseConfiguredEligibilityAndFrozenRewards(t *testing.T) {
	rules := productionOperationRules(t)
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, clock.Location())
	s := OperationState{
		Account: Account{Level: 50, ServerDay: 14, ClearedStage: 9, Residence: map[int]int{1: 55}},
		Now:     at, NewInstanceID: "10001", Balances: map[string]int64{},
	}
	apply := func(action, key, project string) (OperationPlan, error) {
		return rules.Plan(&s, OperationRequest{ModuleID: 20, Action: action, Key: key, ProjectID: project})
	}
	if _, err := apply("visit", "2", ""); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("visit before required clear: %v", err)
	}
	s.Account.ClearedStage = 10
	for i := 0; i < 3; i++ {
		p, err := apply("visit", "2", "")
		if err != nil || !p.MetadataOnly || len(p.Costs) != 1 || p.Costs[0].Asset != "residence_shard_002" || p.Costs[0].Amount != 25 {
			t.Fatalf("targeted visit %d: %+v, %v", i, p, err)
		}
		s.Balances["residence_shard_002"] += 25
	}
	if _, err := apply("visit", "2", ""); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("fourth visit without bonus: %v", err)
	}
	if _, err := apply("commission_start", "1", "commission_021"); !errors.Is(err, ErrOperationInvalid) {
		t.Fatalf("wrong department: %v", err)
	}
	if _, err := apply("commission_start", "1", "commission_011"); err != nil {
		t.Fatal(err)
	}
	run := s.Residence.Commissions["10001"]
	if run.CompletesAt != at.Add(80*time.Minute).Unix() || run.Reward.Amount != 3 || run.Remainder != 4500 || run.Version == "" {
		t.Fatalf("commission snapshot = %+v", run)
	}
	if _, err := apply("commission_claim", "10001", ""); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("commission granted early: %v", err)
	}
	s.Now = time.Unix(run.CompletesAt, 0)
	if _, err := apply("visit_bonus", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := apply("visit_bonus", "", ""); err == nil {
		t.Fatal("same day bonus repeated")
	}
	if _, err := apply("visit", "2", ""); err != nil {
		t.Fatal(err)
	}
	s.Account.Residence[1] = 100
	paid, err := apply("commission_claim", "10001", "")
	if err != nil || len(paid.Costs) != 1 || paid.Costs[0] != run.Reward || s.Residence.Remainders[1] != 4500 {
		t.Fatalf("settled reward = %+v remainder = %v, %v", paid, s.Residence.Remainders, err)
	}
	if _, err := apply("commission_claim", "10001", ""); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("settled project could be claimed again: %v", err)
	}
	s.Now = clock.DayStart(at).AddDate(0, 0, 1)
	s.Balances["residence_shard_002"] = 100
	if _, err := apply("visit", "2", ""); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("visit continued after synthesis threshold: %v", err)
	}
	if _, err := apply("visit_bonus", "", ""); err == nil || s.Residence.Visits != 0 || s.Residence.BonusVisits != 0 {
		t.Fatalf("old commission leaked to new business day: %+v, %v", s.Residence, err)
	}
}
