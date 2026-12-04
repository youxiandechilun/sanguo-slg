package main

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealFourLuBuFormationAndDuplicateReward(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_FORMATION_DELIVERY_", "http://127.0.0.1:18115", "sanguo_delivery_leaderboard_test")
	player, login, role := createDeliveryRole(t, base, 1001, "lubu")
	want := []int{3401, 4401, 5404, 6401}
	seedDeliveryDailyRole(t, db, role.Role, 190, 0, want)
	player.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "lubu-trial"}).
		decode(t, http.StatusOK, 0, nil)
	before := player.balances(t)
	draw := recruit.DrawRequest{RequestID: "lubu-first-draw", HallID: recruit.NormalHall, DrawCount: 1,
		PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}
	var duplicate, replay recruit.DrawReceipt
	player.post("recruit.draw", draw).decode(t, http.StatusOK, 0, &duplicate)
	player.post("recruit.draw", draw).decode(t, http.StatusOK, 0, &replay)
	after := player.balances(t)
	if len(duplicate.Results) != 1 || duplicate.Results[0].GeneralID != 3401 || duplicate.Results[0].New ||
		duplicate.Results[0].Shards != 100 || after["general_shard_3401"]-before["general_shard_3401"] != 100 ||
		!reflect.DeepEqual(replay, duplicate) {
		t.Fatal("repeated acquisition of the same version did not pay exactly 100 dedicated shards")
	}

	saveDeliveryFormation(t, player, "lubu-four-saved", 4, 6401)
	read := func(client deliveryRequestClient) formation.Preset {
		t.Helper()
		var presets []formation.Preset
		client.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
		at := slices.IndexFunc(presets, func(row formation.Preset) bool { return row.Mode == formation.PVE })
		if at < 0 {
			t.Fatal("campaign formation was not returned")
		}
		return presets[at]
	}
	saved := read(player)
	if len(saved.Draft.Squads) != 1 || len(saved.Draft.Squads[0].Members) != 4 {
		t.Fatal("the four distinct Lu Bu variants did not save together")
	}
	altered := saved.Draft.Squads[0]
	members := slices.Clone(altered.Members)
	reused := members[0]
	reused.Row, reused.Col = 0, 1
	altered.Members = append(members, reused)
	player.post("formation.save", formation.SaveRequest{RequestID: "lubu-duplicate-slot", Mode: formation.PVE,
		Version: saved.Version, Draft: formation.Draft{Squads: []formation.Squad{altered}}}).
		decode(t, http.StatusBadRequest, 2102, nil)
	player = reloginTutorialRole(t, player, login, role)
	if !reflect.DeepEqual(read(player), saved) || player.balances(t)["general_shard_3401"] != after["general_shard_3401"] {
		t.Fatal("relogin lost the four variants or the duplicate shard balance")
	}
	result := clearTutorialCampaignStage(t, player, 1, "")
	if result.Presentation == nil {
		t.Fatal("formation did not produce an authoritative presentation")
	}
	var actual []int
	for _, unit := range result.Presentation.InitialUnits {
		if unit.Side == 0 {
			actual = append(actual, unit.GeneralID)
		}
	}
	slices.Sort(actual)
	if !slices.Equal(actual, want) {
		t.Fatalf("authoritative attackers=%v, want the four distinct variants %v", actual, want)
	}
	t.Logf("four independent Lu Bu cards %v saved, survived relogin and appeared in the authoritative first battle; repeated instance rejected and duplicate card paid 100 shards once", actual)
}
