package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

type tutorialAttemptView struct {
	Reference string `json:"reference"`
	Stage     int    `json:"stage"`
	Loan      bool   `json:"loan"`
	Ignited   bool   `json:"ignited"`
	Active    bool   `json:"active"`
}

type tutorialBattleView struct {
	deliverySettlement
	Trial bool `json:"trial"`
}

// TestRealTutorialToGuidedTenAndAFK creates a unique role and uses only player HTTP
// operations. No levels, inventory, lineups, or stores are seeded.
func TestRealTutorialToGuidedTenAndAFK(t *testing.T) {
	runTutorialToGuidedTenAndAFK(t, "trial")
}

func TestRealSkippedTutorialToGuidedTenAndAFK(t *testing.T) {
	runTutorialToGuidedTenAndAFK(t, "trial_skip")
}

func runTutorialToGuidedTenAndAFK(t *testing.T, trialAction string) deliveryRequestClient {
	t.Helper()
	client := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: deliveryTarget(t).String()}
	completed, _ := progressDeliveryTutorial(t, client, 1001, trialAction)
	return completed
}

func progressDeliveryTutorial(t *testing.T, client deliveryRequestClient, origin int64, trialAction string) (deliveryRequestClient, account.RoleCard) {
	t.Helper()
	client, login, created := createDeliveryRole(t, client, origin, "batch2")
	t.Logf("natural progression: isolated role=%d origin=%d level=%d tutorial entry=%s", created.RoleID, created.OriginServerID, created.Level, trialAction)

	afkStatus := pve.Command{Mode: "afk", Action: "status"}
	client.post("pve.command", afkStatus).decode(t, http.StatusConflict, 43002, nil)
	startAssets := client.balances(t)
	var trialReply pve.Result
	trial := pve.Command{Mode: "campaign", Action: trialAction, RequestID: "tutorial-trial"}
	client.post("pve.command", trial).decode(t, http.StatusOK, 0, &trialReply)
	var trialData tutorialBattleView
	decodeTutorialData(t, trialReply, &trialData)
	if !trialData.Trial || len(trialReply.Rewards) != 0 {
		t.Fatalf("invalid real trial result: outcome=%q presentation=%+v", trialData.Outcome, trialReply.Presentation)
	}
	if trialAction == "trial" {
		if trialReply.Replay == nil || trialReply.Presentation == nil || trialReply.Presentation.SceneType != "trial" ||
			len(trialReply.Presentation.InitialUnits) < 2 || trialReply.Presentation.InitialUnits[0].GeneralID != 6401 ||
			trialReply.Presentation.InitialUnits[1].GeneralID != 6101 {
			t.Fatalf("missing actual trial replay: outcome=%q presentation=%+v", trialData.Outcome, trialReply.Presentation)
		}
		t.Logf("trial result=%s, tick=%d, borrowed generals=6401/6101, replay events=%d", trialData.Outcome, trialReply.Replay.TotalTicks, len(trialReply.Replay.Events))
	} else if trialData.Outcome != "skipped" || trialReply.Replay != nil {
		t.Fatalf("invalid trial skip result: outcome=%q", trialData.Outcome)
	}
	var trialReceipt pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "receipt", Reference: trial.RequestID}).
		decode(t, http.StatusOK, 0, &trialReceipt)
	if !reflect.DeepEqual(trialReply, trialReceipt) || !reflect.DeepEqual(startAssets, client.balances(t)) {
		t.Fatal("trial receipt changed or borrowed trial contents reached inventory")
	}
	var status account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	var owned []formation.OwnedGeneral
	client.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	if status.MainClears != 0 || status.Tutorial.Step != "first_draw" || len(owned) != 0 {
		t.Fatalf("trial progress=%d step=%q owned=%d", status.MainClears, status.Tutorial.Step, len(owned))
	}

	var firstDraw recruit.DrawReceipt
	client.post("recruit.draw", recruit.DrawRequest{
		RequestID: "tutorial-first-draw", HallID: recruit.NormalHall, DrawCount: 1,
		PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle,
	}).decode(t, http.StatusOK, 0, &firstDraw)
	if len(firstDraw.Results) != 1 || firstDraw.Results[0].GeneralID != 3401 || firstDraw.Cost.Amount != 0 {
		t.Fatalf("unexpected free draw: %+v", firstDraw.Results)
	}
	saveTutorialFormation(t, client, "tutorial-single-formation", 1)
	for stage := 1; stage <= 3; stage++ {
		clearTutorialCampaignStage(t, client, stage, "")
		if stage < 3 {
			upgradeTutorialHero(t, client, 3401, 1, stage+1, "")
		}
	}
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.MainClears != 3 || status.Tutorial.Step != "ten_draw" || client.balances(t)["normal_recruit_token"] != 10 {
		t.Fatalf("guided draw prerequisites changed: clears=%d step=%s", status.MainClears, status.Tutorial.Step)
	}

	ten := recruit.DrawRequest{RequestID: "tutorial-guided-ten", HallID: recruit.NormalHall, DrawCount: 10,
		PaymentMethod: recruit.PayToken, TutorialTrigger: recruit.GuidedTen}
	var guided, replayedDraw recruit.DrawReceipt
	client.post("recruit.draw", ten).decode(t, http.StatusOK, 0, &guided)
	client.post("recruit.draw", ten).decode(t, http.StatusOK, 0, &replayedDraw)
	remainingTokens := client.balances(t)["normal_recruit_token"]
	if len(guided.Results) != 10 || guided.Results[9].GeneralID != 3201 || guided.Cost.Asset != "normal_recruit_token" ||
		guided.Cost.Amount != 10 || remainingTokens != 0 || !reflect.DeepEqual(guided, replayedDraw) {
		t.Fatalf("guided draw did not settle exactly once: draws=%d cost=%+v tokens=%d", len(guided.Results), guided.Cost, remainingTokens)
	}
	t.Log("stage 3 granted 10 tokens; guided draw charged them once and returned general 3201 in slot 10")

	count := saveTutorialFormation(t, client, "tutorial-expanded-formation", 6)
	upgradeTutorialHero(t, client, 3201, 1, 2, "")
	upgradeTutorialHero(t, client, 3401, 7, 1, "weapon")
	for stage := 4; stage <= 7; stage++ {
		clearTutorialCampaignStage(t, client, stage, "")
	}
	t.Logf("naturally reached stage 8 with %d deployed heroes", count)
	client.post("pve.command", afkStatus).decode(t, http.StatusConflict, 43002, nil)
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: 8, RequestID: "tutorial-unstarted"}).
		decode(t, http.StatusNotFound, 43004, nil)
	start := pve.Command{Mode: "campaign", Action: "start", Stage: 8, RequestID: "tutorial-fire-start"}
	attempt := readTutorialAttempt(t, client, start)
	if attempt.Reference == "" || attempt.Stage != 8 || !attempt.Active || !attempt.Loan || attempt.Ignited {
		t.Fatalf("invalid first stage 8 attempt: %+v", attempt)
	}
	resume := pve.Command{Mode: "campaign", Action: "resume", Reference: attempt.Reference}
	client = reloginTutorialRole(t, client, login, created)
	if resumed := readTutorialAttempt(t, client, resume); resumed != attempt {
		t.Fatalf("stage 8 attempt changed after sign-in: %+v", resumed)
	}
	ignite := pve.Command{Mode: "campaign", Action: "ignite", Stage: 8, Reference: attempt.Reference, RequestID: "tutorial-fire-ignite"}
	ignited := readTutorialAttempt(t, client, ignite)
	if !ignited.Active || !ignited.Loan || !ignited.Ignited || ignited.Reference != attempt.Reference {
		t.Fatalf("invalid ignited state: %+v", ignited)
	}
	if retried := readTutorialAttempt(t, client, ignite); retried != ignited {
		t.Fatalf("same ignite request changed the attempt: %+v", retried)
	}
	ignite.RequestID = "tutorial-fire-ignite-new"
	client.post("pve.command", ignite).decode(t, http.StatusConflict, 43003, nil)
	client = reloginTutorialRole(t, client, login, created)
	if resumed := readTutorialAttempt(t, client, resume); resumed != ignited {
		t.Fatalf("ignited attempt changed after sign-in: %+v", resumed)
	}
	fight := clearTutorialCampaignStage(t, client, 8, attempt.Reference)
	pulses := 0
	for _, event := range fight.Replay.Events {
		if event.SkillLabel == "上风口火攻" {
			pulses++
		}
	}
	t.Logf("stage 8 snapshot start/resume/ignite/reference fight: reference=%s, fire events=%d", attempt.Reference, pulses)
	if pulses == 0 || client.balances(t)["stratagem_101"] != 0 {
		t.Fatal("ignition was absent from the replay or temporary stratagem reached the inventory")
	}
	client.post("pve.command", resume).decode(t, http.StatusNotFound, 43004, nil)
	client = reloginTutorialRole(t, client, login, created)
	checkTutorialAfk(t, client, afkStatus)
	return client, created
}

func createDeliveryRole(t *testing.T, client deliveryRequestClient, origin int64, prefix string) (deliveryRequestClient, deliveryCredentials, account.RoleCard) {
	t.Helper()
	unique := strconv.FormatInt(time.Now().UnixNano(), 36)
	login := deliveryCredentials{Account: prefix + "_" + unique, Password: "Delivery2_" + unique}
	var auth account.PasswordAuthResult
	client.post("account.register", login).decode(t, http.StatusOK, 0, &auth)
	if len(auth.Servers) == 0 || auth.Servers[0].ID != 1001 {
		t.Fatal("the isolated database must continue to recommend region 1001")
	}
	var created account.RoleCard
	client.post("account.role.create", deliveryCharacter{
		Credential: auth.Credential, OriginID: origin, Nickname: "测" + unique[len(unique)-8:], RequestID: "create",
	}).decode(t, http.StatusOK, 0, &created)
	return selectTutorialRole(t, client, auth.Credential, created), login, created
}

func selectTutorialRole(t *testing.T, c deliveryRequestClient, credential string, role account.RoleCard) deliveryRequestClient {
	t.Helper()
	var selected account.SelectedRole
	c.post("account.role.select", deliveryCharacter{Credential: credential, OriginID: role.OriginServerID}).
		decode(t, http.StatusOK, 0, &selected)
	if selected.Token == "" || selected.Role.RoleID != role.RoleID {
		t.Fatal("role selection failed to restore the test character")
	}
	c.token = selected.Token
	return c
}

func reloginTutorialRole(t *testing.T, c deliveryRequestClient, login deliveryCredentials, role account.RoleCard) deliveryRequestClient {
	t.Helper()
	c.token = ""
	var auth account.PasswordAuthResult
	c.post("account.password_login", login).decode(t, http.StatusOK, 0, &auth)
	return selectTutorialRole(t, c, auth.Credential, role)
}

func saveTutorialFormation(t *testing.T, c deliveryRequestClient, id string, maximum int) int {
	t.Helper()
	return saveDeliveryFormation(t, c, id, maximum, 3401)
}

func saveDeliveryFormation(t *testing.T, c deliveryRequestClient, id string, maximum, commanderGeneral int) int {
	t.Helper()
	var owned []formation.OwnedGeneral
	c.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	slices.SortFunc(owned, func(a, b formation.OwnedGeneral) int { return b.GeneralID - a.GeneralID })
	commander := slices.IndexFunc(owned, func(general formation.OwnedGeneral) bool { return general.GeneralID == commanderGeneral })
	if commander < 0 {
		t.Fatalf("starting general missing or changed: %+v", owned)
	}
	owned[0], owned[commander] = owned[commander], owned[0]
	cells := [6][2]int{{1, 3}, {0, 3}, {2, 3}, {1, 2}, {0, 2}, {2, 2}}
	count := min(len(owned), maximum)
	members := make([]formation.Selection, count)
	for i, general := range owned[:count] {
		members[i] = formation.Selection{Row: cells[i][0], Col: cells[i][1], GeneralInstanceID: general.InstanceID}
	}
	var presets []formation.Preset
	c.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	index := slices.IndexFunc(presets, func(preset formation.Preset) bool { return preset.Mode == formation.PVE })
	if index < 0 {
		t.Fatal("campaign preset slot is absent")
	}
	c.post("formation.save", formation.SaveRequest{RequestID: id, Mode: formation.PVE, Version: presets[index].Version,
		Draft: formation.Draft{Squads: []formation.Squad{{Members: members, CommanderInstanceID: members[0].GeneralInstanceID}}}}).
		decode(t, http.StatusOK, 0, nil)
	return count
}

func clearTutorialCampaignStage(t *testing.T, c deliveryRequestClient, stage int, reference string) pve.Result {
	t.Helper()
	start := c.balances(t)
	var reply pve.Result
	c.post("pve.command", pve.Command{Mode: "campaign", Action: "fight", Stage: stage, Reference: reference,
		RequestID: fmt.Sprintf("tutorial-stage-%d", stage)}).decode(t, http.StatusOK, 0, &reply)
	var settled tutorialBattleView
	decodeTutorialData(t, reply, &settled)
	if reply.Replay == nil {
		t.Fatalf("stage %d missing replay: %+v", stage, settled)
	}
	t.Logf("stage %d outcome=%s best_stars=%d ticks=%d first_clear=%t", stage, settled.Outcome, settled.BestStars, reply.Replay.TotalTicks, settled.FirstClear)
	if settled.Outcome != "win" || !settled.FirstClear || settled.Stage != stage || settled.BestStars < 1 || reply.Replay.WinnerSide != 0 {
		t.Fatalf("natural progression stopped at stage %d: settlement=%+v final_units=%+v", stage, settled, reply.Replay.FinalUnits)
	}
	if after := c.balances(t)["stamina"]; after != start["stamina"] {
		t.Fatalf("first clear %d changed stamina from %d to %d", stage, start["stamina"], after)
	}
	return reply
}

func upgradeTutorialHero(t *testing.T, c deliveryRequestClient, general, module, rank int, slot string) {
	t.Helper()
	var current growth.GrowthStatus
	c.post("growth.status", struct {
		GeneralID int `json:"general_id"`
	}{general}).decode(t, http.StatusOK, 0, &current)
	c.post("growth.apply", growth.OperationRequest{
		RequestID: fmt.Sprintf("tutorial-upgrade-%d-%d-%d-%s", general, module, rank, slot),
		Action:    "upgrade", ModuleID: module, GeneralID: general, Slot: slot,
		ExpectedVersion: current.Version, TargetRank: rank,
	}).decode(t, http.StatusOK, 0, nil)
}

func readTutorialAttempt(t *testing.T, c deliveryRequestClient, command pve.Command) tutorialAttemptView {
	t.Helper()
	var result pve.Result
	c.post("pve.command", command).decode(t, http.StatusOK, 0, &result)
	var data tutorialAttemptView
	decodeTutorialData(t, result, &data)
	return data
}

func decodeTutorialData(t *testing.T, result pve.Result, data any) {
	t.Helper()
	if err := json.Unmarshal(result.Data, data); err != nil {
		t.Fatalf("failed to decode tutorial result: %v", err)
	}
}

func checkTutorialAfk(t *testing.T, c deliveryRequestClient, command pve.Command) {
	t.Helper()
	var statusResult, quickResult, replay pve.Result
	type afkView struct {
		Stage        int   `json:"stage"`
		SecondsLimit int64 `json:"seconds_limit"`
		QuickUsed    int   `json:"quick_used"`
		NextGold     int64 `json:"next_gold"`
	}
	var status afkView
	c.post("pve.command", command).decode(t, http.StatusOK, 0, &statusResult)
	decodeTutorialData(t, statusResult, &status)
	if status.Stage != 8 || status.SecondsLimit != 24*3600 || status.QuickUsed != 0 || status.NextGold != 0 {
		t.Fatalf("unexpected first unlocked AFK status: %+v", status)
	}
	var result struct {
		Seconds   int64 `json:"seconds"`
		Quick     bool  `json:"quick"`
		GoldSpent int64 `json:"gold_spent"`
	}
	before := c.balances(t)
	quick := pve.Command{Mode: "afk", Action: "quick", RequestID: "tutorial-quick-afk"}
	c.post("pve.command", quick).decode(t, http.StatusOK, 0, &quickResult)
	decodeTutorialData(t, quickResult, &result)
	c.post("pve.command", quick).decode(t, http.StatusOK, 0, &replay)
	after := c.balances(t)
	if !result.Quick || result.Seconds != 2*3600 || result.GoldSpent != 0 || after["gold"] != before["gold"] ||
		len(quickResult.Rewards) < 2 || !reflect.DeepEqual(quickResult, replay) {
		t.Fatalf("first AFK income did not settle once for free: %+v, rewards=%+v", result, quickResult.Rewards)
	}
	for _, grant := range quickResult.Rewards {
		if grant.Amount <= 0 || before[grant.Asset]+grant.Amount != after[grant.Asset] {
			t.Fatalf("AFK asset did not settle once: %+v", grant)
		}
	}
	c.post("pve.command", command).decode(t, http.StatusOK, 0, &statusResult)
	decodeTutorialData(t, statusResult, &status)
	if status.QuickUsed != 1 {
		t.Fatalf("quick usage after replay=%d", status.QuickUsed)
	}
	t.Logf("AFK opened after stage 8; one free 7200-second payout granted %+v", quickResult.Rewards)
}
