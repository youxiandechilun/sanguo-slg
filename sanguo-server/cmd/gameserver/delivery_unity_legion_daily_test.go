package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

func TestRealDeliveryUnityLegionDaily(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_LEGION") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_LEGION to run the isolated Unity scenario")
	}
	const realm = "http://127.0.0.1:18090"
	const listen = "127.0.0.1:18098"
	const fixture = "unity-18098-legion-daily.json"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_PROFILE_", realm, "sanguo_delivery_profile_test")
	player, login, card := createDeliveryRole(t, base, 1001, "uilegi")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	deps := newDeliverySeasonDependencies(t, db)
	if err := deps.assets.ApplyWithReason(context.Background(), card.Role, "delivery:unity-legion-daily-balances", "delivery.fixture",
		[]inventory.Delta{{Asset: "gold", Amount: 300}, {Asset: "copper", Amount: 20000}}); err != nil {
		t.Fatal(err)
	}
	saveDeliveryFormation(t, player, "unity-legion-base-lineup", 6, 6401)
	copyDeliveryConflictFormation(t, player, formation.Imperial, 6, "unity-legion-boss-lineup")
	rules, err := imperial.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	at := &deliverySeasonClock{}
	at.set(clock.DayStart(clock.Now()).Add(19*time.Hour + 32*time.Minute))
	mode := imperial.NewService(rules, imperial.NewMySQLRepo(db, deps.ids), deps.teams, deps.accounts, deps.assets,
		deps.mailbox, deps.ids, func() (string, *battle.RuleSet) {
			current := deps.catalog.Battle()
			return current.Version, current.Rules
		}, at.now)
	harness := deps.handler(t, imperial.NewHandler(mode))
	c := player
	c.base = harness.URL
	var league imperial.Legion
	doDeliveryLegionWrite(t, c, imperial.Command{Action: "create", Name: "军团验" + strconv.FormatInt(card.RoleID, 36),
		RequestID: "unity-legion-create"}, &league)
	before := player.balances(t)
	serveDeliveryUnityRealm(t, listen, realm, harness.URL, at, "imperial.command")
	c.base = "http://" + listen
	exportDeliveryWindowsRole(t, fixture, c, login, card, nil)
	runDeliveryUnitySeason(t, c.base, fixture, "LegionDailySettlesFormalSignChestResearchAndBoss", "batch4-legion-daily-formal-retest.xml")
	player = reloginTutorialRole(t, player, login, card)
	after := player.balances(t)
	c = player
	c.base = harness.URL
	var status struct {
		Daily struct {
			Boss *struct {
				Attempts int   `json:"attempts_used"`
				Damage   int64 `json:"damage"`
				Claimed  bool  `json:"participation_claimed"`
			} `json:"boss"`
			Research struct {
				Donated int64 `json:"donated"`
			} `json:"research"`
		} `json:"daily"`
	}
	var reply imperial.Result
	c.post("imperial.command", imperial.Command{Action: "status"}).decode(t, http.StatusOK, 0, &reply)
	if err := json.Unmarshal(reply.Data, &status); err != nil {
		t.Fatalf("decode legion status after relogin: %v", err)
	}
	if after["gold"] != before["gold"]-30 || after["copper"] != before["copper"]-5000 || after["wash_stone"] != before["wash_stone"]+5 ||
		status.Daily.Research.Donated != 5 || status.Daily.Boss == nil || status.Daily.Boss.Attempts != 1 || status.Daily.Boss.Damage <= 0 || !status.Daily.Boss.Claimed {
		t.Fatalf("legion daily after relogin: gold=%d copper=%d wash_stone=%d donated=%d boss=%+v",
			after["gold"]-before["gold"], after["copper"]-before["copper"], after["wash_stone"]-before["wash_stone"],
			status.Daily.Research.Donated, status.Daily.Boss)
	}
	t.Logf("formal legion %d, game time %s: sign charged 30 gold, daily chest +2 wash stone, research 5 points charged 5000 copper, boss damage %d and +3 participation wash stone; single attempt restored",
		league.ID, at.now().Format(time.RFC3339), status.Daily.Boss.Damage)
}
