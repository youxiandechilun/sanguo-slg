package growth

import (
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestAdvisorConsultUsesSharedDailyAttemptsAndUnlocksAtRankZero(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	s.Now = time.Date(2026, 12, 2, 15, 59, 0, 0, time.UTC)
	s.Account.ServerDay = 26
	s.Account.ClearedStage = 9
	req := OperationRequest{ModuleID: 19, Action: "consult", Key: "9"}
	if _, err := r.Plan(&s, req); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("early story gate: %v", err)
	}
	s.Account.ClearedStage = 30
	late := req
	late.Key = "11"
	if _, err := r.Plan(&s, late); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("next batch started before server day27: %v", err)
	}
	mustVisit := func(req OperationRequest) {
		t.Helper()
		plan, err := r.Plan(&s, req)
		if err != nil || len(plan.Costs) != 0 {
			t.Fatalf("visit quote %+v, %v", plan, err)
		}
	}
	mustVisit(req)
	other := req
	other.Key = "10"
	mustVisit(other)
	if _, err := r.Plan(&s, req); !errors.Is(err, ErrOperationLocked) {
		t.Fatalf("switched target for an extra visit: %v", err)
	}
	s.Now = s.Now.Add(2 * time.Minute)
	s.Account.ServerDay++
	for range 3 {
		mustVisit(req)
		mustVisit(req)
		s.Now = s.Now.AddDate(0, 0, 1)
		s.Account.ServerDay++
	}
	if rank, owned := s.Ranks[idKey(19, "9")]; !owned || rank != 0 {
		t.Fatalf("consulted advisor ownership=%t rank=%d", owned, rank)
	}
	if s.Ranks["advisor:visits:10"] != 1 {
		t.Fatal("switching target reset historical progress")
	}
	if _, err := r.Plan(&s, req); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("owned target eligible for more consult: %v", err)
	}
	req.Action = "appoint"
	if _, err := r.Plan(&s, req); err != nil || s.Account.AdvisorID != 9 || s.Account.AdvisorRank != 0 {
		t.Fatalf("rank-zero appointment %+v %v", s.Account, err)
	}
}

func TestAlreadyOwnedNamedAdvisorConsumesRewardAndKeepsRank(t *testing.T) {
	r := productionOperationRules(t)
	s := testOperationState()
	primary := idKey(19, "1")
	s.Ranks[primary] = 5
	plan, err := r.Plan(&s, OperationRequest{ModuleID: 19, Action: "acquire", Key: "1"})
	if err != nil || s.Ranks[primary] != 5 || !containsCost(plan.Costs, inventory.Delta{Asset: "advisor_1", Amount: -1}) ||
		!containsCost(plan.Costs, inventory.Delta{Asset: "advisor_book", Amount: 25}) {
		t.Fatalf("duplicate prestige grant %+v %v", plan, err)
	}
}
