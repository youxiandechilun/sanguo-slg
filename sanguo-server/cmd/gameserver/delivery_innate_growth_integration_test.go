package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

const innateDeliveryHero = 1101

func TestRealInnateRefinementJadeAndSeal(t *testing.T) {
	gameURL, schema := "http://127.0.0.1:18127", "sanguo_delivery_innate_test"
	if os.Getenv("SANGUO_TEST_INNATE_GAME_URL") == "http://127.0.0.1:18130" {
		gameURL, schema = "http://127.0.0.1:18130", "sanguo_delivery_innate_opt_test"
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_INNATE_", gameURL, schema)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	player, login, role := createDeliveryRole(t, base, 1001, "innate")
	seedDeliveryDailyRole(t, db, role.Role, 19, 0, nil)
	assets, ids := openDeliverySpecialAssets(t, db)
	configDir := filepath.Join("..", "..", "configs")
	recruitRules, err := recruit.LoadRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	appearance, err := growth.LoadOperationRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, nil)
	grantCollectionCards(t, ctx, recruiter, role.Role, 1101, 1102, 1103, 1104, 1105, 1106, 1107, 6101, 6401)
	saveDeliveryFormation(t, player, "innate-campaign", 6, innateDeliveryHero)
	publishCollectionLineup(t, player)
	if err := assets.ApplyWithReason(ctx, role.Role, "innate-material-fixture", "delivery.fixture", []inventory.Delta{
		{Asset: "copper", Amount: 100000}, {Asset: "equip_stone", Amount: 3000}, {Asset: "refine_iron", Amount: 8000},
		{Asset: "gem_polish_dust", Amount: 100}, {Asset: "seal_shard", Amount: 600}, {Asset: "jade_powder", Amount: 400},
	}); err != nil {
		t.Fatal(err)
	}
	moveDay := innateDeliveryClock(t, ctx, db)
	t.Run("refinement", func(t *testing.T) {
		moveDay(t, 2)
		rejectInnate(t, player, growth.OperationRequest{RequestID: "refine-too-early", ModuleID: 8, Slot: "weapon", Action: "upgrade"}, http.StatusConflict, 42002)
		moveDay(t, 3)
		prior := readCollectionDefense(t, player)
		const slot = "weapon"
		for _, sample := range []struct {
			quality      string
			rank         int
			refineCost   int64
			stones, iron int64
		}{
			{"green", 0, 0, 30, 10}, {"blue", 5, 185, 80, 25}, {"purple", 10, 668, 180, 55},
			{"orange", 15, 1280, 360, 110}, {"red", 20, 1984, 720, 220}, {"mythic", 25, 2759, 1400, 420},
		} {
			if sample.rank != 0 {
				rejectInnate(t, player, growth.OperationRequest{RequestID: "promote-gate-" + sample.quality, ModuleID: 8, Slot: slot,
					Action: "promote"}, http.StatusConflict, 42002)
				applyInnate(t, player, growth.OperationRequest{RequestID: "refine-" + sample.quality, ModuleID: 8, Slot: slot,
					Action: "upgrade", TargetRank: sample.rank}, map[string]int64{"refine_iron": -sample.refineCost})
			}
			promoted := applyInnate(t, player, growth.OperationRequest{RequestID: "promote-" + sample.quality, ModuleID: 8, Slot: slot,
				Action: "promote"}, map[string]int64{"equip_stone": -sample.stones, "refine_iron": -sample.iron})
			piece := promoted.Hero.Equipment[slot]
			if piece.Quality != sample.quality || piece.Refine != sample.rank || piece.InstanceID != "" {
				t.Fatalf("promotion did not preserve innate equipment and refinement: %+v", piece)
			}
		}
		rejectInnate(t, player, growth.OperationRequest{RequestID: "promote-over-mythic", ModuleID: 8, Slot: slot, Action: "promote"}, http.StatusBadRequest, 42001)
		rejectInnate(t, player, growth.OperationRequest{RequestID: "refine-above-cap", ModuleID: 8, Slot: slot, Action: "upgrade", TargetRank: 361}, http.StatusBadRequest, 42001)
		player = reloginTutorialRole(t, player, login, role)
		piece := readInnate(t, player, innateDeliveryHero).State.Hero.Equipment[slot]
		if piece.Quality != "mythic" || piece.Refine != 25 || innateStat(t, readCollectionDefense(t, player), innateDeliveryHero, battle.StatATK) <=
			innateStat(t, prior, innateDeliveryHero, battle.StatATK) {
			t.Fatal("relogin and battle did not restore mythic weapon at refinement 25")
		}
		t.Log("refinement opened on day 3; all six promotion prices and five minimum-refinement gates, mythic cap, exact replay and battle stat restoration passed")
	})
	t.Run("jade", func(t *testing.T) {
		const firstSlot = "1"
		rejectInnate(t, player, growth.OperationRequest{RequestID: "jade-too-early", ModuleID: 10, Slot: firstSlot, Action: "upgrade"}, http.StatusConflict, 42002)
		locked := readCollectionDefense(t, player)
		moveDay(t, 4)
		defaults := readCollectionDefense(t, player)
		if innateStat(t, defaults, innateDeliveryHero, battle.StatATK) <= innateStat(t, locked, innateDeliveryHero, battle.StatATK) {
			t.Error("opening day 4 did not add the default Lv1 jade stats to the published formation")
		}
		rejectInnate(t, player, growth.OperationRequest{RequestID: "jade-slot-9-locked", ModuleID: 10, Slot: "9", Action: "upgrade"}, http.StatusConflict, 42002)
		purchased := player.balances(t)
		const offer = "general_store_gem_choice_all_1"
		order := liveops.CommercialCommand{RequestID: "innate-legacy-shop", Key: offer, Count: 1, Action: "shop_buy"}
		var obtained, replay deliverySeasonShopReceipt
		readDeliveryCommercial(t, player, order, &obtained)
		readDeliveryCommercial(t, player, order, &replay)
		if !reflect.DeepEqual(obtained, replay) || !reflect.DeepEqual(obtained.Grants, []inventory.Delta{{Asset: "gem_choice_all_1", Amount: 1}}) ||
			player.balances(t)["copper"] != purchased["copper"]-3000 {
			t.Fatal("old compatible jade choice box did not charge exactly 3000 copper")
		}
		open := struct {
			RequestID string `json:"request_id"`
			Item      string `json:"item_id"`
			Choice    string `json:"choice"`
			Quantity  int    `json:"quantity"`
		}{"innate-legacy-box-open", "gem_choice_all_1", "gem_garnet_1", 1}
		player.post("inventory.open", open).decode(t, http.StatusOK, 0, nil)
		player.post("inventory.open", open).decode(t, http.StatusOK, 0, nil)
		if wallet := player.balances(t); wallet["gem_choice_all_1"] != 0 || wallet["gem_garnet_1"] != 1 {
			t.Fatal("legacy box choice did not enter inventory exactly once")
		}
		grown := applyInnate(t, player, growth.OperationRequest{RequestID: "jade-upgrade-cross-tier", ModuleID: 10, Slot: firstSlot,
			Action: "upgrade", TargetRank: 11}, map[string]int64{"gem_polish_dust": -27, "copper": -33100})
		if grown.Hero.GemSlots[0].ItemID != "gem_ruby_11" || grown.Hero.GemSlots[0].InstanceID != "" || appearance.ResolveHeroAppearance(19, *grown.Hero).Gems[1].Tier != 2 {
			t.Fatalf("upgrade did not produce the stage-two innate jade: %+v", grown.Hero.GemSlots)
		}
		ruby := readCollectionDefense(t, player)
		if got := innateStat(t, ruby, innateDeliveryHero, battle.StatATK) - innateStat(t, defaults, innateDeliveryHero, battle.StatATK); got != 12 {
			t.Fatalf("ruby Lv1→11 must replace +18 ATK by +30 ATK in battle, got delta %g", got)
		}
		changed := applyInnate(t, player, growth.OperationRequest{RequestID: "jade-change-amber", ModuleID: 10, Slot: firstSlot,
			Key: "amber", Action: "switch"}, nil)
		if changed.Hero.GemSlots[0].ItemID != "gem_amber_11" {
			t.Fatal("type switch lost the paid slot rank")
		}
		rejectInnate(t, player, growth.OperationRequest{RequestID: "jade-amber-third", ModuleID: 10, Slot: "2", Key: "amber",
			Action: "switch"}, http.StatusConflict, 42002)
		rejectInnate(t, player, growth.OperationRequest{RequestID: "jade-above-cap", ModuleID: 10, Slot: firstSlot,
			Action: "upgrade", TargetRank: 361}, http.StatusBadRequest, 42001)
		player = reloginTutorialRole(t, player, login, role)
		if restored := readInnate(t, player, innateDeliveryHero); restored.State.Hero.GemSlots[0].ItemID != "gem_amber_11" ||
			player.balances(t)["gem_garnet_1"] != 1 || readCollectionDefense(t, player).ID == ruby.ID {
			t.Fatal("relogin lost the switched jade, legacy box item or updated battle panel")
		}
		var preview growth.RebirthPreview
		player.post("growth.rebirthPreview", struct {
			GeneralID int `json:"general_id"`
		}{innateDeliveryHero}).decode(t, http.StatusOK, 0, &preview)
		refunds := make(map[string]int64, len(preview.Refunds))
		for _, line := range preview.Refunds {
			refunds[line.Asset] += line.Amount
		}
		if refunds["gem_polish_dust"] != 27 || refunds["copper"] != 33100 {
			t.Fatalf("free switch did not preserve the exact paid jade refund: %v", refunds)
		}
		t.Log("jade Lv1 default battle bonuses, day 4, Lv19 ninth-slot rejection, exact 27 dust/33100 copper, stage 2, free type preservation, two-type limit and old choice box passed")
	})
	t.Run("seal", func(t *testing.T) {
		moveDay(t, 11)
		rejectInnate(t, player, growth.OperationRequest{RequestID: "seal-too-early", ModuleID: 12, Action: "upgrade"}, http.StatusConflict, 42002)
		moveDay(t, 12)
		before := readCollectionDefense(t, player)
		sealed := applyInnate(t, player, growth.OperationRequest{RequestID: "seal-upgrade-cross-tier", ModuleID: 12, Action: "upgrade", TargetRank: 11},
			map[string]int64{"seal_shard": -495, "jade_powder": -275})
		if sealed.Hero.SealID != "tiger" || sealed.Hero.SealRank != 11 || sealed.Hero.SealInstanceID != "" ||
			appearance.ResolveHeroAppearance(19, *sealed.Hero).Seal.Tier != 2 {
			t.Fatal("spear hero did not get innate Tiger Seal rank 11/stage 2")
		}
		tiger := readCollectionDefense(t, player)
		if innateStat(t, tiger, 6101, battle.StatDEF) <= innateStat(t, before, 6101, battle.StatDEF) {
			t.Fatal("Tiger Seal aura did not raise an ally's DEF")
		}
		for _, key := range []string{"vajra", "jade"} {
			changed := applyInnate(t, player, growth.OperationRequest{RequestID: "seal-switch-" + key, ModuleID: 12, Key: key, Action: "switch"}, nil)
			if changed.Hero.SealID != key || changed.Hero.SealRank != 11 {
				t.Fatalf("switch lost seal form or level: %+v", changed.Hero)
			}
		}
		rejectInnate(t, player, growth.OperationRequest{RequestID: "seal-unknown-shape", ModuleID: 12, Key: "obsolete", Action: "switch"}, http.StatusBadRequest, 42001)
		rejectInnate(t, player, growth.OperationRequest{RequestID: "seal-above-cap", ModuleID: 12, Action: "upgrade", TargetRank: 361}, http.StatusBadRequest, 42001)
		player = reloginTutorialRole(t, player, login, role)
		final := readInnate(t, player, innateDeliveryHero).State.Hero
		if final.SealRank != 11 || final.SealID != "jade" || innateStat(t, readCollectionDefense(t, player), 6101, battle.StatHP) <=
			innateStat(t, tiger, 6101, battle.StatHP) {
			t.Fatal("relogin lost the free seal switch or Jade Seal HP aura")
		}
		t.Log("seal opened on day 12; rank 11 spent 495 shards and 275 powder; both free shape changes preserved rank and updated team aura after relogin")
	})
	t.Run("untrained_seal_shape", func(t *testing.T) {
		fresh, _, card := createDeliveryRole(t, base, 1001, "sealsw")
		grantCollectionCards(t, ctx, recruiter, card.Role, innateDeliveryHero)
		before := readInnate(t, fresh, innateDeliveryHero)
		if before.State.Account.ServerDay < 12 {
			moveDay(t, 12)
		}
		changed := applyInnate(t, fresh, growth.OperationRequest{RequestID: "seal-switch-untrained", ModuleID: 12, Key: "jade", Action: "switch"}, nil)
		if changed.Hero.SealRank != before.State.Hero.SealRank {
			t.Fatalf("free shape change altered paid seal level from %d to %d", before.State.Hero.SealRank, changed.Hero.SealRank)
		}
	})
	t.Run("jade_slot_at_level_twenty", func(t *testing.T) {
		fresh, _, card := createDeliveryRole(t, base, 1001, "jade20")
		seedDeliveryDailyRole(t, db, card.Role, 20, 0, nil)
		grantCollectionCards(t, ctx, recruiter, card.Role, innateDeliveryHero)
		if err := assets.ApplyWithReason(ctx, card.Role, "innate-level-twenty-fixture", "delivery.fixture", []inventory.Delta{{Asset: "gem_polish_dust", Amount: 2}}); err != nil {
			t.Fatal(err)
		}
		before := readInnate(t, fresh, innateDeliveryHero)
		if before.State.Account.ServerDay < 4 {
			moveDay(t, 4)
		}
		if len(appearance.ResolveHeroAppearance(20, *before.State.Hero).Gems) != 10 {
			t.Fatal("account level 20 did not unlock ten jade slots")
		}
		upgraded := applyInnate(t, fresh, growth.OperationRequest{RequestID: "jade-slot-9-at-20", ModuleID: 10, Slot: "9", Action: "upgrade"},
			map[string]int64{"gem_polish_dust": -2, "copper": -1060})
		if upgraded.Hero.GemSlots[0].ItemID != "gem_garnet_2" {
			t.Fatal("slot 9 did not start with the configured garnet type")
		}
	})
	t.Run("legacy_jade_slot_identity", func(t *testing.T) {
		fresh, credentials, card := createDeliveryRole(t, base, 1001, "oldgem")
		grantCollectionCards(t, ctx, recruiter, card.Role, 1101, 1102, 1103, 1104, 1105, 1106)
		if readInnate(t, fresh, innateDeliveryHero).State.Account.ServerDay < 4 {
			moveDay(t, 4)
		}
		id, err := ids.Next()
		if err != nil {
			t.Fatal(err)
		}
		instance := growth.PhysicalItem{ID: strconv.FormatInt(id, 10), Kind: "gem", ItemID: "gem_ruby_12", Slot: "16", GeneralID: innateDeliveryHero, Level: 12}
		body, err := json.Marshal(instance)
		if err != nil {
			t.Fatal(err)
		}
		inserted, err := db.ExecContext(ctx, `INSERT INTO growth_instances(server_id,origin_server_id,role_id,id,instance_key,kind,template_id,
owner_general_id,slot,item_level,body_json) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, card.ServerID, card.OriginServerID, card.RoleID, id,
			instance.ID, instance.Kind, instance.ItemID, instance.GeneralID, instance.Slot, instance.Level, body)
		checkFixtureRows(t, inserted, err, 1)
		old := growth.Hero{LegacyGemFloor: 16, GemSlots: []growth.GemSlot{{Slot: 16, ItemID: instance.ItemID, InstanceID: instance.ID}}}
		state, err := json.Marshal(old)
		if err != nil {
			t.Fatal(err)
		}
		updated, err := db.ExecContext(ctx, `UPDATE player_generals SET growth_json=? WHERE server_id=? AND player_id=? AND general_cfg_id=?`,
			state, card.ServerID, card.RoleID, innateDeliveryHero)
		checkFixtureRows(t, updated, err, 1)
		saveDeliveryFormation(t, fresh, "legacy-jade-formation", 6, innateDeliveryHero)
		publishCollectionLineup(t, fresh)
		if readCollectionDefense(t, fresh).ID <= 0 {
			t.Fatal("historical physical jade prevented battle snapshot publication")
		}
		rejectInnate(t, fresh, growth.OperationRequest{RequestID: "jade-legacy-mutation", ModuleID: 10, Slot: "16", Key: "amber", Action: "switch"}, http.StatusConflict, 42003)
		fresh = reloginTutorialRole(t, fresh, credentials, card)
		persisted := readInnate(t, fresh, innateDeliveryHero).State.Hero
		var owner, itemLevel int
		var template string
		err = db.QueryRowContext(ctx, `SELECT owner_general_id,template_id,item_level FROM growth_instances WHERE server_id=? AND origin_server_id=? AND role_id=? AND instance_key=?`,
			card.ServerID, card.OriginServerID, card.RoleID, instance.ID).Scan(&owner, &template, &itemLevel)
		if err != nil || owner != instance.GeneralID || template != instance.ItemID || itemLevel != instance.Level ||
			persisted.LegacyGemFloor != 16 || !reflect.DeepEqual(persisted.GemSlots, old.GemSlots) {
			t.Fatal("historical slot persisted without its original capacity, grade or item identity")
		}
		t.Log("stored legacy physical jade at slot 16 remained readable and battle-valid at account Lv1; online mutation was rejected and relogin preserved its identity")
	})
}

func innateDeliveryClock(t *testing.T, ctx context.Context, db *sql.DB) func(*testing.T, int) {
	t.Helper()
	var original time.Time
	if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=1001").Scan(&original); err != nil {
		t.Fatal(err)
	}
	current := original
	t.Cleanup(func() {
		if current.Equal(original) {
			return
		}
		restore, release := context.WithTimeout(context.Background(), 5*time.Second)
		defer release()
		result, err := db.ExecContext(restore, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", original, current)
		checkFixtureRows(t, result, err, 1)
	})
	return func(t *testing.T, day int) {
		t.Helper()
		opening := clock.DayStart(clock.Now()).AddDate(0, 0, 1-day).UTC()
		result, err := db.ExecContext(ctx, "UPDATE game_servers SET opened_at=? WHERE server_id=1001 AND opened_at=?", opening, current)
		checkFixtureRows(t, result, err, 1)
		current = opening
	}
}

func readInnate(t *testing.T, player deliveryRequestClient, id int) growth.GrowthStatus {
	t.Helper()
	var result growth.GrowthStatus
	player.post("growth.status", struct {
		GeneralID int `json:"general_id"`
	}{id}).decode(t, http.StatusOK, 0, &result)
	return result
}

func rejectInnate(t *testing.T, player deliveryRequestClient, cmd growth.OperationRequest, status, code int) {
	t.Helper()
	cmd.GeneralID = innateDeliveryHero
	cmd.ExpectedVersion = readInnate(t, player, cmd.GeneralID).Version
	before := player.balances(t)
	player.post("growth.apply", cmd).decode(t, status, code, nil)
	if !maps.Equal(before, player.balances(t)) || readInnate(t, player, cmd.GeneralID).Version != cmd.ExpectedVersion {
		t.Fatalf("denied growth request %s changed wallet or version", cmd.RequestID)
	}
}

func applyInnate(t *testing.T, player deliveryRequestClient, cmd growth.OperationRequest, expected map[string]int64) growth.OperationResult {
	t.Helper()
	cmd.GeneralID = innateDeliveryHero
	cmd.ExpectedVersion = readInnate(t, player, cmd.GeneralID).Version
	before := player.balances(t)
	var result, replay growth.OperationResult
	player.post("growth.apply", cmd).decode(t, http.StatusOK, 0, &result)
	player.post("growth.apply", cmd).decode(t, http.StatusOK, 0, &replay)
	actual := make(map[string]int64, len(result.Changes))
	for _, change := range result.Changes {
		actual[change.Asset] += change.Amount
	}
	for asset, change := range actual {
		before[asset] += change
		if before[asset] == 0 {
			delete(before, asset)
		}
	}
	if !maps.Equal(actual, expected) || !reflect.DeepEqual(result, replay) || !maps.Equal(before, player.balances(t)) {
		t.Fatalf("growth %s expected exact settlements %v, got %v", cmd.RequestID, expected, actual)
	}
	return result
}

func innateStat(t *testing.T, report formation.Snapshot, hero int, stat battle.StatIndex) float64 {
	t.Helper()
	for _, unit := range report.Squads[0].Units {
		if unit.GeneralID == hero {
			return unit.Stats[stat]
		}
	}
	t.Fatalf("published formation omitted hero %d", hero)
	return 0
}
