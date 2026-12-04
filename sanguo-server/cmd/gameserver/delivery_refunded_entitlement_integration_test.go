package main

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pkg/clock"
)

func TestRealRefundedPassAndFundUnclaimedRewards(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_REPORT_", "http://127.0.0.1:18088", "sanguo_delivery_batch6_rehearsal_test")
	c, login, card := createDeliveryRole(t, base, 1001, "refundp")
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401})
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	service := liveops.NewCommercial(rules, liveops.NewCommercialRepo(db, deps.ids), deps.accounts, deps.assets, nil,
		deps.mailbox, []byte(strings.Repeat("b", 32)), clock.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	expectedXP := readDeliveryCommercialStatus(t, c).Pass["experience"] + 200
	if err := service.CreditActivity(ctx, card.Role, clock.Now(), "delivery:refund-pass-activity", 200); err != nil {
		t.Fatal(err)
	}
	t.Log("fixture only: credited the new player's pass through the real activity-credit service with 200 activity points")
	pay := func(sku string, fen int64) liveops.PaymentNotice {
		t.Helper()
		row := newDeliveryPaymentNotice(card.Role, sku, sku, fen)
		sendDeliveryPaymentNotice(t, base, row).decode(t, http.StatusOK, 0, nil)
		return row
	}
	basePass := pay("season_pass_base", 6800)
	upgrade := pay("season_pass_upgrade", 6000)
	fund := pay("growth_fund", 9800)
	owned := readDeliveryCommercialStatus(t, c)
	if owned.NetPaidFen != 22600 || owned.Pass["experience"] != expectedXP ||
		owned.Pass["sku:season_pass_base"] != 1 || owned.Pass["sku:season_pass_upgrade"] != 1 {
		t.Fatalf("expected both active pass tracks before refund: %+v", owned)
	}
	refund := func(n liveops.PaymentNotice) {
		t.Helper()
		n.Event = "refunded"
		n.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
		n.RefundAt = &n.IssuedAt
		for range 2 {
			var ack deliveryPaymentAck
			sendDeliveryPaymentNotice(t, base, n).decode(t, http.StatusOK, 0, &ack)
			if ack.Order != n.Order || ack.State != "refunded" {
				t.Fatalf("refund acknowledgement: %+v", ack)
			}
		}
	}
	refund(upgrade)
	paidTier := liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "plus", Tier: 2, RequestID: "refundp-plus-unclaimed"}
	c.post("liveops.commercial", paidTier).decode(t, http.StatusConflict, 40991, nil)
	status := readDeliveryCommercialStatus(t, c)
	if status.NetPaidFen != 16600 || status.Pass["sku:season_pass_upgrade"] != 0 || status.Pass["sku:season_pass_base"] != 1 {
		t.Fatalf("refunded upgrade or still-active base not reflected in status: %+v", status)
	}
	t.Log("upgrade-only refund removed the unpaid higher track from status and denied an unclaimed reward with HTTP 409/40991; base track remained active")
	premium := liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "premium", Tier: 1, RequestID: "refundp-paid-premium"}
	premiumGrants := []inventory.Delta{{Asset: "wash_stone", Amount: 20}, {Asset: "tiger_tally", Amount: 5}}
	rewardDeliveryCommercial(t, c, premium, premiumGrants)
	refund(basePass)
	refund(fund)
	c = reloginTutorialRole(t, c, login, card)
	before := c.balances(t)
	paidTier.Key, paidTier.RequestID = "premium", "refundp-premium-unclaimed"
	c.post("liveops.commercial", paidTier).decode(t, http.StatusConflict, 40991, nil)
	fundClaim := liveops.CommercialCommand{Action: "claim", Kind: "fund", Tier: 20, RequestID: "refundp-fund-unclaimed"}
	c.post("liveops.commercial", fundClaim).decode(t, http.StatusConflict, 40991, nil)
	var recovered []inventory.Delta
	readDeliveryCommercial(t, c, premium, &recovered)
	if !reflect.DeepEqual(recovered, premiumGrants) || !reflect.DeepEqual(c.balances(t), before) {
		t.Fatal("refund changed the historical paid claim or granted any unclaimed assets")
	}
	restored := readDeliveryCommercialStatus(t, c)
	if restored.NetPaidFen != 0 || restored.Pass["experience"] != expectedXP ||
		restored.Pass["sku:season_pass_base"] != 0 || restored.Pass["sku:season_pass_upgrade"] != 0 {
		t.Fatalf("refund status did not recover on relogin: %+v", restored)
	}
	free := liveops.CommercialCommand{Action: "claim", Kind: "pass", Key: "free", Tier: 1, RequestID: "refundp-free"}
	rewardDeliveryCommercial(t, c, free, []inventory.Delta{{Asset: "normal_recruit_token", Amount: 2}})
	var orders, historicalBuckets int
	err = db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM commercial_orders WHERE origin_server_id=? AND role_id=? AND refund_micros>0),
		(SELECT COUNT(*) FROM commercial_buckets WHERE origin_server_id=? AND role_id=? AND amount=1
		 AND bucket_key IN ('sku:season_pass_base','sku:season_pass_upgrade','sku:growth_fund'))`,
		card.Role.OriginServerID, card.Role.RoleID, card.Role.OriginServerID, card.Role.RoleID).Scan(&orders, &historicalBuckets)
	if err != nil || orders != 3 || historicalBuckets != 3 {
		t.Fatalf("entitlement refund must keep all purchase rows and purchase-limit markers: orders=%d buckets=%d: %v", orders, historicalBuckets, err)
	}
	t.Log("base and fund refunds: unclaimed premium and fund HTTP 409/40991 after relogin; old claim receipt unchanged, free reward remains claimable, 3 refunded order rows and 3 historical purchase counters kept")
}
