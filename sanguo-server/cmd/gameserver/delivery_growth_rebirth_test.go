package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/recruit"
)

func TestDeliveryGrowthWashRebirth(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	player, login, role := createDeliveryRole(t, base, deliveryFixtureRealm, "b3wash")
	seedDeliveryDailyRole(t, db, role.Role, 35, 0, nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	fixture := newDeliveryPlayerSystems(t, ctx, db, role.Role, role.Nickname)
	configDir := filepath.Join("..", "..", "configs")
	recruitRules, err := recruit.LoadRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	const generalID = 3401
	recruiter := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), fixture.assets, fixture.ids, clock.Now, nil)
	if err := recruiter.GrantGenerals(ctx, role.Role, "seed-wash-hero", generalID, 1); err != nil {
		t.Fatal(err)
	}
	const material = "wash_stone"
	if err := fixture.assets.Apply(ctx, role.Role, "seed-wash-stones", []inventory.Delta{{Asset: material, Amount: 100}}); err != nil {
		t.Fatal(err)
	}
	statusRequest := struct {
		GeneralID int `json:"general_id"`
	}{generalID}
	var status growth.GrowthStatus
	rules, err := growth.LoadOperationRules(configDir)
	if err != nil {
		t.Fatal(err)
	}
	var openedAt time.Time
	if err := db.QueryRowContext(ctx, "SELECT opened_at FROM game_servers WHERE server_id=?", role.OriginServerID).Scan(&openedAt); err != nil {
		t.Fatal(err)
	}
	// Washing unlocks on opening day 16. Advance only this service's clock.
	serviceTime := openedAt.AddDate(0, 0, 15)
	if now := clock.Now(); now.After(serviceTime) {
		serviceTime = now
	}
	growthRepo := growth.NewMySQLRepo(db)
	formations := formation.NewService(formation.NewMySQLRepo(db), nil, nil, fixture.ids, growthRepo)
	service := growth.NewService(rules, growthRepo, fixture.assets, fixture.ids, formations, func() time.Time { return serviceTime })
	mux := http.NewServeMux()
	growth.NewHandler(service).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if token, ok := gamehttp.Bearer(r.Header.Get("Authorization")); ok && token == player.token {
				r = r.WithContext(gamehttp.WithRole(r.Context(), role.Role))
			}
			next(w, r)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	candidate := deliveryRequestClient{client: server.Client(), base: server.URL, token: player.token}
	readStatus := func() growth.GrowthStatus {
		t.Helper()
		var current growth.GrowthStatus
		candidate.post("growth.status", statusRequest).decode(t, http.StatusOK, 0, &current)
		return current
	}
	apply := func(request growth.OperationRequest) growth.OperationResult {
		t.Helper()
		var result growth.OperationResult
		candidate.post("growth.apply", request).decode(t, http.StatusOK, 0, &result)
		return result
	}
	checkBalance := func(want int64) {
		t.Helper()
		if balance, err := fixture.assets.Balance(ctx, role.Role, material); err != nil || balance != want {
			t.Fatalf("wash stones = %d, want %d: %v", balance, want, err)
		}
	}

	status = readStatus()
	wash := growth.OperationRequest{RequestID: "wash-first", Action: "wash", GeneralID: generalID, ModuleID: 9,
		Slot: "weapon", Count: 1, ExpectedVersion: status.Version}
	first := apply(wash)
	if retry := apply(wash); !reflect.DeepEqual(first, retry) {
		t.Fatal("retry changed the first wash receipt")
	}
	checkBalance(90)
	const pending = "hero:3401:equip:weapon"
	status = readStatus()
	if len(status.State.PendingAffixes[pending]) != 4 {
		t.Fatalf("first wash pending options: %v", status.State.PendingAffixes[pending])
	}
	confirmed := apply(growth.OperationRequest{RequestID: "wash-accept", Action: "accept", GeneralID: generalID,
		ModuleID: 9, Slot: "weapon", Choice: 1, ExpectedVersion: status.Version})
	if !reflect.DeepEqual(confirmed.Hero.Equipment["weapon"].Affixes, status.State.PendingAffixes[pending]) {
		t.Fatal("confirmed affixes differ from the paid preview")
	}
	wash.RequestID, wash.ExpectedVersion = "wash-second", confirmed.Version
	second := apply(wash)
	checkBalance(80)

	player = reloginTutorialRole(t, player, login, role)
	candidate.token = player.token
	status = readStatus()
	if status.Version != second.Version || len(status.State.PendingAffixes[pending]) != 4 ||
		!reflect.DeepEqual(status.State.Hero.Equipment["weapon"].Affixes, confirmed.Hero.Equipment["weapon"].Affixes) {
		t.Fatal("re-login lost confirmed or pending wash state")
	}
	var preview growth.RebirthPreview
	candidate.post("growth.rebirthPreview", statusRequest).decode(t, http.StatusOK, 0, &preview)
	wantRefund := []inventory.Delta{{Asset: material, Amount: 20}}
	if preview.Version != second.Version || preview.GeneralID != generalID || !reflect.DeepEqual(preview.Refunds, wantRefund) {
		t.Fatalf("unexpected rebirth preview: %+v", preview)
	}
	rebirth := growth.OperationRequest{RequestID: "wash-rebirth", Action: "rebirth", GeneralID: generalID,
		ExpectedVersion: preview.Version - 1}
	candidate.post("growth.apply", rebirth).decode(t, http.StatusConflict, 42004, nil)
	checkBalance(80)
	rebirth.ExpectedVersion = preview.Version
	result := apply(rebirth)
	if !reflect.DeepEqual(result.Changes, wantRefund) || !reflect.DeepEqual(result, apply(rebirth)) {
		t.Fatal("rebirth did not return the exact preview once")
	}
	checkBalance(100)
	status = readStatus()
	if len(status.State.PendingAffixes[pending]) != 0 || len(status.State.Hero.Equipment["weapon"].Affixes) != 0 {
		t.Fatal("rebirth retained pending or confirmed affixes")
	}
	candidate.post("growth.rebirthPreview", statusRequest).decode(t, http.StatusOK, 0, &preview)
	if len(preview.Refunds) != 0 {
		t.Fatal("spent transactions stayed refundable after rebirth")
	}
	t.Logf("role %d, service opening day %d: 100 to 90 to 80 wash stones; confirmed plus pending survive re-login at version %d; stale rebirth is rejected; 20 refunded once at version %d",
		role.RoleID, status.State.Account.ServerDay, second.Version, result.Version)
}
