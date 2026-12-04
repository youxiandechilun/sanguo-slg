package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
)

// TestDeliveryEquipmentSalvage uses a fresh role and the dedicated MySQL ledger.
// SANGUO_TEST_DELIVERY_SALVAGE_HTTP=1 runs the requests through the deployed gameserver.
func TestDeliveryEquipmentSalvage(t *testing.T) {
	upstream := deliveryTarget(t)
	if upstream.String() != "http://127.0.0.1:18080" {
		t.Fatal("equipment salvage fixture requires http://127.0.0.1:18080")
	}
	db := openPlayerSystemsFixtureDB(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	player, login, role := createDeliveryRole(t, base, 1001, "salvage")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fixture := newDeliveryPlayerSystems(t, ctx, db, role.Role, role.Nickname)
	const weapon = "purple_equip_weapon"
	const helm = "orange_equip_helm"
	const iron = "refine_iron"
	initialIron, err := fixture.assets.Balance(ctx, role.Role, iron)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.assets.Apply(ctx, role.Role, "seed-salvage-templates", []inventory.Delta{
		{Asset: weapon, Amount: 2}, {Asset: helm, Amount: 1},
	}); err != nil {
		t.Fatal(err)
	}

	deployed := os.Getenv("SANGUO_TEST_DELIVERY_SALVAGE_HTTP") == "1"
	connect := func(player deliveryRequestClient, fixture deliveryPlayerSystems) deliveryRequestClient {
		if deployed {
			return player
		}
		mux := http.NewServeMux()
		inventory.NewHandler(fixture.assets).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if token, ok := gamehttp.Bearer(r.Header.Get("Authorization")); ok && token == player.token {
					r = r.WithContext(gamehttp.WithRole(r.Context(), fixture.role))
				}
				next(w, r)
			}
		})
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		return deliveryRequestClient{client: server.Client(), base: server.URL, token: player.token}
	}
	client := connect(player, fixture)
	type request struct {
		ID string `json:"request_id"`
		inventory.SalvageRequest
	}
	req := request{ID: "salvage-purple", SalvageRequest: inventory.SalvageRequest{Asset: weapon, Quantity: 1}}
	anonymous := client
	anonymous.token = ""
	authCode := 40141
	if deployed {
		authCode = 40101
	}
	anonymous.post("inventory.salvage", req).decode(t, http.StatusUnauthorized, authCode, nil)
	fixture.requireLedger(t, ctx, "inventory.client:salvage-purple", 0)

	const attempts = 4
	responses := make(chan deliveryResponse, attempts)
	for range attempts {
		go func() { responses <- client.post("inventory.salvage", req) }()
	}
	for range attempts {
		res := <-responses
		res.decode(t, http.StatusOK, 0, nil)
		if len(res.Data) != 0 {
			t.Fatalf("unexpected salvage response data %s", res.Data)
		}
	}
	fixture.requireLedger(t, ctx, "inventory.client:salvage-purple", 2)

	client.post("inventory.salvage", request{ID: req.ID, SalvageRequest: inventory.SalvageRequest{Asset: weapon, Quantity: 2}}).
		decode(t, http.StatusConflict, 40943, nil)
	client.post("inventory.salvage", request{ID: "insufficient", SalvageRequest: inventory.SalvageRequest{Asset: weapon, Quantity: 2}}).
		decode(t, http.StatusConflict, 40941, nil)
	fixture.requireLedger(t, ctx, "inventory.client:insufficient", 0)
	client.post("inventory.salvage", request{ID: "salvage-orange", SalvageRequest: inventory.SalvageRequest{Asset: helm, Quantity: 1}}).
		decode(t, http.StatusOK, 0, nil)
	fixture.requireLedger(t, ctx, "inventory.client:salvage-orange", 2)

	player = reloginTutorialRole(t, player, login, role)
	client = connect(player, newDeliveryPlayerSystems(t, ctx, db, role.Role, role.Nickname))
	client.post("inventory.salvage", req).decode(t, http.StatusOK, 0, nil)
	fixture.requireLedger(t, ctx, "inventory.client:salvage-purple", 2)

	var bag inventory.Bag
	client.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	balances := make(map[string]int64, len(bag.Balances))
	for _, balance := range bag.Balances {
		balances[balance.Asset] = balance.Amount
	}
	if balances[weapon] != 1 || balances[helm] != 0 || balances[iron] != initialIron+22 || len(bag.Overflow) != 0 {
		t.Fatalf("unexpected inventory after re-login: weapon=%d helm=%d iron=%d overflow=%d", balances[weapon], balances[helm], balances[iron], len(bag.Overflow))
	}
	t.Logf("isolated role %d, deployed HTTP=%t: four concurrent purple requests settled once, orange settled once, 22 refine_iron persisted after re-login", role.RoleID, deployed)
}
