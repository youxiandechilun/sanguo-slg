package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/sheji"
)

func openDeliveryConflictRealm(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	return openDeliveryBatchRealm(t, 4)
}

func openDeliveryBatchRealm(t *testing.T, batch int) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	return openDeliveryIsolatedRealm(t, fmt.Sprintf("SANGUO_TEST_BATCH%d_", batch),
		fmt.Sprintf("http://127.0.0.1:%d", 18080+batch), fmt.Sprintf("sanguo_delivery_batch%d_test", batch))
}

func openDeliveryIsolatedRealm(t *testing.T, env, target, schema string) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	url := os.Getenv(env + "GAME_URL")
	dsn := os.Getenv(env + "MYSQL_DSN")
	if url == "" || dsn == "" {
		t.Skipf("set %sGAME_URL and %sMYSQL_DSN for the isolated candidate", env, env)
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil || parsed.Addr != "127.0.0.1:3306" || parsed.Net != "tcp" || parsed.DBName != schema || url != target {
		t.Fatalf("this test requires isolated HTTP target %s and schema %s", target, schema)
	}
	cfg := &config.Config{MySQLDSN: dsn}
	if err := configureGameDatabase(cfg); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("mysql", cfg.MySQLDSN)
	if err != nil {
		t.Fatalf("could not open the fixture database %s", schema)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var actualSchema string
	if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&actualSchema); err != nil || actualSchema != schema {
		t.Fatalf("fixture database identity: schema=%q error=%v", actualSchema, err)
	}
	c := deliveryRequestClient{base: target, client: &http.Client{Timeout: 15 * time.Second}}
	var ready struct{ Ready bool }
	c.do(http.MethodGet, "/readyz", nil).decode(t, http.StatusOK, 0, &ready)
	if !ready.Ready {
		t.Fatal("isolated gameserver is not ready")
	}
	t.Logf("true realm 1001 HTTP %s, MySQL %s, wall clock %s", target, actualSchema, clock.Now().Format(time.RFC3339Nano))
	return c, db
}

func TestRealBatch4ShejiConquestAndDefense(t *testing.T) {
	base, db := openDeliveryConflictRealm(t)
	first, firstLogin, firstCard := createDeliveryRole(t, base, 1001, "shejia")
	second, secondLogin, secondCard := createDeliveryRole(t, base, 1001, "shejib")
	for _, fixture := range []struct {
		client deliveryRequestClient
		role   model.Role
	}{{first, firstCard.Role}, {second, secondCard.Role}} {
		seedDeliveryDailyRole(t, db, fixture.role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
		saveDeliveryFormation(t, fixture.client, "sheji-fixture-lineup", 6, 6401)
		copyDeliveryConflictFormation(t, fixture.client, formation.Sheji, 6, "sheji-defense-setup")
	}
	var listed sheji.Result
	first.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &listed)
	index := slices.IndexFunc(listed.Cities, func(city sheji.CityView) bool { return city.Owner == nil && city.Tier == "normal" })
	if len(listed.Cities) != 100 || index < 0 {
		t.Fatalf("sheji listing count=%d neutral normal city index=%d", len(listed.Cities), index)
	}
	target := listed.Cities[index]
	attack := sheji.Command{Action: "challenge", City: target.ID, Version: &target.Version, RequestID: "sheji-concurrent"}
	start := make(chan struct{})
	results := make(chan deliveryResponse, 2)
	for _, c := range []deliveryRequestClient{first, second} {
		go func() {
			<-start
			results <- c.post("sheji.command", attack)
		}()
	}
	close(start)
	var winner sheji.Result
	wins, conflicts := 0, 0
	for i := 0; i < 2; i++ {
		reply := <-results
		t.Logf("sheji same-version concurrent challenge city=%d: HTTP %d/%d", target.ID, reply.status, reply.Code)
		if reply.status == http.StatusConflict {
			reply.decode(t, http.StatusConflict, 47004, nil)
			conflicts++
		} else {
			reply.decode(t, http.StatusOK, 0, &winner)
			if winner.Outcome == "win" {
				wins++
			}
		}
	}
	if wins != 1 || conflicts != 1 || winner.City == nil || winner.City.Owner == nil || winner.Replay == nil ||
		winner.Replay.WinnerSide != 0 || winner.City.ShieldUntil == nil || winner.Orders == nil || winner.OrdersSpent != 0 {
		t.Fatalf("expected one victory with the free first normal capture and one version conflict: wins=%d conflicts=%d result=%+v", wins, conflicts, winner)
	}
	owner, ownerLogin, ownerCard, other := first, firstLogin, firstCard, second
	if *winner.City.Owner == secondCard.Role {
		owner, ownerLogin, ownerCard, other = second, secondLogin, secondCard, first
	}
	if *winner.City.Owner != ownerCard.Role || winner.City.Version == target.Version || !winner.Orders.FreeNormalUsed || winner.Orders.Quantity != 6 {
		t.Fatalf("capture owner, version, or free attempt not persisted: %+v", winner)
	}
	t.Logf("sheji occupation role=%d city=%d shield=%s orders=%d spent=%d battle ticks=%d", ownerCard.Role.RoleID,
		target.ID, winner.City.ShieldUntil.Format(time.RFC3339), winner.Orders.Quantity, winner.OrdersSpent, winner.Replay.TotalTicks)
	var receipt sheji.Result
	owner.post("sheji.command", attack).decode(t, http.StatusOK, 0, &receipt)
	if !reflect.DeepEqual(winner, receipt) {
		t.Fatal("capture retry did not return the stored victory")
	}
	shield := sheji.Command{Action: "challenge", City: target.ID, Version: &winner.City.Version, RequestID: "sheji-shielded"}
	other.post("sheji.command", shield).decode(t, http.StatusConflict, 47005, nil)
	t.Log("sheji challenge during active shield, using the current version: HTTP 409/47005")

	version := copyDeliveryConflictFormation(t, owner, formation.Sheji, 4, "sheji-defense-replacement")
	defend := sheji.Command{Action: "defend", City: target.ID, Version: &winner.City.Version, RequestID: "sheji-defend"}
	var changed, retry sheji.Result
	owner.post("sheji.command", defend).decode(t, http.StatusOK, 0, &changed)
	owner.post("sheji.command", defend).decode(t, http.StatusOK, 0, &retry)
	if changed.Outcome != "defend" || changed.City == nil || changed.City.ShieldUntil == nil ||
		!changed.City.ShieldUntil.Equal(*winner.City.ShieldUntil) || changed.City.Version == winner.City.Version ||
		changed.City.DefensePower == winner.City.DefensePower || !reflect.DeepEqual(retry, changed) {
		t.Fatalf("sheji defense did not refresh definition while preserving the shield: %+v", changed)
	}
	var actualOwner, actualVersion, savedFormation int64
	err := db.QueryRow(`SELECT owner_player_id,revision,JSON_UNQUOTE(JSON_EXTRACT(defense_json,'$.preset_version'))
		FROM sheji_cities WHERE server_id=1001 AND city_id=?`, target.ID).Scan(&actualOwner, &actualVersion, &savedFormation)
	if err != nil || actualOwner != ownerCard.Role.RoleID || actualVersion != changed.City.Version || savedFormation != version {
		t.Fatalf("MySQL defense snapshot owner=%d city revision=%d formation=%d: %v", actualOwner, actualVersion, savedFormation, err)
	}
	t.Logf("sheji defend HTTP 200/0 with identical retry; MySQL preset=%d, power changed %d→%d, shield cutoff unchanged",
		savedFormation, winner.City.DefensePower, changed.City.DefensePower)

	deadline := time.Now().Add(8 * time.Second)
	for {
		var preview sheji.Result
		owner.post("sheji.command", sheji.Command{Action: "status"}).decode(t, http.StatusOK, 0, &preview)
		if len(preview.Rewards) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no natural income accrued within eight seconds")
		}
		time.Sleep(200 * time.Millisecond)
	}
	before := owner.balances(t)
	claim := sheji.Command{Action: "claim", City: target.ID, Version: &changed.City.Version, RequestID: "sheji-claim"}
	var payout sheji.Result
	retry = sheji.Result{}
	owner.post("sheji.command", claim).decode(t, http.StatusOK, 0, &payout)
	owner.post("sheji.command", claim).decode(t, http.StatusOK, 0, &retry)
	if payout.Outcome != "claim" || len(payout.Rewards) == 0 || !reflect.DeepEqual(retry, payout) {
		t.Fatalf("sheji natural income or duplicate claim failed: %+v", payout)
	}
	owner = reloginTutorialRole(t, owner, ownerLogin, ownerCard)
	verifyDeliverySpecialGrants(t, before, owner.balances(t), payout.Rewards)
	var load sheji.Result
	owner.post("sheji.command", sheji.Command{Action: "receipt", RequestID: claim.RequestID}).decode(t, http.StatusOK, 0, &load)
	if !reflect.DeepEqual(payout, load) {
		t.Fatal("income receipt changed after logging in again")
	}
	load = sheji.Result{}
	owner.post("sheji.command", sheji.Command{Action: "status"}).decode(t, http.StatusOK, 0, &load)
	if load.City == nil || load.City.Owner == nil || *load.City.Owner != ownerCard.Role || load.City.Version != changed.City.Version {
		t.Fatalf("city ownership or defense version was lost after relogin: %+v", load.City)
	}
	t.Logf("sheji natural claim HTTP 200/0: rewards=%+v credited once; ownership, defense revision and receipt restored after relogin", payout.Rewards)
}

func copyDeliveryConflictFormation(t *testing.T, c deliveryRequestClient, mode formation.Mode, count int, key string) int64 {
	t.Helper()
	var presets []formation.Preset
	c.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	source := slices.IndexFunc(presets, func(p formation.Preset) bool { return p.Mode == formation.PVE })
	dest := slices.IndexFunc(presets, func(p formation.Preset) bool { return p.Mode == mode })
	if source < 0 || dest < 0 || len(presets[source].Draft.Squads) != 1 || len(presets[source].Draft.Squads[0].Members) < count {
		t.Fatalf("expected %d saved PVE members and a %s preset", count, mode)
	}
	squad := presets[source].Draft.Squads[0]
	squad.Members = squad.Members[:count]
	var saved formation.WriteResult
	c.post("formation.save", formation.SaveRequest{
		RequestID: key, Mode: mode, Version: presets[dest].Version, Draft: formation.Draft{Squads: []formation.Squad{squad}},
	}).decode(t, http.StatusOK, 0, &saved)
	return saved.Version
}

type deliveryLegionView struct {
	Legion  imperial.Legion   `json:"legion"`
	Members []imperial.Member `json:"members"`
	Self    struct {
		Office      int   `json:"office"`
		Application int64 `json:"application_legion_id,string"`
	} `json:"self"`
	Daily struct {
		CheckIn struct {
			Signed   bool `json:"signed"`
			Progress int  `json:"progress"`
		} `json:"checkin"`
		Research struct {
			Donated  int64                             `json:"donated"`
			Branches map[string]deliveryLegionResearch `json:"branches"`
		} `json:"research"`
	} `json:"daily"`
}

type deliveryLegionResearch struct {
	Level int
	Extra int64
}

func TestRealBatch4LegionMembershipAndDaily(t *testing.T) {
	base, db := openDeliveryConflictRealm(t)
	leader, leaderLogin, leaderCard := createDeliveryRole(t, base, 1001, "clanlea")
	member, memberLogin, memberCard := createDeliveryRole(t, base, 1001, "clanmem")
	assets, _ := openDeliverySpecialAssets(t, db)
	for _, role := range []model.Role{leaderCard.Role, memberCard.Role} {
		seedDeliveryDailyRole(t, db, role, 190, 2, []int{6401})
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		err := assets.ApplyWithReason(ctx, role, "delivery:legion-seed-copper", "delivery.fixture", []inventory.Delta{{Asset: "copper", Amount: 30000}})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
	startGold := leader.balances(t)["gold"]
	makeClan := imperial.Command{Action: "create", RequestID: "legion-create", Name: "验收" + strconv.FormatInt(leaderCard.Role.RoleID, 36)}
	var clan imperial.Legion
	doDeliveryLegionWrite(t, leader, makeClan, &clan)
	if clan.ID <= 0 || clan.Leader != leaderCard.Role.RoleID || clan.Capacity != 8 || leader.balances(t)["gold"] != startGold-200 {
		t.Fatalf("VIP2 legion create did not debit 200 gold once: %+v", clan)
	}
	approveEarly := imperial.Command{Action: "approve", Target: memberCard.Role.RoleID, RequestID: "legion-unapplied"}
	leader.post("imperial.command", approveEarly).decode(t, http.StatusForbidden, 40385, nil)
	apply := imperial.Command{Action: "apply", Legion: clan.ID, RequestID: "legion-apply"}
	var application struct {
		Legion int64 `json:"application"`
	}
	doDeliveryLegionWrite(t, member, apply, &application)
	if application.Legion != clan.ID {
		t.Fatalf("pending application was not saved: %+v", application)
	}
	member = reloginTutorialRole(t, member, memberLogin, memberCard)
	if status := readDeliveryLegionStatus(t, member); status.Self.Application != clan.ID || status.Self.Office != 0 {
		t.Fatalf("applicant state after login=%+v", status.Self)
	}
	type applicantsPage struct {
		Applications []imperial.LegionApplication `json:"applications"`
		NextAfterID  int64                        `json:"next_after_id,string"`
	}
	var pending imperial.Result
	leader.post("imperial.command", imperial.Command{Action: "applications"}).decode(t, http.StatusOK, 0, &pending)
	var applicants applicantsPage
	if err := json.Unmarshal(pending.Data, &applicants); err != nil ||
		len(applicants.Applications) != 1 || applicants.Applications[0].RoleID != memberCard.Role.RoleID || applicants.NextAfterID != 0 {
		t.Fatalf("leader's MySQL-backed pending applications=%+v: %v", applicants, err)
	}
	leader.post("imperial.command", imperial.Command{Action: "applications", Target: memberCard.Role.RoleID}).decode(t, http.StatusOK, 0, &pending)
	if err := json.Unmarshal(pending.Data, &applicants); err != nil || len(applicants.Applications) != 0 {
		t.Fatalf("applications cursor did not advance beyond the pending role: %+v error=%v", applicants, err)
	}
	approve := imperial.Command{Action: "approve", Target: memberCard.Role.RoleID, RequestID: "legion-approve"}
	var joined imperial.Legion
	doDeliveryLegionWrite(t, leader, approve, &joined)
	if joined.ID != clan.ID {
		t.Fatalf("approved applicant joined unexpected legion: %+v", joined)
	}
	verifyDeliveryLegion(t, leader, clan.ID, leaderCard.Role, memberCard.Role)
	verifyDeliveryLegion(t, member, clan.ID, leaderCard.Role, memberCard.Role)
	member.post("imperial.command", imperial.Command{Action: "applications"}).decode(t, http.StatusForbidden, 40385, nil)
	leader.post("imperial.command", imperial.Command{Action: "applications"}).decode(t, http.StatusOK, 0, &pending)
	if err := json.Unmarshal(pending.Data, &applicants); err != nil || len(applicants.Applications) != 0 {
		t.Fatalf("approval did not clear the application: %+v error=%v", applicants, err)
	}
	t.Log("legion application read HTTP 200/0 restored after applicant relogin, exact ID cursor and approval hide the row, members receive HTTP 403/40385")
	t.Logf("legion=%d: create, apply and approve all HTTP 200/0 with identical retries; roles %d and %d, premature approval HTTP 403/40385",
		clan.ID, leaderCard.Role.RoleID, memberCard.Role.RoleID)
	if os.Getenv("SANGUO_TEST_BATCH4_EXPORT_CHAT") == "1" {
		saveDeliveryChatLogins(t, clan.ID, leaderLogin, leaderCard, memberLogin, memberCard)
	}

	leaderBefore, memberBefore := leader.balances(t), member.balances(t)
	sign := imperial.Command{Action: "checkin", Index: 1, RequestID: "legion-sign-copper"}
	var progress int
	doDeliveryLegionWrite(t, leader, sign, &progress)
	if progress != 10 {
		t.Fatalf("copper checkin progress=%d want 10", progress)
	}
	sign.RequestID += "-again"
	leader.post("imperial.command", sign).decode(t, http.StatusConflict, 40986, nil)
	doDeliveryLegionWrite(t, member, imperial.Command{Action: "checkin", Index: 2, RequestID: "legion-sign-gold"}, &progress)
	if progress != 30 {
		t.Fatalf("shared legion checkin progress=%d want 30", progress)
	}
	checkChest := imperial.Command{Action: "claim_checkin", Index: 1, RequestID: "legion-chest"}
	var chest []inventory.Delta
	doDeliveryLegionWrite(t, leader, checkChest, &chest)
	if !slices.Equal(chest, []inventory.Delta{{Asset: "wash_stone", Amount: 2}}) {
		t.Fatalf("unexpected legion chest: %+v", chest)
	}
	checkChest.RequestID += "-again"
	leader.post("imperial.command", checkChest).decode(t, http.StatusConflict, 40985, nil)

	research := imperial.Command{Action: "research", Key: "attack", Amount: 15, RequestID: "legion-attack-research"}
	var tech deliveryLegionResearch
	doDeliveryLegionWrite(t, leader, research, &tech)
	if tech.Level != 0 || tech.Extra != 15 {
		t.Fatalf("first research donation=%+v", tech)
	}
	doDeliveryLegionWrite(t, member, research, &tech)
	if tech.Level != 1 || tech.Extra != 0 {
		t.Fatalf("second research donation did not level shared technology: %+v", tech)
	}
	research.Amount, research.RequestID = 16, "legion-research-over-limit"
	member.post("imperial.command", research).decode(t, http.StatusConflict, 40985, nil)

	leader = reloginTutorialRole(t, leader, leaderLogin, leaderCard)
	member = reloginTutorialRole(t, member, memberLogin, memberCard)
	verifyDeliveryLegion(t, leader, clan.ID, leaderCard.Role, memberCard.Role)
	verifyDeliveryLegion(t, member, clan.ID, leaderCard.Role, memberCard.Role)
	for _, c := range []deliveryRequestClient{leader, member} {
		daily := readDeliveryLegionStatus(t, c).Daily
		if !daily.CheckIn.Signed || daily.CheckIn.Progress != 30 || daily.Research.Donated != 15 ||
			daily.Research.Branches["attack"] != (deliveryLegionResearch{Level: 1}) {
			t.Fatalf("legion daily API did not restore sign-in and research after relogin: %+v", daily)
		}
	}
	verifyDeliverySpecialGrants(t, leaderBefore, leader.balances(t), []inventory.Delta{{Asset: "copper", Amount: -25000}, {Asset: "wash_stone", Amount: 2}})
	verifyDeliverySpecialGrants(t, memberBefore, member.balances(t), []inventory.Delta{{Asset: "gold", Amount: -30}, {Asset: "copper", Amount: -15000}})
	checkDeliveryLegionStorage(t, db, clan.ID, leaderCard.Role, memberCard.Role)
	t.Logf("legion checkin HTTP 200/0 progress=10→30 and chest=%+v, research level=1/extra=0; separate duplicates or excess rejected, exact wallet balances and SQL restored", chest)
}

func doDeliveryLegionWrite(t *testing.T, c deliveryRequestClient, cmd imperial.Command, data any) {
	t.Helper()
	var result, repeat imperial.Result
	resp := c.post("imperial.command", cmd)
	t.Logf("imperial action=%s request=%s HTTP %d/%d", cmd.Action, cmd.RequestID, resp.status, resp.Code)
	resp.decode(t, http.StatusOK, 0, &result)
	c.post("imperial.command", cmd).decode(t, http.StatusOK, 0, &repeat)
	if !reflect.DeepEqual(result, repeat) {
		t.Fatalf("legion write %s did not return the previous receipt", cmd.Action)
	}
	if err := json.Unmarshal(result.Data, data); err != nil {
		t.Fatalf("legion %s response: %v", cmd.Action, err)
	}
}

func verifyDeliveryLegion(t *testing.T, c deliveryRequestClient, id int64, leader, member model.Role) {
	t.Helper()
	status := readDeliveryLegionStatus(t, c)
	if status.Legion.ID != id || len(status.Members) != 2 {
		t.Fatalf("legion status id=%d members=%d", status.Legion.ID, len(status.Members))
	}
	foundLeader, foundMember := false, false
	for _, row := range status.Members {
		foundLeader = foundLeader || row.Role == leader && row.Office == 3
		foundMember = foundMember || row.Role == member && row.Office == 1
	}
	if !foundLeader || !foundMember {
		t.Fatalf("legion status did not preserve the expected roles and offices: %+v", status.Members)
	}
}

func readDeliveryLegionStatus(t *testing.T, c deliveryRequestClient) deliveryLegionView {
	t.Helper()
	var result imperial.Result
	c.post("imperial.command", imperial.Command{Action: "status"}).decode(t, http.StatusOK, 0, &result)
	var status deliveryLegionView
	if err := json.Unmarshal(result.Data, &status); err != nil {
		t.Fatalf("read legion status: %v", err)
	}
	return status
}

func checkDeliveryLegionStorage(t *testing.T, db *sql.DB, id int64, leader, member model.Role) {
	t.Helper()
	day := clock.Now().Format("20060102")
	var registered, progress, technology int
	err := db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM players WHERE server_id=1001 AND origin_server_id=1001 AND legion_id=? AND player_id IN (?,?)),
		(SELECT JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.Progress')) FROM imperial_state WHERE server_id=1001 AND scope_id=? AND state_key=?),
		(SELECT JSON_UNQUOTE(JSON_EXTRACT(body_json,'$.attack.Level')) FROM imperial_state WHERE server_id=1001 AND scope_id=? AND state_key='research')`,
		id, leader.RoleID, member.RoleID, id, "checkin:"+day, id).Scan(&registered, &progress, &technology)
	if err != nil || registered != 2 || progress != 30 || technology != 1 {
		t.Fatalf("legion MySQL members=%d progress=%d technology=%d: %v", registered, progress, technology, err)
	}
	for _, entry := range []struct {
		role   model.Role
		reason string
		delta  int64
	}{
		{leader, "imperial.create", -200}, {leader, "imperial.checkin", -10000},
		{leader, "imperial.checkin.chest", 2}, {leader, "imperial.research", -15000},
		{member, "imperial.checkin", -30}, {member, "imperial.research", -15000},
	} {
		var count int
		var delta int64
		err := db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(delta),0)
			FROM currency_ledger WHERE origin_server_id=? AND player_id=? AND reason=?`,
			entry.role.OriginServerID, entry.role.RoleID, entry.reason).Scan(&count, &delta)
		if err != nil || count != 1 || delta != entry.delta {
			t.Fatalf("legion ledger role=%d reason=%s movements=%d delta=%d want=%d: %v", entry.role.RoleID, entry.reason, count, delta, entry.delta, err)
		}
	}
}

type deliveryChatLogin struct {
	deliveryCredentials
	Nickname string `json:"nickname"`
	RoleID   string `json:"role_id"`
	OriginID int64  `json:"origin_server_id"`
}

func saveDeliveryChatLogins(t *testing.T, id int64, leaderAuth deliveryCredentials, leader account.RoleCard, memberAuth deliveryCredentials, member account.RoleCard) {
	t.Helper()
	destination, err := filepath.Abs(filepath.Join("..", "..", "..", "sanguo-client", "Logs", "DevelopmentCompletion",
		clock.Now().Format("2006-01-02"), "private", "batch4-chat-fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	credential := func(auth deliveryCredentials, card account.RoleCard) deliveryChatLogin {
		return deliveryChatLogin{auth, card.Nickname, strconv.FormatInt(card.Role.RoleID, 10), card.Role.OriginServerID}
	}
	data := struct {
		GameURL string              `json:"game_url"`
		Legion  string              `json:"legion_id"`
		Players []deliveryChatLogin `json:"players"`
	}{
		GameURL: "http://127.0.0.1:18084", Legion: strconv.FormatInt(id, 10),
		Players: []deliveryChatLogin{credential(leaderAuth, leader), credential(memberAuth, member)},
	}
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, append(body, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("exported the two isolation-only chat logins to the local ignored fixture file")
}
