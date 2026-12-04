package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestPrepareDeliveryUnityLordCollections(t *testing.T) {
	if os.Getenv("SANGUO_TEST_COLLECTIONS_EXPORT_UNITY") != "1" {
		t.Skip("set SANGUO_TEST_COLLECTIONS_EXPORT_UNITY to prepare the private Unity collection fixture")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_COLLECTIONS_", "http://127.0.0.1:18126", "sanguo_delivery_collections_test")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	player, login, role := createDeliveryRole(t, base, 1001, "uicodex")
	seedDeliveryDailyRole(t, db, role.Role, 25, 0, nil)
	assets, ids := openDeliverySpecialAssets(t, db)
	recruitRules, err := recruit.LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, nil)
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "unity-collections-trial"})
	grantCollectionCards(t, ctx, recruiter, role.Role, 1101, 1102, 1103, 1104, 1105, 1106, 1107)
	saveDeliveryFormation(t, player, "collection-campaign", 6, 1101)
	grantCollectionCards(t, ctx, recruiter, role.Role, 3401, 4402, 5404)
	synthesizeCollectionCard(t, ctx, assets, player, role.Role, 6401, "unity-collections")
	publishCollectionLineup(t, player)
	if err := assets.ApplyWithReason(ctx, role.Role, "unity-collections-awakening-fixture", "delivery.fixture", []inventory.Delta{
		{Asset: "break_pill", Amount: 5}, {Asset: "wushuang_stone", Amount: 1},
	}); err != nil {
		t.Fatal(err)
	}
	var initial growth.GrowthStatus
	var awakened, reborn growth.OperationResult
	player.post("growth.status", struct{}{}).decode(t, http.StatusOK, 0, &initial)
	player.post("growth.apply", growth.OperationRequest{RequestID: "unity-collections-awaken", ExpectedVersion: initial.Version,
		ModuleID: 3, GeneralID: 3401, Action: "upgrade", TargetRank: 1}).decode(t, http.StatusOK, 0, &awakened)
	player.post("growth.apply", growth.OperationRequest{RequestID: "unity-collections-rebirth", ExpectedVersion: awakened.Version,
		GeneralID: 3401, Action: "rebirth"}).decode(t, http.StatusOK, 0, &reborn)
	if reborn.Hero == nil || reborn.Hero.Awakening != 0 || reborn.Account == nil || reborn.Account.PeakAwakening[3401] != 1 {
		t.Fatal("fixture must show zero current awakening and a retained historical rank")
	}

	before := readCollectionDefense(t, player)
	var original time.Time
	if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=1001").Scan(&original); err != nil {
		t.Fatal(err)
	}
	if initial.State.Account.ServerDay == 1 {
		adjusted := original.AddDate(0, 0, -1)
		result, err := db.ExecContext(ctx, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", adjusted, original)
		checkFixtureRows(t, result, err, 1)
		t.Cleanup(func() {
			if !t.Failed() {
				return
			}
			restore, release := context.WithTimeout(context.Background(), 5*time.Second)
			defer release()
			result, err := db.ExecContext(restore, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", original, adjusted)
			checkFixtureRows(t, result, err, 1)
		})
	}
	player = reloginTutorialRole(t, player, login, role)
	codex, _ := checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 11, 112)
	chronicles, _ := checkCollectionReadOnly(t, ctx, db, player, role.Role, 22, 11, 112)
	if codex.PeakAwakening[3401] != 1 || codex.OwnedStars[4401] != 0 || chronicles.ServerDay < 2 {
		t.Fatal("relogged account does not show the expected codex history and unlocked chronicles")
	}
	for _, id := range []int{3401, 4402, 5404, 6401} {
		if chronicles.OwnedStars[id] != 1 {
			t.Fatalf("fixture chronicle must own card %d", id)
		}
	}
	after := readCollectionDefense(t, player)
	if before.Source.ServerDay == 1 {
		compareCollectionLineups(t, before, after, func(old battle.StatBlock) battle.StatBlock {
			old[battle.StatATK] *= 1.195 / 1.015
			old[battle.StatArmorPen] += .15
			return old
		})
	}
	const fixture = "unity-18126-lord-collections.json"
	exportDeliveryWindowsRole(t, fixture, player, login, role, map[string]any{
		"server_day": chronicles.ServerDay, "owned_count": 11, "codex_points": 112, "codex_level": 1,
		"owned_historic_awakening_general_id": 3401, "historic_awakening_rank": 1, "current_awakening_rank": 0,
		"unowned_general_id": 4401, "chronicle_id": "flying_general", "chronicle_member_ids": []int{3401, 4402, 5404, 6401},
		"defense_snapshot_id":    strconv.FormatInt(after.ID, 10),
		"original_opened_at_utc": original.UTC().Format(time.RFC3339Nano),
	})
	t.Logf("official role %s reopened on server day %d with 11 collected cards, 112 points, retained awakening rank 1, an unowned variant and active Flying General chronicle",
		strconv.FormatInt(role.RoleID, 10), chronicles.ServerDay)
}
