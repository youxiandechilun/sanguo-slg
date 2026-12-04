package main

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

func TestRealRoleAvatar(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryProfileDatabase(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	first, login, role := createDeliveryRole(t, base, 1001, "avtara")
	second, _, other := createDeliveryRole(t, base, 1001, "avtarb")
	t.Logf("isolated avatar roles: %d and %d", role.RoleID, other.RoleID)
	const listRoute, setRoute = "account.profile.avatars", "account.profile.avatar"
	type selection struct {
		RequestID string `json:"request_id"`
		Avatar    string `json:"avatar"`
	}
	checkChoices := func(c deliveryRequestClient, avatar string, want []account.AvatarOption) {
		t.Helper()
		var view account.AvatarChoices
		c.post(listRoute, struct{}{}).decode(t, http.StatusOK, 0, &view)
		if view.Avatar != avatar || !slices.Equal(view.Options, want) {
			t.Fatalf("avatar choices=%+v, want avatar=%s options=%v", view, avatar, want)
		}
	}
	base.post(listRoute, struct{}{}).decode(t, http.StatusUnauthorized, 40101, nil)
	base.post(setRoute, selection{"unauthorized", "officer"}).decode(t, http.StatusUnauthorized, 40101, nil)
	first.post(setRoute, selection{"external", "https://example.com/portrait.png"}).decode(t, http.StatusBadRequest, 1101, nil)
	first.post(setRoute, selection{"unowned", "general_3401"}).decode(t, http.StatusConflict, 1108, nil)
	defaultOnly := []account.AvatarOption{{ID: "officer"}}
	checkChoices(first, "officer", defaultOnly)
	first.post("pve.command", pve.Command{Mode: "campaign", Action: "trial", RequestID: "avatar-trial"}).decode(t, http.StatusOK, 0, nil)
	first.post(setRoute, selection{"loan-avatar", "general_6401"}).decode(t, http.StatusConflict, 1108, nil)
	checkChoices(first, "officer", defaultOnly)
	first.post("recruit.draw", recruit.DrawRequest{RequestID: "avatar-free-draw", HallID: recruit.NormalHall, DrawCount: 1,
		PaymentMethod: recruit.PayFree, TutorialTrigger: recruit.FirstSingle}).decode(t, http.StatusOK, 0, nil)
	unlocked := append(defaultOnly, account.AvatarOption{ID: "general_3401", GeneralID: 3401})
	checkChoices(first, "officer", unlocked)
	second.post(setRoute, selection{"select", "general_3401"}).decode(t, http.StatusConflict, 1108, nil)
	checkChoices(second, "officer", defaultOnly)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	legacy, err := db.ExecContext(ctx, "UPDATE players SET avatar='3401' WHERE player_id=? AND server_id=? AND origin_server_id=?",
		role.RoleID, role.ServerID, role.OriginServerID)
	checkFixtureRows(t, legacy, err, 1)
	checkChoices(first, "general_3401", unlocked)
	balances := first.balances(t)
	request := selection{"select", "general_3401"}
	var chosen account.RoleCard
	first.post(setRoute, request).decode(t, http.StatusOK, 0, &chosen)
	if chosen.Avatar != "general_3401" || chosen.Role != role.Role {
		t.Fatalf("avatar selection returned %+v", chosen)
	}
	first.post(setRoute, selection{"select", "officer"}).decode(t, http.StatusConflict, 1107, nil)
	first = reloginTutorialRole(t, first, login, role)
	var status account.Status
	first.post("account.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if status.Avatar != "general_3401" || status.Role != role.Role {
		t.Fatalf("re-login lost persisted avatar: %+v", status.RoleCard)
	}
	first.post(setRoute, selection{"return-default", "officer"}).decode(t, http.StatusOK, 0, nil)
	var replay account.RoleCard
	first.post(setRoute, request).decode(t, http.StatusOK, 0, &replay)
	checkChoices(first, "officer", unlocked)
	if replay != chosen || !reflect.DeepEqual(balances, first.balances(t)) {
		t.Fatalf("original avatar receipt changed or selection moved inventory: %+v", replay)
	}
	var receipts int
	var finalAvatar string
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_account_commands
		WHERE origin_server_id=? AND role_id=? AND JSON_CONTAINS_PATH(result_json,'one','$.avatar_role')`,
		role.OriginServerID, role.RoleID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT avatar FROM players WHERE origin_server_id=? AND player_id=?", role.OriginServerID, role.RoleID).
		Scan(&finalAvatar); err != nil {
		t.Fatal(err)
	}
	if receipts != 2 || finalAvatar != "officer" {
		t.Fatalf("avatar SQL receipts=%d final avatar=%q", receipts, finalAvatar)
	}
	t.Logf("avatar API: default, ownership, borrowed trial rejection, numeric legacy compatibility, re-login and idempotency verified; MySQL receipts=%d", receipts)
}
