package main

import (
	"context"
	"net/http"
	"os"
	"reflect"
	"testing"

	"sanguo-server/internal/arena"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealFriendMirrorSparring(t *testing.T) {
	const address = "http://127.0.0.1:18115"
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_SPAR_", address, "sanguo_delivery_leaderboard_test")
	first, login, actor := createDeliveryRole(t, base, 1001, "spara")
	friend, _, opponent := createDeliveryRole(t, base, 1001, "sparb")
	_, _, foreign := createDeliveryRole(t, base, 902, "sparc")
	roster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	seedDeliveryDailyRole(t, db, actor.Role, 10, 0, nil)
	seedDeliveryDailyRole(t, db, opponent.Role, 190, 0, roster)
	first.post("pve.command", pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "spar-skip-trial"}).
		decode(t, http.StatusOK, 0, nil)
	first.post("recruit.draw", recruit.DrawRequest{RequestID: "spar-starter-draw", HallID: recruit.NormalHall,
		DrawCount: 1, PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).
		decode(t, http.StatusOK, 0, nil)
	saveDeliveryFormation(t, first, "spar-attacker-formation", 1, 3401)
	saveDeliveryFormation(t, friend, "spar-defender-formation", 6, 6101)
	request := func(peer int64, key string) arena.Command {
		return arena.Command{Action: "spar", Target: peer, RequestID: key}
	}
	spar := func(c deliveryRequestClient, cmd arena.Command) deliveryResponse {
		return c.post("arena.spar", struct {
			RequestID string `json:"request_id"`
			Target    int64  `json:"target_role_id,string"`
		}{cmd.RequestID, cmd.Target})
	}
	relation := func(c deliveryRequestClient, action string, peer int64, key string) {
		t.Helper()
		c.post("liveops.chat", liveops.ChatCommand{Action: action, PeerID: peer, RequestID: key}).
			decode(t, http.StatusOK, 0, nil)
	}
	spar(first, request(opponent.RoleID, "spar-not-a-friend")).decode(t, http.StatusForbidden, 40361, nil)
	spar(first, request(foreign.RoleID, "spar-other-realm")).decode(t, http.StatusForbidden, 40361, nil)
	relation(first, "invite", opponent.RoleID, "spar-invite")
	spar(first, request(opponent.RoleID, "spar-invite-pending")).decode(t, http.StatusForbidden, 40361, nil)
	relation(friend, "accept", actor.RoleID, "spar-accept")
	spar(first, request(opponent.RoleID, "spar-without-defense")).decode(t, http.StatusConflict, 40961, nil)
	version := copyDeliveryConflictFormation(t, friend, formation.Arena, 6, "spar-defense-formation")
	friend.post("formation.defense.publish", formation.PublishRequest{RequestID: "spar-publish", Version: version}).
		decode(t, http.StatusOK, 0, nil)

	firstBefore, friendBefore := first.balances(t), friend.balances(t)
	cmd := request(opponent.RoleID, "spar-same-request")
	responses := make(chan deliveryResponse, 2)
	for range 2 {
		go func() { responses <- spar(first, cmd) }()
	}
	var settled, concurrent arena.Result
	(<-responses).decode(t, http.StatusOK, 0, &settled)
	(<-responses).decode(t, http.StatusOK, 0, &concurrent)
	if settled.SparRequestID != cmd.RequestID || !settled.Practice || settled.HistoryGold != 0 ||
		settled.Replay == nil || settled.Presentation == nil || len(settled.Presentation.InitialUnits) != 7 ||
		!reflect.DeepEqual(settled, concurrent) {
		t.Fatal("expected a single authoritative 1-v-6 unranked result under concurrent retries")
	}
	var found bool
	for _, unit := range settled.Presentation.InitialUnits {
		found = found || (unit.Side == 1 && unit.GeneralID == 6101)
	}
	if !found {
		t.Fatal("battle did not use the published friend's mirror")
	}
	spar(first, request(foreign.RoleID, cmd.RequestID)).decode(t, http.StatusConflict, 40962, nil)
	relation(friend, "block", actor.RoleID, "spar-block")
	spar(first, request(opponent.RoleID, "spar-blocked")).decode(t, http.StatusForbidden, 40361, nil)
	first = reloginTutorialRole(t, first, login, actor)
	var restored arena.Result
	spar(first, cmd).decode(t, http.StatusOK, 0, &restored)
	if !reflect.DeepEqual(settled, restored) || !reflect.DeepEqual(firstBefore, first.balances(t)) ||
		!reflect.DeepEqual(friendBefore, friend.balances(t)) {
		t.Fatal("relogin changed the stored report or the match changed either balance")
	}
	var history arena.BattleReportList
	first.post("arena.reports", struct{}{}).decode(t, http.StatusOK, 0, &history)
	if len(history.Reports) != 1 {
		t.Fatalf("expected one retained sparring report, got %d", len(history.Reports))
	}
	first.post("arena.report", struct {
		ID int64 `json:"report_id,string"`
	}{history.Reports[0].ID}).decode(t, http.StatusOK, 0, &restored)
	if !reflect.DeepEqual(settled, restored) {
		t.Fatal("battle history did not reopen the same sparring report")
	}
	var receipts, seats int
	ctx := context.Background()
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM arena_receipts WHERE origin_server_id=? AND role_id=?`,
		actor.OriginServerID, actor.RoleID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM arena_seats WHERE server_id=? AND role_id IN (?,?)`,
		actor.ServerID, actor.RoleID, opponent.RoleID).Scan(&seats); err != nil {
		t.Fatal(err)
	}
	if receipts != 1 || seats != 0 {
		t.Fatalf("sparring receipts=%d ranked seats=%d", receipts, seats)
	}
	t.Logf("real accepted friends, unpublished mirror denied, official 1-v-6 report and one receipt; no asset or ladder changes, re-login history survived blocking")
	if os.Getenv("SANGUO_TEST_SPAR_EXPORT_LOGIN") == "1" {
		relation(friend, "unblock", actor.RoleID, "spar-reopen")
		relation(first, "invite", opponent.RoleID, "spar-invite-unity")
		relation(friend, "accept", actor.RoleID, "spar-accept-unity")
		exportDeliveryWindowsRole(t, "unity-18115-friend-spar.json", first, login, actor, nil)
	}
}
