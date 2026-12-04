package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

type deliveryCredentials struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}

type deliveryCharacter struct {
	Credential string `json:"credential"`
	OriginID   int64  `json:"origin_server_id"`
	Nickname   string `json:"nickname,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
}

type deliveryStage struct {
	ID       int  `json:"id"`
	Stars    int  `json:"stars"`
	CanEnter bool `json:"can_enter"`
}

type deliverySettlement struct {
	Stage      int    `json:"stage"`
	Outcome    string `json:"outcome"`
	BestStars  int    `json:"best_stars"`
	Experience int64  `json:"account_exp"`
	FirstClear bool   `json:"first_clear"`
}

type deliveryRequestClient struct {
	client  *http.Client
	base    string
	token   string
	observe func(string, time.Duration)
}

type deliveryEnvelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type deliveryResponse struct {
	deliveryEnvelope
	path   string
	status int
	err    error
}

// Run against a gameserver configured with the dedicated delivery test database and Redis.
// This test creates a unique account and leaves the role available for ledger inspection.
func TestRealFirstCampaign(t *testing.T) {
	runRealFirstCampaign(t, deliveryTarget(t), nil)
}

func deliveryTarget(t *testing.T) *url.URL {
	t.Helper()
	target := os.Getenv("SANGUO_TEST_DELIVERY_GAME_URL")
	if target == "" {
		t.Skip("set SANGUO_TEST_DELIVERY_GAME_URL for the isolated gameserver")
	}
	upstream, err := url.Parse(target)
	if err != nil || upstream.Scheme != "http" || !net.ParseIP(upstream.Hostname()).IsLoopback() ||
		upstream.Port() != "18080" || upstream.Path != "" || upstream.RawQuery != "" || upstream.User != nil {
		t.Fatal("isolated gameserver URL must be http://127.0.0.1:18080 or http://[::1]:18080")
	}
	return upstream
}

func runRealFirstCampaign(t *testing.T, upstream *url.URL, observe func(string, time.Duration)) {
	t.Helper()
	httpClient := &http.Client{Timeout: 15 * time.Second}
	client := deliveryRequestClient{client: httpClient, base: upstream.String(), observe: observe}
	client.do(http.MethodGet, "/readyz", nil).decode(t, http.StatusOK, 0, nil)

	unique := strconv.FormatInt(time.Now().UnixNano(), 36)
	login := deliveryCredentials{Account: "batch1_" + unique, Password: "Delivery1_" + unique}
	var auth account.PasswordAuthResult
	client.post("account.register", login).decode(t, http.StatusOK, 0, &auth)
	region := slices.IndexFunc(auth.Servers, func(server account.Server) bool {
		return server.ID == 1001 && (server.Status == account.ServerOpen || server.Status == account.ServerRecommended)
	})
	if region < 0 || auth.Credential == "" || len(auth.Roles) != 0 {
		t.Fatal("registration did not return the seeded open region and an empty role list")
	}
	selection := deliveryCharacter{Credential: auth.Credential, OriginID: auth.Servers[region].ID}
	creation := selection
	creation.Nickname, creation.RequestID = "验"+unique[len(unique)-8:], "create"
	var created account.RoleCard
	client.post("account.role.create", creation).decode(t, http.StatusOK, 0, &created)
	if created.RoleID <= 0 || created.Level != 1 {
		t.Fatalf("new character id=%d level=%d", created.RoleID, created.Level)
	}
	client.token = auth.Credential
	client.post("account.status", struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	client.token = ""
	var selected account.SelectedRole
	client.post("account.role.select", selection).decode(t, http.StatusOK, 0, &selected)
	if selected.Role != created || selected.Token == "" || !selected.ExpiresAt.After(time.Now()) {
		t.Fatal("role selection did not issue a valid session for the created character")
	}
	client.token = selected.Token
	t.Logf("registered isolated role %d on %d", created.RoleID, created.OriginServerID)

	var home account.Status
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &home)
	var redPoints liveops.RedPointStatus
	client.post("liveops.redpoints.status", struct{}{}).decode(t, http.StatusOK, 0, &redPoints)
	start := client.balances(t)
	if home.RoleCard != created || len(home.Home) != 8 || len(redPoints.Groups) == 0 || home.Tutorial.Step != "trial" ||
		start["stamina"] != 120 || start["copper"] != 15000 || start["expbook"] != 6000 {
		t.Fatalf("invalid starting city: buildings=%d red point groups=%d stamina=%d copper=%d expbook=%d",
			len(home.Home), len(redPoints.Groups), start["stamina"], start["copper"], start["expbook"])
	}
	t.Logf("main city: %d buildings and %d red point groups; starting assets read from inventory.list", len(home.Home), len(redPoints.Groups))
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "trial-skip"}).decode(t, http.StatusOK, 0, nil)
	var draw recruit.DrawReceipt
	client.post("recruit.draw", recruit.DrawRequest{
		RequestID: "draw", HallID: recruit.NormalHall, DrawCount: 1, PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle,
	}).decode(t, http.StatusOK, 0, &draw)
	var owned []formation.OwnedGeneral
	client.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	if len(draw.Results) != 1 || draw.Results[0].GeneralID != 3401 || len(owned) != 1 ||
		owned[0].InstanceID <= 0 || owned[0].GeneralID != draw.Results[0].GeneralID || draw.Cost.Amount != 0 {
		t.Fatal("tutorial draw did not grant the expected owned hero")
	}
	hero := owned[0]
	statusInput := struct {
		GeneralID int `json:"general_id"`
	}{hero.GeneralID}
	var heroStatus growth.GrowthStatus
	client.post("growth.status", statusInput).decode(t, http.StatusOK, 0, &heroStatus)
	levelUp := growth.OperationRequest{
		RequestID: "level-2", Action: "upgrade", ModuleID: 1, GeneralID: hero.GeneralID,
		ExpectedVersion: heroStatus.Version, TargetRank: 2,
	}
	if heroStatus.State.Hero == nil || heroStatus.State.Hero.Level != 1 {
		t.Fatal("the initial growth level is missing or is not 1")
	}
	client.post("growth.apply", levelUp).decode(t, http.StatusBadRequest, 42001, nil)
	fight := pve.Command{Mode: "campaign", Action: "fight", Stage: 1, RequestID: "first-fight"}
	client.post("pve.command", fight).decode(t, http.StatusConflict, 43002, nil)
	if after := client.balances(t); !reflect.DeepEqual(after, start) {
		t.Fatalf("the rejected operations mutated the starting balances: %v", after)
	}
	if first, next := client.stage(t, 1), client.stage(t, 2); !first.CanEnter || first.Stars != 0 || next.CanEnter {
		t.Fatalf("invalid starting campaign: first=%+v next=%+v", first, next)
	}

	var presets []formation.Preset
	client.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	preset := slices.IndexFunc(presets, func(item formation.Preset) bool { return item.Mode == formation.PVE })
	if preset < 0 || presets[preset].Version != 0 {
		t.Fatal("new character is missing the empty PVE formation")
	}
	save := formation.SaveRequest{RequestID: "formation", Mode: formation.PVE, Version: presets[preset].Version,
		Draft: formation.Draft{Squads: []formation.Squad{{
			CommanderInstanceID: hero.InstanceID,
			Members:             []formation.Selection{{Row: 1, Col: 3, GeneralInstanceID: hero.InstanceID}},
		}}},
	}
	var saved formation.WriteResult
	client.post("formation.save", save).decode(t, http.StatusOK, 0, &saved)
	if saved.Version <= 0 {
		t.Fatal("formation was not persisted")
	}
	replies := make(chan deliveryResponse, 2)
	for range 2 {
		go func() { replies <- client.post("pve.command", fight) }()
	}
	settlement, duplicate := <-replies, <-replies
	var result pve.Result
	settlement.decode(t, http.StatusOK, 0, &result)
	verdict := deliveryBattle(t, result, hero)
	t.Logf("first clear: stars=%d, ticks=%d, battle events=%d, config=%s", verdict.BestStars,
		result.Replay.TotalTicks, len(result.Replay.Events), result.Presentation.ConfigVersion)
	var duplicateResult pve.Result
	duplicate.decode(t, http.StatusOK, 0, &duplicateResult)
	deliverySameBattle(t, result, duplicateResult)
	fight.Stage = 2
	client.post("pve.command", fight).decode(t, http.StatusConflict, 43003, nil)

	rewarded := client.balances(t)
	expected := map[string]int64{"copper": 580, "expbook": 120}
	if len(result.Rewards) != len(expected) || rewarded["stamina"] != start["stamina"] {
		t.Fatal("unexpected number of first-clear rewards or stamina changed")
	}
	for _, grant := range result.Rewards {
		if grant.Amount != expected[grant.Asset] || rewarded[grant.Asset] != start[grant.Asset]+grant.Amount {
			t.Fatalf("reward %s=%d did not reach the balance exactly once", grant.Asset, grant.Amount)
		}
	}
	client.post("growth.status", statusInput).decode(t, http.StatusOK, 0, &heroStatus)
	levelUp.ExpectedVersion = heroStatus.Version
	var upgraded, upgradeReplay growth.OperationResult
	client.post("growth.apply", levelUp).decode(t, http.StatusOK, 0, &upgraded)
	client.post("growth.apply", levelUp).decode(t, http.StatusOK, 0, &upgradeReplay)
	if upgraded.Hero == nil || upgraded.Hero.Level != 2 || upgraded.Version <= heroStatus.Version || !reflect.DeepEqual(upgraded, upgradeReplay) {
		t.Fatal("hero level increase or growth replay did not persist")
	}
	afterUpgrade := client.balances(t)
	if afterUpgrade["expbook"] != rewarded["expbook"]-150 || afterUpgrade["copper"] != rewarded["copper"]-800 {
		t.Fatal("growth did not charge the expected costs exactly once")
	}
	t.Logf("growth: hero Lv.%d, version=%d, expbook=%d, copper=%d", upgraded.Hero.Level, upgraded.Version,
		afterUpgrade["expbook"], afterUpgrade["copper"])

	previousToken := client.token
	client.token = ""
	client.post("account.password_login", login).decode(t, http.StatusOK, 0, &auth)
	if len(auth.Roles) != 1 || auth.Roles[0].RoleID != created.RoleID || auth.Roles[0].Level < 2 {
		t.Fatal("password re-login did not recover the leveled role")
	}
	selection.Credential = auth.Credential
	client.post("account.role.select", selection).decode(t, http.StatusOK, 0, &selected)
	if selected.Token == "" || selected.Token == previousToken || selected.Role.RoleID != created.RoleID {
		t.Fatal("role selection after sign-in did not issue a fresh session")
	}
	superseded := client
	superseded.token, superseded.observe = previousToken, nil
	superseded.post("account.status", struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	client.token = selected.Token
	client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &home)
	client.post("growth.status", statusInput).decode(t, http.StatusOK, 0, &heroStatus)
	client.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	if home.MainClears != 1 || home.Stamina != start["stamina"] || heroStatus.State.Hero == nil ||
		heroStatus.State.Hero.Level != 2 || heroStatus.Version != upgraded.Version ||
		presets[preset].Version != saved.Version || !reflect.DeepEqual(client.balances(t), afterUpgrade) {
		t.Fatal("re-login did not restore stage, balances, formation and hero state")
	}
	if first, next := client.stage(t, 1), client.stage(t, 2); first.Stars < 1 || !next.CanEnter {
		t.Fatalf("campaign after re-login: first=%+v next=%+v", first, next)
	}
	var recovered pve.Result
	client.post("pve.command", pve.Command{Mode: "campaign", Action: "receipt", Reference: fight.RequestID}).decode(t, http.StatusOK, 0, &recovered)
	deliverySameBattle(t, result, recovered)
	deliveryStream(t, upstream, client, created, unique)
	if observe != nil {
		for range 8 {
			client.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, nil)
			client.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, nil)
			client.post("liveops.redpoints.status", struct{}{}).decode(t, http.StatusOK, 0, nil)
			client.stage(t, 1)
		}
	}
	t.Log("re-login recovered the role, formation, hero level, assets, campaign stars and the original battle receipt")
}

func deliveryBattle(t *testing.T, result pve.Result, hero formation.OwnedGeneral) deliverySettlement {
	t.Helper()
	var settlement deliverySettlement
	err := json.Unmarshal(result.Data, &settlement)
	if err != nil || settlement.Outcome != "win" || settlement.Stage != 1 || !settlement.FirstClear ||
		settlement.BestStars < 1 || settlement.Experience != 460 || result.Replay == nil ||
		result.Replay.WinnerSide != 0 || result.Replay.TickRateHz != 10 || len(result.Replay.Events) == 0 {
		t.Fatalf("expected a first-clear victory with replay, got %+v, decode=%v", settlement, err)
	}
	view := result.Presentation
	if view == nil || view.SceneType != "pve_main" || view.Terrain != "forest" || view.ConfigVersion == "" ||
		len(view.InitialUnits) < 2 || view.InitialUnits[0].GeneralID != hero.GeneralID ||
		view.InitialUnits[0].UnitID != "g"+strconv.FormatInt(hero.InstanceID, 10) ||
		view.InitialUnits[0].Side != 0 || view.InitialUnits[0].Row != 1 || view.InitialUnits[0].Col != 3 || view.InitialUnits[1].Side != 1 {
		t.Fatalf("missing or incorrect initial unit placement: %+v", view)
	}
	return settlement
}

func deliverySameBattle(t *testing.T, first, second pve.Result) {
	t.Helper()
	var firstData, secondData deliverySettlement
	if err := json.Unmarshal(first.Data, &firstData); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.Data, &secondData); err != nil {
		t.Fatal(err)
	}
	if firstData != secondData || !slices.Equal(first.Rewards, second.Rewards) ||
		!reflect.DeepEqual(first.Replay, second.Replay) || !reflect.DeepEqual(first.Presentation, second.Presentation) {
		t.Fatal("battle receipt changed on retry or re-login")
	}
}

func (c deliveryRequestClient) balances(t *testing.T) map[string]int64 {
	t.Helper()
	var bag inventory.Bag
	c.post("inventory.list", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	balances := make(map[string]int64, len(bag.Balances))
	for _, balance := range bag.Balances {
		balances[balance.Asset] = balance.Amount
	}
	return balances
}

func (c deliveryRequestClient) stage(t *testing.T, id int) deliveryStage {
	t.Helper()
	var response pve.Result
	c.post("pve.command", pve.Command{Mode: "campaign", Action: "list", Stage: id}).decode(t, http.StatusOK, 0, &response)
	var stages []deliveryStage
	if err := json.Unmarshal(response.Data, &stages); err != nil || len(stages) != 1 || stages[0].ID != id {
		t.Fatalf("stage %d returned an unexpected list, decode=%v", id, err)
	}
	return stages[0]
}

func (c deliveryRequestClient) post(route string, body any) deliveryResponse {
	return c.do(http.MethodPost, "/api/game/v1/"+route, body)
}

func (c deliveryRequestClient) do(method, path string, body any) (out deliveryResponse) {
	out.path = path
	if c.observe != nil {
		label := method + " " + path
		switch command := body.(type) {
		case pve.Command:
			label += " " + command.Mode + "/" + command.Action
		case liveops.ChatCommand:
			label += " " + command.Action
		}
		started := time.Now()
		defer func() { c.observe(label+" "+strconv.Itoa(out.status), time.Since(started)) }()
	}
	payload, err := json.Marshal(body)
	if err != nil {
		out.err = err
		return
	}
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		out.err = err
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.client.Do(req)
	if err != nil {
		out.err = err
		return
	}
	out.status = res.StatusCode
	err = json.NewDecoder(res.Body).Decode(&out.deliveryEnvelope)
	closeErr := res.Body.Close()
	if err != nil {
		out.err = err
	} else {
		out.err = closeErr
	}
	return
}

func (r deliveryResponse) decode(t *testing.T, status, code int, data any) {
	t.Helper()
	if r.err != nil || r.status != status || r.Code != code {
		t.Fatalf("%s HTTP status=%d (want %d), code=%d (want %d), msg=%q, error=%v", r.path, r.status, status, r.Code, code, r.Msg, r.err)
	}
	if data != nil {
		if err := json.Unmarshal(r.Data, data); err != nil {
			t.Fatal(err)
		}
	}
}
