package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/sandtable"
	"sanguo-server/internal/sheji"
)

type deliveryVIPTier struct {
	Level    int                        `json:"vip"`
	RMB      int64                      `json:"rmb"`
	Stamina  int                        `json:"stamina_buys"`
	Quick    int                        `json:"quick_afk"`
	Dungeons int                        `json:"dungeon_buys"`
	AFK      float64                    `json:"afk_bonus"`
	Unlocks  map[string]json.RawMessage `json:"unlocks"`
	Free     []inventory.Delta          `json:"free_once"`
}

type deliveryVIPView struct {
	NetPaid int64                     `json:"net_paid_fen"`
	Tier    deliveryVIPTier           `json:"vip"`
	Claims  []deliveryCommercialClaim `json:"claims"`
}

func TestRealVIPThresholdsRefundAndGamePrivileges(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_VIP_", "http://127.0.0.1:18129", "sanguo_delivery_vip_test")
	setDeliveryInnateServerDay(t, db, 18)
	client, login, card := createDeliveryRole(t, base, 1001, "viprun")
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6101, 6201, 6301, 6401, 6102, 6202})
	deps := newDeliverySeasonDependencies(t, db)
	if err := deps.assets.ApplyWithReason(context.Background(), card.Role, "vip-test-fixture", "delivery.fixture", []inventory.Delta{
		{Asset: inventory.Gold, Amount: 10000}, {Asset: "wash_stone", Amount: 1000},
	}); err != nil {
		t.Fatal(err)
	}
	update, err := db.Exec("UPDATE players SET main_clears=15,main_stage_id=16,ftue_flags=31 WHERE player_id=? AND server_id=1001 AND origin_server_id=1001", card.RoleID)
	checkFixtureRows(t, update, err, 1)
	saveDeliveryFormation(t, client, "vip-live-campaign", 6, 6401)
	version := copyDeliveryConflictFormation(t, client, formation.Arena, 6, "vip-live-defense")
	client.post("formation.defense.publish", formation.PublishRequest{RequestID: "vip-live-defense-publish", Version: version}).decode(t, http.StatusOK, 0, nil)

	cfg := readDeliveryDivineConfig[struct {
		Tiers []deliveryVIPTier `json:"vip_levels"`
	}](t, deps.configDir, "vip_commercial.json")
	wantRMB := [...]int64{0, 6, 30, 98, 200, 500, 1000, 2000, 3500, 6000, 10000, 16000, 25000, 40000, 60000, 90000, 140000, 200000, 300000}
	if len(cfg.Tiers) != len(wantRMB) {
		t.Fatal("VIP catalog does not cover level 0 through 18")
	}
	for level, row := range cfg.Tiers {
		if row.Level != level || row.RMB != wantRMB[level] {
			t.Fatalf("VIP%d threshold %+v", level, row)
		}
	}
	var products []deliveryCommerceProduct
	readDeliveryCommercial(t, client, liveops.CommercialCommand{Action: "products"}, &products)
	jades := slices.DeleteFunc(slices.Clone(products), func(row deliveryCommerceProduct) bool { return !strings.HasPrefix(row.ID, "jade_") })
	slices.SortFunc(jades, func(a, b deliveryCommerceProduct) int { return int(b.Price - a.Price) })
	minimum := slices.IndexFunc(jades, func(row deliveryCommerceProduct) bool { return row.ID == "jade_6" })
	if minimum < 0 || jades[minimum].Price != 600 {
		t.Fatal("the minimum jade package does not cost 600 fen")
	}
	supreme := slices.IndexFunc(products, func(row deliveryCommerceProduct) bool { return row.ID == "supreme_card" })
	if supreme < 0 || products[supreme].Price != 6800 {
		t.Fatal("the exact VIP2 to VIP3 step needs the configured 6800-fen supreme card")
	}

	var paidFen int64
	var orders int
	post := func(product deliveryCommerceProduct) liveops.PaymentNotice {
		t.Helper()
		orders++
		notice := newDeliveryPaymentNotice(card.Role, fmt.Sprintf("vip-order-%d", orders), product.ID, product.Price)
		var receipt deliveryPaymentAck
		sendDeliveryPaymentNotice(t, base, notice).decode(t, http.StatusOK, 0, &receipt)
		if receipt.State != "paid" || receipt.Order != notice.Order {
			t.Fatalf("bad signature-payment receipt %+v", receipt)
		}
		paidFen += product.Price
		return notice
	}
	checkTier := func(level int, balance int64) deliveryVIPView {
		t.Helper()
		var got deliveryVIPView
		readDeliveryCommercial(t, client, liveops.CommercialCommand{Action: "status"}, &got)
		want := cfg.Tiers[level]
		if got.NetPaid != balance || got.Tier.Level != level || got.Tier.RMB != want.RMB || got.Tier.Stamina != want.Stamina ||
			got.Tier.Quick != want.Quick || got.Tier.Dungeons != want.Dungeons || got.Tier.AFK != want.AFK {
			t.Fatalf("VIP%d expected net=%d and %+v, got net=%d tier=%+v", level, balance, want, got.NetPaid, got.Tier)
		}
		wantUnlocks := make(map[string]string)
		for _, row := range cfg.Tiers[:level+1] {
			for k, v := range row.Unlocks {
				wantUnlocks[k] = string(v)
			}
		}
		gotUnlocks := make(map[string]string)
		for k, v := range got.Tier.Unlocks {
			gotUnlocks[k] = string(v)
		}
		if !maps.Equal(gotUnlocks, wantUnlocks) {
			t.Fatalf("VIP%d cumulative privilege keys differ: have=%v want=%v", level, gotUnlocks, wantUnlocks)
		}
		checkDeliveryVIPLiveLimits(t, client, want)
		return got
	}

	checkTier(0, 0)
	work := &deliveryVIPPrivilegeTest{t: t, c: client, db: db, owner: card.RoleID}
	work.atTier(0)
	var final liveops.PaymentNotice
	for level := 1; level < len(cfg.Tiers); level++ {
		threshold := cfg.Tiers[level].RMB * 100
		lastPack := jades[minimum]
		if level == 3 {
			lastPack = products[supreme]
		}
		if gap := threshold - paidFen - lastPack.Price; gap > 0 {
			for _, item := range deliveryVIPExactOrders(t, jades, gap) {
				post(item)
			}
		}
		checkTier(level-1, threshold-lastPack.Price)
		final = post(lastPack)
		state := checkTier(level, threshold)
		claim := slices.IndexFunc(state.Claims, func(c deliveryCommercialClaim) bool { return c.Kind == "vip" && c.Tier == level })
		if claim < 0 || !state.Claims[claim].Claimable || state.Claims[claim].Claimed || !slices.Equal(state.Claims[claim].Grants, cfg.Tiers[level].Free) {
			t.Fatalf("VIP%d exact threshold did not unlock the configured one-time chest", level)
		}
		if level == 1 || level == 18 {
			sendDeliveryPaymentNotice(t, base, final).decode(t, http.StatusOK, 0, nil)
			checkTier(level, threshold)
			rewardDeliveryCommercial(t, client, liveops.CommercialCommand{Action: "claim", Kind: "vip", Tier: level, RequestID: fmt.Sprintf("vip-live-box-%d", level)}, cfg.Tiers[level].Free)
		}
		work.atTier(level)
		t.Logf("signed threshold VIP%d: exact %d fen, limits stamina=%d quickAFK=%d daily=%d, offline=%.0f%% and %d cumulative unlocks",
			level, threshold, cfg.Tiers[level].Stamina, cfg.Tiers[level].Quick, cfg.Tiers[level].Dungeons, cfg.Tiers[level].AFK*100, len(state.Tier.Unlocks))
	}

	if paidFen != 30000000 {
		t.Fatalf("wrong accumulated payment %d", paidFen)
	}
	refund := final
	refund.Event = "refunded"
	refund.IssuedAt = time.Now().UTC().Truncate(time.Millisecond)
	refund.RefundAt = &refund.IssuedAt
	for range 2 {
		var ack deliveryPaymentAck
		sendDeliveryPaymentNotice(t, base, refund).decode(t, http.StatusOK, 0, &ack)
		if ack.State != "refunded" || ack.Order != final.Order {
			t.Fatalf("bad idempotent refund acknowledgement %+v", ack)
		}
	}
	client = reloginTutorialRole(t, client, login, card)
	restored := checkTier(18, paidFen-jades[minimum].Price)
	if !slices.ContainsFunc(restored.Claims, func(c deliveryCommercialClaim) bool {
		return c.Kind == "vip" && c.Tier == 18 && c.Claimed && !c.Claimable
	}) {
		t.Fatal("relogin lost the already-claimed VIP18 chest")
	}
	var rows, paid, vip, debt int64
	err = db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM commercial_orders WHERE channel=? AND origin_server_id=? AND role_id=?),
		(SELECT COALESCE(SUM(IF(refund_event_micros=0,paid_fen,0)),0) FROM commercial_orders WHERE channel=? AND origin_server_id=? AND role_id=?),
		(SELECT vip_level FROM players WHERE server_id=1001 AND player_id=?),
		(SELECT JSON_UNQUOTE(JSON_EXTRACT(state_json,'$.Debt.dragon_jade')) FROM commercial_profiles WHERE origin_server_id=? AND role_id=?)`,
		final.Channel, card.OriginServerID, card.RoleID, final.Channel, card.OriginServerID, card.RoleID,
		card.RoleID, card.OriginServerID, card.RoleID).Scan(&rows, &paid, &vip, &debt)
	if err != nil || rows != int64(orders) || paid != paidFen-600 || vip != 18 || debt != 60 {
		t.Fatalf("MySQL orders=%d netFen=%d vip=%d jadeDebt=%d: %v", rows, paid, vip, debt, err)
	}
	checkDeliveryVIPLegacyAffix(t, client, db, deps, card.Role)
	if os.Getenv("SANGUO_TEST_VIP_EXPORT") == "1" {
		exportDeliveryWindowsRole(t, "unity-18129-vip-legacy-affix.json", client, login, card, map[string]any{
			"vip": 18, "net_paid_fen": paid, "general_id": 6401, "legacy_equip_slot": "helm",
			"legacy_affix_stat": "CritDmg", "legacy_affix_tier": 2, "legacy_affix_roll": 29, "legacy_battle_bonus": .054,
		})
	}
	t.Logf("%d unique signed local orders reached all 18 thresholds; refund HTTP 200 replay settled once, net %d→%d, 60 jade debt and VIP18 retained on SQL and relogin",
		orders, paidFen, paid)
}

func deliveryVIPExactOrders(t *testing.T, products []deliveryCommerceProduct, gap int64) []deliveryCommerceProduct {
	t.Helper()
	const unit = 200
	if gap < 0 || gap%unit != 0 {
		t.Fatalf("cannot express exact %d fen with repeatable yuan packs", gap)
	}
	for _, row := range products {
		if row.Price <= 0 || row.Price%unit != 0 {
			t.Fatalf("nonconforming payment pack %s", row.ID)
		}
	}
	points := int(gap / unit)
	best, pick := make([]int, points+1), make([]int, points+1)
	for target := 1; target <= points; target++ {
		best[target], pick[target] = points+1, -1
		for p, row := range products {
			left := target - int(row.Price/unit)
			if left >= 0 && best[left]+1 < best[target] {
				best[target], pick[target] = best[left]+1, p
			}
		}
	}
	if pick[points] < 0 {
		t.Fatalf("no repeatable jade combinations for %d fen", gap)
	}
	chosen := make([]deliveryCommerceProduct, 0, best[points])
	for points > 0 {
		pack := products[pick[points]]
		chosen = append(chosen, pack)
		points -= int(pack.Price / unit)
	}
	return chosen
}

func checkDeliveryVIPLiveLimits(t *testing.T, client deliveryRequestClient, tier deliveryVIPTier) {
	t.Helper()
	var player account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &player)
	if player.VIP != tier.Level || player.PurchaseLimit != tier.Stamina {
		t.Fatalf("account.status VIP%d stamina cap=%d want=%d", player.VIP, player.PurchaseLimit, tier.Stamina)
	}
	var afk pve.Result
	client.post("pve.command", pve.Command{Mode: "afk", Action: "status"}).decode(t, http.StatusOK, 0, &afk)
	var quick struct {
		Cap int `json:"quick_limit"`
	}
	decodeTutorialData(t, afk, &quick)
	if quick.Cap != tier.Quick {
		t.Fatalf("VIP%d live AFK quick cap=%d expected=%d", tier.Level, quick.Cap, tier.Quick)
	}
	for _, dungeon := range readDeliveryDaily(t, client) {
		if dungeon.BuyLimit != max(0, tier.Dungeons-dungeon.Bought) {
			t.Fatalf("VIP%d %s can buy=%d already=%d configured=%d", tier.Level, dungeon.Key, dungeon.BuyLimit, dungeon.Bought, tier.Dungeons)
		}
	}
}

type deliveryVIPPrivilegeTest struct {
	t          *testing.T
	c          deliveryRequestClient
	db         *sql.DB
	owner      int64
	baseQuick  int64
	auraBefore battle.StatBlock
	auraAt14   battle.StatBlock
}

func (f *deliveryVIPPrivilegeTest) atTier(level int) {
	t, client := f.t, f.c
	t.Helper()
	pveAction := func(command pve.Command) pve.Result {
		t.Helper()
		var result pve.Result
		client.post("pve.command", command).decode(t, http.StatusOK, 0, &result)
		return result
	}
	checkOrders := func(want int64) {
		t.Helper()
		var state sheji.Result
		client.post("sheji.command", sheji.Command{Action: "status"}).decode(t, http.StatusOK, 0, &state)
		if state.OrderCap != want || state.Orders == nil || state.Orders.Quantity != 6 {
			t.Fatalf("VIP%d city order cap=%d want=%d; balance=%+v", level, state.OrderCap, want, state.Orders)
		}
	}
	var dailyBuy = pve.Command{Mode: "daily", Action: "buy", Key: "treasury", RequestID: "vip-live-buy-daily"}
	var eliteSweep = pve.Command{Mode: "elite", Action: "sweep", Stage: 1, Count: 2, RequestID: "vip-live-elite-batch"}
	var dailySweep = pve.Command{Mode: "daily", Action: "sweep_all", RequestID: "vip-live-daily-batch"}
	shopCommand := func(key string) liveops.CommercialCommand {
		return liveops.CommercialCommand{Action: "shop_buy", Key: key, Count: 1, RequestID: "vip-live-shop-" + key}
	}
	buyWith := func(item string, price, offerID string, cost int64) {
		t.Helper()
		cmd := shopCommand(offerID)
		before := client.balances(t)
		var first, repeat struct {
			Grants []inventory.Delta `json:"grants"`
		}
		readDeliveryCommercial(t, client, cmd, &first)
		readDeliveryCommercial(t, client, cmd, &repeat)
		after := client.balances(t)
		if !reflect.DeepEqual(first, repeat) || !slices.Contains(first.Grants, inventory.Delta{Asset: item, Amount: 1}) ||
			after[item]-before[item] != 1 || before[price]-after[price] != cost {
			t.Fatalf("VIP%d shop %s did not debit %d %s and issue one %s once", level, offerID, cost, price, item)
		}
	}
	wash := func(target string, n int, keep []int, action string) (growth.OperationRequest, growth.GrowthStatus) {
		var status growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": 6401}).decode(t, http.StatusOK, 0, &status)
		return growth.OperationRequest{Action: action, GeneralID: 6401, ModuleID: 9, Slot: target, Count: n, KeepSlots: keep,
			RequestID: fmt.Sprintf("vip-wash-%d-%s-%s", level, target, action), ExpectedVersion: status.Version}, status
	}
	unit := func() battle.StatBlock {
		t.Helper()
		var defense formation.Snapshot
		client.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &defense)
		units, err := defense.BattleUnits(0, 1)
		if err != nil || defense.Source.VIP != level {
			t.Fatalf("VIP%d mismatch in battle mirror: %v", level, err)
		}
		for _, u := range units {
			if u.GeneralID == 6401 {
				return u.Stats
			}
		}
		t.Fatal("VIP mirror misses the sample general")
		return battle.StatBlock{}
	}
	switch level {
	case 0:
		result := pveAction(pve.Command{Mode: "afk", Action: "quick", RequestID: "vip-afk-free-0"})
		f.baseQuick = deliveryDivineDeltas(result.Rewards)["copper"]
		if f.baseQuick == 0 {
			t.Fatal("VIP0 real quick AFK grant missing")
		}
		client.post("pve.command", pve.Command{Mode: "afk", Action: "quick", RequestID: "vip-afk-denied-0"}).
			decode(t, http.StatusConflict, 43002, nil)
		client.post("pve.command", dailyBuy).decode(t, http.StatusConflict, 43002, nil)
	case 1:
		result := pveAction(pve.Command{Mode: "afk", Action: "quick", RequestID: "vip-afk-discount-1"})
		copper := deliveryDivineDeltas(result.Rewards)["copper"]
		if math.Abs(float64(copper)-float64(f.baseQuick)*1.05) > 1 {
			t.Fatalf("VIP1 quick AFK copper=%d baseline=%d", copper, f.baseQuick)
		}
		pveAction(dailyBuy)
		t.Logf("VIP0 second quick AFK and daily purchase denied; VIP1 second quick AFK paid +5%% (copper %d→%d), daily buy succeeded", f.baseQuick, copper)
	case 2:
		fight := pveAction(pve.Command{Mode: "elite", Action: "challenge", Stage: 1, RequestID: "vip-live-elite-initial"})
		var boss deliveryEliteBoss
		decodeTutorialData(t, fight, &boss)
		if boss.Stars != 3 {
			t.Fatalf("expected three stars to enable sweep, got %+v", boss)
		}
		client.post("pve.command", eliteSweep).decode(t, http.StatusConflict, 43002, nil)
	case 3:
		out := pveAction(eliteSweep)
		var boss deliveryEliteBoss
		decodeTutorialData(t, out, &boss)
		if boss.Remaining != 0 || len(out.Rewards) == 0 {
			t.Fatal("VIP3 batch sweep did not consume two remaining elite attempts")
		}
		pveAction(pve.Command{Mode: "daily", Action: "challenge", Key: "treasury", Difficulty: 1, RequestID: "vip-live-daily-initial"})
		client.post("pve.command", dailySweep).decode(t, http.StatusConflict, 43002, nil)
		t.Log("VIP2 batch elite rejected; VIP3 used both remaining attempts and received actual elite sweep grants")
	case 4:
		if out := pveAction(dailySweep); len(out.Rewards) == 0 {
			t.Fatal("VIP4 daily sweep_all did not grant rewards")
		}
		checkOrders(6)
		req, _ := wash("weapon", 10, nil, "wash")
		client.post("growth.apply", req).decode(t, http.StatusConflict, 42002, nil)
	case 5:
		checkOrders(9)
		req, before := wash("weapon", 10, nil, "wash")
		var result growth.OperationResult
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, &result)
		_, preview := wash("weapon", 0, nil, "accept")
		if result.Version != before.Version+1 || len(preview.State.PendingAffixes["hero:6401:equip:weapon"]) != 40 {
			t.Fatal("VIP5 did not offer four candidates per roll for all 10 paid washes")
		}
		req, _ = wash("weapon", 0, nil, "accept")
		req.Choice = 1
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, nil)
		unit()
		client.post("liveops.commercial", shopCommand("vip_black_market_advanced_recruit_token")).decode(t, http.StatusConflict, 40991, nil)
		t.Log("VIP4 daily sweep_all granted rewards; VIP5 city cap 6→9 and 10 washes produced 40 affix candidates")
	case 6:
		buyWith("advanced_recruit_token", "gold", "vip_black_market_advanced_recruit_token", 150)
		var list pve.Result
		client.post("pve.command", pve.Command{Mode: "elite", Action: "list"}).decode(t, http.StatusOK, 0, &list)
		var elite []struct {
			Free int `json:"vip_free_resets_remaining"`
		}
		decodeTutorialData(t, list, &elite)
		if len(elite) == 0 || elite[0].Free != 0 {
			t.Fatal("VIP6 unexpectedly has a free elite reset")
		}
	case 7:
		balance := client.balances(t)[inventory.Gold]
		out := pveAction(pve.Command{Mode: "elite", Action: "reset", Stage: 1, RequestID: "vip-live-elite-free"})
		var boss deliveryEliteBoss
		decodeTutorialData(t, out, &boss)
		if boss.Remaining != 3 || client.balances(t)[inventory.Gold] != balance {
			t.Fatal("VIP7 free reset did not restore three elite attempts")
		}
		client.post("liveops.commercial", shopCommand("vip8_purple")).decode(t, http.StatusConflict, 40991, nil)
		t.Log("VIP6 black-market purchase granted one token for 150 gold; VIP7 elite reset restored 3 attempts without charging")
	case 8:
		buyWith("purple_full_cultivation_choice", "dragon_jade", "vip8_purple", 3500)
	case 9:
		req, _ := wash("weapon", 1, []int{1, 2}, "wash")
		before := client.balances(t)["wash_stone"]
		var result growth.OperationResult
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, &result)
		want := deliveryDivineDeltas(result.Changes)["wash_stone"]
		if want != -17 || client.balances(t)["wash_stone"]-before != want {
			t.Fatalf("VIP9 two locked affixes should use 17 discounted wash stones, actual delta=%d", want)
		}
		t.Log("VIP8 gold-jade special offer issued the five-star purple choice box; VIP9 two-lock wash cost 17 instead of 20")
	case 11:
		client.post("liveops.commercial", shopCommand("vip12_counter")).decode(t, http.StatusConflict, 40991, nil)
	case 12:
		buyWith("counter_stratagem_max_choice", "dragon_jade", "vip12_counter", 5000)
		t.Log("VIP12 closed at VIP11, then delivered the max counter-stratagem selection box once")
	case 13:
		update, err := f.db.Exec(`UPDATE growth_role_state SET body_json=JSON_SET(body_json,'$.ranks."9:hero:6401:equip:armor"',79)
			WHERE server_id=1001 AND origin_server_id=1001 AND role_id=?`, f.owner)
		checkFixtureRows(t, update, err, 1)
		req, before := wash("armor", 1, nil, "wash")
		if before.State.Ranks["9:hero:6401:equip:armor"] != 79 {
			t.Fatal("VIP13 pity probe did not prepare its previous 79 attempts")
		}
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, nil)
		_, after := wash("armor", 0, nil, "accept")
		pending := after.State.PendingAffixes["hero:6401:equip:armor"]
		if len(pending) != 4 || pending[0].Tier != 5 || after.State.Ranks["9:hero:6401:equip:armor"] != 0 {
			t.Fatal("VIP13 special pity did not force and reset the 80th wash")
		}
		t.Log("VIP13 generated a red first affix and reset pity on the 80th roll from a prepared 79-roll history")
		f.auraBefore = unit()
	case 14, 15, 16, 17:
		p := unit()
		if level == 14 {
			f.auraAt14 = p
		}
		bonus, final := map[int]int{14: 1, 15: 1, 16: 2, 17: 2}[level], map[int]float64{14: 0, 15: .04, 16: .04, 17: .06}[level]
		for _, stat := range []battle.StatIndex{battle.StatHP, battle.StatATK, battle.StatDEF} {
			increment := f.auraAt14[stat] - f.auraBefore[stat]
			if increment <= 0 || math.Abs(p[stat]-f.auraBefore[stat]-float64(bonus)*increment) > 2 {
				t.Fatalf("VIP%d base stat %d expected %d increments from VIP14, got %g from %g", level, stat, bonus, p[stat], f.auraBefore[stat])
			}
		}
		if math.Abs(p[battle.StatFinalDmgUp]-f.auraBefore[battle.StatFinalDmgUp]-final) > 1e-9 ||
			math.Abs(p[battle.StatFinalDmgDown]-f.auraBefore[battle.StatFinalDmgDown]-final) > 1e-9 {
			t.Fatalf("VIP%d live aura not baked: current=%+v base=%+v", level, p, f.auraBefore)
		}
		t.Logf("VIP%d battle aura: HP %.0f→%.0f, final up/down +%.0f%%", level, f.auraBefore[battle.StatHP], p[battle.StatHP], final*100)
	}
}

func TestRealVIP7SandtableMarchSpeed(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_VIP_", "http://127.0.0.1:18129", "sanguo_delivery_vip_test")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		actor := run.roles[0]
		c := actor.use(run.harness)
		var offers []deliveryCommerceProduct
		readDeliveryCommercial(t, actor.route, liveops.CommercialCommand{Action: "products"}, &offers)
		jades := slices.DeleteFunc(offers, func(row deliveryCommerceProduct) bool {
			return !strings.HasPrefix(row.ID, "jade_")
		})
		pay := func(gap int64, key string) {
			t.Helper()
			for i, pack := range deliveryVIPExactOrders(t, jades, gap) {
				order := newDeliveryPaymentNotice(actor.card.Role, fmt.Sprintf("vip-speed-%s-%d", key, i), pack.ID, pack.Price)
				sendDeliveryPaymentNotice(t, base, order).decode(t, http.StatusOK, 0, nil)
			}
		}
		pay(100000, "six")
		if initial := readDeliveryCommercialStatus(t, actor.route); initial.VIP.Level != 6 {
			t.Fatalf("sandtable starting role is VIP%d, expected 6", initial.VIP.Level)
		}
		var lane int
		var slow sandtable.Result
		for node := 1; node <= sandtable.NodeCount; node++ {
			var view sandtable.Result
			resp := c.post("sandtable.command", sandtable.Command{Action: "route", Team: 1, Node: node})
			if resp.status != http.StatusOK || resp.Code != 0 {
				continue
			}
			resp.decode(t, http.StatusOK, 0, &view)
			if len(view.Route) == 1 && view.TravelSeconds == 45 && view.GrainCost == 10 {
				lane, slow = node, view
				break
			}
		}
		if lane == 0 {
			t.Fatal("sandbox did not expose a dry, unblocked 45-second edge")
		}
		pay(100000, "seven")
		if current := readDeliveryCommercialStatus(t, actor.route); current.NetPaidFen != 200000 || current.VIP.Level != 7 {
			t.Fatalf("signed VIP7 route test purchase did not apply: %+v", current)
		}
		fast := runDeliverySandtable(t, c, sandtable.Command{Action: "route", Team: 1, Node: lane})
		if fast.TravelSeconds != 41 || fast.GrainCost != slow.GrainCost || !slices.Equal(fast.Route, slow.Route) {
			t.Fatalf("same unmodified road expected 45→41 seconds with stable grain: old=%+v new=%+v", slow.Route, fast.Route)
		}
		cmd := sandtable.Command{Action: "march", Team: 1, Node: lane, RequestID: "vip7-live-march"}
		marched := runDeliverySandtable(t, c, cmd)
		again := runDeliverySandtable(t, c, cmd)
		if marched.Player == nil || marched.Player.Teams[0].Arrival-run.clock.now().Unix() != 41 ||
			marched.Player.Grain != 290 || !reflect.DeepEqual(marched, again) {
			t.Fatal("formal VIP7 dispatch and retry did not use the faster preview duration or single charge")
		}
		live, err := run.repo.Map(run.ctx, run.key)
		if err != nil {
			t.Fatal(err)
		}
		seat := slices.IndexFunc(live.Seats[:], func(v sandtable.Seat) bool { return v.Role == actor.card.Role })
		if seat < 0 || live.Seats[seat].Teams[0].VIPMarchBP != 1000 {
			t.Fatal("VIP7 army speed must persist across later route edges in the MySQL shard snapshot")
		}
		t.Logf("VIP6→VIP7 by signed orders, same live dry route to node %d: 45→41 seconds, grain 10 unchanged, arrival stored at +41 seconds; speed snapshot 1000bp and retry charged once", lane)
	})
}

func checkDeliveryVIPLegacyAffix(t *testing.T, c deliveryRequestClient, db *sql.DB, deps deliverySeasonDependencies, role model.Role) {
	t.Helper()
	read := func() float64 {
		t.Helper()
		var mirror formation.Snapshot
		c.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &mirror)
		units, err := mirror.BattleUnits(0, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range units {
			if unit.GeneralID == 6401 {
				return unit.Stats[battle.StatCritDmg]
			}
		}
		t.Fatal("legacy-affix sample is missing from the published mirror")
		return 0
	}
	readHistoricalReceipt := func() []byte {
		t.Helper()
		var data []byte
		err := db.QueryRow(`SELECT result_json FROM growth_operation_receipts WHERE origin_server_id=? AND role_id=? AND request_id='vip-wash-5-weapon-accept'`,
			role.OriginServerID, role.RoleID).Scan(&data)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before, receipt := read(), readHistoricalReceipt()
	piece, err := json.Marshal(growth.Piece{Quality: "white", Affixes: []growth.Affix{{Stat: "CritDmg", Tier: 2, Roll: 29}}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := db.Exec(`UPDATE player_generals SET growth_json=JSON_SET(growth_json,'$.equipment.helm',CAST(? AS JSON))
		WHERE server_id=? AND player_id=? AND general_cfg_id=6401`, string(piece), role.ServerID, role.RoleID)
	checkFixtureRows(t, updated, err, 1)
	if err := deps.teams.MarkGrowthDirty(context.Background(), role); err != nil {
		t.Fatal(err)
	}
	if delta := read() - before; math.Abs(delta-.054) > 1e-9 {
		t.Fatalf("legacy CritDmg must cap at its second-tier maximum (0.054), got %g", delta)
	}
	var status growth.GrowthStatus
	c.post("growth.status", map[string]int{"general_id": 6401}).decode(t, http.StatusOK, 0, &status)
	var stored int
	err = db.QueryRow(`SELECT JSON_EXTRACT(growth_json,'$.equipment.helm.affixes[0].roll') FROM player_generals
		WHERE server_id=? AND player_id=? AND general_cfg_id=6401`, role.ServerID, role.RoleID).Scan(&stored)
	if err != nil || stored != 29 || status.State.Hero == nil ||
		!slices.Equal(status.State.Hero.Equipment["helm"].Affixes, []growth.Affix{{Stat: "CritDmg", Tier: 2, Roll: 29}}) ||
		!slices.Equal(receipt, readHistoricalReceipt()) {
		t.Fatalf("rebaking changed the native status's raw roll, SQL value or saved operation receipt: roll=%d %v", stored, err)
	}
	t.Log("historical tier-2 CritDmg roll 29 remained in growth.status and MySQL after a native rebake at +5.4%; the saved wash receipt bytes did not change")
}

func TestRealVIP11ShejiProductionBonus(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_VIP_", "http://127.0.0.1:18129", "sanguo_delivery_vip_test")
	client, _, card := createDeliveryRole(t, base, 1001, "vipcty")
	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, client, "vip-city-campaign", 6, 6401)
	copyDeliveryConflictFormation(t, client, formation.Sheji, 6, "vip-city-defense")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	redisConn := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16437"})
	t.Cleanup(func() { _ = redisConn.Close() })
	if err := redisConn.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := sheji.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	season := &deliverySeasonClock{}
	wall := clock.Now().Truncate(time.Second)
	start := wall.Add(-2 * time.Hour)
	if clock.WeekStart(wall).After(start) || clock.DayStart(wall).After(start) {
		t.Skip("the city production interval must fit inside one natural game day and week")
	}
	season.set(start)
	mode := sheji.NewService(rules, sheji.NewMySQLRepo(db, deps.ids), cache.NewRedisLocker(redisConn), deps.teams,
		deps.accounts, account.NewMySQLRepo(db), deps.assets, deps.mailbox, deps.catalog.EncounterCatalog, season.now)
	throughClock := client
	throughClock.base = deps.handler(t, sheji.NewHandler(mode)).URL
	run := func(cmd sheji.Command) sheji.Result {
		t.Helper()
		var value sheji.Result
		throughClock.post("sheji.command", cmd).decode(t, http.StatusOK, 0, &value)
		return value
	}
	var products []deliveryCommerceProduct
	readDeliveryCommercial(t, client, liveops.CommercialCommand{Action: "products"}, &products)
	jades := slices.DeleteFunc(products, func(row deliveryCommerceProduct) bool { return !strings.HasPrefix(row.ID, "jade_") })
	pay := func(gap int64, tag string, rank int) {
		t.Helper()
		for i, pack := range deliveryVIPExactOrders(t, jades, gap) {
			signed := newDeliveryPaymentNotice(card.Role, fmt.Sprintf("vipcity-%s-%d", tag, i), pack.ID, pack.Price)
			sendDeliveryPaymentNotice(t, base, signed).decode(t, http.StatusOK, 0, nil)
		}
		if actual := readDeliveryCommercialStatus(t, client); actual.VIP.Level != rank {
			t.Fatalf("want VIP%d for production, actual %+v", rank, actual.VIP)
		}
	}
	pay(1000000, "ten", 10)
	list := run(sheji.Command{Action: "list"})
	slot := slices.IndexFunc(list.Cities, func(city sheji.CityView) bool { return city.Tier == "normal" && city.Owner == nil })
	if slot < 0 {
		t.Fatal("city production fixture requires an available neutral normal city")
	}
	city := list.Cities[slot]
	win := run(sheji.Command{Action: "challenge", City: city.ID, Version: &city.Version, RequestID: "vip-city-occupy"})
	if win.Outcome != "win" || win.City == nil || win.City.Owner == nil || *win.City.Owner != card.Role {
		t.Fatal("real neutral battle failed to prepare a production source")
	}
	season.set(start.Add(time.Hour))
	before := run(sheji.Command{Action: "status"})
	pay(600000, "eleven", 11)
	after := run(sheji.Command{Action: "status"})
	starting, improved := deliveryDivineDeltas(before.Rewards), deliveryDivineDeltas(after.Rewards)
	for _, item := range []string{"copper", "grain", "wood", "iron"} {
		if starting[item] <= 0 || improved[item] != starting[item]*115/100 {
			t.Fatalf("VIP11 city production for %s was %d→%d, want +15%% rounded down", item, starting[item], improved[item])
		}
	}
	if starting["sheji_coins"] <= 0 || starting["sheji_coins"] != improved["sheji_coins"] {
		t.Fatal("VIP11 resource perk changed the independent score coin amount")
	}
	bag := client.balances(t)
	settled := run(sheji.Command{Action: "claim", City: city.ID, RequestID: "vip-city-claim"})
	if !maps.Equal(improved, deliveryDivineDeltas(settled.Rewards)) {
		t.Fatal("the canonical city claim used a different award from the VIP11 preview")
	}
	verifyDeliverySpecialGrants(t, bag, client.balances(t), settled.Rewards)
	t.Logf("same 1-hour holding and signed VIP10→11: copper %d→%d, grain/wood/iron +15%%, score %d coins unchanged, issued through formal claim",
		starting["copper"], improved["copper"], starting["sheji_coins"])
}
