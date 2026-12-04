package main

import (
	"context"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const (
	pairZhaoBlue = 3201
	pairZhaoGold = 6202
	pairLiuBlue  = 3203
	pairLiuRed   = 5205
	pairDiao     = 3403
	pairObserver = 1101
)

func TestRealPairBondsFollowOwnedAndDeployedVariants(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PAIR_BONDS_", "http://127.0.0.1:18128", "sanguo_delivery_pair_bonds_test")
	setDeliveryInnateServerDay(t, db, 1)
	client, login, card := createDeliveryRole(t, base, 1001, "pairbd")
	ctx := context.Background()
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := recruit.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(rules, recruit.NewMySQLRepo(db), deps.assets, deps.ids, clock.Now, nil).WithPanelInvalidator(deps.teams)
	owned := func() []formation.OwnedGeneral {
		t.Helper()
		var heroes []formation.OwnedGeneral
		client.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &heroes)
		return heroes
	}
	status := func(id int) growth.GrowthStatus {
		t.Helper()
		var state growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": id}).decode(t, http.StatusOK, 0, &state)
		if state.State.Hero == nil || state.State.Hero.GeneralID != id {
			t.Fatalf("hero %d was not loaded", id)
		}
		return state
	}
	grantCard := func(id, stars int) {
		t.Helper()
		key := fmt.Sprintf("pair-bond-own-%d", id)
		if err := recruiter.GrantGenerals(ctx, card.Role, key, id, 1); err != nil {
			t.Fatal(err)
		}
		if stars > 1 {
			required := [5]int64{0, 0, 40, 120, 240}
			asset := "general_shard_" + strconv.Itoa(id)
			if err := deps.assets.ApplyWithReason(ctx, card.Role, key+"-shards", "delivery.fixture",
				[]inventory.Delta{{Asset: asset, Amount: required[stars]}}); err != nil {
				t.Fatal(err)
			}
			var upgraded growth.OperationResult
			client.post("growth.apply", growth.OperationRequest{GeneralID: id, ModuleID: 26, Action: "upgrade", TargetRank: stars,
				RequestID: key + "-stars", ExpectedVersion: status(id).Version}).decode(t, http.StatusOK, 0, &upgraded)
			if upgraded.Hero == nil || upgraded.Hero.Stars != stars {
				t.Fatalf("hero %d did not attain %d stars", id, stars)
			}
		}
	}
	inspect := func(id, module, statusCode, code int) growth.OperationResult {
		t.Helper()
		query := growth.OperationRequest{Action: "inspect", GeneralID: id, ModuleID: module,
			RequestID: fmt.Sprintf("pair-bond-inspect-%d", module), ExpectedVersion: status(pairZhaoBlue).Version}
		var given growth.OperationResult
		reply := client.post("growth.apply", query)
		if statusCode == http.StatusOK {
			reply.decode(t, statusCode, code, &given)
		} else {
			reply.decode(t, statusCode, code, nil)
		}
		return given
	}
	mirror := func() formation.Snapshot {
		t.Helper()
		var snapshot formation.Snapshot
		client.post("formation.defense.get", struct{}{}).decode(t, http.StatusOK, 0, &snapshot)
		return snapshot
	}
	publish := func(key string, ids ...int) formation.Snapshot {
		t.Helper()
		preset := saveDeliveryPairBondFormation(t, client, owned(), formation.Arena, key, ids)
		client.post("formation.defense.publish", formation.PublishRequest{RequestID: key + "-publish", Version: preset}).decode(t, http.StatusOK, 0, nil)
		return mirror()
	}

	fillers := []int{pairObserver, 1102, 1103, 1105}
	grantCard(pairZhaoBlue, 3)
	for _, id := range fillers {
		grantCard(id, 1)
	}
	inspect(pairZhaoBlue, 27, http.StatusConflict, 42002)
	saveDeliveryPairBondFormation(t, client, owned(), formation.PVE, "pair-bond-peer-missing", slices.Concat([]int{pairZhaoBlue}, fillers))
	without, err := deps.teams.Capture(ctx, card.Role, formation.PVE)
	if err != nil {
		t.Fatal(err)
	}
	checkDeliveryPairStat(t, without, pairZhaoBlue, battle.StatFinalDmgDown, 0)
	grantCard(pairLiuBlue, 4)
	dayOne := publish("pair-bond-blue-pair", slices.Concat([]int{pairZhaoBlue}, fillers, []int{pairLiuBlue})...)
	if dayOne.Source.ServerDay != 1 {
		t.Fatalf("firmly expected day 1, got %d", dayOne.Source.ServerDay)
	}
	checkDeliveryPairStat(t, dayOne, pairZhaoBlue, battle.StatFinalDmgDown, 0)
	checkDeliveryPairStat(t, dayOne, pairLiuBlue, battle.StatFinalDmgDown, 0)
	t.Log("opening day 1: module 27 inspect returned HTTP 409/42002; official PVE and arena snapshots had no pair damage reduction")

	setDeliveryInnateServerDay(t, db, 2)
	dayTwo := mirror()
	if dayTwo.Source.ServerDay != 2 || dayTwo.ID == dayOne.ID || dayTwo.Source.GrowthRevision != dayOne.Source.GrowthRevision ||
		dayTwo.PresetVersion != dayOne.PresetVersion {
		t.Fatal("the published arena defense did not rebake solely because of opening day")
	}
	for _, id := range []int{pairZhaoBlue, pairLiuBlue} {
		before := deliveryPairUnit(t, dayOne, id)
		after := deliveryPairUnit(t, dayTwo, id)
		checkDeliveryPairStat(t, dayTwo, id, battle.StatFinalDmgDown, .003)
		if after.Stats[battle.StatHP] <= before.Stats[battle.StatHP] ||
			after.Stats[battle.StatATK] != before.Stats[battle.StatATK] ||
			after.Stats[battle.StatDEF] != before.Stats[battle.StatDEF] {
			t.Fatalf("rank-three protector bond applied the wrong personal stats to %d", id)
		}
		t.Logf("bond_001 day2 general=%d HP %.0f→%.0f; personal final damage reduction +0.30%%",
			id, before.Stats[battle.StatHP], after.Stats[battle.StatHP])
	}
	if deliveryPairUnit(t, dayOne, pairObserver).Stats != deliveryPairUnit(t, dayTwo, pairObserver).Stats {
		t.Fatal("the partner relation affected an unrelated observed card")
	}

	grantCard(pairZhaoGold, 3)
	grantCard(pairLiuRed, 2)
	dualZhao := publish("pair-bond-two-zhao", pairZhaoBlue, pairObserver, 1102, 1103, pairZhaoGold, pairLiuBlue)
	checkDeliveryPairStat(t, dualZhao, pairZhaoBlue, battle.StatFinalDmgDown, 0)
	checkDeliveryPairStat(t, dualZhao, pairZhaoGold, battle.StatFinalDmgDown, .003)
	checkDeliveryPairStat(t, dualZhao, pairLiuBlue, battle.StatFinalDmgDown, .003)
	t.Log("two deployed Zhao Yun variants tied at three stars; gold 6202 with greater aptitude alone received the pair contribution, while Liu Bei 3203 kept rank 3")

	lower := publish("pair-bond-red-liu-deployed", slices.Concat([]int{pairZhaoBlue}, fillers, []int{pairLiuRed})...)
	checkDeliveryPairStat(t, lower, pairZhaoBlue, battle.StatFinalDmgDown, .0016)
	checkDeliveryPairStat(t, lower, pairLiuRed, battle.StatFinalDmgDown, .0016)
	grantCard(pairDiao, 1)
	fallbackIDs := slices.Concat([]int{pairZhaoBlue}, fillers, []int{pairDiao})
	fallback := publish("pair-bond-bench-liu", fallbackIDs...)
	checkDeliveryPairStat(t, fallback, pairZhaoBlue, battle.StatFinalDmgDown, .003)
	checkDeliveryPairStat(t, fallback, pairZhaoBlue, battle.StatArmorPen, .004)
	checkDeliveryPairStat(t, fallback, pairDiao, battle.StatArmorPen, .004)
	checkDeliveryPairStat(t, fallback, pairDiao, battle.StatFinalDmgDown, 0)
	checkDeliveryPairStat(t, fallback, pairObserver, battle.StatArmorPen, 0)
	if deliveryPairUnit(t, lower, pairObserver).Stats != deliveryPairUnit(t, fallback, pairObserver).Stats {
		t.Fatal("two simultaneous personal relations changed the unrelated observer")
	}
	t.Log("deployed 2-star red Liu Bei over benched 4-star blue downgraded guard to rank 2 for both members; taking both Liu cards off arena reverted to 4-star owned blue for rank 3 on Zhao Yun")
	t.Log("bond_002 with 1-star Diao Chan coexisted and granted ArmorPen +0.40% solely to Zhao Yun and Diao Chan; unrelated observer unchanged")

	pveIDs := slices.Concat([]int{pairZhaoBlue}, fillers, []int{pairLiuRed})
	pveVersion := saveDeliveryPairBondFormation(t, client, owned(), formation.PVE, "pair-bond-red-liu-pve", pveIDs)
	pvePanel, err := deps.teams.Capture(ctx, card.Role, formation.PVE)
	if err != nil {
		t.Fatal(err)
	}
	checkDeliveryPairStat(t, pvePanel, pairZhaoBlue, battle.StatFinalDmgDown, .0016)
	checkDeliveryPairStat(t, pvePanel, pairLiuRed, battle.StatFinalDmgDown, .0016)
	checkDeliveryPairStat(t, pvePanel, pairZhaoBlue, battle.StatArmorPen, .004)
	if got := mirror(); !reflect.DeepEqual(got, fallback) {
		t.Fatal("moving Liu Bei into the PVE preset silently affected the published arena defense")
	}
	t.Log("PVE separately selected its deployed 2-star red Liu Bei while the arena mirror retained its own rank-three fallback")

	config := readDeliveryDivineConfig[struct {
		Bonds struct {
			Variants  map[string][]int            `json:"subject_variants"`
			Profiles  map[string]map[string][]int `json:"profiles_bp"`
			Relations []struct {
				ID, Name, Kind, Profile string
				Subjects                []string
			}
		}
	}](t, deps.configDir, "hero_growth.json").Bonds
	for i, id := range []string{"bond_001", "bond_002"} {
		pos := slices.IndexFunc(config.Relations, func(row struct {
			ID, Name, Kind, Profile string
			Subjects                []string
		}) bool {
			return row.ID == id
		})
		if pos < 0 || config.Relations[pos].Name != [2]string{"长坂护主", "月下白马"}[i] ||
			config.Relations[pos].Kind != [2]string{"史实", "架空"}[i] ||
			!slices.Contains(config.Relations[pos].Subjects, "赵云") ||
			!slices.Contains(config.Relations[pos].Subjects, [2]string{"刘备", "貂蝉"}[i]) {
			t.Fatalf("known relation %s does not match the exact catalog identity", id)
		}
	}
	if len(config.Relations) != 261 || !slices.Contains(config.Variants["赵云"], pairZhaoGold) ||
		!slices.Contains(config.Variants["刘备"], pairLiuRed) || config.Profiles["护卫"]["FinalDmgDown"][2] != 30 ||
		config.Profiles["奇袭"]["ArmorPen"][0] != 40 {
		t.Fatal("config did not expose exact relation membership and stage effects")
	}
	before := status(pairZhaoBlue)
	bag := client.balances(t)
	personal := inspect(pairZhaoBlue, 27, http.StatusOK, 0)
	if personal.Version != before.Version || personal.Hero == nil || personal.Hero.Stars != 3 || personal.Account == nil ||
		personal.Account.OwnedStars[pairLiuRed] != 2 || personal.Account.OwnedStars[pairLiuBlue] != 4 ||
		personal.Account.OwnedStars[pairZhaoGold] != 3 || personal.Account.OwnedStars[pairDiao] != 1 ||
		len(personal.Changes) != 0 || !maps.Equal(bag, client.balances(t)) {
		t.Fatal("native inspect failed to return actual card stars without mutation")
	}
	t.Logf("inspect module 27 read version=%d and exact owned stars; relation table exposes bond_001 长坂护主 and bond_002 月下白马 with original kind and configured stage values", personal.Version)

	// Verify the existing whole-army collection as an independent control for item 39.
	for _, id := range []int{3202, 3204, 3205, 3206} {
		grantCard(id, 1)
	}
	history := inspect(0, 22, http.StatusOK, 0)
	if history.Account == nil || history.Account.OwnedStars[3206] != 1 ||
		history.Hero != nil || len(history.Changes) != 0 {
		t.Fatal("module 22 did not expose the separate collection inventory")
	}
	chronicles := mirror()
	priorObserver := deliveryPairUnit(t, fallback, pairObserver)
	allArmyObserver := deliveryPairUnit(t, chronicles, pairObserver)
	if math.Abs(allArmyObserver.Stats[battle.StatCritDmg]-priorObserver.Stats[battle.StatCritDmg]-.20) > 1e-9 ||
		allArmyObserver.Stats[battle.StatFinalDmgDown] != priorObserver.Stats[battle.StatFinalDmgDown] ||
		allArmyObserver.Stats[battle.StatArmorPen] != priorObserver.Stats[battle.StatArmorPen] {
		t.Fatal("five tigers did not apply its global CritDmg independently to the unrelated observer")
	}
	t.Log("module 22/collection control: completing Five Tigers off the arena team yielded +20% CritDmg on unrelated 1101; no personal protector or ambush effect leaked")

	client = reloginTutorialRole(t, client, login, card)
	restored := inspect(pairZhaoBlue, 27, http.StatusOK, 0)
	if restored.Account == nil || !maps.Equal(restored.Account.OwnedStars, history.Account.OwnedStars) ||
		!reflect.DeepEqual(mirror(), chronicles) {
		t.Fatal("formal re-login did not recover relation inputs and the same arena snapshot")
	}
	var presets []formation.Preset
	client.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	if !slices.ContainsFunc(presets, func(p formation.Preset) bool { return p.Mode == formation.PVE && p.Version == pveVersion }) {
		t.Fatal("the mode-specific PVE preset version was lost after relogin")
	}
	var stage pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 1, RequestID: "pair-bond-campaign"}).decode(t, http.StatusOK, 0, &stage)
	if stage.Replay == nil || stage.Presentation == nil || stage.Replay.WinnerSide != 0 ||
		!slices.ContainsFunc(stage.Presentation.InitialUnits, func(unit pve.BattleInitialUnit) bool { return unit.Side == 0 && unit.GeneralID == pairLiuRed }) ||
		slices.ContainsFunc(stage.Presentation.InitialUnits, func(unit pve.BattleInitialUnit) bool { return unit.Side == 0 && unit.GeneralID == pairLiuBlue }) {
		t.Fatal("campaign did not use its stored lineup and the selected card")
	}
	t.Logf("native relogin restored exact owned IDs/stars and independent presets; campaign battle reused PVE lineup in %d ticks", stage.Replay.TotalTicks)
}

func saveDeliveryPairBondFormation(t *testing.T, c deliveryRequestClient, owned []formation.OwnedGeneral, mode formation.Mode, key string, ids []int) int64 {
	t.Helper()
	var presets []formation.Preset
	c.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	i := slices.IndexFunc(presets, func(p formation.Preset) bool { return p.Mode == mode })
	if i < 0 {
		t.Fatalf("missing %s preset slot", mode)
	}
	members := make([]formation.Selection, 0, len(ids))
	for slot, id := range ids {
		index := slices.IndexFunc(owned, func(g formation.OwnedGeneral) bool { return g.GeneralID == id })
		if index < 0 {
			t.Fatalf("missing owned general %d", id)
		}
		members = append(members, formation.Selection{Row: (slot + 1) % 3, Col: 3 - slot/3, GeneralInstanceID: owned[index].InstanceID})
	}
	var result formation.WriteResult
	c.post("formation.save", formation.SaveRequest{RequestID: key, Mode: mode, Version: presets[i].Version,
		Draft: formation.Draft{Squads: []formation.Squad{{Members: members, CommanderInstanceID: members[0].GeneralInstanceID}}}}).
		decode(t, http.StatusOK, 0, &result)
	return result.Version
}

func TestPrepareDeliveryUnityPairBonds(t *testing.T) {
	if os.Getenv("SANGUO_TEST_PAIR_BONDS_EXPORT") != "1" {
		t.Skip("set SANGUO_TEST_PAIR_BONDS_EXPORT to export the isolated Unity pair roster")
	}
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PAIR_BONDS_", "http://127.0.0.1:18128", "sanguo_delivery_pair_bonds_test")
	setDeliveryInnateServerDay(t, db, 2)
	client, login, card := createDeliveryRole(t, base, 1001, "uibond")
	seedDeliveryDailyRole(t, db, card.Role, 30, 0, nil)
	deps := newDeliverySeasonDependencies(t, db)
	grantDeliveryDivineRoster(t, db, deps, card.Role, pairZhaoBlue, pairZhaoGold, pairLiuBlue, pairLiuRed, pairDiao)
	ctx := context.Background()
	for _, item := range []struct {
		id, stars int
		fragments int64
	}{{pairZhaoBlue, 3, 120}, {pairZhaoGold, 3, 120}, {pairLiuBlue, 4, 240}, {pairLiuRed, 2, 40}} {
		key := fmt.Sprintf("unity-pair-bond-%d", item.id)
		asset := "general_shard_" + strconv.Itoa(item.id)
		if err := deps.assets.ApplyWithReason(ctx, card.Role, key+"-shards", "delivery.fixture", []inventory.Delta{{Asset: asset, Amount: item.fragments}}); err != nil {
			t.Fatal(err)
		}
		var before growth.GrowthStatus
		client.post("growth.status", map[string]int{"general_id": item.id}).decode(t, http.StatusOK, 0, &before)
		client.post("growth.apply", growth.OperationRequest{GeneralID: item.id, TargetRank: item.stars, ModuleID: 26,
			Action: "upgrade", RequestID: key, ExpectedVersion: before.Version}).decode(t, http.StatusOK, 0, nil)
	}
	updated, err := db.Exec(`UPDATE players SET main_clears=15,main_stage_id=15,ftue_flags=31 WHERE player_id=? AND server_id=? AND origin_server_id=?`,
		card.RoleID, card.ServerID, card.OriginServerID)
	checkFixtureRows(t, updated, err, 1)
	var roster []formation.OwnedGeneral
	client.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &roster)
	ids := []int{pairZhaoBlue, pairLiuRed, pairDiao}
	version := saveDeliveryPairBondFormation(t, client, roster, formation.PVE, "unity-pair-bond-preset", ids)
	client = reloginTutorialRole(t, client, login, card)
	var player account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &player)
	snapshot, err := deps.teams.Capture(ctx, card.Role, formation.PVE)
	if err != nil || snapshot.PresetVersion != version || snapshot.Source.ServerDay != 2 || player.Tutorial.Step != "" {
		t.Fatalf("Unity pair roster did not restore its expected opening date and PVE preset: %v", err)
	}
	checkDeliveryPairStat(t, snapshot, pairZhaoBlue, battle.StatFinalDmgDown, .0016)
	checkDeliveryPairStat(t, snapshot, pairLiuRed, battle.StatFinalDmgDown, .0016)
	checkDeliveryPairStat(t, snapshot, pairDiao, battle.StatArmorPen, .004)
	exportDeliveryWindowsRole(t, "unity-18128-pair-bonds.json", client, login, card, map[string]any{
		"server_day": 2, "pve_general_ids": ids,
		"owned_stars": map[int]int{pairZhaoBlue: 3, pairZhaoGold: 3, pairLiuBlue: 4, pairLiuRed: 2, pairDiao: 1},
		"pve_bonds":   map[string]int{"bond_001": 2, "bond_002": 1},
	})
	t.Logf("Unity pair fixture %d: PVE Zhao Yun 3201, red Liu Bei 5205 and Diao Chan 3403; guard rank 2, ambush rank 1; blue Liu Bei 3203 remains owned at four stars",
		card.RoleID)
}

func deliveryPairUnit(t *testing.T, snapshot formation.Snapshot, id int) battle.SquadUnit {
	t.Helper()
	units, err := snapshot.BattleUnits(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(units, func(unit battle.SquadUnit) bool { return unit.GeneralID == id })
	if i < 0 {
		t.Fatalf("hero %d is missing from snapshot %d", id, snapshot.ID)
	}
	return units[i]
}

func checkDeliveryPairStat(t *testing.T, snapshot formation.Snapshot, id int, stat battle.StatIndex, want float64) {
	t.Helper()
	got := deliveryPairUnit(t, snapshot, id).Stats[stat]
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("day=%d general=%d stat=%d actual=%g expected=%g", snapshot.Source.ServerDay, id, stat, got, want)
	}
}
