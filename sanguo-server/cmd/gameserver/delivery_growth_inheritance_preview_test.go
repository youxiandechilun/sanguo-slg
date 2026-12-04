package main

import (
	"context"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/recruit"
)

func TestRealGrowthInheritancePreview(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_INHERITANCE_", "http://127.0.0.1:18091", "sanguo_delivery_batch6_arena_render_test")
	player, login, card := createDeliveryRole(t, base, 1001, "inherit")
	seedDeliveryDailyRole(t, db, card.Role, 20, 0, nil)
	ctx := context.Background()
	assets, ids := openDeliverySpecialAssets(t, db)
	rules, err := recruit.LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	recruiter := recruit.NewService(rules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, nil)
	const sourceID, targetID = 3401, 3102
	if err := recruiter.GrantGenerals(ctx, card.Role, "inheritance-source-fixture", sourceID, 1); err != nil {
		t.Fatal(err)
	}
	if err := recruiter.GrantGenerals(ctx, card.Role, "inheritance-target-fixture", targetID, 1); err != nil {
		t.Fatal(err)
	}
	type request struct {
		GeneralID       int `json:"general_id"`
		TargetGeneralID int `json:"target_general_id"`
	}
	input := request{sourceID, targetID}
	const previewRoute = "growth.inheritancePreview"
	base.post(previewRoute, input).decode(t, http.StatusUnauthorized, 40101, nil)
	player.post(previewRoute, request{sourceID, sourceID}).decode(t, http.StatusBadRequest, 42001, nil)
	player.post(previewRoute, request{sourceID, 6202}).decode(t, http.StatusNotFound, 42005, nil)

	status := func(generalID int) growth.GrowthStatus {
		t.Helper()
		answer := growth.GrowthStatus{}
		player.post("growth.status", struct {
			GeneralID int `json:"general_id"`
		}{generalID}).decode(t, http.StatusOK, 0, &answer)
		return answer
	}
	refunds := func(generalID int) growth.RebirthPreview {
		t.Helper()
		answer := growth.RebirthPreview{}
		player.post("growth.rebirthPreview", struct {
			GeneralID int `json:"general_id"`
		}{generalID}).decode(t, http.StatusOK, 0, &answer)
		return answer
	}
	original := status(sourceID)
	player.post("growth.apply", growth.OperationRequest{
		RequestID: "inheritance-train-source", Action: "upgrade", ModuleID: 1, GeneralID: sourceID,
		ExpectedVersion: original.Version, TargetRank: 2,
	}).decode(t, http.StatusOK, 0, nil)
	source, target := status(sourceID), status(targetID)
	paid := refunds(sourceID)
	if len(paid.Refunds) == 0 {
		t.Fatal("charged source training did not have verified refundable history")
	}
	balance := player.balances(t)
	var preview, repeated growth.InheritancePreview
	player.post(previewRoute, input).decode(t, http.StatusOK, 0, &preview)
	player.post(previewRoute, input).decode(t, http.StatusOK, 0, &repeated)
	if !preview.CanSubmit || !reflect.DeepEqual(repeated, preview) || preview.Version != source.Version ||
		!reflect.DeepEqual(preview.Source, source.State.Hero) || !reflect.DeepEqual(preview.Target, target.State.Hero) ||
		preview.SourceAfter == nil || preview.SourceAfter.Level != 1 || preview.TargetAfter == nil || preview.TargetAfter.Level != 2 ||
		preview.SourceAfter.Stars != preview.Source.Stars || preview.TargetAfter.Stars != preview.Target.Stars {
		t.Fatalf("preview does not match the owned heroes or expected transfer: %+v", preview)
	}
	if sourceNow, targetNow := status(sourceID), status(targetID); !reflect.DeepEqual(sourceNow, source) ||
		!reflect.DeepEqual(targetNow, target) || !reflect.DeepEqual(refunds(sourceID), paid) {
		t.Fatal("preview mutated either growth snapshot or paid history")
	}
	afterPreview := player.balances(t)
	if afterPreview["copper"] != balance["copper"] || afterPreview["expbook"] != balance["expbook"] {
		t.Fatal("preview changed assets")
	}
	commit := growth.OperationRequest{
		RequestID: "inheritance-confirm", Action: "inherit", GeneralID: sourceID, TargetGeneralID: targetID, ExpectedVersion: preview.Version,
	}
	var confirmed growth.OperationResult
	player.post("growth.apply", commit).decode(t, http.StatusOK, 0, &confirmed)
	if confirmed.Version != preview.Version+1 || !reflect.DeepEqual(confirmed.Hero, preview.SourceAfter) ||
		!reflect.DeepEqual(confirmed.TargetHero, preview.TargetAfter) || len(confirmed.Changes) != 0 {
		t.Fatalf("confirmed inheritance differs from the preview: %+v", confirmed)
	}
	player = reloginTutorialRole(t, player, login, card)
	var retried growth.OperationResult
	player.post("growth.apply", commit).decode(t, http.StatusOK, 0, &retried)
	if !reflect.DeepEqual(retried, confirmed) {
		t.Fatal("relogin and retry did not preserve the same receipt")
	}
	afterCommit := player.balances(t)
	if afterCommit["copper"] != balance["copper"] || afterCommit["expbook"] != balance["expbook"] ||
		len(refunds(sourceID).Refunds) != 0 || !reflect.DeepEqual(refunds(targetID).Refunds, paid.Refunds) {
		t.Fatal("inheritance changed the asset balance or failed to move refundable history")
	}
	stale := commit
	stale.RequestID = "inheritance-stale"
	player.post("growth.apply", stale).decode(t, http.StatusConflict, 42004, nil)
	var blocked growth.InheritancePreview
	player.post(previewRoute, input).decode(t, http.StatusOK, 0, &blocked)
	if blocked.CanSubmit || blocked.Version != confirmed.Version || blocked.SourceAfter != nil || blocked.TargetAfter != nil ||
		!strings.Contains(blocked.Reason, "目标武将已有养成") {
		t.Fatalf("already trained target should return a specific block: %+v", blocked)
	}
	freshRejected := stale
	freshRejected.RequestID = "inheritance-trained-target"
	freshRejected.ExpectedVersion = blocked.Version
	player.post("growth.apply", freshRejected).decode(t, http.StatusConflict, 42003, nil)
	t.Logf("authenticated growth inheritance read was repeatable and read-only; source Lv.2→1, target Lv.1→2, refund history %v moved without asset cost, version %d→%d, old version and trained target rejected",
		paid.Refunds, preview.Version, confirmed.Version)
}
