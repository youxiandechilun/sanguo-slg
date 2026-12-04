package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

type deliveryDemonProgress struct {
	Used    int    `json:"attempts_used"`
	Bought  int    `json:"attempts_bought"`
	Total   int64  `json:"total_damage"`
	Best    int64  `json:"best_damage"`
	Claimed uint32 `json:"claimed_mask"`
}

type deliveryDemonView struct {
	deliveryDemonProgress
	Date int `json:"date"`
	Boss struct {
		ID string `json:"boss_id"`
	} `json:"boss"`
	Remaining  int       `json:"attempts_remaining"`
	Cutoff     time.Time `json:"settles_at"`
	Milestones []struct {
		Tier    int               `json:"tier"`
		Minimum int64             `json:"min_damage"`
		Grants  []inventory.Delta `json:"grants"`
	} `json:"milestones"`
}

func TestRealDemonBossRoleAndRanking(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	c, login, card := createDeliveryRole(t, base, deliveryFixtureRealm, "demon")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "demon-formation", 6, 6401)

	const mode = "demon_boss"
	status := pve.Command{Mode: mode, Action: "status"}
	var start deliveryDemonView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &start)
	now := time.Now().In(clock.Location())
	boss := [...]string{"boss_lvbu", "boss_dongzhuo", "boss_zhouyu", "boss_lvbu", "boss_dongzhuo", "boss_zhouyu", "boss_lvbu"}[now.Weekday()]
	date, err := strconv.Atoi(now.Format("20060102"))
	y, month, day := now.Date()
	cutoff := time.Date(y, month, day, 22, 0, 0, 0, clock.Location())
	if err != nil || start.Boss.ID != boss || start.Date != date || !start.Cutoff.Equal(cutoff) ||
		start.Remaining != 3 || start.deliveryDemonProgress != (deliveryDemonProgress{}) ||
		len(start.Milestones) == 0 || start.Milestones[0].Tier != 1 || start.Milestones[0].Minimum != 500000 {
		t.Fatalf("unexpected starting demon status for %s: %+v", now, start)
	}
	t.Logf("demon status HTTP 200/0: date=%d boss=%s attempts=%d rank cutoff=%s", start.Date, start.Boss.ID, start.Remaining, start.Cutoff)
	enterBalance := c.balances(t)
	claim := pve.Command{Mode: mode, Action: "claim", Stage: 1, RequestID: "demon-milestone-1"}
	c.post("pve.command", claim).decode(t, http.StatusConflict, 43002, nil)
	last := start
	firstAt := time.Now()
	for i := 1; i <= 2; i++ {
		cmd := pve.Command{Mode: mode, Action: "challenge", RequestID: "demon-challenge-" + strconv.Itoa(i)}
		reply := readDeliverySpecialPVE(t, c, cmd)
		var next deliveryDemonView
		decodeTutorialData(t, reply, &next)
		damage := next.Total - last.Total
		if reply.Replay == nil || reply.Presentation == nil || reply.Presentation.SceneType != mode ||
			reply.Replay.TickRateHz <= 0 || reply.Replay.TotalTicks > 60*reply.Replay.TickRateHz ||
			len(reply.Rewards) != 0 || damage <= 0 || next.Best != max(last.Best, damage) ||
			next.Remaining != 3-i || next.Used != i || next.Bought != 0 {
			t.Fatalf("demon challenge %d failed to settle the fight: damage=%d status=%+v", i, damage, next)
		}
		verifyDeliverySpecialRetry(t, c, cmd, reply)
		t.Logf("demon challenge %d HTTP 200/0 and same-request replay: damage=%d, total=%d, best=%d, attempts=%d, replay=%d ticks",
			i, damage, next.Total, next.Best, next.Remaining, reply.Replay.TotalTicks)
		last = next
	}

	var board []pve.DemonRank
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, pve.Command{Mode: mode, Action: "rank", Count: 100}), &board)
	if firstAt.Before(cutoff) && time.Now().Before(cutoff) {
		index := slices.IndexFunc(board, func(row pve.DemonRank) bool { return row.PlayerID == card.Role.RoleID })
		if index < 0 || board[index].Position != index+1 || board[index].Damage != last.Best {
			t.Fatalf("demon rank does not reflect the best single attempt: rank=%d total=%d best=%d", index, last.Total, last.Best)
		}
		var stored int64
		err := db.QueryRow(`SELECT damage FROM pve_demon_scores WHERE server_id=? AND day_key=? AND origin_server_id=? AND role_id=?`,
			card.Role.ServerID, date, card.Role.OriginServerID, card.Role.RoleID).Scan(&stored)
		if err != nil || stored != last.Best {
			t.Fatalf("stored daily score=%d, want=%d: %v", stored, last.Best, err)
		}
		t.Logf("demon rank HTTP 200/0: rank=%d best=%d vs total=%d, MySQL score=%d", board[index].Position, last.Best, last.Total, stored)
	} else {
		t.Log("demon rank HTTP 200/0; the 22:00 scoring window was unavailable for the two fresh challenges")
	}

	if last.Total < start.Milestones[0].Minimum {
		t.Fatalf("the fixture accumulated %d damage, milestone 1 requires %d", last.Total, start.Milestones[0].Minimum)
	}
	reward := readDeliverySpecialPVE(t, c, claim)
	verifyDeliverySpecialRetry(t, c, claim, reward)
	duplicate := claim
	duplicate.RequestID = "demon-milestone-second-claim"
	c.post("pve.command", duplicate).decode(t, http.StatusConflict, 43003, nil)
	if !slices.Equal(reward.Rewards, start.Milestones[0].Grants) {
		t.Fatalf("demon milestone grants=%+v, want=%+v", reward.Rewards, start.Milestones[0].Grants)
	}
	c = reloginTutorialRole(t, c, login, card)
	var restored deliveryDemonView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &restored)
	last.Claimed = 1
	if !reflect.DeepEqual(restored, last) {
		t.Fatalf("demon status changed after relogin: got=%+v want=%+v", restored, last)
	}
	verifyDeliverySpecialReceipt(t, c, claim, reward)
	verifyDeliverySpecialGrants(t, enterBalance, c.balances(t), reward.Rewards)
	checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(mode, claim.RequestID, "milestone"), reward.Rewards)
	var stored deliveryDemonProgress
	readDeliverySpecialState(t, db, card.Role, mode, strconv.Itoa(date), &stored)
	if stored != restored.deliveryDemonProgress {
		t.Fatalf("demon MySQL progress=%+v, want=%+v", stored, restored.deliveryDemonProgress)
	}
	t.Logf("demon milestone HTTP 200/0, independent second claim HTTP 409/43003; relogin restores state, receipt and one ledger change per reward=%+v",
		reward.Rewards)
}

type deliveryBaguaHealth struct {
	HP  int64 `json:"hp"`
	Max int64 `json:"max_hp"`
}

type deliveryBaguaProgress struct {
	Week     int                         `json:"week"`
	Floor    int                         `json:"floor"`
	Power    int64                       `json:"power_snapshot"`
	Selected int                         `json:"selected_node"`
	Health   map[int]deliveryBaguaHealth `json:"health"`
	Relics   []string                    `json:"relics"`
	Pending  []string                    `json:"pending_relics"`
}

type deliveryBaguaChoice struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Power int64  `json:"power"`
}

type deliveryBaguaView struct {
	deliveryBaguaProgress
	Choices []deliveryBaguaChoice `json:"choices"`
	Resets  time.Time             `json:"resets_at"`
}

func TestRealBaguaMazeRoleAndCarry(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	c, login, card := createDeliveryRole(t, base, deliveryFixtureRealm, "bagua")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, c, "bagua-formation", 6, 6401)

	const mode = "bagua_maze"
	status := pve.Command{Mode: mode, Action: "status"}
	var state deliveryBaguaView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &state)
	week := clock.WeekStart(time.Now())
	if strconv.Itoa(state.Week) != week.Format("20060102") || state.Floor != 1 || state.Power <= 0 ||
		!state.Resets.Equal(week.AddDate(0, 0, 7)) || len(state.Health) != 0 {
		t.Fatalf("unexpected starting maze snapshot: %+v", state)
	}
	t.Logf("maze status HTTP 200/0: week=%d floor=%d power=%d resets=%s choices=%+v",
		state.Week, state.Floor, state.Power, state.Resets, state.Choices)

	var lastCommand pve.Command
	var lastReply pve.Result
	carryVerified, fountain := 0, false
	for state.Floor < 5 && (carryVerified == 0 || !fountain) {
		floor := state.Floor
		choice := chooseDeliveryBaguaNode(t, state, carryVerified > 0 && !fountain)
		before := c.balances(t)
		action := "challenge"
		if choice.ID == "fountain" {
			action = "choose"
		}
		cmd := pve.Command{Mode: mode, Action: action, Stage: floor, Choice: choice.Index, RequestID: fmt.Sprintf("bagua-floor-%d", floor)}
		reply := readDeliverySpecialPVE(t, c, cmd)
		verifyDeliverySpecialRetry(t, c, cmd, reply)
		var next deliveryBaguaView
		decodeTutorialData(t, reply, &next)
		if choice.ID == "fountain" {
			if reply.Replay != nil || !maps.Equal(next.Health, deliveryFountainHealth(state.Health)) {
				t.Fatalf("fountain floor %d health before=%+v after=%+v", floor, state.Health, next.Health)
			}
			fountain = true
			t.Logf("maze floor %d fountain HTTP 200/0 and same-request replay: before=%+v after=%+v", floor, state.Health, next.Health)
		} else {
			if reply.Replay == nil || reply.Replay.WinnerSide != 0 || reply.Presentation == nil || reply.Presentation.SceneType != mode ||
				len(next.Health) == 0 {
				t.Fatalf("maze floor %d choice=%s failed to settle as a victory: state=%+v", floor, choice.ID, next)
			}
			depleted := verifyDeliveryBaguaCarry(t, reply, state.Health)
			carryVerified += depleted
			t.Logf("maze floor %d %s index=%d HTTP 200/0 and same-request replay: %d injured units entered with saved HP, final HP=%+v",
				floor, choice.ID, choice.Index, depleted, next.Health)
		}
		if next.Floor != floor+1 || next.Selected != 0 || next.Power != state.Power || next.Week != state.Week || len(reply.Rewards) == 0 {
			t.Fatalf("maze floor %d failed to advance with rewards and the same snapshot: %+v grants=%+v", floor, next, reply.Rewards)
		}
		verifyDeliverySpecialGrants(t, before, c.balances(t), reply.Rewards)
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(mode, cmd.RequestID, "floor"), reply.Rewards)
		lastCommand, lastReply = cmd, reply
		state = next
		if len(state.Pending) > 0 {
			relic := pve.Command{Mode: mode, Action: "relic", Stage: state.Floor, Choice: 1, RequestID: cmd.RequestID + "-relic"}
			selected := readDeliverySpecialPVE(t, c, relic)
			verifyDeliverySpecialRetry(t, c, relic, selected)
			var afterRelic deliveryBaguaView
			decodeTutorialData(t, selected, &afterRelic)
			if afterRelic.Floor != state.Floor || !maps.Equal(afterRelic.Health, state.Health) ||
				len(afterRelic.Pending) != 0 || len(afterRelic.Relics) != len(state.Relics)+1 ||
				afterRelic.Relics[len(afterRelic.Relics)-1] != state.Pending[0] {
				t.Fatalf("maze floor %d did not save the chosen relic: %+v", floor, afterRelic)
			}
			t.Logf("maze floor %d relic HTTP 200/0 and same-request replay: %s", floor, state.Pending[0])
			state = afterRelic
		}
	}
	if carryVerified == 0 && !fountain {
		t.Fatal("maze verification did not expose injured units carrying HP or a fountain by the end of floor 4")
	}
	c = reloginTutorialRole(t, c, login, card)
	var restored deliveryBaguaView
	decodeTutorialData(t, readDeliverySpecialPVE(t, c, status), &restored)
	if !reflect.DeepEqual(restored, state) {
		t.Fatalf("maze relogin state differs: got=%+v want=%+v", restored, state)
	}
	verifyDeliverySpecialReceipt(t, c, lastCommand, lastReply)
	var stored deliveryBaguaProgress
	readDeliverySpecialState(t, db, card.Role, mode, strconv.Itoa(state.Week), &stored)
	if !reflect.DeepEqual(stored, state.deliveryBaguaProgress) {
		t.Fatalf("maze MySQL progress=%+v, want=%+v", stored, state.deliveryBaguaProgress)
	}
	t.Logf("maze relogin and MySQL verified: reached floor=%d, saved HP=%+v, relics=%v, injured carry observations=%d, fountain=%t",
		restored.Floor, restored.Health, restored.Relics, carryVerified, fountain)
}

func chooseDeliveryBaguaNode(t *testing.T, state deliveryBaguaView, fountain bool) deliveryBaguaChoice {
	t.Helper()
	if len(state.Choices) != 3 {
		t.Fatalf("maze floor %d has %d choices, want 3", state.Floor, len(state.Choices))
	}
	var guard, elite, spring deliveryBaguaChoice
	for i, choice := range state.Choices {
		if choice.Index != i+1 || choice.Name == "" {
			t.Fatalf("maze floor %d returned invalid choice: %+v", state.Floor, choice)
		}
		switch choice.ID {
		case "guard":
			guard = choice
		case "elite":
			elite = choice
		case "fountain":
			spring = choice
		case "merchant":
		default:
			t.Fatalf("maze floor %d returned an unknown choice: %+v", state.Floor, choice)
		}
	}
	if fountain && spring.Index != 0 {
		return spring
	}
	if guard.Index != 0 && guard.Power > 0 {
		return guard
	}
	if elite.Index != 0 && elite.Power > 0 {
		return elite
	}
	t.Fatalf("maze floor %d returned no eligible battle choice: %+v", state.Floor, state.Choices)
	return deliveryBaguaChoice{}
}

func verifyDeliveryBaguaCarry(t *testing.T, reply pve.Result, previous map[int]deliveryBaguaHealth) int {
	t.Helper()
	initial := make(map[string]int64)
	for _, event := range reply.Replay.Events {
		if event.Type == "charge" && event.Tick == 0 {
			initial[event.ActorID] = event.RemainHP
		}
	}
	depleted := 0
	for _, unit := range reply.Presentation.InitialUnits {
		prior, ok := previous[unit.GeneralID]
		if unit.Side != 0 || !ok {
			continue
		}
		if prior.HP <= 0 || initial[unit.UnitID] != prior.HP {
			t.Fatalf("general %d opened the replay with HP=%d, want prior=%+v", unit.GeneralID, initial[unit.UnitID], prior)
		}
		if prior.HP < prior.Max {
			depleted++
		}
	}
	return depleted
}

func deliveryFountainHealth(previous map[int]deliveryBaguaHealth) map[int]deliveryBaguaHealth {
	next := maps.Clone(previous)
	revive := 0
	for id, health := range next {
		if health.HP == 0 && (revive == 0 || id < revive) {
			revive = id
		}
	}
	for id, health := range next {
		if health.HP > 0 || id == revive {
			health.HP = min(health.Max, health.HP+max(1, health.Max/2))
			next[id] = health
		}
	}
	return next
}

func readDeliverySpecialPVE(t *testing.T, c deliveryRequestClient, cmd pve.Command) pve.Result {
	t.Helper()
	var result pve.Result
	response := c.post("pve.command", cmd)
	if response.status != http.StatusOK || response.Code != 0 {
		t.Logf("pve.command mode=%s action=%s stage=%d choice=%d request=%s", cmd.Mode, cmd.Action, cmd.Stage, cmd.Choice, cmd.RequestID)
	}
	response.decode(t, http.StatusOK, 0, &result)
	return result
}

func verifyDeliverySpecialRetry(t *testing.T, c deliveryRequestClient, cmd pve.Command, result pve.Result) {
	t.Helper()
	retry := readDeliverySpecialPVE(t, c, cmd)
	if !reflect.DeepEqual(retry, result) {
		t.Fatalf("%s %s changed on an identical request", cmd.Mode, cmd.RequestID)
	}
}

func verifyDeliverySpecialReceipt(t *testing.T, c deliveryRequestClient, cmd pve.Command, result pve.Result) {
	t.Helper()
	restored := readDeliverySpecialPVE(t, c, pve.Command{Mode: cmd.Mode, Action: "receipt", Reference: cmd.RequestID})
	if !reflect.DeepEqual(restored, result) {
		t.Fatalf("%s %s receipt changed after relogin", cmd.Mode, cmd.RequestID)
	}
}

func verifyDeliverySpecialGrants(t *testing.T, before, after map[string]int64, rewards []inventory.Delta) {
	t.Helper()
	expected := make(map[string]int64, len(rewards))
	for _, reward := range rewards {
		expected[reward.Asset] += reward.Amount
	}
	for asset, amount := range expected {
		if after[asset] != before[asset]+amount {
			t.Fatalf("%s balance moved from %d to %d, want net movement %d", asset, before[asset], after[asset], amount)
		}
	}
	if before["stamina"] != after["stamina"] {
		t.Fatalf("special PVE changed stamina: before=%d after=%d", before["stamina"], after["stamina"])
	}
}

func checkDeliverySpecialLedger(t *testing.T, db *sql.DB, role model.Role, key string, rewards []inventory.Delta) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT currency_type,delta FROM currency_ledger
		WHERE server_id=? AND origin_server_id=? AND player_id=? AND request_id=? ORDER BY line_no`,
		role.ServerID, role.OriginServerID, role.RoleID, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var stored []inventory.Delta
	for rows.Next() {
		var line inventory.Delta
		if err := rows.Scan(&line.Asset, &line.Amount); err != nil {
			t.Fatal(err)
		}
		stored = append(stored, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored, rewards) {
		t.Fatalf("reward ledger movements=%+v, want one per requested movement=%+v", stored, rewards)
	}
}

func readDeliverySpecialState(t *testing.T, db *sql.DB, role model.Role, mode, key string, state any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var raw []byte
	err := db.QueryRowContext(ctx, `SELECT state_json FROM pve_records WHERE server_id=? AND origin_server_id=? AND role_id=? AND mode=? AND record_key=?`,
		role.ServerID, role.OriginServerID, role.RoleID, mode, key).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, state); err != nil {
		t.Fatal(err)
	}
}
