package main

import (
	"context"
	"net/http"
	"os"
	"slices"
	"testing"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealDeliveryUnityTutorialAndSynthesis(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_TUTORIAL") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_TUTORIAL to run the isolated Unity scenario")
	}
	const target = "http://127.0.0.1:18090"
	const guideFixture = "unity-18090-tutorial-three.json"
	const fireFixture = "unity-18090-tutorial-eight.json"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PROFILE_", target, "sanguo_delivery_profile_test")
	prepare := func(prefix string, terrain bool) deliverySeasonRole {
		t.Helper()
		player, login, card := createDeliveryRole(t, base, 1001, prefix)
		player.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "unity-tut-skip"}).
			decode(t, http.StatusOK, 0, nil)
		player.post("recruit.draw", recruit.DrawRequest{RequestID: "unity-tut-free-single", HallID: recruit.NormalHall,
			DrawCount: 1, PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
		saveTutorialFormation(t, player, "unity-tut-first-formation", 1)
		for stage := 1; stage <= 3; stage++ {
			clearTutorialCampaignStage(t, player, stage, "")
			if stage < 3 {
				upgradeTutorialHero(t, player, 3401, 1, stage+1, "")
			}
		}
		if terrain {
			player.post("recruit.draw", recruit.DrawRequest{RequestID: "unity-tut-prepare-guided", HallID: recruit.NormalHall,
				DrawCount: 10, PaymentMethod: recruit.PayToken, TutorialTrigger: recruit.GuidedTen}).decode(t, http.StatusOK, 0, nil)
			saveTutorialFormation(t, player, "unity-tut-formed", 6)
			upgradeTutorialHero(t, player, 3201, 1, 2, "")
			upgradeTutorialHero(t, player, 3401, 7, 1, "weapon")
			for stage := 4; stage <= 7; stage++ {
				clearTutorialCampaignStage(t, player, stage, "")
			}
		}
		return deliverySeasonRole{player, login, card}
	}
	guide := prepare("uiguid", false)
	fire := prepare("uifire", true)
	assets, _ := openDeliverySpecialAssets(t, db)
	if err := assets.ApplyWithReason(context.Background(), guide.card.Role, "delivery:unity-synthesis-fixture", "delivery.fixture",
		[]inventory.Delta{{Asset: "general_shard_6102", Amount: 105}}); err != nil {
		t.Fatal(err)
	}
	if guide.route.balances(t)["normal_recruit_token"] != 10 {
		t.Fatal("third stage has not actually granted ten recruit tokens")
	}
	exportDeliveryWindowsRole(t, guideFixture, guide.route, guide.login, guide.card, nil)
	exportDeliveryWindowsRole(t, fireFixture, fire.route, fire.login, fire.card, nil)
	runDeliveryUnitySeason(t, target, guideFixture, "FormalTutorialCoachAndRosterSynthesisRecoverPlayerState", "batch2-tutorial-coach-synthesis-formal.xml",
		"SANGUO_TERRAIN_DELIVERY_FIXTURE", fireFixture)
	guide.route = reloginTutorialRole(t, guide.route, guide.login, guide.card)
	var owned []formation.OwnedGeneral
	guide.route.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	balance := guide.route.balances(t)
	if balance["normal_recruit_token"] != 0 || balance["general_shard_6102"] != 5 ||
		!slices.ContainsFunc(owned, func(hero formation.OwnedGeneral) bool { return hero.GeneralID == 6102 && hero.Stars == 1 }) {
		t.Fatal("guide and roster synthesis did not persist expected token/shard deductions and one-star general")
	}
	fire.route = reloginTutorialRole(t, fire.route, fire.login, fire.card)
	var progress account.Status
	fire.route.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &progress)
	if progress.MainClears != 8 {
		t.Fatalf("terrain tutorial did not complete stage 8: %d", progress.MainClears)
	}
	t.Log("Unity confirmed third-stage guided ten from ten earned tokens, roster synthesis spent 100 of 105 shards for one star, and separate role's ignition resumed after login before clearing stage 8")
}
