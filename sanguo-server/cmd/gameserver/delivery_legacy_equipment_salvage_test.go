package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/recruit"
)

const (
	legacySalvageTemplate = "purple_equip_weapon"
	legacySalvageGeneral  = 3401
)

type deliveryLegacySalvageRequest struct {
	RequestID  string `json:"request_id"`
	InstanceID string `json:"instance_id,omitempty"`
	inventory.SalvageRequest
}

func TestRealLegacyEquipmentSalvage(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_SALVAGE_HISTORY_", "http://127.0.0.1:18119", "sanguo_delivery_leaderboard_test")
	c, login, card := createDeliveryRole(t, base, 1001, "salvh")
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	prepareDeliveryLegacyEquipmentGeneral(t, c)
	legacy, oldRequest, oldReceipt := seedDeliveryLegacyEquipment(t, ctx, db, c, card.Role)
	before := c.balances(t)
	if before[legacySalvageTemplate] != 1 {
		t.Fatalf("want one unequipped stack item separate from the legacy instance, got %d", before[legacySalvageTemplate])
	}
	verifyDeliveryLegacyEquipment(t, c, legacy, oldRequest, oldReceipt)

	malformed := deliveryLegacySalvageRequest{RequestID: "salvage-history-mixed", InstanceID: legacy.ID,
		SalvageRequest: inventory.SalvageRequest{Asset: legacy.ItemID, Quantity: 1}}
	c.post("inventory.salvage", malformed).decode(t, http.StatusBadRequest, 40041, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, malformed.RequestID, nil)
	itemKey := deliveryLegacySalvageRequest{RequestID: "salvage-history-id-as-item",
		SalvageRequest: inventory.SalvageRequest{Asset: legacy.ID, Quantity: 1}}
	c.post("inventory.salvage", itemKey).decode(t, http.StatusBadRequest, 40041, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, itemKey.RequestID, nil)
	if !maps.Equal(before, c.balances(t)) {
		t.Fatal("a rejected attempt to identify the legacy instance changed inventory")
	}
	verifyDeliveryLegacyEquipment(t, c, legacy, oldRequest, oldReceipt)
	t.Logf("legacy instance %s appears in growth.items; historical 15 stone / 1000 copper debit is verifiable; mixed inputs and instance key as item_id return 400/40041 without debit or receipt", legacy.ID)

	stack := deliveryLegacySalvageRequest{RequestID: "salvage-history-template",
		SalvageRequest: inventory.SalvageRequest{Asset: legacy.ItemID, Quantity: 1}}
	payout := []inventory.Delta{{Asset: legacy.ItemID, Amount: -1}, {Asset: "refine_iron", Amount: 6}}
	for range 2 {
		c.post("inventory.salvage", stack).decode(t, http.StatusOK, 0, nil)
	}
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, stack.RequestID, payout)
	after := c.balances(t)
	want := maps.Clone(before)
	delete(want, legacy.ItemID)
	want["refine_iron"] += 6
	if !maps.Equal(want, after) {
		t.Fatalf("template salvage must settle one stack debit and 6 base iron, got copper=%d stone=%d iron=%d item=%d",
			after[inventory.Copper]-before[inventory.Copper], after["equip_stone"]-before["equip_stone"],
			after["refine_iron"]-before["refine_iron"], after[legacy.ItemID]-before[legacy.ItemID])
	}
	verifyDeliveryLegacyEquipment(t, c, legacy, oldRequest, oldReceipt)
	t.Logf("same-template stack credited exactly 6 refine_iron; the legacy instance, 15 stone and 1000 copper history did not participate in that settlement")

	changed := stack
	changed.Quantity = 2
	c.post("inventory.salvage", changed).decode(t, http.StatusConflict, 40943, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, stack.RequestID, payout)
	missing := stack
	missing.RequestID = "salvage-history-empty-stack"
	c.post("inventory.salvage", missing).decode(t, http.StatusConflict, 40941, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, missing.RequestID, nil)
	if !maps.Equal(after, c.balances(t)) {
		t.Fatal("changed-payload replay or insufficient-balance rejection altered inventory")
	}

	instance := deliveryLegacySalvageRequest{RequestID: "salvage-history-instance", InstanceID: legacy.ID}
	checkDeliveryLegacySalvageRejections(t, ctx, db, base, c, card.Role, legacy, instance)
	assets, _ := openDeliverySpecialAssets(t, db)
	const maxStack = 999_999_999_999_999
	if err := assets.ApplyWithoutOverflow(ctx, card.Role, "delivery:salvage-history-fill", "delivery.fixture",
		[]inventory.Delta{{Asset: "refine_iron", Amount: maxStack - 5 - after["refine_iron"]}}); err != nil {
		t.Fatal(err)
	}
	filled := c.balances(t)
	c.post("inventory.salvage", instance).decode(t, http.StatusConflict, 40942, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, instance.RequestID, nil)
	if !maps.Equal(filled, c.balances(t)) {
		t.Fatal("full output stack changed assets or completed the legacy salvage")
	}
	verifyDeliveryLegacyEquipment(t, c, legacy, oldRequest, oldReceipt)
	if err := assets.ApplyWithoutOverflow(ctx, card.Role, "delivery:salvage-history-space", "delivery.fixture",
		[]inventory.Delta{{Asset: "refine_iron", Amount: -1}}); err != nil {
		t.Fatal(err)
	}
	beforeInstance := c.balances(t)
	var first, retry inventory.EquipmentSalvageResult
	c.post("inventory.salvage", instance).decode(t, http.StatusOK, 0, &first)
	c.post("inventory.salvage", instance).decode(t, http.StatusOK, 0, &retry)
	instancePayout := []inventory.Delta{
		{Asset: legacy.ItemID, Amount: -1}, {Asset: "refine_iron", Amount: 6}, {Asset: "equip_stone", Amount: 15},
	}
	wantInstance := inventory.EquipmentSalvageResult{RequestID: instance.RequestID, InstanceID: legacy.ID, ItemID: legacy.ItemID,
		BaseRewards: instancePayout[1:2], RefundedMaterials: instancePayout[2:]}
	if !reflect.DeepEqual(wantInstance, first) || !reflect.DeepEqual(first, retry) {
		t.Fatalf("legacy salvage first and same-key replay must match the base/material split: %+v %+v", first, retry)
	}
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, instance.RequestID, instancePayout)
	beforeInstance["refine_iron"] += 6
	beforeInstance["equip_stone"] += 15
	if !maps.Equal(beforeInstance, c.balances(t)) {
		t.Fatal("legacy receipt must return only 6 base iron and 15 verified stone; neither the template stack nor copper may change")
	}
	verifyDeliveryLegacyEquipmentRemoved(t, c, legacy.ID)
	changedInstance := instance
	changedInstance.InstanceID = "9999999"
	c.post("inventory.salvage", changedInstance).decode(t, http.StatusConflict, 40943, nil)
	missingInstance := instance
	missingInstance.RequestID = "salvage-history-consumed-instance"
	c.post("inventory.salvage", missingInstance).decode(t, http.StatusNotFound, 40441, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, missingInstance.RequestID, nil)

	c = reloginTutorialRole(t, c, login, card)
	c.post("inventory.salvage", stack).decode(t, http.StatusOK, 0, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, stack.RequestID, payout)
	c.post("inventory.salvage", instance).decode(t, http.StatusOK, 0, &retry)
	requireDeliveryLegacySalvageLedger(t, ctx, db, card.Role, instance.RequestID, instancePayout)
	verifyDeliveryLegacyEquipmentRemoved(t, c, legacy.ID)
	checkDeliverySpecialLedger(t, db, card.Role, deliveryLegacyInvestmentLedgerID(oldRequest.RequestID), oldReceipt.Changes)
	if !maps.Equal(beforeInstance, c.balances(t)) || !reflect.DeepEqual(first, retry) {
		t.Fatal("template or instance replay after password login and role selection changed settlement")
	}
	t.Logf("role %d: rejected full material stack with zero debit, retried same key successfully; instance %s was consumed once and credited 6 base iron + 15 verified stone; historical copper unchanged and exact instance receipt restored after re-login", card.RoleID, legacy.ID)
	if os.Getenv("SANGUO_TEST_EQUIPMENT_SALVAGE_EXPORT_LOGIN") == "1" {
		player, playerLogin, playerCard := createDeliveryRole(t, base, 1001, "eqexp")
		prepareDeliveryLegacyEquipmentGeneral(t, player)
		unspent, original, prior := seedDeliveryLegacyEquipment(t, ctx, db, player, playerCard.Role)
		verifyDeliveryLegacyEquipment(t, player, unspent, original, prior)
		exportDeliveryWindowsRole(t, "unity-18119-equipment-salvage.json", player, playerLogin, playerCard,
			map[string]any{"instance_id": unspent.ID})
	}
}

func prepareDeliveryLegacyEquipmentGeneral(t *testing.T, c deliveryRequestClient) {
	t.Helper()
	readDeliverySpecialPVE(t, c, pve.Command{Mode: "campaign", Action: "trial_skip", RequestID: "salvage-history-trial"})
	c.post("recruit.draw", recruit.DrawRequest{RequestID: "salvage-history-starter", HallID: recruit.NormalHall,
		TutorialTrigger: recruit.FirstSingle, PaymentMethod: recruit.PayFree, DrawCount: 1}).decode(t, http.StatusOK, 0, nil)
}

func checkDeliveryLegacySalvageRejections(t *testing.T, ctx context.Context, db *sql.DB, base, c deliveryRequestClient,
	role model.Role, legacy growth.PhysicalItem, request deliveryLegacySalvageRequest) {
	t.Helper()
	foreign, _, foreignCard := createDeliveryRole(t, base, 1001, "salvp")
	foreignBefore := foreign.balances(t)
	foreign.post("inventory.salvage", request).decode(t, http.StatusNotFound, 40441, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, foreignCard.Role, request.RequestID, nil)
	if !maps.Equal(foreignBefore, foreign.balances(t)) {
		t.Fatal("foreign instance request altered the requesting role's assets")
	}

	_, ids := openDeliverySpecialAssets(t, db)
	id, err := ids.Next()
	if err != nil {
		t.Fatal(err)
	}
	unknown := legacy
	unknown.ID, unknown.Piece.InstanceID = strconv.FormatInt(id, 10), strconv.FormatInt(id, 10)
	unknown.GeneralID, unknown.Slot = legacySalvageGeneral, "weapon"
	row, err := db.ExecContext(ctx, `INSERT INTO growth_instances
		(id,server_id,origin_server_id,role_id,instance_key,kind,template_id,owner_general_id,slot,body_json)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, unknown.ID, unknown.Kind,
		unknown.ItemID, unknown.GeneralID, unknown.Slot, marshalDeliveryLegacyFixture(t, unknown))
	checkFixtureRows(t, row, err, 1)
	ownerBefore := c.balances(t)
	denied := deliveryLegacySalvageRequest{RequestID: "salvage-history-equipped", InstanceID: unknown.ID}
	c.post("inventory.salvage", denied).decode(t, http.StatusConflict, 40943, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, role, denied.RequestID, nil)
	unknown.GeneralID, unknown.Slot = 0, ""
	row, err = db.ExecContext(ctx, `UPDATE growth_instances SET owner_general_id=0,slot='',body_json=?
		WHERE server_id=? AND origin_server_id=? AND role_id=? AND instance_key=?`, marshalDeliveryLegacyFixture(t, unknown),
		role.ServerID, role.OriginServerID, role.RoleID, unknown.ID)
	checkFixtureRows(t, row, err, 1)
	denied.RequestID = "salvage-history-unverified"
	c.post("inventory.salvage", denied).decode(t, http.StatusConflict, 40944, nil)
	requireDeliveryLegacySalvageLedger(t, ctx, db, role, denied.RequestID, nil)
	var bag growth.GrowthItemPage
	c.post("growth.items", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	if !slices.ContainsFunc(bag.Items, func(item growth.PhysicalItem) bool { return reflect.DeepEqual(item, unknown) }) ||
		!maps.Equal(ownerBefore, c.balances(t)) {
		t.Fatal("equipped or unverified instance request altered the owner's inventory")
	}
	t.Logf("fixture-only matched-rank item %s without history rejected after detach; foreign, equipped and unverified requests each wrote zero receipt and ledger rows", unknown.ID)
}

func seedDeliveryLegacyEquipment(t *testing.T, ctx context.Context, db *sql.DB, c deliveryRequestClient, role model.Role) (growth.PhysicalItem, growth.OperationRequest, growth.OperationResult) {
	t.Helper()
	assets, ids := openDeliverySpecialAssets(t, db)
	if err := assets.ApplyWithoutOverflow(ctx, role, "delivery:salvage-history-fixture", "delivery.fixture", []inventory.Delta{
		{Asset: legacySalvageTemplate, Amount: 2}, {Asset: "equip_stone", Amount: 40},
	}); err != nil {
		t.Fatal(err)
	}
	var status growth.GrowthStatus
	c.post("growth.status", struct {
		GeneralID int `json:"general_id"`
	}{legacySalvageGeneral}).decode(t, http.StatusOK, 0, &status)
	if status.State.Hero == nil {
		t.Fatal("legacy fixture must attach to the actual recruited general in its historical receipt")
	}
	instanceID, err := ids.Next()
	if err != nil {
		t.Fatal(err)
	}
	receiptID, err := ids.Next()
	if err != nil {
		t.Fatal(err)
	}
	key := strconv.FormatInt(instanceID, 10)
	item := growth.PhysicalItem{ID: key, Kind: "equipment", ItemID: legacySalvageTemplate,
		Piece: growth.Piece{InstanceID: key, Quality: "purple", Enhance: 1}}
	request := growth.OperationRequest{RequestID: "salvage-history-original-upgrade", Action: "upgrade", ModuleID: 7,
		GeneralID: legacySalvageGeneral, Slot: "weapon", InstanceID: key, TargetRank: 1, ExpectedVersion: 1}
	// The 21f0b7a physical equipment rules mark the upgrade non-refundable by the hero.
	// Its rank-1 table debits 15 equip_stone and 1000 copper, and its receipt records the equipped instance ID.
	charged := []inventory.Delta{{Asset: "equip_stone", Amount: -15}, {Asset: inventory.Copper, Amount: -1000}}
	hero := *status.State.Hero
	hero.Equipment = map[string]growth.Piece{"weapon": item.Piece}
	receipt := growth.OperationResult{RequestID: request.RequestID, Version: 2, Hero: &hero, Changes: charged}
	itemJSON := marshalDeliveryLegacyFixture(t, item)
	receiptJSON := marshalDeliveryLegacyFixture(t, receipt)
	requestHash := sha256.Sum256(marshalDeliveryLegacyFixture(t, request))

	// Record actual fixture debits through the inventory service; the SQL rows represent the old equipment
	// after upgrade and unequip. The second grant remains an ordinary, separately owned template stack.
	if err := assets.ApplyWithoutOverflow(ctx, role, "delivery:salvage-history-convert", "delivery.fixture",
		[]inventory.Delta{{Asset: legacySalvageTemplate, Amount: -1}}); err != nil {
		t.Fatal(err)
	}
	ledgerID := deliveryLegacyInvestmentLedgerID(request.RequestID)
	if err := assets.ApplyWithReason(ctx, role, ledgerID, "growth.upgrade", charged); err != nil {
		t.Fatal(err)
	}
	row, err := db.ExecContext(ctx, `INSERT INTO growth_instances
		(id,server_id,origin_server_id,role_id,instance_key,kind,template_id,owner_general_id,body_json)
		VALUES(?,?,?,?,?,?,?,0,?)`, instanceID, role.ServerID, role.OriginServerID, role.RoleID, key, item.Kind, item.ItemID, itemJSON)
	checkFixtureRows(t, row, err, 1)
	row, err = db.ExecContext(ctx, `INSERT INTO growth_operation_receipts
		(id,server_id,origin_server_id,role_id,request_id,request_hash,result_json) VALUES(?,?,?,?,?,?,?)`,
		receiptID, role.ServerID, role.OriginServerID, role.RoleID, request.RequestID, requestHash[:], receiptJSON)
	checkFixtureRows(t, row, err, 1)
	checkDeliverySpecialLedger(t, db, role, ledgerID, charged)
	t.Logf("fixture only: role=%d legacy item=%s template=%s rank=1, recorded legacy-format receipt=%s matching its actual recorded debit %v", role.RoleID, key, item.ItemID, request.RequestID, charged)
	return item, request, receipt
}

func verifyDeliveryLegacyEquipment(t *testing.T, c deliveryRequestClient, item growth.PhysicalItem, request growth.OperationRequest, receipt growth.OperationResult) {
	t.Helper()
	var bag growth.GrowthItemPage
	c.post("growth.items", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	if !slices.ContainsFunc(bag.Items, func(stored growth.PhysicalItem) bool { return reflect.DeepEqual(stored, item) }) {
		t.Fatalf("growth backpack did not retain the historical instance %+v: %v", item, bag.Items)
	}
	var replay growth.OperationResult
	c.post("growth.apply", request).decode(t, http.StatusOK, 0, &replay)
	if !reflect.DeepEqual(receipt, replay) {
		t.Fatalf("legacy growth receipt no longer matches its exact prior payload: %+v", replay)
	}
}

func verifyDeliveryLegacyEquipmentRemoved(t *testing.T, c deliveryRequestClient, instanceID string) {
	t.Helper()
	var bag growth.GrowthItemPage
	c.post("growth.items", struct{}{}).decode(t, http.StatusOK, 0, &bag)
	if slices.ContainsFunc(bag.Items, func(item growth.PhysicalItem) bool { return item.ID == instanceID }) {
		t.Fatalf("salvaged legacy instance %s still appears in the growth backpack", instanceID)
	}
}

func requireDeliveryLegacySalvageLedger(t *testing.T, ctx context.Context, db *sql.DB, role model.Role, key string, movements []inventory.Delta) {
	t.Helper()
	requestID := "inventory.client:" + key
	checkDeliverySpecialLedger(t, db, role, requestID, movements)
	wantReceipts := 0
	if len(movements) != 0 {
		wantReceipts = 1
	}
	var receipts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inventory_receipts WHERE server_id=? AND origin_server_id=? AND player_id=? AND request_id=?`,
		role.ServerID, role.OriginServerID, role.RoleID, requestID).Scan(&receipts); err != nil || receipts != wantReceipts {
		t.Fatalf("%s receipt count=%d want %d: %v", key, receipts, wantReceipts, err)
	}
}

func marshalDeliveryLegacyFixture[T any](t *testing.T, value T) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func deliveryLegacyInvestmentLedgerID(requestID string) string {
	digest := sha256.Sum256([]byte(requestID + "\x00assets"))
	return "growth.internal:" + base64.RawURLEncoding.EncodeToString(digest[:])
}
