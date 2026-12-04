package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pkg/clock"
)

func TestRealClaimedPassAndFundRefundDebt(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_REPORT_", "http://127.0.0.1:18088", "sanguo_delivery_batch6_rehearsal_test")
	player, login, card := createDeliveryRole(t, base, 1001, "paidnew")
	old, _, oldCard := createDeliveryRole(t, base, 1001, "paidold")
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401})
	seedDeliveryDailyRole(t, db, oldCard.Role, 190, 0, []int{6401})
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	mode := liveops.NewCommercial(rules, liveops.NewCommercialRepo(db, deps.ids), deps.accounts, deps.assets, nil,
		deps.mailbox, []byte(strings.Repeat("b", 32)), clock.Now)
	harness := deps.handler(t, mode, inventory.NewHandler(deps.assets))
	c, legacy := player, old
	c.base, legacy.base = harness.URL, harness.URL
	payment := base
	payment.base = harness.URL
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := mode.CreditActivity(ctx, card.Role, clock.Now(), "delivery:claimed-refund-pass", 100); err != nil {
		t.Fatal(err)
	}
	t.Log("new role pass XP sourced from the real CreditActivity service; derived official HTTP handler uses current Go refund code and the isolated MySQL database")

	pay := func(endpoint deliveryRequestClient, sku string, fen int64, order liveops.PaymentNotice) liveops.PaymentNotice {
		t.Helper()
		order.SKU, order.PaidFen = sku, fen
		sendDeliveryPaymentNotice(t, endpoint, order).decode(t, http.StatusOK, 0, nil)
		return order
	}
	refund := func(order liveops.PaymentNotice) {
		t.Helper()
		order.Event = "refunded"
		order.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
		order.RefundAt = &order.IssuedAt
		for range 2 {
			var ack deliveryPaymentAck
			sendDeliveryPaymentNotice(t, payment, order).decode(t, http.StatusOK, 0, &ack)
			if ack.State != "refunded" {
				t.Fatalf("expected settled refund: %+v", ack)
			}
		}
	}
	row := func(sku string, fen int64) liveops.PaymentNotice {
		return pay(payment, sku, fen, newDeliveryPaymentNotice(card.Role, sku, sku, fen))
	}
	debt := func(origin, role int64, asset string) int64 {
		t.Helper()
		var amount int64
		err := db.QueryRow(`SELECT COALESCE(JSON_UNQUOTE(JSON_EXTRACT(state_json,?)),0) FROM commercial_profiles WHERE origin_server_id=? AND role_id=?`,
			"$.Debt."+asset, origin, role).Scan(&amount)
		if err != nil {
			t.Fatal(err)
		}
		return amount
	}
	newDebt := func(asset string) int64 { return debt(card.Role.OriginServerID, card.Role.RoleID, asset) }
	refund(row("jade_98", 9800))
	if newDebt("wash_stone") != 80 {
		t.Fatal("the prior real refund did not establish 80 wash-stone debt")
	}
	basePass, plus, fund := row("season_pass_base", 6800), row("season_pass_upgrade", 6000), row("growth_fund", 9800)
	premium := liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "premium", Tier: 1, RequestID: "paidnew-premium"}
	premiumGrants := []inventory.Delta{{Asset: "tiger_tally", Amount: 5}}
	rewardDeliveryCommercial(t, c, premium, premiumGrants)
	rewardDeliveryCommercial(t, c, liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "plus", Tier: 1, RequestID: "paidnew-plus"},
		[]inventory.Delta{{Asset: "forge_stone", Amount: 15}})
	rewardDeliveryCommercial(t, c, liveops.CommercialCommand{Action: "claim", Kind: "fund", Tier: 20, RequestID: "paidnew-fund"},
		[]inventory.Delta{{Asset: "gold", Amount: 800}})
	if newDebt("wash_stone") != 60 {
		t.Fatal("premium reward did not apply the withheld 20 wash stones to existing debt")
	}
	refund(plus)
	if newDebt("forge_stone") != 15 || newDebt("wash_stone") != 60 || newDebt("tiger_tally") != 0 {
		t.Fatal("upgrade refund did not preserve the still-covered premium reward")
	}
	refund(basePass)
	refund(fund)
	if newDebt("forge_stone") != 15 || newDebt("wash_stone") != 80 || newDebt("tiger_tally") != 5 || newDebt("gold") != 800 {
		t.Fatal("refunded paid claims did not add exact delivered amounts and restore the 20 withheld wash stones")
	}
	player = reloginTutorialRole(t, player, login, card)
	c.token = player.token
	var repeated []inventory.Delta
	readDeliveryCommercial(t, c, premium, &repeated)
	if !slices.Equal(repeated, premiumGrants) {
		t.Fatalf("pre-refund paid claim receipt changed after relogin: %+v", repeated)
	}
	data := readDeliveryCommercialStatus(t, c)
	if data.NetPaidFen != 0 || data.Pass["sku:season_pass_base"] != 0 || data.Pass["sku:season_pass_upgrade"] != 0 {
		t.Fatalf("refund did not retain disabled entitlement status: %+v", data)
	}
	t.Log("current claim snapshots: upgrade-only refund added 15 forge stone debt, then base restored 20 withheld wash stones and added 5 tiger tally debt; fund added 800 gold; repeated notifications and original claim receipt intact")

	oldFund := pay(base, "growth_fund", 9800, newDeliveryPaymentNotice(oldCard.Role, "legacy-fund", "growth_fund", 9800))
	rewardDeliveryCommercial(t, old, liveops.CommercialCommand{Action: "claim", Kind: "fund", Tier: 20, RequestID: "paidold-fund"},
		[]inventory.Delta{{Asset: "gold", Amount: 800}})
	var snapshots int
	err = db.QueryRow(`SELECT COUNT(*) FROM commercial_commands WHERE origin_server_id=? AND role_id=? AND request_id LIKE '!commercial:%'`,
		oldCard.Role.OriginServerID, oldCard.Role.RoleID).Scan(&snapshots)
	if err != nil || snapshots != 0 {
		t.Fatalf("native legacy claim unexpectedly has the new snapshot: count=%d error=%v", snapshots, err)
	}
	refund(oldFund)
	if debt(oldCard.Role.OriginServerID, oldCard.Role.RoleID, "gold") != 800 {
		t.Fatal("legacy claimed fund refund did not find its actual positive grant ledger row")
	}
	oldClaim := liveops.CommercialCommand{Action: "claim", Kind: "fund", Tier: 30, RequestID: "paidold-fund-not-owned"}
	legacy.post("liveops.commercial", oldClaim).decode(t, http.StatusConflict, 40991, nil)
	t.Log("native pre-fix claim had no internal snapshot; current refund recovered 800 actual gold from the exact legacy ledger source, never estimated missing older withholding")
}
