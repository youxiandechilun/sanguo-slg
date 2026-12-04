package main

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

type deliveryTowerProgressView struct {
	deliveryTowerView
	PreviewFloor int   `json:"preview_floor"`
	PreviewPower int64 `json:"preview_power"`
	PreviewBoss  bool  `json:"preview_boss"`
	NextFloor    int   `json:"next_floor"`
}

func TestRealTowerConsecutiveHighFloorsAndBosses(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	c, login, card := createDeliveryRole(t, base, 1001, "towrun")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "tower-high-main-formation", 6, 6401)
	deps := newDeliverySeasonDependencies(t, db)
	cfg := readDeliveryResourceConfig(t, deps.configDir).Tower
	at := &deliverySeasonClock{}
	at.set(clock.Now())
	actor := c
	actor.base = newDeliveryResourceHandler(t, db, deps, at)
	initial := readDeliveryTowerHigh(t, actor, cfg.Floors)
	if !initial.Unlocked || initial.Highest != 0 || initial.NextFloor != 1 || initial.SweepTarget != 0 ||
		initial.PreviewFloor != cfg.Floors || initial.PreviewPower <= 0 || !initial.PreviewBoss {
		t.Fatalf("tower does not expose a new role and configured last boss preview: %+v", initial)
	}
	actor.post("pve.command", pve.Command{Mode: "tower", Action: "challenge", Stage: 2, RequestID: "tower-high-out-of-order"}).
		decode(t, http.StatusConflict, 43002, nil)
	firstSweep := pve.Command{Mode: "tower", Action: "sweep", RequestID: "tower-high-preview-sweep"}
	actor.post("pve.command", firstSweep).decode(t, http.StatusConflict, 43003, nil)
	t.Logf("new role %d begins at floor 0, final boss preview=%d power=%d, out-of-order challenge and initial sweep correctly rejected",
		card.Role.RoleID, initial.PreviewFloor, initial.PreviewPower)
	startBalances := actor.balances(t)
	var fullAwards []inventory.Delta
	var saved pve.Result
	var lastRequest pve.Command
	highest, bosses := 0, 0
	for i := 1; i <= cfg.Floors; i++ {
		var state deliveryTowerProgressView
		var win pve.Result
		for attempt := range 3 {
			cmd := pve.Command{Mode: "tower", Action: "challenge", Stage: i, RequestID: fmt.Sprintf("tower-high-%d-%d", i, attempt)}
			reply := readDeliverySpecialPVE(t, actor, cmd)
			state = deliveryTowerProgressView{}
			decodeTutorialData(t, reply, &state)
			if reply.Replay == nil || reply.Presentation == nil || reply.Presentation.SceneType != "pve_tower" ||
				state.PreviewFloor != i || state.PreviewBoss != (i%cfg.BossEvery == 0) {
				t.Fatalf("tower floor %d lacks genuine playback and exact floor metadata: %+v", i, state)
			}
			if state.Won {
				if reply.Replay.WinnerSide != 0 || state.Highest != i {
					t.Fatalf("tower floor %d victory did not advance actual results: %+v", i, state)
				}
				win, lastRequest = reply, cmd
				break
			}
			if state.Highest != highest || len(reply.Rewards) != 0 {
				t.Fatalf("tower loss floor %d unexpectedly emitted progression or rewards", i)
			}
			t.Logf("tower floor %d attempt %d lost after %d ticks; role stayed at %d", i, attempt+1, reply.Replay.TotalTicks, highest)
		}
		if !state.Won {
			t.Logf("three real attempts exhausted at floor %d; verified highest consecutive floor is %d", i, highest)
			break
		}
		highest = i
		wanted := []inventory.Delta{{Asset: "copper", Amount: cfg.Copper.Base + cfg.Copper.Step*int64(i)}}
		wanted = append(wanted, cfg.Normal...)
		if state.PreviewBoss {
			bosses++
			wanted = append(wanted, cfg.Boss...)
		}
		if !slices.Equal(win.Rewards, wanted) {
			t.Fatalf("tower floor %d grants %+v differ from configured %+v", i, win.Rewards, wanted)
		}
		fullAwards = append(fullAwards, wanted...)
		saved = win
		if state.PreviewBoss || i == 1 || i == cfg.Floors {
			verifyDeliverySpecialRetry(t, actor, lastRequest, win)
			checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey("tower", lastRequest.RequestID, "reward"), wanted)
			t.Logf("tower floor %d boss=%t victory, %d ticks, grants=%+v", i, state.PreviewBoss, win.Replay.TotalTicks, wanted)
		}
	}
	if highest < 100 || bosses != highest/cfg.BossEvery {
		t.Fatalf("high-floor verification did not reach floor 100 with consecutive boss checks: floor=%d bosses=%d", highest, bosses)
	}
	verifyDeliverySpecialGrants(t, startBalances, actor.balances(t), fullAwards)
	var stored int
	err := db.QueryRow(`SELECT JSON_UNQUOTE(JSON_EXTRACT(state_json,'$.highest'))
		FROM pve_records WHERE origin_server_id=? AND role_id=? AND mode='tower' AND record_key='progress'`,
		card.Role.OriginServerID, card.Role.RoleID).Scan(&stored)
	if err != nil || stored != highest {
		t.Fatalf("tower MySQL highest=%d expected=%d: %v", stored, highest, err)
	}
	status := readDeliveryTowerHigh(t, actor, highest)
	if status.Highest != highest || status.SweepTarget != 0 ||
		highest == cfg.Floors && status.NextFloor != 0 {
		t.Fatalf("final-day highest and snapshot for sweep disagree: %+v", status)
	}
	at.set(clock.DayStart(at.now().AddDate(0, 0, 1)))
	c = reloginTutorialRole(t, c, login, card)
	actor.token = c.token
	next := readDeliveryTowerHigh(t, actor, highest)
	if next.Highest != highest || next.SweepTarget != highest-cfg.Offset || next.SweepRemaining != 1 {
		t.Fatalf("tower previous-day sweep ceiling did not restore after relogin: %+v", next)
	}
	verifyDeliverySpecialReceipt(t, actor, lastRequest, saved)
	beforeSweep := actor.balances(t)
	sweep := pve.Command{Mode: "tower", Action: "sweep", RequestID: "tower-high-daily-sweep"}
	swept := readDeliverySpecialPVE(t, actor, sweep)
	verifyDeliverySpecialRetry(t, actor, sweep, swept)
	n := int64(next.SweepTarget)
	normal := []inventory.Delta{{Asset: "copper", Amount: n*cfg.Copper.Base + cfg.Copper.Step*n*(n+1)/2}}
	for _, row := range cfg.Normal {
		normal = append(normal, inventory.Delta{Asset: row.Asset, Amount: row.Amount * n})
	}
	if swept.Replay != nil || !slices.Equal(swept.Rewards, normal) {
		t.Fatalf("tower sweep at %d gave %+v, want %+v", n, swept.Rewards, normal)
	}
	verifyDeliverySpecialGrants(t, beforeSweep, actor.balances(t), normal)
	checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey("tower", sweep.RequestID, "reward"), normal)
	sweep.RequestID += "-exhausted"
	actor.post("pve.command", sweep).decode(t, http.StatusConflict, 43003, nil)
	t.Logf("tower role=%d: consecutive HTTP wins=%d/%d with %d boss grants, SQL highest=%d, next Shanghai day sweep to %d granted ordinary rewards once and retained original final replay after relogin",
		card.Role.RoleID, highest, cfg.Floors, bosses, stored, next.SweepTarget)
}

func readDeliveryTowerHigh(t *testing.T, c deliveryRequestClient, floor int) deliveryTowerProgressView {
	t.Helper()
	var state deliveryTowerProgressView
	result := readDeliverySpecialPVE(t, c, pve.Command{Mode: "tower", Action: "status", Stage: floor})
	decodeTutorialData(t, result, &state)
	return state
}
