package main

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/pve"
)

const appearanceListRoute = "account.profile.appearance"
const appearanceSetRoute = "account.profile.appearance.set"

type deliveryAppearanceRequest struct {
	RequestID string `json:"request_id"`
	account.AppearanceUpdate
}

func openDeliveryAppearanceRealm(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	return openDeliveryIsolatedRealm(t, "SANGUO_TEST_PROFILE_", "http://127.0.0.1:18090", "sanguo_delivery_profile_test")
}

func readDeliveryAppearance(t *testing.T, c deliveryRequestClient) account.AppearanceChoices {
	t.Helper()
	var view account.AppearanceChoices
	c.post(appearanceListRoute, struct{}{}).decode(t, http.StatusOK, 0, &view)
	return view
}

func expectAppearanceOption(t *testing.T, choices []account.AppearanceOption, id string, unlocked bool) {
	t.Helper()
	i := slices.IndexFunc(choices, func(option account.AppearanceOption) bool { return option.ID == id })
	if i < 0 || choices[i].Unlocked != unlocked || choices[i].Name == "" || choices[i].Condition == "" {
		t.Fatalf("appearance option %q did not expose a condition and eligibility=%t", id, unlocked)
	}
}

func TestRealPlayerAppearanceProfile(t *testing.T) {
	base, db := openDeliveryAppearanceRealm(t)
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	// Realm age is a fixture only. Main clears are still earned through play.
	if _, err := db.ExecContext(ctx, `UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(), INTERVAL 7 DAY))
		WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	c, login, card := createDeliveryRole(t, base, 1001, "lookrun")
	b, _, _ := createDeliveryRole(t, base, 1001, "lookoth")
	bronze, campaign, imperial, office, vip, launch, honor, empty := "bronze", "campaign", "imperial", "office_001", "vip_17", "launch_general", "honor_001", ""
	req := func(id string, frame, title *string) deliveryAppearanceRequest {
		return deliveryAppearanceRequest{id, account.AppearanceUpdate{FrameID: frame, TitleID: title}}
	}
	base.post(appearanceListRoute, struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	base.post(appearanceSetRoute, req("look-noauth", &bronze, nil)).decode(t, http.StatusUnauthorized, 40101, nil)
	illegal := "public-image://bronze"
	c.post(appearanceSetRoute, req("look-unknown", &illegal, nil)).decode(t, http.StatusBadRequest, 1101, nil)
	c.post(appearanceSetRoute, req("look-empty", nil, nil)).decode(t, http.StatusBadRequest, 1101, nil)
	c.post(appearanceSetRoute, req("look-campaign-locked", &campaign, nil)).decode(t, http.StatusConflict, 1108, nil)
	c.post(appearanceSetRoute, req("look-office-locked", nil, &office)).decode(t, http.StatusConflict, 1108, nil)
	first := readDeliveryAppearance(t, c)
	if first.AppearanceSelection != (account.AppearanceSelection{FrameID: bronze}) || len(first.Frames) != 3 || len(first.Titles) != 304 {
		t.Fatalf("unexpected initial selection or option count: %+v, %d frames and %d titles", first.AppearanceSelection, len(first.Frames), len(first.Titles))
	}
	expectAppearanceOption(t, first.Frames, bronze, true)
	expectAppearanceOption(t, first.Frames, imperial, false)
	expectAppearanceOption(t, first.Titles, office, false)
	expectAppearanceOption(t, first.Titles, vip, false)
	expectAppearanceOption(t, first.Titles, launch, false)
	expectAppearanceOption(t, first.Titles, honor, false)

	seedDeliveryDailyRole(t, db, card.Role, 190, 0, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "appearance-formation", 6, 6401)
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "look-skip-trial"})
	for stage := 1; stage <= 80; stage++ {
		cmd := pve.Command{Mode: "campaign", Action: "fight", Stage: stage, RequestID: fmt.Sprintf("look-stage-%d", stage)}
		if stage == 8 {
			snapshot := readTutorialAttempt(t, c, pve.Command{Mode: "campaign", Action: "start", Stage: stage, RequestID: "look-stage-fire"})
			cmd.Reference = snapshot.Reference
		}
		result := readDeliverySpecialPVE(t, c, cmd)
		var victory deliverySettlement
		decodeTutorialData(t, result, &victory)
		if !victory.FirstClear || victory.Outcome != "win" || victory.Stage != stage || result.Replay == nil {
			t.Fatalf("campaign qualification stopped at stage %d: %+v", stage, victory)
		}
		if stage == 79 {
			expectAppearanceOption(t, readDeliveryAppearance(t, c).Frames, campaign, false)
		}
	}
	expectAppearanceOption(t, readDeliveryAppearance(t, c).Frames, campaign, true)
	t.Log("campaign frame stayed locked after 79 sequential real victories and unlocked only on the 80th")

	deps := newDeliverySeasonDependencies(t, db)
	if err := deps.assets.ApplyWithReason(ctx, card.Role, "appearance-merit-fixture", "delivery.fixture",
		[]inventory.Delta{{Asset: "merit_badge", Amount: 4}}); err != nil {
		t.Fatal(err)
	}
	var progress growth.GrowthStatus
	c.post("growth.status", struct{}{}).decode(t, http.StatusOK, 0, &progress)
	cmd := growth.OperationRequest{RequestID: "look-feed-merit", Action: "feed", ModuleID: 23, ExpectedVersion: progress.Version,
		Ingredients: []growth.Ingredient{{Asset: "merit_badge", Quantity: 4}}}
	c.post("growth.apply", cmd).decode(t, http.StatusOK, 0, nil)
	expectAppearanceOption(t, readDeliveryAppearance(t, c).Titles, office, true)

	// Legacy/privileged facts are intentionally prepared in this isolated character only.
	if _, err := deps.accounts.UpdateVIP(ctx, card.Role, "appearance-vip-fixture", 17); err != nil {
		t.Fatal(err)
	}
	legacy, err := db.ExecContext(ctx, `UPDATE players SET global_growth=JSON_SET(global_growth,'$.honors',JSON_ARRAY('honor_001'))
		WHERE server_id=? AND origin_server_id=? AND player_id=?`, card.ServerID, card.OriginServerID, card.RoleID)
	checkFixtureRows(t, legacy, err, 1)
	grant := []inventory.Delta{{Asset: launch, Amount: 1}}
	if err := deps.mailbox.EnqueueRanked(ctx, card.Role, "appearance-test-issued-title", "交付专测称号奖励", grant); err != nil {
		t.Fatal(err)
	}
	expectAppearanceOption(t, readDeliveryAppearance(t, c).Titles, launch, false)
	claimDeliveryImperialMail(t, c, "交付专测称号奖励", mail.CategoryRankReward, grant)
	earned := readDeliveryAppearance(t, c)
	expectAppearanceOption(t, earned.Titles, vip, true)
	expectAppearanceOption(t, earned.Titles, honor, true)
	expectAppearanceOption(t, earned.Titles, launch, true)
	stillLocked := readDeliveryAppearance(t, b)
	expectAppearanceOption(t, stillLocked.Frames, campaign, false)
	expectAppearanceOption(t, stillLocked.Titles, office, false)
	expectAppearanceOption(t, stillLocked.Titles, launch, false)
	if err := deps.assets.ApplyWithReason(ctx, card.Role, "appearance-remove-item-fixture", "delivery.fixture",
		[]inventory.Delta{{Asset: launch, Amount: -1}}); err != nil {
		t.Fatal(err)
	}
	expectAppearanceOption(t, readDeliveryAppearance(t, c).Titles, launch, true)
	t.Log("appearance sources verified: official rank via growth.apply feed, fixture VIP17 and stored honor, unclaimed launch title locked, real mail claim unlocks it permanently")

	c.post("account.profile.avatar", map[string]string{"request_id": "look-old-avatar", "avatar": "general_6101"}).decode(t, http.StatusOK, 0, nil)
	balances := c.balances(t)
	frame := req("look-frame", &campaign, nil)
	title := req("look-title", nil, &office)
	frameReply, titleReply := make(chan deliveryResponse, 1), make(chan deliveryResponse, 1)
	start := make(chan struct{})
	go func() { <-start; frameReply <- c.post(appearanceSetRoute, frame) }()
	go func() { <-start; titleReply <- c.post(appearanceSetRoute, title) }()
	close(start)
	var chosenFrame, chosenTitle account.AppearanceSelection
	(<-frameReply).decode(t, http.StatusOK, 0, &chosenFrame)
	(<-titleReply).decode(t, http.StatusOK, 0, &chosenTitle)
	c = reloginTutorialRole(t, c, login, card)
	restored := readDeliveryAppearance(t, c)
	if restored.AppearanceSelection != (account.AppearanceSelection{FrameID: campaign, TitleID: office}) ||
		chosenFrame.FrameID != campaign || chosenTitle.TitleID != office {
		t.Fatalf("disjoint concurrent edits or session restoration lost a field: %v %v %v", chosenFrame, chosenTitle, restored.AppearanceSelection)
	}
	var avatar account.AvatarChoices
	c.post("account.profile.avatars", struct{}{}).decode(t, http.StatusOK, 0, &avatar)
	if avatar.Avatar != "general_6101" {
		t.Fatal("appearance update changed the ordinary avatar")
	}
	c.post(appearanceSetRoute, req("look-frame", &bronze, nil)).decode(t, http.StatusConflict, 1107, nil)
	c.post("account.profile.avatar", map[string]string{"request_id": "look-frame", "avatar": "officer"}).decode(t, http.StatusConflict, 1107, nil)
	c.post(appearanceSetRoute, req("look-clear-title", nil, &empty)).decode(t, http.StatusOK, 0, nil)
	c.post(appearanceSetRoute, req("look-reset-frame", &bronze, nil)).decode(t, http.StatusOK, 0, nil)
	var oldFrame, oldTitle account.AppearanceSelection
	c.post(appearanceSetRoute, frame).decode(t, http.StatusOK, 0, &oldFrame)
	c.post(appearanceSetRoute, title).decode(t, http.StatusOK, 0, &oldTitle)
	if oldFrame != chosenFrame || oldTitle != chosenTitle || !maps.Equal(balances, c.balances(t)) ||
		readDeliveryAppearance(t, c).AppearanceSelection != (account.AppearanceSelection{FrameID: bronze}) {
		t.Fatal("receipt replay changed the live selection or wallet")
	}
	b.post(appearanceSetRoute, req("look-frame", &bronze, nil)).decode(t, http.StatusOK, 0, nil)

	var saved account.AppearanceSelection
	var persistent bool
	err = db.QueryRowContext(ctx, `SELECT frame_id,title_id,JSON_UNQUOTE(JSON_EXTRACT(earned_json,'$.campaign'))='true'
		FROM account_appearance WHERE origin_server_id=? AND role_id=?`, card.OriginServerID, card.RoleID).Scan(&saved.FrameID, &saved.TitleID, &persistent)
	if err != nil || !persistent || saved != (account.AppearanceSelection{FrameID: bronze}) {
		t.Fatalf("SQL appearance record did not retain unlocked campaign frame: %+v err=%v", saved, err)
	}
	var receipts int
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_account_commands WHERE origin_server_id=? AND role_id=?
		AND JSON_CONTAINS_PATH(result_json,'one','$.appearance')`, card.OriginServerID, card.RoleID).Scan(&receipts)
	if err != nil || receipts != 4 {
		t.Fatalf("SQL appearance receipts=%d expected 4: %v", receipts, err)
	}
	t.Logf("role=%d retained both partial updates after relogin; explicit clear and defaults restored; four durable original receipts, no item debit, cross-role isolation preserved",
		card.RoleID)
	if os.Getenv("SANGUO_TEST_PROFILE_EXPORT_LOGIN") == "1" {
		exportDeliveryWindowsRole(t, "unity-18090-profile-appearance.json", c, login, card, map[string]any{
			"frame_id": bronze, "title_id": empty, "unlocked_frame_id": campaign, "unlocked_title_id": office,
		})
		t.Log("exported one private test character with base frame equipped, no title selected, and natural campaign and office unlocks")
	}
}

func TestRealImperialChampionAppearanceFrame(t *testing.T) {
	base, db := openDeliveryAppearanceRealm(t)
	runDeliveryImperialRankedFinalInRealm(t, base, db, func(_ *sql.DB, champion, spectator deliverySeasonRole) {
		won := readDeliveryAppearance(t, champion.route)
		absent := readDeliveryAppearance(t, spectator.route)
		expectAppearanceOption(t, won.Frames, "imperial", true)
		expectAppearanceOption(t, absent.Frames, "imperial", false)
		frame := "imperial"
		request := deliveryAppearanceRequest{"show-imperial-crown", account.AppearanceUpdate{FrameID: &frame}}
		spectator.route.post(appearanceSetRoute, request).decode(t, http.StatusConflict, 1108, nil)
		var selection account.AppearanceSelection
		champion.route.post(appearanceSetRoute, request).decode(t, http.StatusOK, 0, &selection)
		champion.route = reloginTutorialRole(t, champion.route, champion.login, champion.card)
		if selection.FrameID != frame || !reflect.DeepEqual(selection, readDeliveryAppearance(t, champion.route).AppearanceSelection) {
			t.Fatal("the deployed champion's frame selection failed to persist")
		}
		t.Logf("historically settled top-division final unlocked imperial frame for deployed champion role=%d; prediction-only role=%d remains ineligible",
			champion.card.RoleID, spectator.card.RoleID)
	})
}
