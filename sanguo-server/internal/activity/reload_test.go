package activity

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestActivityCatalogPublishesNewIDsAndRetainsReceiptsOnRollback(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	const options = `{"offers":[{"id":"trade","limit":1,"costs":[{"item_id":"copper","quantity":2}],"rewards":[{"item_id":"copper","quantity":3}]}]}`
	base := Definition{ID: "base", Name: "常设兑换", Type: "exchange_shop", Cycle: Cycle{Type: "weekly"}, Options: json.RawMessage(options)}
	states := &StateRegistry{}
	service, repo, role := fixtureActivityService(t, &now, states, base)
	repo.roles[testRoleKey(role)] = activityTestData{balances: map[string]int64{inventory.Copper: 8}}
	var templates TemplateRegistry
	if err := RegisterBuiltins(&templates); err != nil {
		t.Fatal(err)
	}
	compile := func(defs ...Definition) *Catalog {
		t.Helper()
		catalog, err := compileCatalog(defs, &templates, states, func(id string) bool { return id == inventory.Copper })
		if err != nil {
			t.Fatal(err)
		}
		return catalog
	}
	baseline := service.catalog.Load()
	edited := base
	edited.Name = "常设兑换改名"
	// JSON object field order has no effect on the published rules.
	edited.Options = json.RawMessage(`{"offers":[{"limit":1,"id":"trade","rewards":[{"quantity":3,"item_id":"copper"}],"costs":[{"quantity":2,"item_id":"copper"}]}]}`)
	added := base
	added.ID, added.Name = "holiday", "限时兑换"
	if err := service.publishCatalog(compile(edited, added)); err != nil {
		t.Fatal(err)
	}
	list, err := service.List(ctx, role)
	if err != nil || len(list.Activities) != 2 || list.Activities[0].Name != edited.Name {
		t.Fatalf("published list = %+v, %v", list, err)
	}
	request := Command{Action: "exchange", ActivityID: added.ID, Key: "trade", Quantity: 1, RequestID: "holiday-trade"}
	receipt, err := service.Execute(ctx, role, request)
	if err != nil {
		t.Fatal(err)
	}
	if got := repo.roles[testRoleKey(role)].balances[inventory.Copper]; got != 9 {
		t.Fatalf("balance after exchange = %d, want 9", got)
	}
	changed := added
	changed.Cycle = Cycle{Type: "daily"}
	if err := service.publishCatalog(compile(edited, changed)); err == nil {
		t.Fatal("published an incompatible cycle for the same activity ID")
	}
	if err := service.publishCatalog(baseline); err != nil {
		t.Fatal(err)
	}
	if err := service.publishCatalog(compile(base, changed)); err == nil {
		t.Fatal("reusing the retired activity ID changed its rules")
	}
	if old, err := service.Receipt(ctx, role, request.RequestID); err != nil || !reflect.DeepEqual(receipt, old) {
		t.Fatalf("receipt after rollback = %+v, %v", old, err)
	}
	if retry, err := service.Execute(ctx, role, request); err != nil || !reflect.DeepEqual(receipt, retry) {
		t.Fatalf("same request after rollback = %+v, %v", retry, err)
	}
	request.RequestID = "new-after-rollback"
	if _, err := service.Execute(ctx, role, request); !errors.Is(err, ErrNotFound) {
		t.Fatalf("new request after rollback = %v, want %v", err, ErrNotFound)
	}
	if err := service.publishCatalog(compile(base, added)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Execute(ctx, role, request); !errors.Is(err, ErrConflict) {
		t.Fatalf("restored activity reopened its spent allowance: %v", err)
	}
	if got := repo.roles[testRoleKey(role)].balances[inventory.Copper]; got != 9 {
		t.Fatalf("balance after rollback and retry = %d, want 9", got)
	}
}
