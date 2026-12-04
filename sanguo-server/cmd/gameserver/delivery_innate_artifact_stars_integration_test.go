package main

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const (
	innateWhite = 1101
	innateRed   = 5404
	innateGold  = 6401
)

func TestRealInnateArtifactsAndGeneralStars(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_INNATE_STARS_", "http://127.0.0.1:18124", "sanguo_delivery_innate_stars_test")
	setDeliveryInnateServerDay(t, db, 10)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, login, card := createDeliveryRole(t, base, 1001, "inast")
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	rewards := recruit.NewService(rules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	whole := func(id int, amount int64, key string) {
		t.Helper()
		if err := rewards.GrantGenerals(ctx, card.Role, key, id, amount); err != nil {
			t.Fatal(err)
		}
	}
	grant := func(key string, assets ...inventory.Delta) {
		t.Helper()
		if err := deps.assets.ApplyWithReason(ctx, card.Role, key, "delivery.fixture", assets); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int{innateRed, innateGold, 3401, 3201, 6201} {
		whole(id, 1, fmt.Sprintf("innate-full-card-%d", id))
	}
	shards := func(id int) string { return "general_shard_" + strconv.Itoa(id) }
	if got := client.balances(t); got[shards(innateRed)] != 0 || got[shards(innateGold)] != 0 {
		t.Fatal("receiving a new full card also credited loose fragments")
	}

	read := func(id int) growth.GrowthStatus {
		t.Helper()
		var state growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": id}).decode(t, http.StatusOK, 0, &state)
		if state.State.Hero == nil || state.State.Hero.GeneralID != id {
			t.Fatalf("hero %d is missing", id)
		}
		return state
	}
	makeRequest := func(id, module, rank int, key string) growth.OperationRequest {
		return growth.OperationRequest{GeneralID: id, ModuleID: module, TargetRank: rank, Action: "upgrade", RequestID: key, ExpectedVersion: read(id).Version}
	}
	testReject := func(req growth.OperationRequest, status, code int) {
		t.Helper()
		hero, bag := read(req.GeneralID), client.balances(t)
		client.post("growth.apply", req).decode(t, status, code, nil)
		if got := read(req.GeneralID); !reflect.DeepEqual(hero, got) || !maps.Equal(bag, client.balances(t)) {
			t.Fatalf("%s rejected with a state change or partial debit", req.RequestID)
		}
	}
	success := 0
	apply := func(req growth.OperationRequest, costs map[string]int64, verifyReplay bool) growth.OperationResult {
		t.Helper()
		before := client.balances(t)
		var got growth.OperationResult
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, &got)
		if got.Version != req.ExpectedVersion+1 || got.Hero == nil || got.Hero.GeneralID != req.GeneralID ||
			!maps.Equal(deliveryDivineDeltas(got.Changes), costs) {
			t.Fatalf("%s unexpected version=%d or costs=%v expected=%v", req.RequestID, got.Version, got.Changes, costs)
		}
		if verifyReplay {
			var again growth.OperationResult
			client.post("growth.apply", req).decode(t, http.StatusOK, 0, &again)
			if !reflect.DeepEqual(got, again) {
				t.Fatalf("%s retry changed the receipt", req.RequestID)
			}
		}
		after := client.balances(t)
		for asset, want := range costs {
			if after[asset]-before[asset] != want {
				t.Fatalf("%s %s delta=%d expected=%d", req.RequestID, asset, after[asset]-before[asset], want)
			}
		}
		success++
		return got
	}

	// Use native synthesis for the white hero and trust the reward service only for fixture material.
	grant("innate-white-unlock-99", inventory.Delta{Asset: shards(innateWhite), Amount: 99})
	unlock := recruit.SynthesizeRequest{RequestID: "innate-white-unlock", GeneralID: innateWhite}
	client.post("recruit.synthesize", unlock).decode(t, http.StatusConflict, 41006, nil)
	if client.balances(t)[shards(innateWhite)] != 99 {
		t.Fatal("failed synthesis charged shards")
	}
	grant("innate-white-unlock-one", inventory.Delta{Asset: shards(innateWhite), Amount: 1})
	var recruited, recruitRetry recruit.GeneralReceipt
	client.post("recruit.synthesize", unlock).decode(t, http.StatusOK, 0, &recruited)
	client.post("recruit.synthesize", unlock).decode(t, http.StatusOK, 0, &recruitRetry)
	createdWhite := read(innateWhite).State.Hero
	if recruited.Star != 1 || recruited.Shards != -100 || recruitRetry != recruited ||
		createdWhite.Stars != 1 || client.balances(t)[shards(innateWhite)] != 0 {
		t.Fatal("native 100-shard one-star unlock or its retry disagrees")
	}
	client.post("recruit.synthesize", recruit.SynthesizeRequest{RequestID: "innate-already-owned-white", GeneralID: innateWhite}).
		decode(t, http.StatusConflict, 41005, nil)
	t.Log("native synthesis: 99 white shards rejected, exactly 100 unlocked one instance at 1 star; retry returned the same receipt")

	artifactRows := readDeliveryDivineConfig[struct {
		Artifact struct {
			Rows []deliveryDivineRankRule `json:"rank_costs"`
		} `json:"artifacts"`
	}](t, deps.configDir, "hero_growth.json").Artifact.Rows
	if len(artifactRows) != 360 {
		t.Fatal("configured innate artifact rank ceiling changed")
	}
	artifactRules, err := growth.LoadOperationRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	allCosts := deliveryDivineRankCosts(artifactRows)
	grant("innate-rank-budget", inventory.Delta{Asset: "forge_stone", Amount: -3 * allCosts["forge_stone"]},
		inventory.Delta{Asset: "weapon_soul", Amount: -3 * allCosts["weapon_soul"]})

	for _, id := range []int{innateWhite, innateRed, innateGold} {
		if read(id).State.Account.ServerDay != 10 {
			t.Fatal("expected native opening day 10")
		}
		testReject(makeRequest(id, 11, 1, fmt.Sprintf("innate-day-ten-%d", id)), http.StatusConflict, 42002)
	}
	setDeliveryInnateServerDay(t, db, 11)
	if read(innateGold).State.Account.ServerDay != 11 {
		t.Fatal("new opening day did not reach growth status")
	}
	invalidForm := makeRequest(innateWhite, 11, 0, "innate-white-exclusive-illegal")
	invalidForm.Key, invalidForm.Action = "exclusive", "equip"
	testReject(invalidForm, http.StatusBadRequest, 42001)
	t.Log("all three qualities rejected artifact growth on server day 10; day 11 enabled innate growth, white could not equip an exclusive form")

	saveDeliveryFormation(t, client, "innate-battle-lineup", 6, innateGold)
	preset := copyDeliveryConflictFormation(t, client, formation.Arena, 6, "innate-defense-lineup")
	client.post("formation.defense.publish", formation.PublishRequest{RequestID: "innate-publish-mirror", Version: preset}).decode(t, http.StatusOK, 0, nil)
	battleUnits := func() map[int]battle.SquadUnit {
		t.Helper()
		var snapshot formation.Snapshot
		client.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &snapshot)
		units, err := snapshot.BattleUnits(0, 1)
		if err != nil || len(units) != 6 {
			t.Fatalf("invalid official battle mirror: %v", err)
		}
		out := make(map[int]battle.SquadUnit, len(units))
		for _, unit := range units {
			out[unit.GeneralID] = unit
		}
		return out
	}
	initial := battleUnits()

	upgradeArtifact := func(id int, noun string, rank int) battle.SquadUnit {
		t.Helper()
		before := read(id).State.Hero.WeaponRank
		out := apply(makeRequest(id, 11, rank, fmt.Sprintf("innate-rank-%d-%d", id, rank)),
			deliveryDivineRankCosts(artifactRows[before:rank]), rank == 11 || rank == 360)
		if out.Hero.WeaponForm != noun || out.Hero.WeaponRank != rank || out.Hero.WeaponInstanceID != "" ||
			len(out.NewInstances) != 0 || len(out.Detached) != 0 {
			t.Fatalf("hero %d rank=%d did not remain an innate %s: %+v", id, rank, noun, out.Hero)
		}
		skin := artifactRules.ResolveHeroAppearance(out.Account.Level, *out.Hero).Weapon
		stage := (rank-1)/10 + 1
		if skin.Tier != stage || skin.IconSuffix == "" || skin.Name == "" {
			t.Fatalf("hero %d rank=%d appearance %+v, expected stage %d", id, rank, skin, stage)
		}
		return battleUnits()[id]
	}

	white10 := upgradeArtifact(innateWhite, "jian", 10)
	white11 := upgradeArtifact(innateWhite, "jian", 11)
	red14 := upgradeArtifact(innateRed, "exclusive", 14)
	red15 := upgradeArtifact(innateRed, "exclusive", 15)
	gold29 := upgradeArtifact(innateGold, "exclusive", 29)
	gold30 := upgradeArtifact(innateGold, "exclusive", 30)
	if white10.WeaponRank != 0 || white11.WeaponRank != 0 || red14.WeaponRank != 14 || red15.WeaponRank != 15 ||
		gold29.WeaponRank != 29 || gold30.WeaponRank != 30 {
		t.Fatal("generic or exclusive artifact ranks were stamped incorrectly")
	}
	verifyDeliveryInnateWeaponEffects(t, deps.catalog.Battle().Rules, red15, gold30)
	t.Log("rank 10→11 changes artifact appearance stage 1→2; battle mirror exposes red 14→15 and gold 29→30, with no generic special-weapon rank")
	for _, spec := range []struct {
		id   int
		form string
	}{{innateWhite, "jian"}, {innateRed, "exclusive"}, {innateGold, "exclusive"}} {
		final := upgradeArtifact(spec.id, spec.form, 360)
		testReject(makeRequest(spec.id, 11, 361, fmt.Sprintf("innate-over-cap-%d", spec.id)), http.StatusBadRequest, 42001)
		if final.Stats[battle.StatATK] <= initial[spec.id].Stats[battle.StatATK] ||
			final.Stats[battle.StatHP] <= initial[spec.id].Stats[battle.StatHP] ||
			math.Abs(final.Stats[battle.StatSkillDmgUp]-initial[spec.id].Stats[battle.StatSkillDmgUp]-0.18) > 1e-9 {
			t.Fatalf("rank-360 artifact for %d was not baked", spec.id)
		}
	}
	if bag := client.balances(t); bag["forge_stone"] != 0 || bag["weapon_soul"] != 0 {
		t.Fatal("the three exact artifact budgets did not reconcile")
	}
	t.Logf("white generic jian, red and gold exclusive all reached Lv360 / 36th appearance stage; each used %d forge stones and %d weapon souls",
		-allCosts["forge_stone"], -allCosts["weapon_soul"])

	artifactPanel := battleUnits()
	grant("innate-stars-fragment-budget", inventory.Delta{Asset: shards(innateWhite), Amount: 420},
		inventory.Delta{Asset: shards(innateRed), Amount: 420}, inventory.Delta{Asset: shards(innateGold), Amount: 39})
	testReject(makeRequest(innateGold, 26, 2, "innate-gold-cannot-use-red-lubu-shards"), http.StatusConflict, 42006)
	grant("innate-gold-final-shard", inventory.Delta{Asset: shards(innateGold), Amount: 1})
	costsByStar := []int64{40, 80, 120, 180}
	for _, id := range []int{innateWhite, innateRed, innateGold} {
		for i, expense := range costsByStar {
			star := i + 2
			if id == innateGold && star == 3 {
				whole(id, 3, "innate-gold-three-duplicates")
				if got := client.balances(t)[shards(id)]; got != 300 {
					t.Fatalf("3 same gold duplicate cards gave %d shards", got)
				}
				grant("innate-gold-final-stars", inventory.Delta{Asset: shards(id), Amount: 80})
			}
			req := makeRequest(id, 26, star, fmt.Sprintf("innate-stars-%d-%d", id, star))
			if out := apply(req, map[string]int64{shards(id): -expense}, star == 2 || star == 5); out.Hero.Stars != star || out.Account.OwnedStars[id] != star {
				t.Fatalf("hero %d star %d not reflected in the owned roster", id, star)
			}
		}
		testReject(makeRequest(id, 26, 6, fmt.Sprintf("innate-star-over-cap-%d", id)), http.StatusBadRequest, 42001)
		if left := client.balances(t)[shards(id)]; left != 0 {
			t.Fatalf("hero %d exact 420-shard budget left %d", id, left)
		}
	}
	whole(innateGold, 1, "innate-max-star-duplicate")
	if client.balances(t)[shards(innateGold)] != 100 || read(innateGold).State.Hero.Stars != 5 {
		t.Fatal("max-star duplicate did not preserve shards and current stars")
	}
	finalPanel := battleUnits()
	for _, id := range []int{innateWhite, innateRed, innateGold} {
		before, after := artifactPanel[id], finalPanel[id]
		if after.UnitID != before.UnitID || after.Stats[battle.StatHP] <= before.Stats[battle.StatHP] ||
			after.Stats[battle.StatATK] <= before.Stats[battle.StatATK] || after.Stats[battle.StatDEF] <= before.Stats[battle.StatDEF] ||
			after.Stats[battle.StatSPD] != before.Stats[battle.StatSPD] ||
			math.Abs(after.Stats[battle.StatSkillDmgUp]-before.Stats[battle.StatSkillDmgUp]-0.04) > 1e-9 {
			t.Fatalf("star panel did not add the cumulative HP/ATK/DEF and 4%% skill damage for hero %d", id)
		}
		t.Logf("hero %d star 1→5 spends 40+80+120+180 own shards, HP %.0f→%.0f, ATK %.0f→%.0f, DEF %.0f→%.0f, skill damage +4%%",
			id, before.Stats[battle.StatHP], after.Stats[battle.StatHP], before.Stats[battle.StatATK], after.Stats[battle.StatATK],
			before.Stats[battle.StatDEF], after.Stats[battle.StatDEF])
	}
	t.Log("same-name red Lu Bu fragments did not pay for 39/40 gold Lu Bu requirement; three duplicate gold cards added 300 own shards and max-star duplicate preserved 100")

	var receipts int
	err = db.QueryRow("SELECT COUNT(*) FROM growth_operation_receipts WHERE server_id=? AND origin_server_id=? AND role_id=?",
		card.ServerID, card.OriginServerID, card.RoleID).Scan(&receipts)
	if err != nil || receipts != success {
		t.Fatalf("native growth receipt count=%d expected=%d %v", receipts, success, err)
	}
	deliveryCheckInnateStarLedger(t, db, card.Role)
	client = reloginTutorialRole(t, client, login, card)
	for _, id := range []int{innateWhite, innateRed, innateGold} {
		hero := read(id).State.Hero
		if hero.Stars != 5 || hero.WeaponRank != 360 || !reflect.DeepEqual(finalPanel[id], battleUnits()[id]) {
			t.Fatalf("hero %d or its battle panel did not restore on login", id)
		}
		var refund growth.RebirthPreview
		client.post("growth.rebirthPreview", map[string]int{"general_id": id}).decode(t, http.StatusOK, 0, &refund)
		if !maps.Equal(deliveryDivineDeltas(refund.Refunds), map[string]int64{"forge_stone": -allCosts["forge_stone"], "weapon_soul": -allCosts["weapon_soul"]}) {
			t.Fatalf("hero %d rebirth preview did not include only actual artifact costs: %+v", id, refund.Refunds)
		}
	}
	var fight pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 1, RequestID: "innate-starry-campaign"}).
		decode(t, http.StatusOK, 0, &fight)
	if fight.Replay == nil || fight.Replay.WinnerSide != 0 || fight.Presentation == nil {
		t.Fatal("campaign battle failed")
	}
	for _, id := range []int{innateWhite, innateRed, innateGold} {
		if !slices.ContainsFunc(fight.Presentation.InitialUnits, func(unit pve.BattleInitialUnit) bool { return unit.GeneralID == id && unit.Side == 0 }) {
			t.Fatalf("public battle presentation omitted grown hero %d", id)
		}
	}
	t.Logf("native relogin restored 3 rank360/5-star heroes and %d durable growth receipts; refund preview excluded stars and campaign won in %d ticks",
		receipts, fight.Replay.TotalTicks)
}

func setDeliveryInnateServerDay(t *testing.T, db *sql.DB, day int) {
	t.Helper()
	opened := clock.DayStart(clock.Now()).AddDate(0, 0, 1-day).Add(time.Minute).UTC()
	_, err := db.Exec("UPDATE game_servers SET opened_at=? WHERE server_id=1001", opened)
	if err != nil {
		t.Fatal(err)
	}
}

func verifyDeliveryInnateWeaponEffects(t *testing.T, rules *battle.RuleSet, red, gold battle.SquadUnit) {
	t.Helper()
	probe := func(player battle.SquadUnit, openingRage, enemyAttack float64) battle.BattleReplay {
		player.Side, player.Row, player.Col = 0, 1, 3
		player.Stats[battle.StatRageInit] = openingRage
		enemy := battle.SquadUnit{UnitID: "innate-probe-opponent", Side: 1, Row: 1, Col: 3, Level: player.Level,
			Troop: battle.TroopSpear, Stats: battle.StatBlock{
				battle.StatHP: 1e9, battle.StatATK: enemyAttack, battle.StatDEF: player.Stats[battle.StatATK] * 2,
				battle.StatSPD: 200, battle.StatHitRate: 1, battle.StatCritDmg: 1.5,
			}}
		return battle.SimulateWithRules(battle.BattleRequest{Seed: 721, SceneType: "arena",
			Attackers: []battle.SquadUnit{player}, Defenders: []battle.SquadUnit{enemy}}, rules)
	}
	firstSkill := func(player battle.SquadUnit, replay battle.BattleReplay) (battle.ReplayEvent, bool) {
		for _, event := range replay.Events {
			if event.ActorID == player.UnitID && event.Type == "skill" && event.Damage > 0 {
				return event, true
			}
		}
		return battle.ReplayEvent{}, false
	}

	redBelow := red
	redBelow.WeaponRank--
	redBefore, beforeOK := firstSkill(red, probe(redBelow, 1000, 1))
	redAfter, afterOK := firstSkill(red, probe(red, 1000, 1))
	if !beforeOK || !afterOK || redAfter.Tick != redBefore.Tick || redAfter.Damage <= redBefore.Damage {
		t.Fatalf("rank-15 red exclusive piercing did not increase the same first skill: below=%+v above=%+v", redBefore, redAfter)
	}

	goldBelow := gold
	goldBelow.WeaponRank--
	goldBefore, beforeOK := firstSkill(gold, probe(goldBelow, 0, gold.Stats[battle.StatHP]*100))
	goldAfter, afterOK := firstSkill(gold, probe(gold, 0, gold.Stats[battle.StatHP]*100))
	if !afterOK || beforeOK && goldAfter.Tick >= goldBefore.Tick {
		t.Fatalf("rank-30 gold exclusive rage did not advance the first skill: below=%+v found=%v above=%+v", goldBefore, beforeOK, goldAfter)
	}
	t.Logf("fixed-seed simulation uses official mirror panels: red rank15 first skill %s damage %d→%d; gold rank30 first skill %s at tick %d, prior rank first-skill=%t (tick %d)",
		redAfter.SkillLabel, redBefore.Damage, redAfter.Damage, goldAfter.SkillLabel, goldAfter.Tick, beforeOK, goldBefore.Tick)
}

func TestPrepareDeliveryUnityInnateArtifactStars(t *testing.T) {
	if os.Getenv("SANGUO_TEST_INNATE_STARS_EXPORT") != "1" {
		t.Skip("set SANGUO_TEST_INNATE_STARS_EXPORT to export the isolated Unity artifact and star fixture")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_INNATE_STARS_", "http://127.0.0.1:18124", "sanguo_delivery_innate_stars_test")
	setDeliveryInnateServerDay(t, db, 11)
	client, login, card := createDeliveryRole(t, base, 1001, "uiinast")
	seedDeliveryDailyRole(t, db, card.Role, 35, 0, nil)
	deps := newDeliverySeasonDependencies(t, db)
	grantDeliveryDivineRoster(t, db, deps, card.Role, innateWhite, innateRed, innateGold)
	err := deps.assets.ApplyWithReason(context.Background(), card.Role, "innate-unity-budget", "delivery.fixture", []inventory.Delta{
		{Asset: "forge_stone", Amount: 3200}, {Asset: "general_shard_1101", Amount: 40},
		{Asset: "general_shard_5404", Amount: 40}, {Asset: "general_shard_6401", Amount: 40},
	})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := db.Exec(`UPDATE players SET main_clears=15,main_stage_id=15,ftue_flags=31 WHERE player_id=? AND server_id=? AND origin_server_id=?`,
		card.RoleID, card.ServerID, card.OriginServerID)
	checkFixtureRows(t, updated, err, 1)
	read := func(id int) growth.GrowthStatus {
		t.Helper()
		var state growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": id}).decode(t, http.StatusOK, 0, &state)
		return state
	}
	ranks := []struct{ id, rank int }{{innateWhite, 10}, {innateRed, 14}, {innateGold, 29}}
	for _, row := range ranks {
		client.post("growth.apply", growth.OperationRequest{GeneralID: row.id, ModuleID: 11, TargetRank: row.rank, Action: "upgrade",
			RequestID: fmt.Sprintf("innate-unity-gate-%d", row.id), ExpectedVersion: read(row.id).Version}).decode(t, http.StatusOK, 0, nil)
	}
	client = reloginTutorialRole(t, client, login, card)
	var status account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.Tutorial.Step != "" {
		t.Fatal("fixture still has a tutorial prompt")
	}
	bag := client.balances(t)
	if bag["forge_stone"] < 242 {
		t.Fatal("fixture does not have enough material for all three next artifact ranks")
	}
	for _, row := range ranks {
		progress := read(row.id)
		if progress.State.Account.ServerDay != 11 || progress.State.Hero == nil || progress.State.Hero.WeaponRank != row.rank ||
			progress.State.Hero.Stars != 1 || bag[fmt.Sprintf("general_shard_%d", row.id)] != 40 {
			t.Fatalf("hero %d is not prepared at the expected weapon and star ranks", row.id)
		}
	}
	exportDeliveryWindowsRole(t, "unity-18124-innate-stars.json", client, login, card, map[string]any{
		"server_day": 11, "forge_stone": bag["forge_stone"], "current_stars": 1, "shards_per_hero": 40,
		"white_general_id": innateWhite, "white_weapon_rank": 10, "red_general_id": innateRed, "red_weapon_rank": 14,
		"gold_general_id": innateGold, "gold_weapon_rank": 29,
	})
	t.Logf("formal Unity fixture %d retained %d stones, white/red/gold artifact ranks 10/14/29, 40 exact shards per hero",
		card.RoleID, bag["forge_stone"])
}

func deliveryCheckInnateStarLedger(t *testing.T, db *sql.DB, role model.Role) {
	t.Helper()
	for _, id := range []int{innateWhite, innateRed, innateGold} {
		var rows, maxStars, persisted int
		var total int64
		err := db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(delta),0),COALESCE(MAX(balance_after),0) FROM currency_ledger WHERE
			server_id=? AND origin_server_id=? AND player_id=? AND reason='inventory.general_stars' AND currency_type=?`,
			role.ServerID, role.OriginServerID, role.RoleID, "general_star_"+strconv.Itoa(id)).Scan(&rows, &total, &maxStars)
		if err != nil || rows != 4 || total != 4 || maxStars != 5 {
			t.Fatalf("hero %d star audit rows=%d increase=%d max=%d: %v", id, rows, total, maxStars, err)
		}
		err = db.QueryRow("SELECT star FROM player_generals WHERE server_id=? AND player_id=? AND general_cfg_id=?",
			role.ServerID, role.RoleID, id).Scan(&persisted)
		if err != nil || persisted != 5 {
			t.Fatalf("hero %d stored star=%d: %v", id, persisted, err)
		}
	}
}
