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

	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const deliveryLevelCapGeneral = 3401

type deliveryLevelCapCost struct {
	ModuleID int `json:"module_id"`
	Start    int `json:"start_rank"`
	Max      int `json:"max_rank"`
	Costs    []struct {
		Asset      string  `json:"item_id"`
		Quantities []int64 `json:"quantities"`
	} `json:"costs"`
}

func TestRealAccountLevelCaps(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_LEVEL_CAP_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	c, login, card := createDeliveryRole(t, base, 1001, "lvlcap")
	const linkedLevel, nearCap, maxLevel = 179, 199, 200
	seedDeliveryDailyRole(t, db, card.Role, linkedLevel, 0, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	assets, _ := openDeliverySpecialAssets(t, db)
	grant := []inventory.Delta{
		{Asset: inventory.Copper, Amount: 80_000_000_000},
		{Asset: "expbook", Amount: 200_000_000},
		{Asset: "equip_stone", Amount: 2_600_000},
		{Asset: "training_order", Amount: 20_000},
	}
	if err := assets.ApplyWithoutOverflow(ctx, card.Role, "delivery:account-level-caps", "delivery.fixture", grant); err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture only: granted isolated role %d %v; upgraded ranks use public requests", card.RoleID, grant)
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "level-cap-trial"})
	c.post("recruit.draw", recruit.DrawRequest{RequestID: "level-cap-starter", HallID: recruit.NormalHall,
		TutorialTrigger: recruit.FirstSingle, PaymentMethod: recruit.PayFree, DrawCount: 1}).decode(t, http.StatusOK, 0, nil)

	var catalog struct {
		Modules []deliveryLevelCapCost `json:"modules"`
	}
	readFullCampaignConfig(t, "growth_upgrades.json", &catalog)
	costs := make(map[int]deliveryLevelCapCost, len(catalog.Modules))
	for _, module := range catalog.Modules {
		costs[module.ModuleID] = module
	}
	testDeliveryGrowthLevelCaps(t, ctx, c, db, card.Role, linkedLevel, costs)
	saveTutorialFormation(t, c, "level-cap-formation", 1)
	clearTutorialCampaignStage(t, c, 1, "")
	if stage := c.stage(t, 1); stage.Stars != 3 {
		t.Fatalf("stage 1 must earn 3 stars for the real sweep: %+v", stage)
	}

	var rules deliveryFullCampaignRules
	readFullCampaignConfig(t, "pve_dungeons.json", &rules)
	if len(rules.Experience) != maxLevel-1 {
		t.Fatalf("want %d experience thresholds, got %d", maxLevel-1, len(rules.Experience))
	}
	var ceiling int64
	for _, expense := range rules.Experience {
		ceiling += expense
	}
	before := readFullCampaignAccount(t, c)
	if before.Level != linkedLevel || before.MainClears != 1 {
		t.Fatalf("unexpected state before the level boundary fixture: level=%d clears=%d", before.Level, before.MainClears)
	}
	row, err := db.ExecContext(ctx, `UPDATE players SET level=?, account_exp=?
		WHERE server_id=? AND origin_server_id=? AND player_id=? AND level=? AND account_exp=? AND main_clears=1`,
		nearCap, ceiling-1, card.ServerID, card.OriginServerID, card.RoleID, before.Level, before.Experience)
	checkFixtureRows(t, row, err, 1)
	t.Logf("fixture only: moved role %d from Lv%d/exp=%d to Lv%d/exp=%d, one point below its configured max; preserved campaign and all growth",
		card.RoleID, before.Level, before.Experience, nearCap, ceiling-1)
	near := readFullCampaignAccount(t, c)
	if near.Level != nearCap || near.Experience != ceiling-1 {
		t.Fatalf("account status did not read the prepared Lv%d/exp=%d boundary: Lv%d/exp=%d", nearCap, ceiling-1, near.Level, near.Experience)
	}
	sweepCost, sweepXP := rules.Main.Stamina, rules.Main.Stamina*rules.Main.Experience
	if sweepCost <= 0 || sweepXP <= 1 {
		t.Fatal("stage 1 sweep must award experience in excess of the remaining single point")
	}
	for _, attempt := range []string{"reach", "past"} {
		stamina := c.balances(t)[inventory.Stamina]
		cmd := pve.Command{Mode: "campaign", Action: "sweep", Stage: 1, Count: 1, RequestID: "level-cap-" + attempt}
		result := readDeliverySpecialPVE(t, c, cmd)
		var settled deliverySettlement
		decodeTutorialData(t, result, &settled)
		current := readFullCampaignAccount(t, c)
		if settled.Outcome != "sweep" || settled.Stage != 1 || settled.Experience != sweepXP ||
			current.Level != maxLevel || current.Experience != ceiling || current.Stamina != stamina-sweepCost {
			t.Fatalf("%s max level: settlement=%+v Lv%d/exp=%d stamina=%d→%d", attempt, settled, current.Level,
				current.Experience, stamina, current.Stamina)
		}
		t.Logf("stage 1 %s: earned %d exp, paid %d stamina, account persisted at Lv%d exp=%d", attempt, sweepXP, sweepCost, current.Level, current.Experience)
	}

	lastRequest, lastReceipt := testDeliveryGrowthLevelCaps(t, ctx, c, db, card.Role, maxLevel, costs)
	stateBefore := readDeliveryLevelCapGrowth(t, c)
	assetsBefore := c.balances(t)
	ledgersBefore := readDeliveryLevelCapReceipts(t, ctx, db, card.Role)
	c = reloginTutorialRole(t, c, login, card)
	accountAfter := readFullCampaignAccount(t, c)
	var replay growth.OperationResult
	c.post("growth.apply", lastRequest).decode(t, http.StatusOK, 0, &replay)
	if accountAfter.Level != maxLevel || accountAfter.Experience != ceiling ||
		!reflect.DeepEqual(stateBefore, readDeliveryLevelCapGrowth(t, c)) ||
		!reflect.DeepEqual(lastReceipt, replay) || !maps.Equal(assetsBefore, c.balances(t)) ||
		ledgersBefore != readDeliveryLevelCapReceipts(t, ctx, db, card.Role) {
		t.Fatal("relogin and idempotent retry must preserve account cap, growth state, balances and ledger counts")
	}
	t.Logf("relogin restored Lv%d exp=%d, hero Lv%d, weapon +%d and barracks %v at growth version %d; replay caused no extra debit",
		accountAfter.Level, accountAfter.Experience, stateBefore.State.Hero.Level, stateBefore.State.Hero.Equipment["weapon"].Enhance,
		stateBefore.State.Account.Barracks, stateBefore.Version)
}

func testDeliveryGrowthLevelCaps(t *testing.T, ctx context.Context, c deliveryRequestClient, db *sql.DB, role model.Role,
	level int, costs map[int]deliveryLevelCapCost) (growth.OperationRequest, growth.OperationResult) {
	t.Helper()
	targets := []struct {
		name  string
		cap   int
		input growth.OperationRequest
	}{
		{"hero", min(200, level), growth.OperationRequest{ModuleID: 1, GeneralID: deliveryLevelCapGeneral}},
		{"weapon", min(360, max(10, 2*level)), growth.OperationRequest{ModuleID: 7, GeneralID: deliveryLevelCapGeneral, Slot: "weapon"}},
		{"spear", level, growth.OperationRequest{ModuleID: 13, Key: "spear"}},
		{"cav", level, growth.OperationRequest{ModuleID: 13, Key: "cav"}},
		{"archer", level, growth.OperationRequest{ModuleID: 13, Key: "archer"}},
		{"shield", level, growth.OperationRequest{ModuleID: 13, Key: "shield"}},
	}
	var lastRequest growth.OperationRequest
	var lastResult growth.OperationResult
	for _, target := range targets {
		before := readDeliveryLevelCapGrowth(t, c)
		if before.State.Account.Level != level {
			t.Fatalf("%s growth account Lv%d, want Lv%d", target.name, before.State.Account.Level, level)
		}
		balancesBefore := c.balances(t)
		ledgerBefore := readDeliveryLevelCapReceipts(t, ctx, db, role)
		request := target.input
		request.Action, request.ExpectedVersion = "upgrade", before.Version
		request.RequestID = fmt.Sprintf("level-cap-%d-%s-over", level, target.name)
		request.TargetRank = target.cap + 1
		c.post("growth.apply", request).decode(t, http.StatusBadRequest, 42001, nil)
		if !reflect.DeepEqual(before, readDeliveryLevelCapGrowth(t, c)) || !maps.Equal(balancesBefore, c.balances(t)) ||
			ledgerBefore != readDeliveryLevelCapReceipts(t, ctx, db, role) {
			t.Fatalf("Lv%d over-cap %s request changed state, assets or receipt counts", level, target.name)
		}

		request.RequestID = fmt.Sprintf("level-cap-%d-%s-at", level, target.name)
		request.TargetRank = target.cap
		requestCap := costs[request.ModuleID]
		initial := deliveryLevelCapRank(before, request)
		wantCosts := deliveryLevelCapExpectedCosts(t, requestCap, initial, target.cap)
		var applied growth.OperationResult
		c.post("growth.apply", request).decode(t, http.StatusOK, 0, &applied)
		after := readDeliveryLevelCapGrowth(t, c)
		if applied.Version != before.Version+1 || after.Version != applied.Version || deliveryLevelCapRank(after, request) != target.cap {
			t.Fatalf("Lv%d %s did not reach configured cap %d from %d", level, target.name, target.cap, initial)
		}
		actualCosts := make(map[string]int64, len(applied.Changes))
		for _, change := range applied.Changes {
			actualCosts[change.Asset] += change.Amount
		}
		if !maps.Equal(wantCosts, actualCosts) {
			t.Fatalf("Lv%d %s returned costs %v, want %v", level, target.name, actualCosts, wantCosts)
		}
		for asset, change := range wantCosts {
			balancesBefore[asset] += change
			if balancesBefore[asset] == 0 {
				delete(balancesBefore, asset)
			}
		}
		ledgerAfter := readDeliveryLevelCapReceipts(t, ctx, db, role)
		if !maps.Equal(balancesBefore, c.balances(t)) || ledgerAfter != [2]int{ledgerBefore[0] + 1, ledgerBefore[1] + 1} {
			t.Fatalf("Lv%d %s successful upgrade must debit the configured costs with one receipt in each ledger", level, target.name)
		}
		t.Logf("Lv%d %s: rank %d rejected (HTTP 400/42001, zero debit and zero receipts), rank %d charged %v and advanced version %d→%d",
			level, target.name, target.cap+1, target.cap, wantCosts, before.Version, after.Version)
		lastRequest, lastResult = request, applied
	}
	return lastRequest, lastResult
}

func readDeliveryLevelCapGrowth(t *testing.T, c deliveryRequestClient) growth.GrowthStatus {
	t.Helper()
	var status growth.GrowthStatus
	c.post("growth.status", struct {
		GeneralID int `json:"general_id"`
	}{deliveryLevelCapGeneral}).decode(t, http.StatusOK, 0, &status)
	if status.State.Hero == nil || status.State.Hero.GeneralID != deliveryLevelCapGeneral {
		t.Fatal("growth status did not return the naturally recruited test general")
	}
	return status
}

func deliveryLevelCapRank(s growth.GrowthStatus, req growth.OperationRequest) int {
	switch req.ModuleID {
	case 1:
		return s.State.Hero.Level
	case 7:
		return s.State.Hero.Equipment[req.Slot].Enhance
	case 13:
		return s.State.Account.Barracks[req.Key]
	default:
		return -1
	}
}

func deliveryLevelCapExpectedCosts(t *testing.T, module deliveryLevelCapCost, current, target int) map[string]int64 {
	t.Helper()
	from, to := max(current, module.Start)-module.Start, target-module.Start
	if module.ModuleID == 0 || target > module.Max || to <= from || len(module.Costs) == 0 {
		t.Fatalf("invalid level cap fixture cost range for module %d: %d→%d", module.ModuleID, current, target)
	}
	want := make(map[string]int64, len(module.Costs))
	for _, row := range module.Costs {
		if to > len(row.Quantities) {
			t.Fatalf("module %d cost rows end before rank %d", module.ModuleID, target)
		}
		var debit int64
		for _, qty := range row.Quantities[from:to] {
			debit -= qty
		}
		if debit != 0 {
			want[row.Asset] = debit
		}
	}
	return want
}

func readDeliveryLevelCapReceipts(t *testing.T, ctx context.Context, db *sql.DB, role model.Role) [2]int {
	t.Helper()
	var counts [2]int
	err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM growth_operation_receipts WHERE server_id=? AND origin_server_id=? AND role_id=?),
		(SELECT COUNT(*) FROM inventory_receipts WHERE server_id=? AND origin_server_id=? AND player_id=?)`,
		role.ServerID, role.OriginServerID, role.RoleID, role.ServerID, role.OriginServerID, role.RoleID).
		Scan(&counts[0], &counts[1])
	if err != nil {
		t.Fatal(err)
	}
	return counts
}
