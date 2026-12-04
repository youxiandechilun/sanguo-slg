package main

import (
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"sanguo-server/internal/imperial"
)

func TestRealLegionApplicationRedPointPermissions(t *testing.T) {
	base, db := openDeliveryRedPointRealm(t)
	leader, _, leaderCard := createDeliveryRole(t, base, 1001, "dotsl")
	other, _, otherCard := createDeliveryRole(t, base, 1001, "dotso")
	member, _, memberCard := createDeliveryRole(t, base, 1001, "dotsm")
	first, _, firstCard := createDeliveryRole(t, base, 1001, "dotsf")
	second, _, secondCard := createDeliveryRole(t, base, 1001, "dotss")

	seedDeliveryDailyRole(t, db, leaderCard.Role, 25, 2, nil)
	seedDeliveryDailyRole(t, db, otherCard.Role, 25, 2, nil)
	create := func(actor deliveryRequestClient, id int64) int64 {
		t.Helper()
		var legion imperial.Legion
		doDeliveryLegionWrite(t, actor, imperial.Command{Action: "create", Name: "红验" + strconv.FormatInt(id, 36),
			RequestID: "redpoint-permission-create"}, &legion)
		return legion.ID
	}
	primary := create(leader, leaderCard.RoleID)
	secondary := create(other, otherCard.RoleID)
	apply := func(actor deliveryRequestClient, legion int64, request string) {
		t.Helper()
		var application struct {
			Legion int64 `json:"application"`
		}
		doDeliveryLegionWrite(t, actor, imperial.Command{Action: "apply", Legion: legion, RequestID: request}, &application)
		if application.Legion != legion {
			t.Fatalf("application returned legion %d, want %d", application.Legion, legion)
		}
	}
	approve := func(actor deliveryRequestClient, target int64, request string) {
		t.Helper()
		var joined imperial.Legion
		doDeliveryLegionWrite(t, actor, imperial.Command{Action: "approve", Target: target, RequestID: request}, &joined)
	}
	apply(member, primary, "redpoint-permission-initial-member")
	approve(leader, memberCard.RoleID, "redpoint-permission-initial-member")
	leaderClear := readPlayerRedPoints(t, leader)
	otherClear := readPlayerRedPoints(t, other)
	memberClear := readPlayerRedPoints(t, member)
	apply(first, primary, "redpoint-permission-first-apply")
	leaderOne := readPlayerRedPoints(t, leader)
	requireDeliveryRedPointChange(t, leaderClear, leaderOne, "legion_invite", 1)
	apply(first, primary, "redpoint-permission-first-apply")
	if replay := readPlayerRedPoints(t, leader); !reflect.DeepEqual(leaderOne, replay) {
		t.Fatal("a replayed application changed red point count or version")
	}
	apply(second, primary, "redpoint-permission-second-apply")
	leaderTwo := readPlayerRedPoints(t, leader)
	requireDeliveryRedPointChange(t, leaderOne, leaderTwo, "legion_invite", 2)
	member.post("imperial.command", imperial.Command{Action: "applications"}).decode(t, http.StatusForbidden, 40385, nil)
	if low := readPlayerRedPoints(t, member); !reflect.DeepEqual(memberClear, low) || playerPoint(low, "legion_invite") != 0 {
		t.Fatal("an ordinary member saw an officer-only badge")
	}
	var promoted imperial.Legion
	doDeliveryLegionWrite(t, leader, imperial.Command{Action: "promote", Target: memberCard.RoleID, Open: true,
		RequestID: "redpoint-permission-promote"}, &promoted)
	deputyTwo := readPlayerRedPoints(t, member)
	requireDeliveryRedPointChange(t, memberClear, deputyTwo, "legion_invite", 2)

	apply(first, secondary, "redpoint-permission-change-target")
	leaderOne = readPlayerRedPoints(t, leader)
	deputyOne := readPlayerRedPoints(t, member)
	otherOne := readPlayerRedPoints(t, other)
	requireDeliveryRedPointChange(t, leaderTwo, leaderOne, "legion_invite", 1)
	requireDeliveryRedPointChange(t, deputyTwo, deputyOne, "legion_invite", 1)
	requireDeliveryRedPointChange(t, otherClear, otherOne, "legion_invite", 1)
	approve(member, secondCard.RoleID, "redpoint-permission-deputy-approve")
	requireDeliveryRedPointChange(t, leaderOne, readPlayerRedPoints(t, leader), "legion_invite", 0)
	requireDeliveryRedPointChange(t, deputyOne, readPlayerRedPoints(t, member), "legion_invite", 0)
	approve(other, firstCard.RoleID, "redpoint-permission-other-approve")
	requireDeliveryRedPointChange(t, otherOne, readPlayerRedPoints(t, other), "legion_invite", 0)
	t.Log("official requests verified two exact pending applications, replay stability, member 40385 and zero badge, deputy promotion, reassignment between two legions and immediate clearance through both officers")
}
