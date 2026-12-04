package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
)

type deliveryPaymentAck struct {
	Channel string `json:"channel"`
	Order   string `json:"order_id"`
	State   string `json:"state"`
}

type deliveryCommercialStatus struct {
	NetPaidFen int64 `json:"net_paid_fen"`
	VIP        struct {
		Level   int `json:"vip"`
		Stamina int `json:"stamina_buys"`
	} `json:"vip"`
	Silver  []liveops.MonthlyWindow
	Supreme []liveops.MonthlyWindow
	Pass    map[string]int64          `json:"pass"`
	Claims  []deliveryCommercialClaim `json:"claims"`
}

type deliveryCommercialClaim struct {
	Kind      string            `json:"kind"`
	Key       string            `json:"key"`
	Tier      int               `json:"tier"`
	Day       int               `json:"day"`
	Claimed   bool              `json:"claimed"`
	Claimable bool              `json:"claimable"`
	Grants    []inventory.Delta `json:"grants"`
}

type deliveryCommerceProduct struct {
	ID     string            `json:"sku_id"`
	Price  int64             `json:"price_fen"`
	Grants []inventory.Delta `json:"grants"`
}

func TestRealBatch5SignedPaymentsRefundAndClaims(t *testing.T) {
	base, db := openDeliveryBatchRealm(t, 5)
	buyer, login, card := createDeliveryRole(t, base, 1001, "payrun")
	other, _, otherRole := createDeliveryRole(t, base, 1001, "payoth")
	var products []deliveryCommerceProduct
	readDeliveryCommercial(t, buyer, liveops.CommercialCommand{Action: "products"}, &products)
	jade := slices.IndexFunc(products, func(item deliveryCommerceProduct) bool { return item.ID == "jade_6" })
	if jade < 0 || products[jade].Price != 600 || !slices.Equal(products[jade].Grants, []inventory.Delta{{Asset: "dragon_jade", Amount: 60}}) {
		t.Fatalf("commercial products did not expose the configured 600-fen package")
	}
	before := buyer.balances(t)
	beforeOther := other.balances(t)
	notice := newDeliveryPaymentNotice(card.Role, "jade-6", "jade_6", 600)
	raw, signature := signDeliveryPayment(t, notice)
	sendDeliveryPayment(t, base, append(slices.Clone(raw), ' '), signature).decode(t, http.StatusUnauthorized, 40192, nil)
	sendDeliveryPayment(t, base, raw, "").decode(t, http.StatusUnauthorized, 40192, nil)
	badAmount := notice
	badAmount.PaidFen = 601
	sendDeliveryPaymentNotice(t, base, badAmount).decode(t, http.StatusBadRequest, 40091, nil)
	late := notice
	late.IssuedAt = late.IssuedAt.Add(-6 * time.Minute)
	late.PaidAt = late.IssuedAt
	sendDeliveryPaymentNotice(t, base, late).decode(t, http.StatusBadRequest, 40091, nil)

	start := make(chan struct{})
	responses := make(chan deliveryResponse, 3)
	for range 3 {
		go func() {
			<-start
			responses <- sendDeliveryPayment(t, base, raw, signature)
		}()
	}
	close(start)
	for range 3 {
		var ack deliveryPaymentAck
		(<-responses).decode(t, http.StatusOK, 0, &ack)
		if ack != (deliveryPaymentAck{Channel: notice.Channel, Order: notice.Order, State: "paid"}) {
			t.Fatalf("same order payment acknowledgement disagrees: %+v", ack)
		}
	}
	claimedOther := notice
	claimedOther.Role = otherRole.Role
	sendDeliveryPaymentNotice(t, base, claimedOther).decode(t, http.StatusConflict, 40992, nil)
	paid := readDeliveryCommercialStatus(t, buyer)
	wallet := buyer.balances(t)
	if paid.NetPaidFen != 600 || paid.VIP.Level != 1 || paid.VIP.Stamina != 3 || wallet["dragon_jade"] != before["dragon_jade"]+60 ||
		wallet["gold"] != before["gold"] || other.balances(t)["dragon_jade"] != beforeOther["dragon_jade"] {
		t.Fatalf("signed 600-fen order produced unexpected payment state: %+v wallet=%+v", paid, wallet)
	}
	verifyDeliveryRechargeScore(t, buyer, card.Role, 60)
	t.Logf("local channel signed order %s: tampered and missing proof HTTP 401/40192, invalid amount and stale envelope HTTP 400/40091, three concurrent retries HTTP 200/0 and 60 jade once; cross-role/order HTTP 409/40992",
		notice.Order)

	vip := liveops.CommercialCommand{Action: "claim", Kind: "vip", Tier: 1, RequestID: "payrun-vip-1"}
	rewardDeliveryCommercial(t, buyer, vip, []inventory.Delta{
		{Asset: "gold", Amount: 50}, {Asset: "advanced_recruit_token", Amount: 1}, {Asset: "wash_stone", Amount: 10},
	})
	first := liveops.CommercialCommand{Action: "claim", Kind: "first", Tier: 1, RequestID: "payrun-first-1"}
	rewardDeliveryCommercial(t, buyer, first, []inventory.Delta{
		{Asset: "general_4201", Amount: 1}, {Asset: "purple_equip_weapon", Amount: 1}, {Asset: "advanced_recruit_token", Amount: 5},
	})
	var generals []formation.OwnedGeneral
	buyer.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &generals)
	if !slices.ContainsFunc(generals, func(row formation.OwnedGeneral) bool { return row.GeneralID == 4201 }) {
		t.Fatal("first recharge reward was absent from the actual roster")
	}
	var beforeRefund = buyer.balances(t)
	refund := notice
	refund.Event = "refunded"
	refund.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
	refund.RefundAt = &refund.IssuedAt
	unknown := refund
	unknown.Order += "-missing"
	sendDeliveryPaymentNotice(t, base, unknown).decode(t, http.StatusNotFound, 40491, nil)
	for range 2 {
		var ack deliveryPaymentAck
		sendDeliveryPaymentNotice(t, base, refund).decode(t, http.StatusOK, 0, &ack)
		if ack.State != "refunded" || ack.Order != notice.Order {
			t.Fatalf("refund acknowledgement %+v", ack)
		}
	}
	var ack deliveryPaymentAck
	sendDeliveryPaymentNotice(t, base, notice).decode(t, http.StatusOK, 0, &ack)
	if ack.State != "refunded" {
		t.Fatal("duplicate successful payment after refund did not return the current refund state")
	}
	var storedPaid, refundAt, debt int64
	err := db.QueryRow(`SELECT o.paid_fen,o.refund_event_micros,
		JSON_UNQUOTE(JSON_EXTRACT(p.state_json,'$.Debt.dragon_jade'))
		FROM commercial_orders o JOIN commercial_profiles p ON p.origin_server_id=o.origin_server_id AND p.role_id=o.role_id
		WHERE o.channel=? AND o.order_id=? AND o.origin_server_id=? AND o.role_id=?`,
		notice.Channel, notice.Order, card.Role.OriginServerID, card.Role.RoleID).Scan(&storedPaid, &refundAt, &debt)
	refunded := readDeliveryCommercialStatus(t, buyer)
	if err != nil || storedPaid != 600 || refundAt != refund.IssuedAt.UnixMicro() || debt != 60 ||
		refunded.NetPaidFen != 0 || refunded.VIP.Level != 1 || buyer.balances(t)["dragon_jade"] != beforeRefund["dragon_jade"] {
		t.Fatalf("refund must retain VIP and wallet while recording debt: status=%+v original=%d refund timestamp=%d debt=%d error=%v",
			refunded, storedPaid, refundAt, debt, err)
	}
	verifyDeliveryRechargeScore(t, buyer, card.Role, 0)
	t.Log("signed refund HTTP 200/0 and identical retry: net paid 600→0, opening rank 60→0, 60 jade debt recorded, VIP1 retained; original paid notice returned refunded")

	replacement := newDeliveryPaymentNotice(card.Role, "jade-replacement", "jade_6", 600)
	sendDeliveryPaymentNotice(t, base, replacement).decode(t, http.StatusOK, 0, nil)
	if buyer.balances(t)["dragon_jade"] != beforeRefund["dragon_jade"] {
		t.Fatal("replacement payment did not repay 60 jade debt before increasing wallet")
	}
	verifyDeliveryRechargeScore(t, buyer, card.Role, 60)
	first.RequestID += "-again"
	buyer.post("liveops.commercial", first).decode(t, http.StatusConflict, 40992, nil)
	day := liveops.CommercialCommand{Action: "claim", Kind: "first_day", Tier: 1, Day: 1, RequestID: "payrun-first-day"}
	rewardDeliveryCommercial(t, buyer, day, []inventory.Delta{{Asset: "gold", Amount: 100}})
	exchangeBefore := buyer.balances(t)
	exchange := struct {
		RequestID string `json:"request_id"`
		inventory.ExchangeRequest
	}{"payrun-jade-for-gold", inventory.ExchangeRequest{From: "dragon_jade", To: "gold", Units: 20}}
	buyer.post("inventory.exchange", exchange).decode(t, http.StatusOK, 0, nil)
	buyer.post("inventory.exchange", exchange).decode(t, http.StatusOK, 0, nil)
	wallet = buyer.balances(t)
	if wallet["dragon_jade"] != exchangeBefore["dragon_jade"]-20 || wallet["gold"] != exchangeBefore["gold"]+20 {
		t.Fatalf("jade conversion did not settle once: before=%+v after=%+v", exchangeBefore, wallet)
	}
	verifyDeliveryRechargeScore(t, buyer, card.Role, 60)
	t.Log("replacement signed payment repaid 60 jade debt; first-day reward and jade→gold 20:20 via player API each credited once, conversion did not add paid score")

	silver := newDeliveryPaymentNotice(card.Role, "silver", "silver_card", 3000)
	sendDeliveryPaymentNotice(t, base, silver).decode(t, http.StatusOK, 0, nil)
	sendDeliveryPaymentNotice(t, base, silver).decode(t, http.StatusOK, 0, nil)
	rewardDeliveryCommercial(t, buyer, liveops.CommercialCommand{Action: "claim", Kind: "card", Key: "silver_card", RequestID: "payrun-silver-daily"},
		[]inventory.Delta{{Asset: "gold", Amount: 300}})
	buyer = reloginTutorialRole(t, buyer, login, card)
	restored := readDeliveryCommercialStatus(t, buyer)
	if restored.NetPaidFen != 3600 || restored.VIP.Level != 2 || len(restored.Silver) != 1 ||
		buyer.balances(t)["dragon_jade"] != wallet["dragon_jade"]+300 || buyer.balances(t)["gold"] != wallet["gold"]+300 {
		t.Fatalf("monthly card state or balance did not restore: %+v", restored)
	}
	var orders, ledgerRows, jadeTotal int64
	err = db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM commercial_orders WHERE origin_server_id=? AND role_id=? AND channel=?),
		(SELECT COUNT(*) FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND currency_type='dragon_jade' AND reason='commercial.payment'),
		(SELECT COALESCE(SUM(delta),0) FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND currency_type='dragon_jade' AND reason='commercial.payment')`,
		card.Role.OriginServerID, card.Role.RoleID, notice.Channel, card.Role.OriginServerID, card.Role.RoleID,
		card.Role.OriginServerID, card.Role.RoleID).Scan(&orders, &ledgerRows, &jadeTotal)
	if err != nil || orders != 3 || ledgerRows != 2 || jadeTotal != 360 {
		t.Fatalf("SQL channel orders=%d paid jade rows=%d grants=%d: %v", orders, ledgerRows, jadeTotal, err)
	}
	t.Log("silver-card signed 3000-fen payment delivered 300 jade and the daily claim 300 gold once, re-login restored VIP2 and one monthly window; MySQL 3 orders and two jade ledger rows totaling 360")
}

func newDeliveryPaymentNotice(role model.Role, id, sku string, fen int64) liveops.PaymentNotice {
	at := time.Now().UTC().Truncate(time.Millisecond)
	return liveops.PaymentNotice{Event: "paid", Channel: "delivery_fixture", Order: fmt.Sprintf("%d-%s", role.RoleID, id),
		SKU: sku, Role: role, PaidFen: fen, PaidAt: at, IssuedAt: at}
}

func signDeliveryPayment(t *testing.T, notice liveops.PaymentNotice) ([]byte, string) {
	t.Helper()
	raw, err := json.Marshal(notice)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(strings.Repeat("b", 32)))
	_, _ = mac.Write([]byte("sanguo-payment-v1\n"))
	_, _ = mac.Write(raw)
	return raw, "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func sendDeliveryPaymentNotice(t *testing.T, base deliveryRequestClient, note liveops.PaymentNotice) deliveryResponse {
	t.Helper()
	raw, signature := signDeliveryPayment(t, note)
	return sendDeliveryPayment(t, base, raw, signature)
}

func sendDeliveryPayment(t *testing.T, base deliveryRequestClient, raw []byte, signature string) (out deliveryResponse) {
	t.Helper()
	const endpoint = "/api/game/v1/liveops.payment"
	out.path = endpoint
	req, err := http.NewRequest(http.MethodPost, base.base+endpoint, bytes.NewReader(raw))
	if err != nil {
		out.err = err
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Game-Payment-Signature", signature)
	resp, err := base.client.Do(req)
	if err != nil {
		out.err = err
		return
	}
	defer resp.Body.Close()
	out.status = resp.StatusCode
	out.err = json.NewDecoder(resp.Body).Decode(&out.deliveryEnvelope)
	return
}

func readDeliveryCommercial(t *testing.T, c deliveryRequestClient, command liveops.CommercialCommand, dst any) {
	t.Helper()
	out := c.post("liveops.commercial", command)
	if out.status != http.StatusOK || out.Code != 0 {
		t.Logf("commercial action=%s kind=%s key=%s tier=%d request=%s", command.Action, command.Kind, command.Key, command.Tier, command.RequestID)
	}
	out.decode(t, http.StatusOK, 0, dst)
}

func readDeliveryCommercialStatus(t *testing.T, c deliveryRequestClient) deliveryCommercialStatus {
	t.Helper()
	var status deliveryCommercialStatus
	readDeliveryCommercial(t, c, liveops.CommercialCommand{Action: "status"}, &status)
	return status
}

func rewardDeliveryCommercial(t *testing.T, c deliveryRequestClient, claim liveops.CommercialCommand, wanted []inventory.Delta) {
	t.Helper()
	before := c.balances(t)
	var first, again []inventory.Delta
	readDeliveryCommercial(t, c, claim, &first)
	readDeliveryCommercial(t, c, claim, &again)
	if !slices.Equal(first, wanted) || !reflect.DeepEqual(first, again) {
		t.Fatalf("commercial reward %s/%d actual=%+v retry=%+v want=%+v", claim.Kind, claim.Tier, first, again, wanted)
	}
	after := c.balances(t)
	for _, grant := range wanted {
		if !strings.HasPrefix(grant.Asset, "general_") && after[grant.Asset] != before[grant.Asset]+grant.Amount {
			t.Fatalf("commercial reward %s did not credit %+v once", claim.Kind, grant)
		}
	}
	claim.RequestID += "-repeat"
	c.post("liveops.commercial", claim).decode(t, http.StatusConflict, 40992, nil)
}

func verifyDeliveryRechargeScore(t *testing.T, c deliveryRequestClient, role model.Role, expected int64) {
	t.Helper()
	var boards []struct {
		Board   string `json:"board"`
		Leaders []struct {
			Role  model.Role `json:"role"`
			Score int64      `json:"score"`
		} `json:"leaders"`
	}
	const opening = "open_server_recharge_rank"
	readDeliveryCommercial(t, c, liveops.CommercialCommand{Action: "ranking", Key: opening}, &boards)
	if len(boards) != 1 || boards[0].Board != opening {
		t.Fatalf("expected exactly one opening recharge leaderboard: %+v", boards)
	}
	var got int64
	for _, row := range boards[0].Leaders {
		if row.Role == role {
			got = row.Score
		}
	}
	if got != expected {
		t.Fatalf("opening checkout score=%d want=%d", got, expected)
	}
}
