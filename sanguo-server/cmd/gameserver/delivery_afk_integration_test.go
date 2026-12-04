package main

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

type deliveryAFKStatus struct {
	Stage        int               `json:"stage"`
	Seconds      int64             `json:"seconds"`
	SecondsLimit int64             `json:"seconds_limit"`
	Available    []inventory.Delta `json:"available"`
	Experience   int64             `json:"account_exp"`
	QuickUsed    int               `json:"quick_used"`
	QuickLimit   int               `json:"quick_limit"`
	NextGold     int64             `json:"next_gold"`
	QuickSeconds int64             `json:"quick_seconds"`
}

type deliveryAFKReceipt struct {
	Seconds    int64 `json:"seconds"`
	Experience int64 `json:"account_exp"`
	Quick      bool  `json:"quick"`
	GoldSpent  int64 `json:"gold_spent"`
}

type storedDeliveryAFKClock struct {
	Stage      int      `json:"stage"`
	LastSecond int64    `json:"last_second"`
	Seconds    int64    `json:"seconds"`
	Credits    [3]int64 `json:"credits"`
	QuickDay   int      `json:"quick_day"`
	QuickUsed  int      `json:"quick_used"`
}

func TestRealAFKUnlockSettlementAndShanghaiReset(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_AFK_", "http://127.0.0.1:18131", "sanguo_delivery_afk_test")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	player, login, card := createDeliveryRole(t, base, 1001, "afkreal")
	t.Logf("registered test role %d with natural campaign progression", card.RoleID)
	checkAFKLocked(t, ctx, db, player, card.Role, "before-campaign")
	advanceDeliveryAFKCampaign(t, ctx, db, player, card.Role)
	player = reloginTutorialRole(t, player, login, card)
	start := readDeliveryAFK(t, player)
	if start.Stage != 8 || start.SecondsLimit != 86400 || start.QuickSeconds != 7200 || start.QuickLimit != 1 || start.QuickUsed != 0 || start.NextGold != 0 {
		t.Fatalf("unexpected fresh AFK state after real stage 8: %+v", start)
	}

	free := pve.Command{Mode: "afk", Action: "quick", RequestID: "afk-free-vip0"}
	repoDeps := newDeliverySeasonDependencies(t, db)
	repo := pve.NewMySQLRepo(db, repoDeps.ids)
	unchanged := readStoredDeliveryAFK(t, ctx, repo, card.Role)
	verifyDeliveryAFKSettlement(t, ctx, db, player, player, card.Role, free, deliveryAFKReceipt{7200, 104, true, 0}, deliveryAFKGains(6234, 728))
	altered := free
	altered.Action = "claim"
	player.post("pve.command", altered).decode(t, http.StatusConflict, 43003, nil)
	used := readStoredDeliveryAFK(t, ctx, repo, card.Role)
	if used.LastSecond != unchanged.LastSecond || used.Stage != unchanged.Stage || used.Seconds != unchanged.Seconds || used.Credits != unchanged.Credits || used.QuickUsed != 1 {
		t.Fatal("free quick AFK mutated offline accrual or did not consume one VIP0 attempt")
	}
	denyDeliveryAFK(t, ctx, db, player, card.Role, pve.Command{Mode: "afk", Action: "quick", RequestID: "afk-vip0-extra"})
	activateDeliveryAFKVIP7(t, base, player, card.Role)
	listed := readDeliveryAFK(t, player)
	if listed.QuickLimit != 6 || listed.QuickUsed != 1 || listed.NextGold != 50 {
		t.Fatalf("VIP7 should preserve the used free attempt and expose the first fee: %+v", listed)
	}
	if existing := player.balances(t)["gold"]; existing != 49 {
		if err := repoDeps.assets.ApplyWithReason(ctx, card.Role, "afk-poor-wallet-fixture", "delivery.fixture",
			[]inventory.Delta{{Asset: "gold", Amount: 49 - existing}}); err != nil {
			t.Fatal(err)
		}
	}
	paid := pve.Command{Mode: "afk", Action: "quick", RequestID: "afk-paid-1"}
	denyDeliveryAFK(t, ctx, db, player, card.Role, paid)
	if current := readDeliveryAFK(t, player); current.QuickUsed != 1 || current.NextGold != 50 {
		t.Fatalf("insufficient balance consumed the first paid attempt: %+v", current)
	}
	if err := repoDeps.assets.ApplyWithReason(ctx, card.Role, "afk-paid-wallet-fixture", "delivery.fixture",
		[]inventory.Delta{{Asset: "gold", Amount: 481}}); err != nil {
		t.Fatal(err)
	}
	prices := []int64{50, 80, 100, 150, 150}
	var firstPaid pve.Result
	for i, price := range prices {
		before := readDeliveryAFK(t, player)
		if before.QuickUsed != i+1 || before.NextGold != price {
			t.Fatalf("paid attempt %d advertised %+v, want %d gold", i+1, before, price)
		}
		sale := pve.Command{Mode: "afk", Action: "quick", RequestID: fmt.Sprintf("afk-paid-%d", i+1)}
		payout := verifyDeliveryAFKSettlement(t, ctx, db, player, player, card.Role, sale, deliveryAFKReceipt{7200, 140, true, price}, deliveryAFKGains(8415, 982))
		if i == 0 {
			firstPaid = payout
		}
	}
	if wallet := player.balances(t); wallet["gold"] != 0 || readDeliveryAFK(t, player).QuickUsed != 6 {
		t.Fatalf("paid ladder did not charge exactly 530 gold and complete all six attempts: gold=%d", wallet["gold"])
	}
	denyDeliveryAFK(t, ctx, db, player, card.Role, pve.Command{Mode: "afk", Action: "quick", RequestID: "afk-vip7-extra"})
	t.Log("official wall-clock role: all three actions refused before 1-8, VIP0 free 7200 seconds and one use, signed entry to VIP7, 49-gold rejection and unchanged usage, exact prices 50/80/100/150/150, total 530 gold, request replay and cap")

	controlled := &deliverySeasonClock{}
	beforeMidnight := clock.DayStart(clock.Now()).AddDate(0, 0, 1).Add(-time.Second)
	controlled.set(beforeMidnight)
	afk, err := pve.LoadAFK(repoDeps.configDir, pve.Dependencies{State: repo, Accounts: repoDeps.accounts, Assets: repoDeps.assets, IDs: repoDeps.ids})
	if err != nil {
		t.Fatal(err)
	}
	service, err := pve.NewService(repo, repoDeps.accounts, nil, controlled.now, afk)
	if err != nil {
		t.Fatal(err)
	}
	harness := repoDeps.handler(t, pve.NewHandler(service))
	timed := deliverySeasonRole{route: player}.use(harness)
	before := readDeliveryAFK(t, timed)
	if before.QuickUsed != 6 || before.QuickLimit != 6 {
		t.Fatal("controlled Shanghai 23:59:59 did not read the actual wallet day's completed queue")
	}
	anchor := pve.Command{Mode: "afk", Action: "claim", RequestID: "afk-shanghai-anchor"}
	verifyDeliveryAFKSettlement(t, ctx, db, timed, player, card.Role, anchor,
		deliveryAFKReceipt{Seconds: before.Seconds, Experience: before.Experience}, before.Available)
	history := readStoredDeliveryAFK(t, ctx, repo, card.Role)
	if history.Seconds != 0 || history.LastSecond != beforeMidnight.Unix() {
		t.Fatal("real offline claim did not reset seconds to the Shanghai boundary anchor")
	}

	midnight := beforeMidnight.Add(time.Second)
	controlled.set(midnight)
	fromYesterday := readDeliveryAFK(t, timed)
	if fromYesterday.QuickUsed != 0 || fromYesterday.NextGold != 0 || fromYesterday.QuickLimit != 6 {
		t.Fatalf("quick AFK did not reset on the Shanghai midnight boundary: %+v", fromYesterday)
	}
	var replay pve.Result
	beforeReplay := player.balances(t)
	timed.post("pve.command", paid).decode(t, http.StatusOK, 0, &replay)
	if !reflect.DeepEqual(firstPaid, replay) || readDeliveryAFK(t, timed).QuickUsed != 0 || !maps.Equal(beforeReplay, player.balances(t)) {
		t.Fatal("yesterday's paid request did not replay unchanged or used today's quota")
	}
	midnightFree := pve.Command{Mode: "afk", Action: "quick", RequestID: "afk-shanghai-new-free"}
	verifyDeliveryAFKSettlement(t, ctx, db, timed, player, card.Role, midnightFree, deliveryAFKReceipt{7200, 140, true, 0}, deliveryAFKGains(8415, 982))
	if since := readStoredDeliveryAFK(t, ctx, repo, card.Role); since.LastSecond != history.LastSecond || since.Credits != history.Credits || since.Seconds != history.Seconds {
		t.Fatal("midnight free purchase changed the offline accumulation anchor")
	}

	for _, hours := range []int{6, 48, 72} {
		controlled.set(beforeMidnight.Add(time.Duration(hours) * time.Hour))
		seconds := int64(min(hours, 24) * 3600)
		available, xp := expectedDeliveryAFKOffline(history.Credits, seconds)
		shown := readDeliveryAFK(t, timed)
		if shown.Seconds != seconds || shown.Experience != xp || !reflect.DeepEqual(shown.Available, available) {
			t.Fatalf("after %d offline hours got %+v, expected %d seconds, %v, %d XP", hours, shown, seconds, available, xp)
		}
		t.Logf("offline %dh from the same stored anchor: %ds, %v, account XP %d", hours, shown.Seconds, shown.Available, shown.Experience)
		if frozen := readStoredDeliveryAFK(t, ctx, repo, card.Role); frozen.LastSecond != history.LastSecond || frozen.Credits != history.Credits || frozen.Seconds != 0 {
			t.Fatal("a read-only offline status changed the persisted timer or fractional balances")
		}
	}
	capped := readDeliveryAFK(t, timed)
	claim := pve.Command{Mode: "afk", Action: "claim", RequestID: "afk-offline-cap-claim"}
	verifyDeliveryAFKSettlement(t, ctx, db, timed, player, card.Role, claim,
		deliveryAFKReceipt{Seconds: 86400, Experience: capped.Experience}, capped.Available)
	player = reloginTutorialRole(t, player, login, card)
	timed = deliverySeasonRole{route: player}.use(harness)
	after := readDeliveryAFK(t, timed)
	if after.Stage != 8 || after.Seconds != 0 || len(after.Available) != 0 || after.Experience != 0 || after.QuickUsed != 0 || after.NextGold != 0 {
		t.Fatalf("re-login did not restore the settled offline state: %+v", after)
	}
	t.Logf("same authenticated role and production MySQL repositories with a controlled PVE clock: Shanghai 23:59:59→00:00 reset, preceding receipt replay stable, 6h payout accrued, 48h/72h both capped at 86400 seconds, cap claim credited %+v and XP %d exactly once; re-login restored cleared pending income",
		capped.Available, capped.Experience)
}

func activateDeliveryAFKVIP7(t *testing.T, base, player deliveryRequestClient, role model.Role) {
	t.Helper()
	for purchase := 1; purchase <= 4; purchase++ {
		notice := newDeliveryPaymentNotice(role, fmt.Sprintf("afk-vip-%d", purchase), "jade_648", 64800)
		var ack deliveryPaymentAck
		sendDeliveryPaymentNotice(t, base, notice).decode(t, http.StatusOK, 0, &ack)
		if ack.State != "paid" {
			t.Fatalf("signed local test purchase did not settle: %+v", ack)
		}
	}
	vip := readDeliveryCommercialStatus(t, player)
	if vip.VIP.Level != 7 || vip.NetPaidFen != 259200 {
		t.Fatalf("signed sandbox purchase did not unlock the configured VIP7 limits: %+v", vip.VIP)
	}
}

func advanceDeliveryAFKCampaign(t *testing.T, ctx context.Context, db *sql.DB, player deliveryRequestClient, role model.Role) {
	t.Helper()
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "afk-skip-trial"})
	player.post("recruit.draw", recruit.DrawRequest{RequestID: "afk-first-draw", HallID: recruit.NormalHall, DrawCount: 1,
		PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
	saveTutorialFormation(t, player, "afk-formation-initial", 1)
	for stage := 1; stage <= 3; stage++ {
		clearTutorialCampaignStage(t, player, stage, "")
		if stage < 3 {
			upgradeTutorialHero(t, player, 3401, 1, stage+1, "")
		}
	}
	player.post("recruit.draw", recruit.DrawRequest{RequestID: "afk-guided-ten", HallID: recruit.NormalHall, DrawCount: 10,
		PaymentMethod: recruit.PayToken, TutorialTrigger: recruit.GuidedTen}).decode(t, http.StatusOK, 0, nil)
	saveTutorialFormation(t, player, "afk-formation-expanded", 6)
	upgradeTutorialHero(t, player, 3201, 1, 2, "")
	upgradeTutorialHero(t, player, 3401, 7, 1, "weapon")
	for stage := 4; stage <= 7; stage++ {
		clearTutorialCampaignStage(t, player, stage, "")
	}
	checkAFKLocked(t, ctx, db, player, role, "at-stage-seven")
	attempt := readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "start", Stage: 8, RequestID: "afk-start-eight"})
	ignited := readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "ignite", Stage: 8, Reference: attempt.Reference, RequestID: "afk-ignite-eight"})
	if !ignited.Ignited {
		t.Fatal("stage-eight loan did not ignite")
	}
	clearTutorialCampaignStage(t, player, 8, ignited.Reference)
}

func checkAFKLocked(t *testing.T, ctx context.Context, db *sql.DB, c deliveryRequestClient, role model.Role, checkpoint string) {
	t.Helper()
	c.post("pve.command", pve.Command{Mode: "afk", Action: "status"}).decode(t, http.StatusConflict, 43002, nil)
	for _, action := range []string{"claim", "quick"} {
		denyDeliveryAFK(t, ctx, db, c, role, pve.Command{Mode: "afk", Action: action, RequestID: "afk-locked-" + checkpoint + "-" + action})
	}
}

func readDeliveryAFK(t *testing.T, c deliveryRequestClient) deliveryAFKStatus {
	t.Helper()
	var status deliveryAFKStatus
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, pve.Command{Mode: "afk", Action: "status"}), &status)
	return status
}

func readStoredDeliveryAFK(t *testing.T, ctx context.Context, repo *pve.MySQLRepo, role model.Role) storedDeliveryAFKClock {
	t.Helper()
	state, found, err := pve.LoadState[storedDeliveryAFKClock](ctx, repo, role, "afk", "clock")
	if err != nil || !found {
		t.Fatalf("real AFK clock missing for progressing role (found=%t): %v", found, err)
	}
	return state
}

func deliveryAFKXP(t *testing.T, ctx context.Context, db *sql.DB, role model.Role) int64 {
	t.Helper()
	var xp int64
	err := db.QueryRowContext(ctx, `SELECT account_exp FROM players WHERE server_id=? AND origin_server_id=? AND player_id=?`,
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&xp)
	if err != nil {
		t.Fatal(err)
	}
	return xp
}

func denyDeliveryAFK(t *testing.T, ctx context.Context, db *sql.DB, c deliveryRequestClient, role model.Role, cmd pve.Command) {
	t.Helper()
	wallet, exp := c.balances(t), deliveryAFKXP(t, ctx, db, role)
	c.post("pve.command", cmd).decode(t, http.StatusConflict, 43002, nil)
	var receipts, ledger int
	err := db.QueryRowContext(ctx, `SELECT
(SELECT COUNT(*) FROM pve_receipts WHERE server_id=? AND origin_server_id=? AND role_id=? AND request_id=?),
(SELECT COUNT(*) FROM currency_ledger WHERE server_id=? AND origin_server_id=? AND player_id=? AND request_id=?)`,
		role.ServerID, role.OriginServerID, role.RoleID, cmd.RequestID,
		role.ServerID, role.OriginServerID, role.RoleID, pve.LedgerKey("afk", cmd.RequestID, "assets")).Scan(&receipts, &ledger)
	if err != nil || receipts != 0 || ledger != 0 || !maps.Equal(wallet, c.balances(t)) || deliveryAFKXP(t, ctx, db, role) != exp {
		t.Fatalf("refused AFK request %s changed wallet, XP, receipt or ledger count: %v", cmd.RequestID, err)
	}
}

func verifyDeliveryAFKSettlement(t *testing.T, ctx context.Context, db *sql.DB, c, wallet deliveryRequestClient,
	role model.Role, cmd pve.Command, want deliveryAFKReceipt, gains []inventory.Delta) pve.Result {
	t.Helper()
	before, xp := wallet.balances(t), deliveryAFKXP(t, ctx, db, role)
	first := readDeliverySpecialPVE(t, c, cmd)
	var decoded deliveryAFKReceipt
	decodeTutorialData(t, first, &decoded)
	repeat := readDeliverySpecialPVE(t, c, cmd)
	receipt := readDeliverySpecialPVE(t, c, pve.Command{Mode: cmd.Mode, Action: "receipt", Reference: cmd.RequestID})
	if decoded != want || !reflect.DeepEqual(first.Rewards, gains) || !reflect.DeepEqual(first, repeat) || !reflect.DeepEqual(first, receipt) {
		t.Fatalf("AFK %s got %+v and %+v, want %+v and %+v with unchanged replay and receipt", cmd.RequestID, decoded, first.Rewards, want, gains)
	}
	moves := append([]inventory.Delta(nil), gains...)
	if want.GoldSpent > 0 {
		moves = append(moves, inventory.Delta{Asset: "gold", Amount: -want.GoldSpent})
	}
	for _, move := range moves {
		before[move.Asset] += move.Amount
	}
	after := wallet.balances(t)
	maps.DeleteFunc(before, func(_ string, amount int64) bool { return amount == 0 })
	maps.DeleteFunc(after, func(_ string, amount int64) bool { return amount == 0 })
	if !maps.Equal(before, after) || deliveryAFKXP(t, ctx, db, role) != xp+want.Experience {
		t.Fatalf("AFK %s did not settle one wallet and account XP delta", cmd.RequestID)
	}
	checkDeliverySpecialLedger(t, db, role, pve.LedgerKey("afk", cmd.RequestID, "assets"), moves)
	return first
}

func deliveryAFKGains(copper, books int64) []inventory.Delta {
	return []inventory.Delta{{Asset: "copper", Amount: copper}, {Asset: "expbook", Amount: books}}
}

func expectedDeliveryAFKOffline(remainders [3]int64, seconds int64) ([]inventory.Delta, int64) {
	// Published stage 8 hourly rates and VIP7's 35% bonus are measured in 1/10000-second units.
	const unitsPerHour = 3600 * 10000
	quantities := remainders
	for i, rate := range [3]int64{3117, 364, 52} {
		quantities[i] = (remainders[i] + rate*seconds*13500) / unitsPerHour
	}
	return deliveryAFKGains(quantities[0], quantities[1]), quantities[2]
}
