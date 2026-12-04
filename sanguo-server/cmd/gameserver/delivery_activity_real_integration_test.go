package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/activity"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
)

type deliveryActivityEventSink struct{ *activity.Service }

func (r deliveryActivityEventSink) RecordGameEvent(ctx context.Context, role model.Role, event model.GameEvent) error {
	return r.RecordActivity(ctx, role, event.ID, event.At, event.Activities)
}

func newDeliveryClockActivity(t *testing.T, d deliverySeasonDependencies, db *sql.DB, at *deliverySeasonClock,
	commercial *liveops.Commercial) *activity.Service {
	t.Helper()
	var templates activity.TemplateRegistry
	if err := activity.RegisterBuiltins(&templates); err != nil {
		t.Fatal(err)
	}
	var states activity.StateRegistry
	for _, row := range []struct {
		metric string
		value  func(account.State) int
	}{
		{"account_level", func(st account.State) int { return st.Level }},
		{"vip_level", func(st account.State) int { return st.VIP }},
		{"main_clears", func(st account.State) int { return st.MainClears }},
	} {
		err := states.Register(row.metric, func(ctx context.Context, role model.Role, _ string) (int64, error) {
			st, err := d.accounts.Progress(ctx, role)
			return int64(row.value(st)), err
		}, withoutActivitySubject)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := states.Register("lifetime_paid_fen", func(ctx context.Context, role model.Role, _ string) (int64, error) {
		return commercial.LifetimePaidFen(ctx, role)
	}, withoutActivitySubject); err != nil {
		t.Fatal(err)
	}
	if err := states.Register("item_balance", d.assets.Balance, d.assets.CanMoveAsset); err != nil {
		t.Fatal(err)
	}
	catalog, err := activity.LoadCatalog(d.configDir, &templates, &states, d.assets.CanMoveAsset)
	if err != nil {
		t.Fatal(err)
	}
	return activity.NewService(catalog, activity.NewMySQLRepo(db, d.ids), d.assets, at.now)
}

func TestRealBatch5TimedActivityAndReceipts(t *testing.T) {
	base, db := openDeliveryBatchRealm(t, 5)
	player, login, card := createDeliveryRole(t, base, 1001, "actrun")
	deps := newDeliverySeasonDependencies(t, db)
	wallTime := time.Now()
	opening := deliveryActivityView(t, player, "opening_recharge_streak")
	fixed := deliveryActivityView(t, player, "campaign_merit_exchange")
	daily := deliveryActivityView(t, player, "daily_online_welfare")
	wheel := deliveryActivityView(t, player, "lucky_wheel")
	if opening.Template != "task_ladder" || fixed.Template != "exchange_shop" || daily.Template != "online_reward" || wheel.Template != "wheel" ||
		wallTime.Before(opening.Window.Start) || !wallTime.Before(opening.Window.End) || !wallTime.Before(fixed.Window.End) {
		t.Fatal("batch 5 fixture requires opening-week, fixed, daily and weekly activity windows")
	}
	t.Logf("activity list HTTP 200/0: opening %s—%s, fixed %s—%s, online %s and wheel %s",
		opening.Window.Start, opening.Window.End, fixed.Window.Start, fixed.Window.End, daily.Window.Key, wheel.Window.Key)
	sign := activity.Command{Action: "check_in", ActivityID: opening.ID, RequestID: "activity-opening-day1"}
	firstSign := doDeliveryActivityWrite(t, player, sign)
	sign.RequestID += "-again"
	player.post("activity.command", sign).decode(t, http.StatusConflict, 49405, nil)
	wheelDraw := activity.Command{Action: "draw", ActivityID: wheel.ID, Quantity: 10, RequestID: "activity-wheel-draw-ten"}
	player.post("activity.command", wheelDraw).decode(t, http.StatusConflict, 49403, nil)

	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6401})
	saveDeliveryFormation(t, player, "activity-pve-formation", 1, 6401)
	for stage := 1; stage <= 5; stage++ {
		clearTutorialCampaignStage(t, player, stage, "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	haveCopper := player.balances(t)["copper"]
	grant := []inventory.Delta{{Asset: "sandtable_merit", Amount: 24}}
	if haveCopper < 22500 {
		grant = append(grant, inventory.Delta{Asset: "copper", Amount: 22500 - haveCopper})
	}
	if err := deps.assets.ApplyWithReason(ctx, card.Role, "delivery:activity-test-grants", "delivery.fixture", grant); err != nil {
		t.Fatal(err)
	}
	t.Logf("activity fixture funds for the test character: %+v", grant)
	before := player.balances(t)
	lottery := doDeliveryActivityWrite(t, player, wheelDraw)
	var draw struct {
		Draws    int64 `json:"draws"`
		Outcomes []struct {
			Pity    bool              `json:"pity"`
			Rewards []inventory.Delta `json:"rewards"`
		} `json:"outcomes"`
	}
	if err := json.Unmarshal(lottery.Data, &draw); err != nil || draw.Draws != 10 || len(draw.Outcomes) != 10 || !draw.Outcomes[9].Pity {
		t.Fatalf("ten wheel draws did not include the tenth-draw guarantee: %v", err)
	}
	moves := []inventory.Delta{{Asset: "copper", Amount: -22500}}
	for _, hit := range draw.Outcomes {
		moves = append(moves, hit.Rewards...)
	}
	verifyDeliverySpecialGrants(t, before, player.balances(t), moves)
	claimDeliveryActivity(t, player, wheel.ID, "wheel_five", "activity-wheel-five", []inventory.Delta{{Asset: "copper_chest", Amount: 1}})
	claimDeliveryActivity(t, player, wheel.ID, "wheel_ten", "activity-wheel-ten", []inventory.Delta{{Asset: "expbook_chest", Amount: 1}})
	t.Log("native activity wheel rejected before 5 clears, then 10 draws paid nine times after the daily free draw; pity appeared at 10, two milestones once")

	exchange := activity.Command{Action: "exchange", ActivityID: fixed.ID, Key: "merit_iron", Quantity: 2, RequestID: "activity-fixed-exchange"}
	player.post("activity.command", exchange).decode(t, http.StatusConflict, 49403, nil)
	paid := newDeliveryPaymentNotice(card.Role, "activity-first-day", "jade_6", 600)
	sendDeliveryPaymentNotice(t, base, paid).decode(t, http.StatusOK, 0, nil)
	if !deliveryActivityOfferAvailable(t, player, fixed.ID, exchange.Key) {
		t.Fatal("real signed recharge did not unlock the fixed activity condition")
	}
	refund := paid
	refund.Event, refund.IssuedAt = "refunded", time.Now().UTC().Truncate(time.Millisecond)
	refund.RefundAt = &refund.IssuedAt
	sendDeliveryPaymentNotice(t, base, refund).decode(t, http.StatusOK, 0, nil)
	player.post("activity.command", exchange).decode(t, http.StatusConflict, 49403, nil)
	replacement := newDeliveryPaymentNotice(card.Role, "activity-first-day-retry", "jade_6", 600)
	sendDeliveryPaymentNotice(t, base, replacement).decode(t, http.StatusOK, 0, nil)
	before = player.balances(t)
	exchanged := doDeliveryActivityWrite(t, player, exchange)
	verifyDeliverySpecialGrants(t, before, player.balances(t), []inventory.Delta{{Asset: "sandtable_merit", Amount: -24}, {Asset: "refine_iron", Amount: 16}})
	over := exchange
	over.RequestID += "-over"
	player.post("activity.command", over).decode(t, http.StatusConflict, 49405, nil)
	t.Log("fixed exchange: no paid amount and refunded paid amount returned HTTP 409/49403; valid replacement paid notice restored condition; two units 24 merit→16 iron once")

	// Use the same domain routes and database, and move only the activity/payment business time.
	at := &deliverySeasonClock{}
	at.set(time.Now())
	commerceRules, err := liveops.LoadCommercialRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	commerce := liveops.NewCommercial(commerceRules, liveops.NewCommercialRepo(db, deps.ids),
		deps.accounts, deps.assets, nil, deps.mailbox, []byte(strings.Repeat("b", 32)), at.now)
	activities := newDeliveryClockActivity(t, deps, db, at, commerce)
	commerce.WithGameEvents(deliveryActivityEventSink{activities})
	harness := deps.handler(t, activity.NewHandler(activities), commerce)
	player = reloginTutorialRole(t, player, login, card)
	injected := player
	injected.base = harness.URL
	verifyDeliveryActivityReceipt(t, injected, firstSign)
	simulateDeliveryOnlineReward(t, injected, at, daily)

	at.set(opening.Window.Start.AddDate(0, 0, 1).Add(time.Minute))
	zeroOnline := deliveryActivityView(t, injected, daily.ID)
	var online struct {
		Seconds int64 `json:"seconds"`
	}
	decodeDeliveryActivityView(t, zeroOnline, &online)
	if zeroOnline.Window.Key == daily.Window.Key || online.Seconds != 0 {
		t.Fatalf("Shanghai midnight did not reset online seconds: %+v %v", online, zeroOnline.Window)
	}
	for day := 2; day <= 3; day++ {
		at.set(opening.Window.Start.AddDate(0, 0, day-1).Add(time.Minute))
		n := newDeliveryPaymentNotice(card.Role, fmt.Sprintf("activity-day-%d", day), "jade_6", 600)
		n.PaidAt, n.IssuedAt = at.now(), at.now()
		sendDeliveryPaymentNotice(t, injected, n).decode(t, http.StatusOK, 0, nil)
		sendDeliveryPaymentNotice(t, injected, n).decode(t, http.StatusOK, 0, nil)
		doDeliveryActivityWrite(t, injected, activity.Command{Action: "check_in", ActivityID: opening.ID, RequestID: fmt.Sprintf("activity-sign-day-%d", day)})
	}
	before = player.balances(t)
	rechargeReward := claimDeliveryActivity(t, injected, opening.ID, "recharge_three_days", "activity-recharge-three",
		[]inventory.Delta{{Asset: "expbook_chest", Amount: 1}})
	claimDeliveryActivity(t, injected, opening.ID, "sign_in_three_days", "activity-sign-three",
		[]inventory.Delta{{Asset: "normal_recruit_token", Amount: 1}})
	verifyDeliverySpecialGrants(t, before, player.balances(t), []inventory.Delta{{Asset: "expbook_chest", Amount: 1}, {Asset: "normal_recruit_token", Amount: 1}})
	at.set(opening.Window.End)
	requireDeliveryActivityClosed(t, injected, opening.ID, "activity-opening-closed")
	verifyDeliveryActivityReceipt(t, injected, rechargeReward)
	at.set(fixed.Window.End)
	requireDeliveryActivityClosed(t, injected, fixed.ID, "activity-fixed-closed")
	verifyDeliveryActivityReceipt(t, injected, exchanged)
	t.Log("injecting Shanghai time: three consecutive recharge/sign days yielded one reward each; each activity disappears at its exact exclusive end and committed receipts remain available")
}

func simulateDeliveryOnlineReward(t *testing.T, c deliveryRequestClient, at *deliverySeasonClock, daily activity.ActivityView) {
	t.Helper()
	cmd := activity.Command{Action: "heartbeat", ActivityID: daily.ID, RequestID: "activity-online-anchor"}
	claim := activity.Command{Action: "claim", ActivityID: daily.ID, Key: "online_5m", RequestID: "activity-online-reward"}
	c.post("activity.command", claim).decode(t, http.StatusConflict, 49403, nil)
	doDeliveryActivityWrite(t, c, cmd)
	for i := 1; i <= 5; i++ {
		at.set(at.now().Add(2 * time.Minute))
		cmd.RequestID = fmt.Sprintf("activity-online-%d", i)
		result := doDeliveryActivityWrite(t, c, cmd)
		var loaded struct {
			Seconds  int64 `json:"seconds"`
			Credited int64 `json:"credited_seconds"`
		}
		if err := json.Unmarshal(result.Data, &loaded); err != nil || loaded.Credited != 60 || loaded.Seconds != 60*int64(i) {
			t.Fatalf("online heartbeat=%+v should credit only a 60s step: %v", loaded, err)
		}
	}
	claimDeliveryActivity(t, c, daily.ID, claim.Key, claim.RequestID, []inventory.Delta{{Asset: "copper", Amount: 1000}})
	t.Log("injected online clock: five 120-second heartbeat gaps each capped at 60, early claim locked, 5-minute 1000 copper reward issued once")
}

func doDeliveryActivityWrite(t *testing.T, c deliveryRequestClient, command activity.Command) activity.ActionResult {
	t.Helper()
	var reply, retry activity.ActionResult
	resp := c.post("activity.command", command)
	if resp.status != http.StatusOK || resp.Code != 0 {
		t.Logf("activity action=%s activity=%s key=%s request=%s", command.Action, command.ActivityID, command.Key, command.RequestID)
	}
	resp.decode(t, http.StatusOK, 0, &reply)
	c.post("activity.command", command).decode(t, http.StatusOK, 0, &retry)
	if !equalDeliveryActivityReceipt(t, reply, retry) || reply.RequestID != command.RequestID {
		t.Fatalf("activity %s did not return the previous receipt", command.RequestID)
	}
	return reply
}

func claimDeliveryActivity(t *testing.T, c deliveryRequestClient, id, key, request string, want []inventory.Delta) activity.ActionResult {
	t.Helper()
	cmd := activity.Command{Action: "claim", ActivityID: id, Key: key, RequestID: request}
	out := doDeliveryActivityWrite(t, c, cmd)
	var rewards struct {
		Rewards []inventory.Delta `json:"rewards"`
	}
	if err := json.Unmarshal(out.Data, &rewards); err != nil || !slices.Equal(rewards.Rewards, want) {
		t.Fatalf("activity claim %s returned %+v, want %+v: %v", key, rewards.Rewards, want, err)
	}
	cmd.RequestID += "-over"
	c.post("activity.command", cmd).decode(t, http.StatusConflict, 49405, nil)
	return out
}

func deliveryActivityView(t *testing.T, c deliveryRequestClient, id string) activity.ActivityView {
	t.Helper()
	var list activity.ListResult
	c.post("activity.command", activity.Command{Action: "list"}).decode(t, http.StatusOK, 0, &list)
	i := slices.IndexFunc(list.Activities, func(a activity.ActivityView) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("activity %s missing from the actual time window list", id)
	}
	return list.Activities[i]
}

func decodeDeliveryActivityView(t *testing.T, view activity.ActivityView, result any) {
	t.Helper()
	raw, err := json.Marshal(view.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, result); err != nil {
		t.Fatal(err)
	}
}

func deliveryActivityOfferAvailable(t *testing.T, c deliveryRequestClient, id, offer string) bool {
	t.Helper()
	var shop struct {
		Offers []struct {
			ID        string `json:"id"`
			Available bool   `json:"available"`
		} `json:"offers"`
	}
	decodeDeliveryActivityView(t, deliveryActivityView(t, c, id), &shop)
	for _, row := range shop.Offers {
		if row.ID == offer {
			return row.Available
		}
	}
	t.Fatalf("activity shop has no offer %q", offer)
	return false
}

func verifyDeliveryActivityReceipt(t *testing.T, c deliveryRequestClient, expected activity.ActionResult) {
	t.Helper()
	var result activity.ActionResult
	c.post("activity.command", activity.Command{Action: "receipt", RequestID: expected.RequestID}).decode(t, http.StatusOK, 0, &result)
	if !equalDeliveryActivityReceipt(t, result, expected) {
		t.Fatalf("activity receipt %s changed after session or window transition", expected.RequestID)
	}
}

func equalDeliveryActivityReceipt(t *testing.T, first, second activity.ActionResult) bool {
	t.Helper()
	// MySQL JSON can reorder object fields when reloading the committed receipt.
	var decoded [2]any
	for i, raw := range []json.RawMessage{first.Data, second.Data} {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded[i]); err != nil {
			t.Fatal(err)
		}
	}
	first.Data, second.Data = nil, nil
	return reflect.DeepEqual(first, second) && reflect.DeepEqual(decoded[0], decoded[1])
}

func requireDeliveryActivityClosed(t *testing.T, c deliveryRequestClient, id, request string) {
	t.Helper()
	var list activity.ListResult
	c.post("activity.command", activity.Command{Action: "list"}).decode(t, http.StatusOK, 0, &list)
	if slices.ContainsFunc(list.Activities, func(a activity.ActivityView) bool { return a.ID == id }) {
		t.Fatalf("activity %s was still listed at its ending instant", id)
	}
	c.post("activity.command", activity.Command{Action: "claim", ActivityID: id, Key: "unused", RequestID: request}).
		decode(t, http.StatusConflict, 49403, nil)
}
