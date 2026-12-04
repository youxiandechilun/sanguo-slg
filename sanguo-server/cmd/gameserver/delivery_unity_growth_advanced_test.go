package main

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealDeliveryUnityAdvancedGrowth(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_GROWTH") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_GROWTH to run the isolated Unity scenario")
	}
	const profileRealm = "http://127.0.0.1:18090"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PROFILE_", profileRealm, "sanguo_delivery_profile_test")
	player, login, card := createDeliveryRole(t, base, 1001, "growui")
	seedDeliveryDailyRole(t, db, card.Role, 35, 0, nil)
	deps := newDeliverySeasonDependencies(t, db)
	ctx := context.Background()
	recruitRules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	const source, target = 3401, 3102
	for _, item := range []struct {
		key string
		id  int
	}{{"unity-growth-source", source}, {"unity-growth-target", target}, {"unity-growth-campaign", 6401}} {
		if err := recruiter.GrantGenerals(ctx, card.Role, item.key, item.id, 1); err != nil {
			t.Fatal(err)
		}
	}
	grants := []inventory.Delta{{Asset: "copper", Amount: 1000000}, {Asset: "training_order", Amount: 30},
		{Asset: "talent_stone", Amount: 100}, {Asset: "stratagem_shard_101", Amount: 40},
		{Asset: "flag_thread", Amount: 100}, {Asset: "lord_artifact_shard_001", Amount: 40},
		{Asset: "tiger_tally", Amount: 8}, {Asset: "siege_blueprint", Amount: 10}, {Asset: "formation_scroll", Amount: 13},
		{Asset: "horse_grass", Amount: 100}, {Asset: "treasure_jade", Amount: 6}, {Asset: "advisor_book", Amount: 25},
		{Asset: "residence_shard_001", Amount: 100}, {Asset: "silk", Amount: 3}, {Asset: "merit_badge", Amount: 3},
		{Asset: "grain", Amount: 50}, {Asset: "wood", Amount: 50}, {Asset: "iron", Amount: 50},
		{Asset: "equip_stone", Amount: 7}, {Asset: "general_shard_3401", Amount: 450}, {Asset: "antique_shard_001", Amount: 40}}
	if err := deps.assets.ApplyWithReason(ctx, card.Role, "unity-growth-fixture-material", "delivery.fixture", grants); err != nil {
		t.Fatal(err)
	}
	saveDeliveryFormation(t, player, "unity-growth-campaign-formation", 1, 6401)
	for stage := 1; stage <= 10; stage++ {
		reference := ""
		if stage == 8 {
			reference = readTutorialAttempt(t, player, pve.Command{Mode: "campaign", Action: "start", Stage: stage,
				RequestID: "unity-growth-campaign-terrain"}).Reference
		}
		clearTutorialCampaignStage(t, player, stage, reference)
	}
	var opened time.Time
	if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=1001").Scan(&opened); err != nil {
		t.Fatal(err)
	}
	at := &deliverySeasonClock{}
	at.set(clock.DayStart(opened).AddDate(0, 0, 30).Add(12 * time.Hour))
	rules, err := growth.LoadOperationRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	service := growth.NewService(rules, growth.NewMySQLRepo(db), deps.assets, deps.ids, deps.teams, at.now)
	harness := deps.handler(t, growth.NewHandler(service))

	readStatus := func(c deliveryRequestClient, id int) growth.GrowthStatus {
		t.Helper()
		var status growth.GrowthStatus
		c.post("growth.status", struct {
			GeneralID int `json:"general_id"`
		}{id}).decode(t, http.StatusOK, 0, &status)
		return status
	}
	c := player
	c.base = harness.URL
	status := readStatus(c, source)
	c.post("growth.apply", growth.OperationRequest{Action: "upgrade", GeneralID: source, ModuleID: 1, ExpectedVersion: status.Version,
		TargetRank: 2, RequestID: "unity-growth-train-source"}).decode(t, http.StatusOK, 0, nil)
	const fixture = "unity-18097-growth.json"
	const listener = "127.0.0.1:18097"
	serveDeliveryUnityRealm(t, listener, profileRealm, harness.URL, at,
		"growth.status", "growth.apply", "growth.items", "growth.inheritancePreview", "growth.rebirthPreview")
	client := player
	client.base = "http://" + listener
	exportDeliveryWindowsRole(t, fixture, client, login, card, nil)
	t.Logf("formal realm role %d uses server day %d only for growth; fixture supplied %d material stacks and three owned heroes, main stage 10 cleared by actual battles",
		card.Role.RoleID, status.State.Account.ServerDay, len(grants))
	runDeliveryUnitySeason(t, client.base, fixture, "AdvancedGrowthUsesFormalPotentialTalentStratagemInheritanceAndBanner", "batch3-advanced-growth-extended-formal.xml")
	c = reloginTutorialRole(t, player, login, card)
	c.base = harness.URL
	from, to := readStatus(c, source), readStatus(c, target)
	if from.State.Hero.Level != 1 || from.State.Hero.Potential != 0 || to.State.Hero.Level != 2 || to.State.Hero.Potential != 1 ||
		len(to.State.Hero.Talents["pojun"]) == 0 || to.State.Hero.Talents["pojun"][0] != 1 || to.State.Hero.StratagemID != 101 ||
		to.State.Account.BannerStars != 1 || to.State.Account.Artifacts["lord_artifact_001"] != 1 {
		t.Fatalf("official relogin did not restore moved talent/stratagem, banner and artifact: source=%v target=%v",
			from.State.Hero.GeneralID, to.State.Hero.GeneralID)
	}
	account := to.State.Account
	t.Logf("restored lord growth: barracks=%v elite=%v siege=%v formations=%v mount=%d treasure=%d advisor=%d residence=%v nobility=%d academy=%v lord_equipment=%v soul=%d/%d antiques=%v",
		account.Barracks, account.EliteRanks, account.Siege, account.Formations, account.MountRank, account.TreasureRank, account.AdvisorID,
		account.Residence, account.NobilityRank, account.Technology, account.LordEquipment, account.SoulLevel, to.State.Numbers["30:soul_xp"], account.Antiques)
	if account.Barracks["spear"] != 2 || account.EliteRanks["虎豹骑"] != 1 || account.Siege["ram"] != 1 || len(account.Formations) == 0 ||
		account.MountRank != 2 || account.TreasureRank != 2 || account.AdvisorID != 1 || account.Residence[1] != 1 ||
		account.NobilityRank != 1 || account.Technology["economy_1"] != "1" || account.LordEquipment["crown"].Enhance != 1 ||
		account.SoulLevel < 0 || to.State.Numbers["30:soul_xp"] <= 0 || account.Antiques["lord_antique_001"] != 1 {
		t.Fatal("official relogin did not restore one operation from each exercised lord progression")
	}
	t.Log("Unity trained and inherited actual hero progress with the same stratagem instance; one operation from each covered lord progression re-read after formal login")
}
