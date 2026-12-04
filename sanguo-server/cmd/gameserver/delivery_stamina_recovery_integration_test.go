package main

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

func TestRealStaminaRecoveryAndPrice(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_STAMINA_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	role, login, card := createDeliveryRole(t, base, 1001, "stamgo")
	seedDeliveryDailyRole(t, db, card.Role, 1, 2, nil)
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := account.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	timing := &deliverySeasonClock{}
	mealWindow := clock.DayStart(clock.Now()).Add(12*time.Hour + 30*time.Minute)
	timing.set(mealWindow)
	timed := account.NewService(account.NewMySQLRepo(db), deps.assets, nil, deps.ids, timing.now, rules)
	harness := deps.handler(t, account.NewHandler(timed))
	client := role
	client.base = harness.URL
	status := func(c deliveryRequestClient) account.Status {
		t.Helper()
		var out account.Status
		c.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &out)
		return out
	}
	type mealRequest struct {
		RequestID string `json:"request_id"`
		Meal      int    `json:"meal"`
	}
	type purchase struct {
		RequestID    string `json:"request_id"`
		ExpectedGold int64  `json:"expected_gold"`
	}
	initial, before := status(client), role.balances(t)
	if initial.Stamina != initial.StaminaCap || len(initial.Meals) != 3 || !initial.Meals[0].Available ||
		initial.Meals[0].Quantity != 60 || initial.Meals[1].Available || initial.NextBuyCost != 50 || initial.PurchaseLimit != 4 {
		t.Fatalf("unexpected official meal or purchase quote: %+v", initial)
	}
	client.post("account.stamina.meal", mealRequest{"evening-too-early", 2}).decode(t, http.StatusConflict, 1108, nil)
	claim := mealRequest{"midday-stamina", 1}
	var meal, mealReplay account.MutationResult
	client.post("account.stamina.meal", claim).decode(t, http.StatusOK, 0, &meal)
	client.post("account.stamina.meal", claim).decode(t, http.StatusOK, 0, &mealReplay)
	client.post("account.stamina.meal", mealRequest{"midday-new-key", 1}).decode(t, http.StatusConflict, 1108, nil)
	if meal.Stamina != initial.Stamina+60 || mealReplay != meal {
		t.Fatal("meal did not credit once above the natural cap")
	}
	first := purchase{"stamina-quoted-first", 50}
	var firstBuy account.MutationResult
	client.post("account.stamina.buy", first).decode(t, http.StatusOK, 0, &firstBuy)
	client.post("account.stamina.buy", purchase{"stamina-quoted-second", 50}).decode(t, http.StatusOK, 0, nil)
	quoted := status(client)
	if quoted.Stamina != initial.Stamina+300 || quoted.NextBuyCost != 80 || quoted.StaminaBuys != 2 {
		t.Fatalf("unexpected third quote or balance: %+v", quoted)
	}
	client.post("account.stamina.buy", purchase{"stamina-expired-price", 50}).decode(t, http.StatusConflict, 1114, nil)
	unchanged := status(client)
	if unchanged.Stamina != quoted.Stamina || unchanged.StaminaBuys != quoted.StaminaBuys ||
		role.balances(t)[inventory.Gold] != before[inventory.Gold]-100 {
		t.Fatal("the stale price changed the wallet or purchase count")
	}
	third := purchase{"stamina-expired-price", 80}
	var bought account.MutationResult
	client.post("account.stamina.buy", third).decode(t, http.StatusOK, 0, &bought)
	client.post("account.stamina.buy", purchase{third.RequestID, 50}).decode(t, http.StatusConflict, 1107, nil)
	role = reloginTutorialRole(t, role, login, card)
	client.token = role.token
	var buyReplay account.MutationResult
	client.post("account.stamina.buy", third).decode(t, http.StatusOK, 0, &buyReplay)
	restored := status(client)
	if buyReplay != bought || restored.Stamina != initial.Stamina+420 || !restored.Meals[0].Claimed ||
		restored.StaminaBuys != 3 || role.balances(t)[inventory.Gold] != before[inventory.Gold]-180 {
		t.Fatal("stamina purchase and meal did not restore from the official session")
	}
	timing.set(mealWindow.AddDate(0, 0, 1))
	next := status(client)
	if next.Stamina != restored.Stamina || next.Meals[0].Claimed || !next.Meals[0].Available ||
		next.StaminaBuys != 0 || next.NextBuyCost != 50 {
		t.Fatalf("next business day did not refresh meal and quota without removing excess stamina: %+v", next)
	}
	t.Log("noon meal +60, three buys +360 at 50/50/80 gold, stale quote did not charge, same-key receipt and Shanghai day reset survived formal relogin")

	if os.Getenv("SANGUO_TEST_UNITY_STAMINA") == "1" {
		const listen = "127.0.0.1:18118"
		const fixture = "unity-18118-stamina-recovery.json"
		user, credentials, character := createDeliveryRole(t, base, 1001, "stamui")
		if err := deps.assets.ApplyWithReason(context.Background(), character.Role, "delivery:stamina-interface", "delivery.fixture",
			[]inventory.Delta{{Asset: inventory.Gold, Amount: 180}}); err != nil {
			t.Fatal(err)
		}
		timing.set(mealWindow)
		serveDeliveryUnityRealm(t, listen, base.base, harness.URL, timing, "account.status", "account.stamina.meal", "account.stamina.buy")
		user.base = "http://" + listen
		exportDeliveryWindowsRole(t, fixture, user, credentials, character, nil)
		runDeliveryUnitySeason(t, user.base, fixture, "MainCityClaimsMealAndBuysStaminaAtTheQuotedPrice", "batch2-stamina-formal.xml")
	}
}
