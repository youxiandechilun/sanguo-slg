package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/arena"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

type deliveryArenaCutoffTeams struct {
	arena.TeamSnapshots
	actor   model.Role
	started chan struct{}
	release chan struct{}
}

func (s deliveryArenaCutoffTeams) Capture(ctx context.Context, actor model.Role, mode formation.Mode) (formation.Snapshot, error) {
	if actor == s.actor {
		select {
		case <-s.release:
		default:
			close(s.started)
			select {
			case <-s.release:
			case <-ctx.Done():
				return formation.Snapshot{}, ctx.Err()
			}
		}
	}
	return s.TeamSnapshots.Capture(ctx, actor, mode)
}

func TestRealArenaRankSettlement(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_ARENA_RANK_", "http://127.0.0.1:18103", "sanguo_delivery_arena_ladder_test")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Keep the independently running wall-clock job behind the injected cutoff.
	first := clock.DayStart(clock.Now()).AddDate(0, 0, 1).Add(20*time.Hour + 50*time.Minute)
	cutoff := first.Add(10 * time.Minute)
	day := first.Year()*10000 + int(first.Month())*100 + first.Day()
	checkDeliveryArenaEmpty(t, db, first, day)
	season := &deliverySeasonClock{}
	season.set(first)
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := arena.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}

	var roles [4]deliverySeasonRole
	rankRoster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	guardRoster := []int{1101, 1201, 1301, 1401, 1102, 1202}
	for i, level := range [4]int{18, 120, 65, 190} {
		c, credentials, card := createDeliveryRole(t, base, 1001, "arank")
		roles[i] = deliverySeasonRole{c, credentials, card}
		roster := rankRoster
		if i == 3 {
			roster = slices.Concat(rankRoster, guardRoster)
		}
		seedDeliveryDailyRole(t, db, card.Role, level, 0, roster)
		switch i {
		case 0:
			weakenDeliveryArenaFixture(t, db, card.Role, 10000, 6)
			saveDeliveryFormation(t, c, "arena-unranked-one", 1, 6401)
			before := c.balances(t)
			practice := doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "practice", RequestID: "arena-practice-without-seat"})
			if !practice.Practice || practice.Seat != nil || practice.HistoryGold != 0 || practice.Replay == nil ||
				practice.Presentation == nil || !reflect.DeepEqual(before, c.balances(t)) ||
				doDeliveryHistoryArenaCommand(t, c, arena.Command{Action: "status"}).Seat != nil {
				t.Fatal("one-squad unranked practice changed seats or assets")
			}
			t.Logf("native HTTP arena.practice: one-general PVE fallback, %d ticks, no seat or grant", practice.Replay.TotalTicks)
		case 3:
			weakenDeliveryArenaFixture(t, db, card.Role, 2000, 6)
		}
		if i == 3 {
			version := saveDeliveryArenaRankLineup(t, c, guardRoster, "arena-rank-guard")
			c.post("formation.defense.publish", formation.PublishRequest{RequestID: "arena-defense-six", Version: version}).decode(t, http.StatusOK, 0, nil)
			saveDeliveryArenaRankLineup(t, c, rankRoster, "arena-rank-offense")
			continue
		}
		saveDeliveryFormation(t, c, "arena-lineup-six", 6, 6401)
		version := copyDeliveryConflictFormation(t, c, formation.Arena, 6, "arena-rank-formation")
		if i == 0 {
			c.post("arena.enter", map[string]string{"request_id": "arena-unpublished"}).decode(t, http.StatusConflict, 40961, nil)
			t.Log("native HTTP arena.enter: unpublished six-general preset rejected HTTP 409/40961")
		}
		c.post("formation.defense.publish", formation.PublishRequest{RequestID: "arena-defense-six", Version: version}).decode(t, http.StatusOK, 0, nil)
	}

	gate := deliveryArenaCutoffTeams{TeamSnapshots: deps.teams, actor: roles[3].card.Role, started: make(chan struct{}), release: make(chan struct{})}
	mode := arena.NewService(rules, arena.NewMySQLRepo(db, deps.ids), gate, deps.accounts, deps.assets, deps.mailbox,
		func() (string, *battle.RuleSet) { data := deps.catalog.Battle(); return data.Version, data.Rules }, season.now).
		WithReportWindow(7*24*time.Hour, 20)
	harness := deps.handler(t, arena.NewHandler(mode))
	release := sync.OnceFunc(func() { close(gate.release) })
	defer release()
	var clients [4]deliveryRequestClient
	status := arena.Command{Action: "status"}
	for i, role := range roles {
		clients[i] = role.use(harness)
		before := role.route.balances(t)[inventory.Gold]
		entry := doDeliveryHistoryArenaCommand(t, clients[i], arena.Command{Action: "enter", RequestID: "arena-join"})
		grant := int64(200)
		if i == 0 {
			grant = 300
		}
		if entry.Seat == nil || entry.Seat.Rank != i+1 || entry.Seat.Best != i+1 || entry.Seat.Revision != 1 ||
			entry.Remaining != 5 || entry.HistoryGold != grant || role.route.balances(t)[inventory.Gold]-before != grant {
			t.Fatalf("tail entry role %d: seat=%+v remaining=%d history=%d", i, entry.Seat, entry.Remaining, entry.HistoryGold)
		}
	}
	t.Log("HTTP arena.enter: four authenticated roles entered ranks 1,2,3,4 with 5 attempts; first entry grants 300,200,200,200")

	refresh := arena.Command{Action: "refresh", RequestID: "arena-refresh"}
	list := doDeliveryHistoryArenaCommand(t, clients[2], refresh)
	if len(list.Candidates) != 2 || list.Candidates[0].Role != roles[1].card.Role || list.Candidates[1].Role != roles[0].card.Role ||
		list.RefreshAt == nil || !list.RefreshAt.Equal(first.Add(10*time.Second)) {
		t.Fatalf("rank 3 candidates or refresh timer disagree: %+v", list)
	}
	if again := doDeliveryHistoryArenaCommand(t, clients[2], refresh); !reflect.DeepEqual(list, again) {
		t.Fatal("candidate refresh retry changed the original response")
	}
	clients[2].post("arena.refresh", map[string]string{"request_id": "arena-refresh-too-early"}).decode(t, http.StatusTooManyRequests, 42961, nil)
	clients[2].post("arena.challenge", map[string]string{"request_id": "arena-unlisted", "target_role_id": strconv.FormatInt(roles[3].card.RoleID, 10)}).
		decode(t, http.StatusConflict, 40961, nil)
	season.set(first.Add(10 * time.Second))
	if next := doDeliveryHistoryArenaCommand(t, clients[2], arena.Command{Action: "refresh", RequestID: "arena-refresh-after-cooldown"}); next.RefreshAt == nil || !next.RefreshAt.Equal(first.Add(20*time.Second)) {
		t.Fatal("candidate refresh did not reopen at ten seconds")
	}

	challenge := func(actor, defender int, key string) arena.Result {
		return doDeliveryHistoryArenaCommand(t, clients[actor], arena.Command{Action: "challenge", RequestID: key, Target: roles[defender].card.RoleID})
	}
	captured := challenge(2, 0, "arena-first-c")
	verifyDeliveryArenaFight(t, captured, 0, 1, 4, 100)
	won := challenge(1, 2, "arena-first-b")
	verifyDeliveryArenaFight(t, won, 0, 1, 4, 100)
	if retry := challenge(1, 2, "arena-first-b"); !reflect.DeepEqual(won, retry) {
		t.Fatal("ranked retry did not return the original battle receipt")
	}
	wantRanks := [4]int{3, 1, 2, 4}
	wantRevision := [4]int64{2, 2, 3, 1}
	for i, rank := range wantRanks {
		view := doDeliveryHistoryArenaCommand(t, clients[i], status)
		if view.Seat == nil || view.Seat.Rank != rank || view.Seat.Revision != wantRevision[i] || view.Seat.Role != roles[i].card.Role {
			t.Fatalf("role %d after swaps, expected seat %d with revision %d, got %+v", i, rank, wantRevision[i], view.Seat)
		}
	}
	t.Logf("HTTP arena.challenge: rank 3→1 (%d ticks), another role rank 2→1 (%d ticks), each breaks #1 for +100; replay did not double-charge",
		captured.Replay.TotalTicks, won.Replay.TotalTicks)

	for i := 1; i <= 5; i++ {
		lost := challenge(0, 1, fmt.Sprintf("arena-attempt-%d", i))
		verifyDeliveryArenaFight(t, lost, 1, 3, 5-i, 0)
	}
	target := strconv.FormatInt(roles[1].card.RoleID, 10)
	clients[0].post("arena.challenge", map[string]string{"request_id": "arena-sixth", "target_role_id": target}).decode(t, http.StatusConflict, 40963, nil)
	practice := doDeliveryHistoryArenaCommand(t, clients[0], arena.Command{Action: "practice", RequestID: "arena-practice-exhausted", Target: roles[1].card.RoleID})
	exhausted := doDeliveryHistoryArenaCommand(t, clients[0], status)
	if !practice.Practice || practice.Seat != nil || practice.HistoryGold != 0 || practice.Replay == nil ||
		exhausted.Seat == nil || exhausted.Seat.Rank != 3 || exhausted.Seat.Best != 1 || exhausted.Remaining != 0 {
		t.Fatal("practice after exhaustion changed the ladder or attempt counter")
	}
	t.Logf("five ranked defeats exhausted the daily limit; sixth HTTP 409/40963; practice vs a player still returned %d ticks", practice.Replay.TotalTicks)

	season.set(cutoff.Add(-time.Second))
	settle := func() {
		t.Helper()
		if err := mode.Settle(ctx, 1001, season.now()); err != nil {
			t.Fatal(err)
		}
	}
	settle()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM arena_days WHERE server_id=1001").Scan(&count); err != nil || count != 0 {
		t.Fatalf("20:59:59 snapshot count=%d error=%v", count, err)
	}

	pendingKey := "arena-before-cutoff"
	pendingBody := map[string]string{"request_id": pendingKey, "target_role_id": target}
	pending := make(chan deliveryResponse, 1)
	go func() { pending <- clients[3].post("arena.challenge", pendingBody) }()
	select {
	case <-gate.started:
	case <-ctx.Done():
		t.Fatal("the ranked request did not reach battle capture")
	}
	season.set(cutoff)
	settle()
	release()
	var stale arena.Result
	(<-pending).decode(t, http.StatusOK, 0, &stale)
	if !stale.Stale || stale.Replay == nil || stale.Presentation == nil || stale.Replay.WinnerSide != 0 ||
		stale.Seat == nil || stale.Seat.Rank != 4 || stale.Remaining != 5 || stale.HistoryGold != 0 {
		t.Fatal("ranked battle crossing 21:00 changed rank or charged its attempts")
	}
	if retried := challenge(3, 1, pendingKey); !reflect.DeepEqual(retried, stale) {
		t.Fatal("stale rank battle recovery changed the stored replay")
	}
	t.Logf("Shanghai 20:59:59 no snapshot, 21:00:00 settled; crossing battle retained %d ticks with stale=true and no attempt charge",
		stale.Replay.TotalTicks)

	season.set(cutoff.Add(time.Second))
	afterCutoff := challenge(3, 1, "arena-first-d")
	verifyDeliveryArenaFight(t, afterCutoff, 0, 1, 4, 100)
	if dropped := doDeliveryHistoryArenaCommand(t, clients[1], status); dropped.Seat == nil || dropped.Seat.Rank != 4 || dropped.Seat.Best != 1 {
		t.Fatal("a post-cutoff victory failed to change the live ladder")
	}
	checkDeliveryArenaFrozenRanks(t, db, day, roles, wantRanks)
	reclaimed := challenge(1, 3, "arena-reclaim-b")
	verifyDeliveryArenaFight(t, reclaimed, 0, 1, 3, 0)
	settle()
	t.Logf("post-freeze rank changes still allowed: challenger took #1 (%d ticks), former leader reclaimed #1 (%d ticks) for zero history gold",
		afterCutoff.Replay.TotalTicks, reclaimed.Replay.TotalTicks)

	season.set(clock.DayStart(first).AddDate(0, 0, 1))
	for i, role := range roles {
		fresh := reloginTutorialRole(t, role.route, role.login, role.card)
		if fresh.token == role.route.token {
			t.Fatal("relogin did not switch to a fresh selected role token")
		}
		var result arena.Result
		// The native wall clock is still on the original day; the cutoff harness verifies midnight semantics.
		fresh.post("arena.status", struct{}{}).decode(t, http.StatusOK, 0, &result)
		if result.Seat == nil || result.Seat.Rank != wantRanks[i] || result.Seat.Best != 1 ||
			result.Seat.Role != role.card.Role || result.Remaining != [4]int{0, 3, 4, 4}[i] {
			t.Fatalf("native role %d did not recover current and best ranks or today's attempts: %+v", i, result)
		}
		clients[i].token = fresh.token
		reset := doDeliveryHistoryArenaCommand(t, clients[i], status)
		if reset.Seat == nil || reset.Seat.Rank != wantRanks[i] || reset.Seat.Best != 1 || reset.Remaining != 5 {
			t.Fatalf("Shanghai midnight did not restore five attempts: role %d result=%+v", i, reset)
		}
		expected := int64(200)
		if i == 1 {
			expected = 300
		}
		claimDeliveryArenaRankMail(t, fresh, expected)
		checkDeliveryArenaLedger(t, db, role.card.Role, [4]int{1, 2, 2, 2}[i])
	}
	checkDeliveryArenaFrozenRanks(t, db, day, roles, wantRanks)
	report := readDeliveryStoredReport(t, db, "arena_receipts", roles[1].card.Role, "arena-first-b")
	var replay arena.Result
	roles[1].route.token = clients[1].token
	roles[1].route.post("arena.report", encodeDeliveryReportID(report.ID)).decode(t, http.StatusOK, 0, &replay)
	if !reflect.DeepEqual(won, replay) {
		t.Fatal("relogin did not restore the original ranked report")
	}
	t.Logf("day=%d frozen payout B/C/A/D=300/200/200/200 once per role; native relogin preserved ranks, bests, and report %d; controlled 00:00 restored 5 attempts",
		day, report.ID)
}

func verifyDeliveryArenaFight(t *testing.T, got arena.Result, winner, rank, remaining int, gold int64) {
	t.Helper()
	if got.Practice || got.Stale || got.Replay == nil || got.Presentation == nil || got.Replay.WinnerSide != winner ||
		got.Seat == nil || got.Seat.Rank != rank || got.Remaining != remaining || got.HistoryGold != gold {
		actualWinner := -1
		if got.Replay != nil {
			actualWinner = got.Replay.WinnerSide
		}
		t.Fatalf("expected winner=%d rank=%d remaining=%d gold=%d: winner=%d seat=%+v remaining=%d gold=%d",
			winner, rank, remaining, gold, actualWinner, got.Seat, got.Remaining, got.HistoryGold)
	}
}

func weakenDeliveryArenaFixture(t *testing.T, db *sql.DB, role model.Role, beforeGeneralID int, want int64) {
	t.Helper()
	update, err := db.Exec(`UPDATE player_generals SET level=1,star=1,cultivation=0,passive_lv=1,ult_lv=1
		WHERE server_id=? AND player_id=? AND general_cfg_id<?`, role.ServerID, role.RoleID, beforeGeneralID)
	checkFixtureRows(t, update, err, want)
}

func saveDeliveryArenaRankLineup(t *testing.T, c deliveryRequestClient, generals []int, key string) int64 {
	t.Helper()
	var owned []formation.OwnedGeneral
	c.post("formation.owned", struct{}{}).decode(t, http.StatusOK, 0, &owned)
	members := make([]formation.Selection, 0, len(generals))
	for i, id := range generals {
		pos := slices.IndexFunc(owned, func(g formation.OwnedGeneral) bool { return g.GeneralID == id })
		if pos < 0 {
			t.Fatalf("lineup fixture is missing general %d", id)
		}
		members = append(members, formation.Selection{Row: (i + 1) % 3, Col: 3 - i/3, GeneralInstanceID: owned[pos].InstanceID})
	}
	var presets []formation.Preset
	c.post("formation.list", struct{}{}).decode(t, http.StatusOK, 0, &presets)
	current := slices.IndexFunc(presets, func(p formation.Preset) bool { return p.Mode == formation.Arena })
	if current < 0 {
		t.Fatal("arena preset is not available")
	}
	var result formation.WriteResult
	c.post("formation.save", formation.SaveRequest{RequestID: key, Mode: formation.Arena, Version: presets[current].Version,
		Draft: formation.Draft{Squads: []formation.Squad{{Members: members, CommanderInstanceID: members[0].GeneralInstanceID}}}}).
		decode(t, http.StatusOK, 0, &result)
	return result.Version
}

func checkDeliveryArenaFrozenRanks(t *testing.T, db *sql.DB, day int, roles [4]deliverySeasonRole, ranks [4]int) {
	t.Helper()
	var data []byte
	var delivered bool
	if err := db.QueryRow("SELECT snapshot_json,delivered FROM arena_days WHERE server_id=1001 AND game_day=?", day).Scan(&data, &delivered); err != nil || !delivered {
		t.Fatalf("missing delivered freeze for %d: delivered=%v error=%v", day, delivered, err)
	}
	var rows []arena.RewardRow
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) != len(roles) {
		t.Fatalf("unexpected freeze length %d: %v", len(rows), err)
	}
	for i, rank := range ranks {
		gold := int64(200)
		if rank == 1 {
			gold = 300
		}
		if want := (arena.RewardRow{Role: roles[i].card.Role, Rank: rank, Gold: gold}); rows[rank-1] != want {
			t.Fatalf("frozen rank %d changed: got %+v, want %+v", rank, rows[rank-1], want)
		}
	}
}

func claimDeliveryArenaRankMail(t *testing.T, c deliveryRequestClient, gold int64) {
	t.Helper()
	var page mail.Page
	c.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &page)
	matches := slices.DeleteFunc(page.Letters, func(row mail.Letter) bool { return row.Subject != "校场演武每日排名奖励" })
	expected := []inventory.Delta{{Asset: inventory.Gold, Amount: gold}}
	if len(matches) != 1 || matches[0].ClaimedAt != nil || matches[0].Category != mail.CategoryRankReward ||
		!slices.Equal(matches[0].Grants, expected) {
		t.Fatalf("expected one unclaimed arena rank letter with %+v, got %+v", expected, matches)
	}
	before := c.balances(t)
	body := map[string]string{"mail_id": strconv.FormatInt(matches[0].ID, 10)}
	var claimed, again mail.Letter
	c.post("mail.claim", body).decode(t, http.StatusOK, 0, &claimed)
	c.post("mail.claim", body).decode(t, http.StatusOK, 0, &again)
	if claimed.ClaimedAt == nil || !reflect.DeepEqual(claimed, again) {
		t.Fatal("mail claim retry did not return the original claim")
	}
	verifyDeliverySpecialGrants(t, before, c.balances(t), expected)
}

func checkDeliveryArenaLedger(t *testing.T, db *sql.DB, role model.Role, milestoneRows int) {
	t.Helper()
	var count int
	var sum int64
	err := db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(delta),0) FROM currency_ledger WHERE server_id=? AND origin_server_id=?
		AND player_id=? AND currency_type='gold' AND reason='arena.milestone'`,
		role.ServerID, role.OriginServerID, role.RoleID).Scan(&count, &sum)
	if err != nil || count != milestoneRows || sum != 300 {
		t.Fatalf("arena history ledger role=%d count=%d sum=%d error=%v", role.RoleID, count, sum, err)
	}
}

func checkDeliveryArenaEmpty(t *testing.T, db *sql.DB, started time.Time, day int) {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM arena_ladders WHERE server_id=1001) +
		(SELECT COUNT(*) FROM arena_seats WHERE server_id=1001) +
		(SELECT COUNT(*) FROM arena_days WHERE server_id=1001)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("arena fixture requires an unused ladder, seats and daily snapshots: found %d records: %v", count, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := dbtx.Within(ctx, db, func(tx context.Context) error {
			q := dbtx.Queryer(tx, db)
			if _, err := q.ExecContext(tx, `DELETE d FROM arena_days d JOIN arena_ladders a ON d.server_id=a.server_id
				WHERE d.server_id=1001 AND a.started_ms=? AND d.game_day=?`, started.UnixMilli(), day); err != nil {
				return err
			}
			if _, err := q.ExecContext(tx, `DELETE s FROM arena_seats s JOIN arena_ladders a ON s.server_id=a.server_id
				WHERE s.server_id=1001 AND a.started_ms=?`, started.UnixMilli()); err != nil {
				return err
			}
			_, err := q.ExecContext(tx, "DELETE FROM arena_ladders WHERE server_id=1001 AND started_ms=?", started.UnixMilli())
			return err
		})
		if err != nil {
			t.Errorf("isolated arena fixture cleanup: %v", err)
		}
	})
}
