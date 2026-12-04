package main

import (
	"context"
	"database/sql"
	"net/http"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealRecruitStatus(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryProfileDatabase(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	client, login, role := createDeliveryRole(t, base, 1001, "rstate")
	t.Logf("isolated recruit status role=%d", role.RoleID)
	base.post("recruit.status", struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	read := func() recruit.RecruitStatus {
		t.Helper()
		var result recruit.RecruitStatus
		client.post("recruit.status", struct{}{}).decode(t, http.StatusOK, 0, &result)
		return result
	}
	fresh := read()
	if fresh.Halls != ([2]recruit.HallStatus{{HallID: recruit.NormalHall}, {HallID: recruit.AdvancedHall}}) ||
		fresh.Copper != (recruit.CopperStatus{DailyLimit: 10, Remaining: 10}) || fresh.Tutorials != (recruit.TutorialStatus{}) {
		t.Fatalf("new character recruit status=%+v", fresh)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	checkDeliveryRecruitRows(t, db, ctx, role.Role, 0, 0)
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "recruit-status-trial"}).
		decode(t, http.StatusOK, 0, nil)
	if status := read(); status.Tutorials != (recruit.TutorialStatus{FirstSingle: true}) {
		t.Fatalf("first tutorial should open after trial, got %+v", status.Tutorials)
	}
	draw := func(id string, hall recruit.HallID, payment recruit.Payment, n int, trigger string) recruit.DrawReceipt {
		t.Helper()
		var result recruit.DrawReceipt
		client.post("recruit.draw", recruit.DrawRequest{
			RequestID: id, HallID: hall, PaymentMethod: payment, DrawCount: n, TutorialTrigger: trigger,
		}).decode(t, http.StatusOK, 0, &result)
		return result
	}
	draw("recruit-status-first", recruit.NormalHall, recruit.PayFree, 1, recruit.FirstSingle)
	if status := read(); status.Tutorials != (recruit.TutorialStatus{}) {
		t.Fatalf("premature guided ten or repeated free first draw: %+v", status.Tutorials)
	}
	saveTutorialFormation(t, client, "recruit-status-team", 1)
	for stage := 1; stage <= 3; stage++ {
		clearTutorialCampaignStage(t, client, stage, "")
		if stage < 3 {
			upgradeTutorialHero(t, client, 3401, 1, stage+1, "")
		}
	}
	if status := read(); status.Tutorials != (recruit.TutorialStatus{GuidedTen: true}) {
		t.Fatalf("guided ten did not open after stage 3 and ten tokens: %+v", status.Tutorials)
	}
	draw("recruit-status-spend-token", recruit.NormalHall, recruit.PayToken, 1, "")
	if status := read(); status.Tutorials.GuidedTen {
		t.Fatal("guided ten remained available with nine tokens")
	}

	ids, err := snowflake.New(1019, clock.Now, snowflake.NewMySQLRepo(db, role.ServerID).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	items, err := inventory.LoadCatalog("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	assets := inventory.NewService(inventory.NewMySQLRepo(db, ids), items)
	err = assets.ApplyWithReason(ctx, role.Role, "delivery:recruit-status", "delivery.fixture", []inventory.Delta{
		{Asset: inventory.Copper, Amount: 50000},
		{Asset: "normal_recruit_token", Amount: 1},
		{Asset: "advanced_recruit_token", Amount: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log("fixture supplied one ordinary token, one advanced token and 50000 copper to the isolated test role")
	if status := read(); status.Tutorials != (recruit.TutorialStatus{GuidedTen: true}) {
		t.Fatalf("guided ten eligibility did not follow the current token balance: %+v", status.Tutorials)
	}
	draw("recruit-status-copper", recruit.NormalHall, recruit.PayCopper, 1, "")
	advanced := draw("recruit-status-advanced", recruit.AdvancedHall, recruit.PayToken, 1, "")
	normal := draw("recruit-status-ten", recruit.NormalHall, recruit.PayToken, 10, recruit.GuidedTen)
	client = reloginTutorialRole(t, client, login, role)
	latest := read()
	if latest.Halls[0].Pity != normal.Pity || latest.Halls[1].Pity != advanced.Pity ||
		latest.Copper.Remaining != 9 || latest.Tutorials != (recruit.TutorialStatus{}) {
		t.Fatalf("re-login did not recover both pools, nine draws and completed tutorial flags: %+v", latest)
	}
	checkDeliveryRecruitRows(t, db, ctx, role.Role, 2, 5)
	yesterday := clock.DayStart(time.Now()).AddDate(0, 0, -1)
	oldDay := yesterday.Year()*10000 + int(yesterday.Month())*100 + yesterday.Day()
	update, err := db.ExecContext(ctx, `UPDATE recruit_hall_state SET copper_date=?
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND hall_id='normal_recruit'`, oldDay, role.ServerID, role.OriginServerID, role.RoleID)
	checkFixtureRows(t, update, err, 1)
	rolled := read()
	if rolled.BusinessDay != latest.BusinessDay || rolled.Copper.Remaining != 10 || rolled.Halls != latest.Halls {
		t.Fatalf("new-day status did not reset only copper quota: %+v", rolled)
	}
	var storedDay, storedUsed int
	err = db.QueryRowContext(ctx, "SELECT copper_date,copper_used FROM recruit_hall_state WHERE origin_server_id=? AND role_id=? AND hall_id='normal_recruit'",
		role.OriginServerID, role.RoleID).Scan(&storedDay, &storedUsed)
	if err != nil || storedDay != oldDay || storedUsed != 1 {
		t.Fatalf("status wrote the rolled projection: stored=%d/%d error=%v", storedDay, storedUsed, err)
	}
	checkDeliveryRecruitRows(t, db, ctx, role.Role, 2, 5)
	t.Logf("re-login normal pity=%+v advanced pity=%+v, copper remaining 9→10 for yesterday fixture, read-only rows pools=2 receipts=5",
		latest.Halls[0].Pity, latest.Halls[1].Pity)
}

func checkDeliveryRecruitRows(t *testing.T, db *sql.DB, ctx context.Context, role model.Role, pools, receipts int) {
	t.Helper()
	var hallsCount, receiptCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM recruit_hall_state WHERE origin_server_id=? AND role_id=?",
		role.OriginServerID, role.RoleID).Scan(&hallsCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM recruit_receipts WHERE origin_server_id=? AND role_id=?",
		role.OriginServerID, role.RoleID).Scan(&receiptCount); err != nil {
		t.Fatal(err)
	}
	if hallsCount != pools || receiptCount != receipts {
		t.Fatalf("recruit records=%d pools and %d receipts; want %d pools and %d receipts", hallsCount, receiptCount, pools, receipts)
	}
}

func TestRealOrdinaryRecruitQuotaAndProtection(t *testing.T) {
	target, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_ORDINARY_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	client, login, role := createDeliveryRole(t, target, 1001, "orddraw")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	deps := newDeliverySeasonDependencies(t, db)
	if err := deps.assets.ApplyWithReason(ctx, role.Role, "delivery:ordinary-recruit", "delivery.fixture", []inventory.Delta{
		{Asset: inventory.Copper, Amount: 500000}, {Asset: "normal_recruit_token", Amount: 10},
	}); err != nil {
		t.Fatal(err)
	}
	before := client.balances(t)
	draw := func(command recruit.DrawRequest) recruit.DrawReceipt {
		t.Helper()
		var receipt recruit.DrawReceipt
		client.post("recruit.draw", command).decode(t, http.StatusOK, 0, &receipt)
		return receipt
	}
	check := func(receipt recruit.DrawReceipt) {
		t.Helper()
		hasBlue := false
		for _, result := range receipt.Results {
			switch result.Quality {
			case "blue":
				hasBlue = true
			case "white", "green":
			default:
				t.Fatalf("unexpected quality in ordinary pool: %s", result.Quality)
			}
			if (result.New && (result.Star != 1 || result.Shards != 0)) || (!result.New && result.Shards != 100) {
				t.Fatalf("ordinary roster award has inconsistent duplicate fields: %+v", result)
			}
		}
		if len(receipt.Results) != 10 || !hasBlue {
			t.Fatalf("ordinary ten-draw protection failed: %+v", receipt)
		}
	}
	copper := recruit.DrawRequest{RequestID: "ordinary-copper-ten", HallID: recruit.NormalHall, DrawCount: 10, PaymentMethod: recruit.PayCopper}
	paid := draw(copper)
	check(paid)
	if paid.Cost.Amount != 500000 {
		t.Fatalf("unexpected copper price: %+v", paid.Cost)
	}
	beyond := recruit.DrawRequest{RequestID: "ordinary-eleventh-copper", HallID: recruit.NormalHall, DrawCount: 1, PaymentMethod: recruit.PayCopper}
	client.post("recruit.draw", beyond).decode(t, http.StatusConflict, 41003, nil)
	token := recruit.DrawRequest{RequestID: "ordinary-token-ten", HallID: recruit.NormalHall, DrawCount: 10, PaymentMethod: recruit.PayToken}
	items := draw(token)
	check(items)
	if items.Cost.Amount != 10 {
		t.Fatalf("unexpected token price: %+v", items.Cost)
	}
	client = reloginTutorialRole(t, client, login, role)
	after := client.balances(t)
	if after[inventory.Copper] != before[inventory.Copper]-500000 || after["normal_recruit_token"] != 0 ||
		!reflect.DeepEqual(draw(copper), paid) || !reflect.DeepEqual(draw(token), items) ||
		!reflect.DeepEqual(client.balances(t), after) {
		t.Fatal("ordinary draws did not settle exactly once across relogin")
	}
	var status recruit.RecruitStatus
	client.post("recruit.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.Copper.Remaining != 0 || status.Halls[0].Pity != items.Pity {
		t.Fatalf("ordinary quota and pity did not persist: %+v", status)
	}
	checkDeliveryRecruitRows(t, db, ctx, role.Role, 1, 2)
	t.Log("both ordinary ten-draws contained blue quality, copper debit 500000 and token debit 10. Eleventh copper draw rejected and two receipts retained after relogin.")
}
