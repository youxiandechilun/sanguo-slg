package main

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealLordCollectionCodexAndChronicles(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_COLLECTIONS_", "http://127.0.0.1:18126", "sanguo_delivery_collections_test")
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	assets, ids := openDeliverySpecialAssets(t, db)
	rules, err := recruit.LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(rules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, nil)

	t.Run("codex", func(t *testing.T) {
		player, login, role := createDeliveryRole(t, base, 1001, "codex")
		seedDeliveryDailyRole(t, db, role.Role, 25, 0, nil)
		grantCollectionCards(t, ctx, recruiter, role.Role, 1101, 1102, 1103, 1104, 1105, 1106, 1107, 1108, 1109)
		saveDeliveryFormation(t, player, "collection-campaign", 6, 1101)
		publishCollectionLineup(t, player)
		before := readCollectionDefense(t, player)
		points, version := checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 9, 90)
		if points.OwnedStars[3401] != 0 || before.Source.ServerDay != 1 {
			t.Fatal("codex threshold fixture must have nine cards on opening day 1")
		}
		synthesizeCollectionCard(t, ctx, assets, player, role.Role, 3401, "codex")
		owned, acquiredVersion := checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 10, 100)
		if owned.OwnedStars[3401] != 1 || acquiredVersion != version {
			t.Fatal("synthesis did not add a one-star collection entry without changing the growth operation version")
		}
		indexed := readCollectionDefense(t, player)
		if indexed.ID == before.ID || indexed.Source.GrowthRevision == before.Source.GrowthRevision {
			t.Fatal("first real acquisition did not invalidate the published battle panel")
		}
		compareCollectionLineups(t, before, indexed, func(old battle.StatBlock) battle.StatBlock {
			for _, stat := range []battle.StatIndex{battle.StatHP, battle.StatATK, battle.StatDEF} {
				old[stat] *= 1.015
			}
			return old
		})

		readDeliverySpecialPVE(t, player, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "codex-trial"})
		draw := recruit.DrawRequest{RequestID: "codex-duplicate", HallID: recruit.NormalHall, DrawCount: 1,
			PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}
		var first, replay recruit.DrawReceipt
		player.post("recruit.draw", draw).decode(t, http.StatusOK, 0, &first)
		player.post("recruit.draw", draw).decode(t, http.StatusOK, 0, &replay)
		if len(first.Results) != 1 || first.Results[0].GeneralID != 3401 || first.Results[0].New || first.Results[0].Shards != 100 ||
			!reflect.DeepEqual(first, replay) || player.balances(t)["general_shard_3401"] != 100 {
			t.Fatal("duplicate draw did not credit exactly 100 shards while preserving roster uniqueness")
		}
		checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 10, 100)

		if err := assets.ApplyWithReason(ctx, role.Role, "codex-awakening-fixture", "delivery.fixture", []inventory.Delta{
			{Asset: "break_pill", Amount: 5}, {Asset: "wushuang_stone", Amount: 1},
		}); err != nil {
			t.Fatal(err)
		}
		wallet := player.balances(t)
		var awakened, reborn, rebirthReplay growth.OperationResult
		player.post("growth.apply", growth.OperationRequest{RequestID: "codex-awaken", ExpectedVersion: acquiredVersion,
			ModuleID: 3, GeneralID: 3401, Action: "upgrade", TargetRank: 1}).decode(t, http.StatusOK, 0, &awakened)
		spent := player.balances(t)
		if awakened.Hero == nil || awakened.Hero.Awakening != 1 || spent["break_pill"] != wallet["break_pill"]-5 ||
			spent["wushuang_stone"] != wallet["wushuang_stone"]-1 {
			t.Fatal("real first awakening did not spend its configured materials")
		}
		checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 10, 102)
		rebirth := growth.OperationRequest{RequestID: "codex-rebirth", ExpectedVersion: awakened.Version, GeneralID: 3401, Action: "rebirth"}
		player.post("growth.apply", rebirth).decode(t, http.StatusOK, 0, &reborn)
		player.post("growth.apply", rebirth).decode(t, http.StatusOK, 0, &rebirthReplay)
		if reborn.Hero == nil || reborn.Hero.Awakening != 0 || !reflect.DeepEqual(reborn, rebirthReplay) || !reflect.DeepEqual(wallet, player.balances(t)) {
			t.Fatal("rebirth did not reset the current awakening and refund exactly once")
		}
		player = reloginTutorialRole(t, player, login, role)
		stored, _ := checkCollectionReadOnly(t, ctx, db, player, role.Role, 21, 10, 102)
		if stored.PeakAwakening[3401] != 1 || stored.OwnedStars[3401] != 1 || playerPoint(readPlayerRedPoints(t, player), "codex_reward") != 0 {
			t.Fatal("re-login lost collection history or introduced a collectible reward")
		}
		compareCollectionLineups(t, indexed, readCollectionDefense(t, player), func(old battle.StatBlock) battle.StatBlock { return old })
		t.Log("codex: 90→100 via real shard synthesis, all six deployed units gained 1.5% HP/ATK/DEF; a real duplicate credited 100 shards, awakening raised points to 102, rebirth and relogin retained history")
	})

	t.Run("chronicles", func(t *testing.T) {
		player, login, role := createDeliveryRole(t, base, 1001, "chrons")
		seedDeliveryDailyRole(t, db, role.Role, 25, 0, nil)
		grantCollectionCards(t, ctx, recruiter, role.Role, 1101, 1102, 1103, 1104, 1105, 1106, 1107)
		saveDeliveryFormation(t, player, "collection-campaign", 6, 1101)
		grantCollectionCards(t, ctx, recruiter, role.Role, 3401, 4402, 5404)
		publishCollectionLineup(t, player)
		locked := readCollectionDefense(t, player)
		if locked.Source.ServerDay != 1 {
			t.Fatal("chronicles time fixture must start on realm day 1")
		}
		player.post("growth.apply", growth.OperationRequest{RequestID: "chronicle-day-one", ModuleID: 22,
			Action: "inspect"}).decode(t, http.StatusConflict, 42002, nil)
		synthesizeCollectionCard(t, ctx, assets, player, role.Role, 6401, "chronicle")
		complete := readCollectionDefense(t, player)
		compareCollectionLineups(t, locked, complete, func(old battle.StatBlock) battle.StatBlock { return old })

		var openedAt time.Time
		if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=1001").Scan(&openedAt); err != nil {
			t.Fatal(err)
		}
		updated, err := db.ExecContext(ctx, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", openedAt.AddDate(0, 0, -1), openedAt)
		checkFixtureRows(t, updated, err, 1)
		t.Cleanup(func() {
			restoreCtx, release := context.WithTimeout(context.Background(), 5*time.Second)
			defer release()
			updated, err := db.ExecContext(restoreCtx, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", openedAt, openedAt.AddDate(0, 0, -1))
			checkFixtureRows(t, updated, err, 1)
		})
		progress, version := checkCollectionReadOnly(t, ctx, db, player, role.Role, 22, 11, 110)
		for _, member := range []int{3401, 4402, 5404, 6401} {
			if progress.OwnedStars[member] != 1 {
				t.Fatalf("chronicle is missing collected card %d", member)
			}
		}
		if progress.ServerDay != 2 || progress.OwnedStars[4401] != 0 {
			t.Fatal("chronicle must activate on day 2 using the configured alternate 4402")
		}
		active := readCollectionDefense(t, player)
		if active.Source.ServerDay != 2 || active.ID == complete.ID || active.PresetVersion != complete.PresetVersion {
			t.Fatal("day 2 did not refresh the unchanged published lineup")
		}
		compareCollectionLineups(t, complete, active, func(old battle.StatBlock) battle.StatBlock {
			old[battle.StatATK] *= 1.195 / 1.015
			old[battle.StatArmorPen] += .15
			return old
		})
		player = reloginTutorialRole(t, player, login, role)
		loaded, restoredVersion := checkCollectionReadOnly(t, ctx, db, player, role.Role, 22, 11, 110)
		if restoredVersion != version || !reflect.DeepEqual(loaded, progress) || !reflect.DeepEqual(readCollectionDefense(t, player), active) {
			t.Fatal("re-login lost active chronicle or changed the published lineup")
		}
		t.Log("chronicles: complete Flying General collection stayed inactive on day 1, then added 18 percentage points ATK and 15 points armor penetration to six unrelated deployed units on day 2; collection and published panel survived relogin")
	})
}

func grantCollectionCards(t *testing.T, ctx context.Context, recruiter *recruit.Service, role model.Role, ids ...int) {
	t.Helper()
	for _, id := range ids {
		if err := recruiter.GrantGenerals(ctx, role, "collection-fixture-"+strconv.Itoa(id), id, 1); err != nil {
			t.Fatal(err)
		}
	}
}

func synthesizeCollectionCard(t *testing.T, ctx context.Context, assets *inventory.Service, player deliveryRequestClient,
	role model.Role, id int, key string) {
	t.Helper()
	asset := "general_shard_" + strconv.Itoa(id)
	if err := assets.ApplyWithReason(ctx, role, key+"-shards-fixture", "delivery.fixture", []inventory.Delta{{Asset: asset, Amount: 100}}); err != nil {
		t.Fatal(err)
	}
	var first, replay recruit.GeneralReceipt
	request := recruit.SynthesizeRequest{RequestID: key + "-synthesis", GeneralID: id}
	player.post("recruit.synthesize", request).decode(t, http.StatusOK, 0, &first)
	player.post("recruit.synthesize", request).decode(t, http.StatusOK, 0, &replay)
	if first.GeneralID != id || first.Star != 1 || first.Shards != -100 || !reflect.DeepEqual(first, replay) || player.balances(t)[asset] != 0 {
		t.Fatalf("synthesis %d did not spend a single set of 100 shards: %+v", id, first)
	}
}

func checkCollectionReadOnly(t *testing.T, ctx context.Context, db *sql.DB, player deliveryRequestClient, role model.Role,
	module, cards, points int) (*growth.Account, int64) {
	t.Helper()
	counts := func() [2]int {
		t.Helper()
		var result [2]int
		err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM currency_ledger WHERE origin_server_id=? AND player_id=?),
(SELECT COUNT(*) FROM growth_operation_receipts WHERE origin_server_id=? AND role_id=?)`,
			role.OriginServerID, role.RoleID, role.OriginServerID, role.RoleID).Scan(&result[0], &result[1])
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	prior, wallet := counts(), player.balances(t)
	var status, after growth.GrowthStatus
	player.post("growth.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	request := growth.OperationRequest{RequestID: "collection-inspect", ModuleID: module, Action: "inspect", ExpectedVersion: status.Version}
	var first, second growth.OperationResult
	player.post("growth.apply", request).decode(t, http.StatusOK, 0, &first)
	player.post("growth.apply", request).decode(t, http.StatusOK, 0, &second)
	player.post("growth.apply", growth.OperationRequest{RequestID: "collection-invalid-upgrade", ModuleID: module,
		Action: "upgrade", ExpectedVersion: status.Version}).decode(t, http.StatusBadRequest, 42001, nil)
	player.post("growth.status", struct{}{}).decode(t, http.StatusOK, 0, &after)
	if first.Account == nil || len(first.Changes) != 0 || first.Version != status.Version || after.Version != status.Version ||
		!reflect.DeepEqual(first, second) || !reflect.DeepEqual(wallet, player.balances(t)) || counts() != prior {
		t.Fatalf("module %d inspection changed version, wallet, ledger or receipt", module)
	}
	actual := 10 * len(first.Account.OwnedStars)
	for _, rank := range first.Account.PeakAwakening {
		actual += rank * 2
	}
	if len(first.Account.OwnedStars) != cards || actual != points {
		t.Fatalf("module %d returned %d cards and %d points, want %d and %d", module, len(first.Account.OwnedStars), actual, cards, points)
	}
	return first.Account, first.Version
}

func publishCollectionLineup(t *testing.T, player deliveryRequestClient) {
	t.Helper()
	version := copyDeliveryConflictFormation(t, player, formation.Arena, 6, "collection-defense-draft")
	player.post("formation.defense.publish", formation.PublishRequest{RequestID: "collection-defense-publish", Version: version}).
		decode(t, http.StatusOK, 0, nil)
}

func readCollectionDefense(t *testing.T, player deliveryRequestClient) formation.Snapshot {
	t.Helper()
	var snapshot formation.Snapshot
	player.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &snapshot)
	return snapshot
}

func compareCollectionLineups(t *testing.T, earlier, later formation.Snapshot, expected func(battle.StatBlock) battle.StatBlock) {
	t.Helper()
	if len(earlier.Squads) != 1 || len(later.Squads) != 1 || len(earlier.Squads[0].Units) != 6 || len(later.Squads[0].Units) != 6 {
		t.Fatal("expected six units in each published snapshot")
	}
	for i, before := range earlier.Squads[0].Units {
		after := later.Squads[0].Units[i]
		if before.UnitID != after.UnitID || before.GeneralID != after.GeneralID || after.GeneralID >= 1200 {
			t.Fatal("a collection card was deployed or the lineup changed")
		}
		want := expected(before.Stats)
		for stat, value := range want {
			tolerance := 1e-9
			if stat < 4 && value != before.Stats[stat] {
				// Core stats are integer-rounded when the authoritative snapshot is baked.
				tolerance = 1.1
			}
			if math.Abs(after.Stats[stat]-value) > tolerance {
				t.Fatalf("general %d stat %d changed from %g to %g, want %g", after.GeneralID, stat, before.Stats[stat], after.Stats[stat], value)
			}
		}
	}
}
