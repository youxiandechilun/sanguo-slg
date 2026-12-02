package growth

import (
	"context"
	"errors"
	"testing"

	"sanguo-server/internal/inventory"
)

func TestNewReceiptCannotProveEarlierGrowth(t *testing.T) {
	s, repo, role := newOperationTest()
	ctx := context.Background()
	legacy := repo.data.Heroes[3101]
	legacy.Level = 10
	repo.data.Heroes[3101] = legacy
	paid, err := s.Execute(ctx, role, OperationRequest{RequestID: "legacy-new-spend", Action: "upgrade", ModuleID: 1, GeneralID: 3101, TargetRank: 11})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreviewRebirth(ctx, role, 3101); !errors.Is(err, ErrGrowthRefundUnverified) {
		t.Fatalf("one new receipt appeared to prove legacy ranks: %v", err)
	}
	if _, err := s.Execute(ctx, role, OperationRequest{RequestID: "legacy-rebirth", Action: "rebirth", GeneralID: 3101, ExpectedVersion: paid.Version}); !errors.Is(err, ErrGrowthRefundUnverified) {
		t.Fatalf("legacy progress could be destroyed: %v", err)
	}
	if repo.data.Heroes[3101].Level != 11 || len(repo.data.Spends[3101]) != 2 || repo.data.Balances["expbook"] != 0 {
		t.Fatalf("invalid rebirth modified stored ranks or spent assets: %+v", repo.data)
	}
}

func TestRebirthRejectsPartialRefundRowsForCoveredGrowth(t *testing.T) {
	s, repo, role := newOperationTest()
	ctx := context.Background()
	_, err := s.Execute(ctx, role, OperationRequest{RequestID: "paid-first", Action: "upgrade", ModuleID: 1, GeneralID: 3101, TargetRank: 2})
	if err != nil {
		t.Fatal(err)
	}
	if preview, err := s.PreviewRebirth(ctx, role, 3101); err != nil || len(preview.Refunds) != 2 {
		t.Fatalf("complete coverage preview %+v, %v", preview, err)
	}
	repo.data.Spends[3101] = []inventory.Delta{{Asset: "copper", Amount: -734}}
	if _, err := s.PreviewRebirth(ctx, role, 3101); !errors.Is(err, ErrGrowthRefundUnverified) {
		t.Fatalf("remaining receipt failed to identify incomplete refund: %v", err)
	}
}
