package main

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

func TestRealUnityRedPointDestinations(t *testing.T) {
	if os.Getenv("SANGUO_TEST_UNITY_REDPOINT") != "1" {
		t.Skip("set SANGUO_TEST_UNITY_REDPOINT to run the isolated Unity scenario")
	}
	base, db := openDeliveryRedPointRealm(t)
	player, credentials, role := createDeliveryRole(t, base, 1001, "uidot")
	peer, _, _ := createDeliveryRole(t, base, 1001, "uidop")
	seedDeliveryDailyRole(t, db, role.Role, 190, 2, []int{6401, 6101, 6201, 6301, 6102, 6202})
	var legion imperial.Legion
	doDeliveryLegionWrite(t, player, imperial.Command{Action: "create", Name: "主城红点" + strconv.FormatInt(role.RoleID, 36),
		RequestID: "unity-redpoint-legion-create"}, &legion)
	var application struct {
		Legion int64 `json:"application"`
	}
	doDeliveryLegionWrite(t, peer, imperial.Command{Action: "apply", Legion: legion.ID, RequestID: "unity-redpoint-legion-apply"}, &application)
	if application.Legion != legion.ID {
		t.Fatal("the peer could not open a real application for the officer")
	}
	peer.post("liveops.chat", liveops.ChatCommand{Action: "invite", RequestID: "unity-redpoint-friend-invite", PeerID: role.RoleID}).
		decode(t, http.StatusOK, 0, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	assets, ids := openDeliverySpecialAssets(t, db)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, clock.Now)
	if err := mailbox.Enqueue(ctx, role.Role, "unity-redpoint-mail-normal", "红点普通邮件", []inventory.Delta{{Asset: inventory.Copper, Amount: 7}}); err != nil {
		t.Fatal(err)
	}
	if err := mailbox.EnqueueRanked(ctx, role.Role, "unity-redpoint-mail-rank", "红点排行邮件", []inventory.Delta{{Asset: inventory.Gold, Amount: 11}}); err != nil {
		t.Fatal(err)
	}
	initial := readPlayerRedPoints(t, player)
	checkDeliveryCampaignTaskDots(t, player, initial, playerPoint(initial, "dungeon_attempts"))
	readDeliverySpecialPVE(t, player, pve.Command{Mode: "tower", Action: "challenge", Stage: 1, RequestID: "unity-redpoint-tower"})
	ready := waitDeliveryMailRedPoints(t, player)
	for _, key := range []string{"dungeon_attempts", "daily_chests", "liveops_claim", "rank_mail", "pass_reward", "hero_upgrade", "friend_request", "legion_invite", "mail_unread"} {
		if playerPoint(ready, key) <= 0 {
			t.Fatalf("official HUD fixture is missing the %s red point: %+v", key, ready.Groups)
		}
	}
	const fixture = "unity-18123-redpoints.json"
	exportDeliveryWindowsRole(t, fixture, player, credentials, role, nil)
	runDeliveryUnitySeason(t, player.base, fixture, "MainCityRedPointsTrackOfficialActions", "batch4-redpoint-destinations-formal.xml")
	player = reloginTutorialRole(t, player, credentials, role)
	after := readPlayerRedPoints(t, player)
	if playerPoint(after, "friend_request") != 0 || playerPoint(after, "legion_invite") != 0 || playerPoint(after, "rank_mail") == 0 {
		t.Fatalf("actual Unity acceptance did not clear just the friend and legion leaves: %+v", after.Groups)
	}
	t.Log("formal city rendered the mapped sources, accepted the incoming contact, approved the legion applicant and restored the settled badges at login")
}
