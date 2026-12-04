package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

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

const deliveryDivineGeneral = 6401

type deliveryDivineCost struct {
	Asset    string `json:"item_id"`
	Quantity int64  `json:"quantity"`
}

type deliveryDivineRankRule struct {
	HeroLevel int                  `json:"hero_level_min"`
	Costs     []deliveryDivineCost `json:"cost"`
}

type deliveryDivineRankConfig struct {
	Divine    struct{ Rows []deliveryDivineRankRule } `json:"divine"`
	Awakening struct{ Rows []deliveryDivineRankRule } `json:"awakening"`
}

type deliveryDivineModule struct {
	ID    int `json:"module_id"`
	Start int `json:"start_rank"`
	Costs []struct {
		Asset   string  `json:"item_id"`
		Amounts []int64 `json:"quantities"`
	} `json:"costs"`
}

func TestRealDivineAwakeningAndSkillProgression(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_DIVINE_GROWTH_", "http://127.0.0.1:18122", "sanguo_delivery_divine_growth_test")
	client, login, card := createDeliveryRole(t, base, 1001, "divgrow")
	ctx := context.Background()
	deps := newDeliverySeasonDependencies(t, db)
	grantDeliveryDivineRoster(t, db, deps, card.Role, deliveryDivineGeneral, 6101, 6201, 6301, 6102, 6202)
	heroRules := readDeliveryDivineConfig[deliveryDivineRankConfig](t, deps.configDir, "hero_growth.json")
	upgradeTable := readDeliveryDivineConfig[struct{ Modules []deliveryDivineModule }](t, deps.configDir, "growth_upgrades.json")
	module := func(id int) deliveryDivineModule {
		t.Helper()
		i := slices.IndexFunc(upgradeTable.Modules, func(row deliveryDivineModule) bool { return row.ID == id })
		if i < 0 {
			t.Fatalf("missing module %d", id)
		}
		return upgradeTable.Modules[i]
	}
	levelCosts, skillCosts := module(1), module(4)
	if len(heroRules.Divine.Rows) != 18 || len(heroRules.Awakening.Rows) != 15 {
		t.Fatal("breakthrough and awakening cap do not match the current rules")
	}

	read := func() growth.GrowthStatus {
		t.Helper()
		var result growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": deliveryDivineGeneral}).decode(t, http.StatusOK, 0, &result)
		if result.State.Hero == nil || result.State.Hero.GeneralID != deliveryDivineGeneral {
			t.Fatal("the requested hero was not loaded")
		}
		return result
	}
	var successful, spent int
	refundable := make(map[string]int64)
	request := func(id int, key string, rank int, requestID string) growth.OperationRequest {
		return growth.OperationRequest{RequestID: requestID, Action: "upgrade", ModuleID: id, GeneralID: deliveryDivineGeneral,
			Key: key, TargetRank: rank, ExpectedVersion: read().Version}
	}
	denied := func(req growth.OperationRequest, httpStatus, code int) {
		t.Helper()
		beforeState, beforeBag := read(), client.balances(t)
		client.post("growth.apply", req).decode(t, httpStatus, code, nil)
		if after := read(); !reflect.DeepEqual(beforeState, after) || !maps.Equal(beforeBag, client.balances(t)) {
			t.Fatalf("rejected growth %s mutated state or inventory", req.RequestID)
		}
	}
	apply := func(req growth.OperationRequest, costs map[string]int64, retry bool) growth.OperationResult {
		t.Helper()
		before := client.balances(t)
		var result growth.OperationResult
		client.post("growth.apply", req).decode(t, http.StatusOK, 0, &result)
		if result.Version != req.ExpectedVersion+1 || result.Hero == nil || !maps.Equal(deliveryDivineDeltas(result.Changes), costs) {
			t.Fatalf("%s version=%d expected=%d; changes=%v want=%v", req.RequestID, result.Version, req.ExpectedVersion+1, result.Changes, costs)
		}
		if retry {
			var again growth.OperationResult
			client.post("growth.apply", req).decode(t, http.StatusOK, 0, &again)
			if !reflect.DeepEqual(result, again) {
				t.Fatalf("retry changed the stored %s receipt", req.RequestID)
			}
		}
		after := client.balances(t)
		for asset, delta := range costs {
			if after[asset]-before[asset] != delta {
				t.Fatalf("%s %s bag delta=%d want=%d", req.RequestID, asset, after[asset]-before[asset], delta)
			}
		}
		successful++
		if req.Action == "upgrade" {
			spent++
			for asset, delta := range costs {
				refundable[asset] += delta
			}
		}
		return result
	}

	grant := func(key string, deltas ...inventory.Delta) {
		t.Helper()
		if err := deps.assets.ApplyWithReason(ctx, card.Role, key, "delivery.fixture", deltas); err != nil {
			t.Fatal(err)
		}
	}
	grant("divine-early-assets", inventory.Delta{Asset: "break_pill", Amount: 49}, inventory.Delta{Asset: "skill_book", Amount: 15})
	baseGrowth := read()
	if baseGrowth.State.Account.Level != 1 || baseGrowth.State.Hero.Level != 1 || baseGrowth.State.Hero.PassiveLevel != 1 ||
		baseGrowth.State.Hero.UltimateLevel != 1 || baseGrowth.State.Account.ServerDay < 1 {
		t.Fatalf("fresh account and hero were not level one: %+v", baseGrowth.State.Hero)
	}
	denied(request(2, "", 1, "divine-hero-level-low"), http.StatusConflict, 42002)
	denied(request(4, "passive", 2, "divine-skill-account-level-low"), http.StatusBadRequest, 42001)
	denied(request(3, "", 1, "divine-await-material"), http.StatusConflict, 42006)
	t.Log("new formal role at Lv1: divine hero level gate HTTP 409/42002, passive above account level HTTP 400/42001, awakening without stones HTTP 409/42006")
	advanceDeliveryDivineAccountFixture(t, db, card.Role, deps.configDir)

	levelBudget := deliveryDivineModuleCosts(levelCosts, 1, 180)
	grant("divine-level-budget", inventory.Delta{Asset: "expbook", Amount: -levelBudget["expbook"]},
		inventory.Delta{Asset: "copper", Amount: -levelBudget["copper"]})
	transition := func(level int) {
		t.Helper()
		current := read().State.Hero.Level
		upgraded := apply(request(1, "", level, fmt.Sprintf("divine-hero-level-%d", level)), deliveryDivineModuleCosts(levelCosts, current, level), false)
		if upgraded.Hero.Level != level {
			t.Fatalf("growth.apply did not restore hero Lv%d", level)
		}
	}
	transition(9)
	denied(request(2, "", 1, "divine-hero-nine"), http.StatusConflict, 42002)
	transition(10)
	denied(request(2, "", 1, "divine-pill-short-by-one"), http.StatusConflict, 42006)
	transition(179)
	denied(request(2, "", 18, "divine-eighteen-level-179"), http.StatusConflict, 42002)
	transition(180)
	t.Log("divine first-rank gate Lv9→10 and last-rank gate Lv179→180 denied below threshold; at Lv10 a 49/50 breakthrough pill budget was rejected")

	divineBudget := deliveryDivineRankCosts(heroRules.Divine.Rows)
	awakeBudget := deliveryDivineRankCosts(heroRules.Awakening.Rows)
	allSkills := deliveryDivineModuleCosts(skillCosts, 1, 15)
	pills := -divineBudget["break_pill"] - awakeBudget["break_pill"] + 30
	stones := -awakeBudget["wushuang_stone"]
	grant("divine-final-budget", inventory.Delta{Asset: "break_pill", Amount: pills - 49},
		inventory.Delta{Asset: "wushuang_stone", Amount: stones - 3},
		inventory.Delta{Asset: "skill_book", Amount: -2*allSkills["skill_book"] - 15})

	saveDeliveryFormation(t, client, "divine-battle-lineup", 6, deliveryDivineGeneral)
	version := copyDeliveryConflictFormation(t, client, formation.Arena, 6, "divine-battle-saved")
	client.post("formation.defense.publish", formation.PublishRequest{RequestID: "divine-battle-published", Version: version}).decode(t, http.StatusOK, 0, nil)
	snapshot := func() (formation.Snapshot, battle.SquadUnit) {
		t.Helper()
		var mirror formation.Snapshot
		client.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &mirror)
		units, err := mirror.BattleUnits(0, 1)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(units, func(unit battle.SquadUnit) bool { return unit.GeneralID == deliveryDivineGeneral })
		if i < 0 || len(units) != 6 {
			t.Fatal("the six-general battle mirror omitted the grown hero")
		}
		return mirror, units[i]
	}
	initialMirror, initial := snapshot()

	lastRank := 0
	for _, rank := range []int{1, 3, 6, 9, 12, 15, 17, 18} {
		out := apply(request(2, "", rank, fmt.Sprintf("divine-rank-%d", rank)),
			deliveryDivineRankCosts(heroRules.Divine.Rows[lastRank:rank]), rank == 1 || rank == 18)
		if out.Hero.Divine != rank || out.Hero.Awakening != 0 {
			t.Fatalf("divine breakthrough %d was not recorded separately", rank)
		}
		lastRank = rank
	}
	denied(request(2, "", 19, "divine-over-cap"), http.StatusBadRequest, 42001)
	divineMirror, divine := snapshot()
	for _, stat := range []battle.StatIndex{battle.StatHP, battle.StatATK, battle.StatDEF, battle.StatSPD} {
		if divine.Stats[stat] <= initial.Stats[stat] {
			t.Fatalf("divine breakthrough did not raise battle stat %d", stat)
		}
	}
	if divineMirror.Source.GrowthRevision == initialMirror.Source.GrowthRevision || divine.Stats[battle.StatRageInit]-initial.Stats[battle.StatRageInit] != 150 ||
		math.Abs(divine.Stats[battle.StatFinalDmgUp]-initial.Stats[battle.StatFinalDmgUp]-0.04) > 1e-9 ||
		math.Abs(divine.Stats[battle.StatFinalDmgDown]-initial.Stats[battle.StatFinalDmgDown]-0.06) > 1e-9 {
		t.Fatalf("divine milestone or formation revision missing: base=%v grown=%v", initial.Stats, divine.Stats)
	}
	t.Logf("divine 0→18 consumed %d breakthrough pills; live mirror HP %.0f→%.0f, ATK %.0f→%.0f, DEF %.0f→%.0f, SPD %.1f→%.1f; rage +150, final damage +4%%, final damage reduction +6%%",
		-divineBudget["break_pill"], initial.Stats[battle.StatHP], divine.Stats[battle.StatHP], initial.Stats[battle.StatATK], divine.Stats[battle.StatATK],
		initial.Stats[battle.StatDEF], divine.Stats[battle.StatDEF], initial.Stats[battle.StatSPD], divine.Stats[battle.StatSPD])

	exchange := request(3, "", 0, "divine-awakening-exchange")
	exchange.Action = "exchange"
	exchange.Ingredients = []growth.Ingredient{{Asset: "break_pill", Quantity: 3}}
	if out := apply(exchange, map[string]int64{"break_pill": -30, "wushuang_stone": 3}, true); out.Hero.Awakening != 0 {
		t.Fatal("material exchange unexpectedly upgraded awakening")
	}
	lastRank = 0
	for _, rank := range []int{1, 5, 10, 15} {
		out := apply(request(3, "", rank, fmt.Sprintf("divine-awakening-%d", rank)),
			deliveryDivineRankCosts(heroRules.Awakening.Rows[lastRank:rank]), rank == 1 || rank == 15)
		if out.Hero.Awakening != rank || out.Hero.Divine != 18 || out.Account == nil || out.Account.PeakAwakening[deliveryDivineGeneral] != rank {
			t.Fatalf("awakening %d or recorded peak is missing", rank)
		}
		lastRank = rank
	}
	denied(request(3, "", 16, "divine-awakening-over-cap"), http.StatusBadRequest, 42001)
	_, awakened := snapshot()
	for _, stat := range []battle.StatIndex{battle.StatHP, battle.StatATK, battle.StatDEF} {
		if awakened.Stats[stat] <= divine.Stats[stat] {
			t.Fatalf("awakening did not raise battle stat %d", stat)
		}
	}
	if awakened.Stats[battle.StatSPD] != divine.Stats[battle.StatSPD] {
		t.Fatal("awakening changed battle speed")
	}
	t.Logf("awake 0→15 consumed %d pills and %d stones; day-one VIP0 exchange used 30 pills for 3 stones once; awakened HP %.0f→%.0f, ATK %.0f→%.0f, DEF %.0f→%.0f; SPD stayed %.1f",
		-awakeBudget["break_pill"], stones, divine.Stats[battle.StatHP], awakened.Stats[battle.StatHP], divine.Stats[battle.StatATK], awakened.Stats[battle.StatATK],
		divine.Stats[battle.StatDEF], awakened.Stats[battle.StatDEF], awakened.Stats[battle.StatSPD])

	passive := request(4, "passive", 15, "divine-passive-fifteen")
	result := apply(passive, allSkills, true)
	if result.Hero.PassiveLevel != 15 || result.Hero.UltimateLevel != 1 {
		t.Fatal("passive training overwrote ultimate level")
	}
	_, skilled := snapshot()
	if skilled.PassiveLevel != 15 || skilled.UltLevel != 1 || skilled.Stats != awakened.Stats {
		t.Fatal("passive rank missing from the battle snapshot or changed its base panel")
	}
	denied(request(4, "passive", 16, "divine-passive-over-cap"), http.StatusBadRequest, 42001)
	ultimate := request(4, "ultimate", 15, "divine-ultimate-fifteen")
	result = apply(ultimate, allSkills, true)
	if result.Hero.PassiveLevel != 15 || result.Hero.UltimateLevel != 15 {
		t.Fatal("ultimate training overwritten or lost a skill rank")
	}
	ultimate.RequestID = "divine-stale-skill-version"
	denied(ultimate, http.StatusConflict, 42004)
	denied(request(4, "ultimate", 16, "divine-ultimate-over-cap"), http.StatusBadRequest, 42001)
	_, final := snapshot()
	if final.PassiveLevel != 15 || final.UltLevel != 15 || final.Stats != awakened.Stats {
		t.Fatal("fully trained skill ranks did not reach the battle mirror")
	}
	t.Logf("passive and ultimate independently reached Lv15 for %d skill books each; same-request replay, stale version and cap checked",
		-allSkills["skill_book"])

	for _, asset := range []string{"break_pill", "wushuang_stone", "skill_book"} {
		if left := client.balances(t)[asset]; left != 0 {
			t.Fatalf("exact %s budget left %d after all upgrades", asset, left)
		}
	}
	checkDeliveryDivineStorage(t, db, card.Role, successful, spent, refundable)
	last := read()
	client = reloginTutorialRole(t, client, login, card)
	if after := read(); !reflect.DeepEqual(last, after) {
		t.Fatal("formal password login did not recover the same growth status")
	}
	_, restored := snapshot()
	if !reflect.DeepEqual(final, restored) {
		t.Fatal("formal password login did not recover the same battle mirror")
	}
	var fight pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 1, RequestID: "divine-battle-stage-one"}).
		decode(t, http.StatusOK, 0, &fight)
	if fight.Replay == nil || fight.Replay.WinnerSide != 0 || fight.Presentation == nil ||
		!slices.ContainsFunc(fight.Presentation.InitialUnits, func(unit pve.BattleInitialUnit) bool { return unit.UnitID == final.UnitID && unit.Side == 0 }) {
		t.Fatal("the restored hero did not appear in the authoritative campaign battle")
	}
	t.Logf("MySQL levels verified with %d growth receipts and %d refundable debits; relogin restored growth version %d and mirror; campaign won in %d ticks using the same hero",
		successful, spent, last.Version, fight.Replay.TotalTicks)
}

func TestPrepareDeliveryUnityDivineGrowth(t *testing.T) {
	if os.Getenv("SANGUO_TEST_DIVINE_GROWTH_EXPORT") != "1" {
		t.Skip("set SANGUO_TEST_DIVINE_GROWTH_EXPORT to export a fresh isolated Unity role")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_DIVINE_GROWTH_", "http://127.0.0.1:18122", "sanguo_delivery_divine_growth_test")
	client, login, card := createDeliveryRole(t, base, 1001, "divui")
	seedDeliveryDailyRole(t, db, card.Role, 30, 0, nil)
	deps := newDeliverySeasonDependencies(t, db)
	grantDeliveryDivineRoster(t, db, deps, card.Role, deliveryDivineGeneral)
	err := deps.assets.ApplyWithReason(context.Background(), card.Role, "divine-unity-assets", "delivery.fixture", []inventory.Delta{
		{Asset: "expbook", Amount: 5000000}, {Asset: "copper", Amount: 50000000},
		{Asset: "break_pill", Amount: 253}, {Asset: "skill_book", Amount: 112},
	})
	if err != nil {
		t.Fatal(err)
	}
	upgradeTutorialHero(t, client, deliveryDivineGeneral, 1, 30, "")
	updated, err := db.Exec(`UPDATE players SET main_clears=15, main_stage_id=15, ftue_flags=31
		WHERE server_id=? AND origin_server_id=? AND player_id=?`, card.ServerID, card.OriginServerID, card.RoleID)
	checkFixtureRows(t, updated, err, 1)
	client = reloginTutorialRole(t, client, login, card)
	var current account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &current)
	var progress growth.GrowthStatus
	client.post("growth.status", map[string]int{"general_id": deliveryDivineGeneral}).decode(t, http.StatusOK, 0, &progress)
	hero := progress.State.Hero
	if current.Tutorial.Step != "" || current.Level != 30 || hero == nil || hero.Level != 30 ||
		hero.Divine != 0 || hero.Awakening != 0 || hero.PassiveLevel != 1 || hero.UltimateLevel != 1 {
		t.Fatal("Unity role must be eligible for the initial breakthrough, exchange and skill ranks")
	}
	exportDeliveryWindowsRole(t, "unity-18122-divine-growth.json", client, login, card, map[string]any{
		"general_id": deliveryDivineGeneral, "hero_level": 30, "divine": 0, "awakening": 0, "passive": 1, "ultimate": 1,
		"break_pill": 253, "wushuang_stone": 0, "skill_book": 112,
	})
	t.Logf("Unity fixture role=%d, general=%d Lv30, breakthrough/awakening at 0, skills 1/1; 253 pills and 112 books with no stone",
		card.RoleID, deliveryDivineGeneral)
}

func grantDeliveryDivineRoster(t *testing.T, db *sql.DB, deps deliverySeasonDependencies, role model.Role, generals ...int) {
	t.Helper()
	rules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(rules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil)
	for _, general := range generals {
		if err := recruiter.GrantGenerals(context.Background(), role, fmt.Sprintf("divine-growth-hero-%d", general), general, 1); err != nil {
			t.Fatal(err)
		}
	}
}

func readDeliveryDivineConfig[T any](t *testing.T, dir, name string) T {
	t.Helper()
	var value T
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func advanceDeliveryDivineAccountFixture(t *testing.T, db *sql.DB, role model.Role, dir string) {
	t.Helper()
	table := readDeliveryDivineConfig[struct {
		Experience []int64 `json:"account_exp_to_next"`
	}](t, dir, "pve_dungeons.json")
	var exp int64
	for _, cost := range table.Experience[:179] {
		exp += cost
	}
	updated, err := db.Exec(`UPDATE players SET level=180,account_exp=? WHERE server_id=? AND origin_server_id=?
		AND player_id=? AND level=1 AND main_clears=0`, exp, role.ServerID, role.OriginServerID, role.RoleID)
	checkFixtureRows(t, updated, err, 1)
	t.Logf("fixture only: elevated same account to Lv180 with %d canonical account EXP; hero level remained unchanged", exp)
}

func deliveryDivineDeltas(deltas []inventory.Delta) map[string]int64 {
	out := make(map[string]int64, len(deltas))
	for _, row := range deltas {
		out[row.Asset] += row.Amount
	}
	return out
}

func deliveryDivineRankCosts(rows []deliveryDivineRankRule) map[string]int64 {
	out := make(map[string]int64)
	for _, row := range rows {
		for _, line := range row.Costs {
			out[line.Asset] -= line.Quantity
		}
	}
	return out
}

func deliveryDivineModuleCosts(rows deliveryDivineModule, from, to int) map[string]int64 {
	out := make(map[string]int64, len(rows.Costs))
	for _, cost := range rows.Costs {
		for _, amount := range cost.Amounts[from-rows.Start : to-rows.Start] {
			if amount != 0 {
				out[cost.Asset] -= amount
			}
		}
	}
	return out
}

func checkDeliveryDivineStorage(t *testing.T, db *sql.DB, role model.Role, receipts, spends int, expected map[string]int64) {
	t.Helper()
	var level, divine, awake, passive, ultimate int
	err := db.QueryRow(`SELECT level,break_tier,cultivation,passive_lv,ult_lv FROM player_generals WHERE server_id=? AND player_id=? AND general_cfg_id=?`,
		role.ServerID, role.RoleID, deliveryDivineGeneral).Scan(&level, &divine, &awake, &passive, &ultimate)
	if err != nil || [5]int{level, divine, awake, passive, ultimate} != [5]int{180, 18, 15, 15, 15} {
		t.Fatalf("unexpected stored hero %d/%d/%d/%d/%d: %v", level, divine, awake, passive, ultimate, err)
	}
	var actual int
	err = db.QueryRow("SELECT COUNT(*) FROM growth_operation_receipts WHERE server_id=? AND origin_server_id=? AND role_id=?",
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&actual)
	if err != nil || actual != receipts {
		t.Fatalf("stored growth receipts=%d expected=%d error=%v", actual, receipts, err)
	}
	rows, err := db.Query(`SELECT debit_json FROM growth_refundable_spends WHERE server_id=? AND origin_server_id=? AND role_id=?
		AND general_id=? AND refund_id IS NULL`, role.ServerID, role.OriginServerID, role.RoleID, deliveryDivineGeneral)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count, totals := 0, make(map[string]int64)
	for rows.Next() {
		var raw []byte
		var amounts []inventory.Delta
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &amounts); err != nil {
			t.Fatal(err)
		}
		for _, amount := range amounts {
			totals[amount.Asset] += amount.Amount
		}
		count++
	}
	if err := rows.Err(); err != nil || count != spends || !maps.Equal(totals, expected) {
		t.Fatalf("refundable debit rows=%d expected=%d, sums=%v expected=%v, error=%v", count, spends, totals, expected, err)
	}
}
