package inventory

import (
	"context"
	"maps"
	"testing"
)

func TestBalanceProjectionAndInvalidationUseWalletMovements(t *testing.T) {
	service, _ := testService(t)
	ctx := context.Background()
	notifications := 0
	service.WithBalanceInvalidator([]string{Copper, "expbook"}, func(_ context.Context, role Role) {
		if role != testRole {
			t.Fatalf("notification role = %v", role)
		}
		notifications++
	})
	grant := []Delta{{Copper, 800}, {"expbook", 150}, {Gold, 5}}
	for range 2 {
		if err := service.Apply(ctx, testRole, "growth-balances", grant); err != nil {
			t.Fatal(err)
		}
	}
	got, err := service.Balances(ctx, testRole, []string{Copper, "expbook", Copper, "wash_stone"})
	want := map[string]int64{Copper: 800, "expbook": 150, "wash_stone": 0}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("wallet projection = %v, %v, want %v", got, err, want)
	}
	if err := service.Apply(ctx, testRole, "unrelated-balance", []Delta{{Gold, 1}}); err != nil {
		t.Fatal(err)
	}
	if notifications != 1 {
		t.Fatalf("notifications = %d, want 1", notifications)
	}
}
