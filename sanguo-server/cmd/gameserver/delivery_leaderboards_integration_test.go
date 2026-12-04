package main

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/leaderboard"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/sandtable"
	"sanguo-server/internal/sheji"
)

func openDeliveryLeaderboards(t *testing.T) (deliveryRequestClient, *sql.DB, *redis.Client) {
	t.Helper()
	c, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_LEADERBOARD_", "http://127.0.0.1:18095", "sanguo_delivery_leaderboard_test")
	if _, err := db.Exec(`UPDATE game_servers SET opened_at=LEAST(opened_at,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 10 DAY))
		WHERE server_id=1001 AND status=1`); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16399", DB: 12})
	t.Cleanup(func() { _ = rdb.Close() })
	return c, db, rdb
}

func readDeliveryLeaderboard(t *testing.T, c deliveryRequestClient, board string, week int) leaderboard.Result {
	t.Helper()
	var result leaderboard.Result
	c.post("leaderboard.list", leaderboard.Request{Board: board, Week: week}).decode(t, http.StatusOK, 0, &result)
	if result.Board != board || result.UpdatedAt.IsZero() || result.Entries == nil {
		t.Fatalf("incomplete leaderboard result: %+v", result)
	}
	return result
}

func deliveryBoardRole(t *testing.T, db *sql.DB, c deliveryRequestClient, realm int64, prefix string, roster []int) deliverySeasonRole {
	t.Helper()
	session, login, card := createDeliveryRole(t, c, realm, prefix)
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
	saveDeliveryFormation(t, session, "board-primary", len(roster), 6401)
	return deliverySeasonRole{session, login, card}
}

func TestRealPowerAndLegionLeaderboards(t *testing.T) {
	base, db, rdb := openDeliveryLeaderboards(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	base.post("leaderboard.list", leaderboard.Request{Board: leaderboard.Power}).decode(t, http.StatusUnauthorized, 40101, nil)
	const otherRealm = 902
	if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at)
		VALUES(902,'排行榜-隔离原区',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 10 DAY))`); err != nil {
		t.Fatal(err)
	}
	roster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	a := deliveryBoardRole(t, db, base, 1001, "rankpwr", roster)
	b := deliveryBoardRole(t, db, base, 1001, "rankmem", []int{6401})
	c := deliveryBoardRole(t, db, base, otherRealm, "rankiso", roster)
	copyDeliveryConflictFormation(t, a.route, formation.Arena, len(roster), "board-strong-arena")
	saveDeliveryFormation(t, a.route, "board-a-narrow-primary", 1, 6401)
	a.route.post("leaderboard.list", leaderboard.Request{Board: leaderboard.Power, Week: 20261207}).decode(t, http.StatusBadRequest, 40901, nil)
	snapshot := newDeliverySeasonDependencies(t, db)
	aPowers, _, err := snapshot.teams.RankedPowers(ctx, a.card.Role)
	if err != nil {
		t.Fatal(err)
	}
	bPowers, _, err := snapshot.teams.RankedPowers(ctx, b.card.Role)
	if err != nil {
		t.Fatal(err)
	}
	power := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	otherPower := readDeliveryLeaderboard(t, b.route, leaderboard.Power, 0)
	if aPowers.Strongest <= aPowers.Primary || aPowers.Strongest <= bPowers.Strongest || power.ServerID != 1001 ||
		power.Mine == nil || otherPower.Mine == nil || power.Mine.Rank >= otherPower.Mine.Rank ||
		power.Mine.ID != strconv.FormatInt(a.card.RoleID, 10) || power.Mine.Score != strconv.FormatInt(aPowers.Strongest, 10) ||
		slices.ContainsFunc(power.Entries, func(row leaderboard.Entry) bool { return row.OriginServerID != 1001 }) {
		t.Fatalf("native power ranking did not use each player's highest real saved team: %+v (%+v vs %+v)", power, aPowers, bPowers)
	}
	isolated := readDeliveryLeaderboard(t, c.route, leaderboard.Power, 0)
	if isolated.ServerID != otherRealm || isolated.Mine == nil || isolated.Mine.ID != strconv.FormatInt(c.card.RoleID, 10) ||
		slices.ContainsFunc(isolated.Entries, func(row leaderboard.Entry) bool { return row.OriginServerID != otherRealm }) {
		t.Fatalf("power board leaked across realms: %+v", isolated)
	}

	key := cache.KeyRankPower(1001)
	values, err := rdb.ZRangeWithScores(ctx, key, 0, -1).Result()
	if err != nil || len(values) != len(power.Entries)+1 || len(values) < 3 || values[0].Score != 0 || values[1].Score != 1 || values[2].Score != 2 {
		t.Fatalf("Redis did not contain an ordinal ZSET: len=%d err=%v", len(values), err)
	}
	hit := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	if !reflect.DeepEqual(hit, power) {
		t.Fatal("Redis hit changed the score strings or response timestamp")
	}
	if err := rdb.Set(ctx, key, "fixture-invalid-redis-type", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	recovered := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	if !slices.Equal(recovered.Entries, power.Entries) || !recovered.UpdatedAt.After(hit.UpdatedAt) ||
		rdb.Type(ctx, key).Val() != "zset" {
		t.Fatal("an unavailable Redis ranking did not recover from MySQL")
	}
	disconnected := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16399", DB: 12})
	if err := disconnected.Close(); err != nil {
		t.Fatal(err)
	}
	fallback := leaderboard.NewService(db, disconnected, snapshot.teams, nil, nil, clock.Now)
	fallbackHarness := snapshot.handler(t, fallback)
	direct := readDeliveryLeaderboard(t, a.use(fallbackHarness), leaderboard.Power, 0)
	if !slices.Equal(power.Entries, direct.Entries) || !reflect.DeepEqual(power.Mine, direct.Mine) {
		t.Fatal("closed Redis client changed the authoritative SQL ranking")
	}

	var legion imperial.Legion
	doDeliveryLegionWrite(t, a.route, imperial.Command{Action: "create", Name: "军功主队验收" + strconv.FormatInt(a.card.RoleID, 36),
		Open: true, RequestID: "board-legion-create"}, &legion)
	solo := readDeliveryLeaderboard(t, a.route, leaderboard.Legion, 0)
	if solo.Mine == nil || solo.Mine.ID != strconv.FormatInt(legion.ID, 10) || solo.Mine.Score != strconv.FormatInt(aPowers.Primary, 10) {
		t.Fatalf("legion ranking source differed from its member's primary squad: %+v", solo)
	}
	var joined imperial.Legion
	doDeliveryLegionWrite(t, b.route, imperial.Command{Action: "apply", Legion: legion.ID, RequestID: "board-legion-join"}, &joined)
	together := readDeliveryLeaderboard(t, b.route, leaderboard.Legion, 0)
	if together.Mine == nil || together.Mine.ID != solo.Mine.ID || together.Mine.Score != strconv.FormatInt(aPowers.Primary+bPowers.Primary, 10) {
		t.Fatalf("legion ranking did not immediately include the new member's primary squad: %+v", together)
	}
	isolatedLegion := readDeliveryLeaderboard(t, c.route, leaderboard.Legion, 0)
	if len(isolatedLegion.Entries) != 0 || isolatedLegion.Mine != nil {
		t.Fatalf("different realm saw foreign legion: %+v", isolatedLegion)
	}

	if err := snapshot.assets.ApplyWithReason(ctx, a.card.Role, "board-upgrade-fixture", "delivery.fixture",
		[]inventory.Delta{{Asset: "equip_stone", Amount: 100}}); err != nil {
		t.Fatal(err)
	}
	upgradeTutorialHero(t, a.route, 6401, 7, 1, "weapon")
	increased := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	currentPowers, _, err := snapshot.teams.RankedPowers(ctx, a.card.Role)
	if err != nil || currentPowers.Strongest <= aPowers.Strongest || currentPowers.Primary <= aPowers.Primary ||
		increased.Mine == nil || increased.Mine.Score != strconv.FormatInt(currentPowers.Strongest, 10) {
		t.Fatalf("real gear upgrade did not update authoritative player rankings: %+v %+v %v", increased, currentPowers, err)
	}
	increasedLegion := readDeliveryLeaderboard(t, a.route, leaderboard.Legion, 0)
	if increasedLegion.Mine == nil || increasedLegion.Mine.Score != strconv.FormatInt(currentPowers.Primary+bPowers.Primary, 10) {
		t.Fatalf("real gear upgrade did not update the same member's total in the legion ranking: %+v", increasedLegion)
	}
	var removed model.Role
	doDeliveryLegionWrite(t, b.route, imperial.Command{Action: "leave", RequestID: "board-legion-leave"}, &removed)
	left := readDeliveryLeaderboard(t, b.route, leaderboard.Legion, 0)
	i := slices.IndexFunc(left.Entries, func(row leaderboard.Entry) bool { return row.ID == solo.Mine.ID })
	if left.Mine != nil || i < 0 || left.Entries[i].Score != strconv.FormatInt(currentPowers.Primary, 10) {
		t.Fatalf("former member remained in the lineage or score: %+v", left)
	}
	a.route = reloginTutorialRole(t, a.route, a.login, a.card)
	if restored := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0); restored.Mine == nil || *restored.Mine != *increased.Mine {
		t.Fatal("player power placement changed after role re-selection")
	}
	t.Logf("realm separation 1001/902, Redis ZSET warm hit and fallback for wrong key type and closed client, highest saved squad %d→%d, primary squad %d→%d, real legion join/leave and gear mutation updated the rankings",
		aPowers.Strongest, currentPowers.Strongest, aPowers.Primary, currentPowers.Primary)

	if os.Getenv("SANGUO_TEST_LEADERBOARD_EXPORT_LOGIN") == "1" {
		exportDeliveryWindowsRole(t, "unity-18095-leaderboard.json", a.route, a.login, a.card, map[string]any{
			"power_score": increased.Mine.Score, "legion_score": left.Entries[i].Score,
		})
	}
	precise := deliveryBoardRole(t, db, base, otherRealm, "rprec", []int{6401})
	checkLeaderboardPrecision(t, ctx, db, rdb, c, precise)
}

func checkLeaderboardPrecision(t *testing.T, ctx context.Context, db *sql.DB, rdb *redis.Client, a, b deliverySeasonRole) {
	t.Helper()
	var large int64
	if err := db.QueryRowContext(ctx, `SELECT GREATEST(COALESCE(MAX(board.strongest),0)+5,9007199254740992)
		FROM leaderboard_player_power board JOIN players p ON p.origin_server_id=board.origin_server_id AND p.player_id=board.role_id
		WHERE p.server_id=?`, a.card.ServerID).Scan(&large); err != nil {
		t.Fatal(err)
	}
	// Isolated projection fixture: adjacent integers beyond the precise range of a Redis score.
	// Player B reaches the larger value earlier but A reached the eventual tied score earlier.
	for i, role := range []model.Role{a.card.Role, b.card.Role} {
		value := large + int64(i)
		result, err := db.ExecContext(ctx, `UPDATE leaderboard_player_power SET strongest=? WHERE origin_server_id=? AND role_id=?`,
			value, role.OriginServerID, role.RoleID)
		checkFixtureRows(t, result, err, 1)
		if _, err := db.ExecContext(ctx, `INSERT INTO leaderboard_reached(board,scope_id,entity_id,score,reached_micros) VALUES('power',?,?,?,?)`,
			role.OriginServerID, role.RoleID, value, 10-i); err != nil {
			t.Fatal(err)
		}
	}
	key := cache.KeyRankPower(int32(a.card.ServerID))
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	distinct := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	if distinct.Entries[0].ID != strconv.FormatInt(b.card.RoleID, 10) || distinct.Entries[0].Score != strconv.FormatInt(large+1, 10) ||
		distinct.Entries[1].Score != strconv.FormatInt(large, 10) || !reflect.DeepEqual(distinct, readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)) {
		t.Fatalf("nearby 64-bit values collapsed in MySQL or Redis: %+v", distinct)
	}
	if _, err := db.ExecContext(ctx, `UPDATE leaderboard_player_power SET strongest=? WHERE origin_server_id=? AND role_id=?`,
		large, b.card.OriginServerID, b.card.RoleID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO leaderboard_reached(board,scope_id,entity_id,score,reached_micros) VALUES('power',?,?,?,?)`,
		b.card.OriginServerID, b.card.RoleID, large, 11); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	tied := readDeliveryLeaderboard(t, b.route, leaderboard.Power, 0)
	if tied.Entries[0].ID != strconv.FormatInt(a.card.RoleID, 10) || tied.Mine == nil || tied.Mine.Rank != 2 {
		t.Fatalf("same score must order by first attained time: %+v", tied)
	}
	if _, err := db.ExecContext(ctx, `UPDATE leaderboard_reached SET reached_micros=10
		WHERE board='power' AND scope_id=? AND entity_id=? AND score=?`, b.card.OriginServerID, b.card.RoleID, large); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	sameMoment := readDeliveryLeaderboard(t, b.route, leaderboard.Power, 0)
	if sameMoment.Entries[0].ID != strconv.FormatInt(a.card.RoleID, 10) || sameMoment.Mine == nil || sameMoment.Mine.Rank != 2 {
		t.Fatal("equal scores attained in the same instant did not order by role ID")
	}
	fixtureOutsideTop100(t, ctx, db, a, large)
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	outside := readDeliveryLeaderboard(t, b.route, leaderboard.Power, 0)
	other := readDeliveryLeaderboard(t, a.route, leaderboard.Power, 0)
	if len(outside.Entries) != 100 || outside.Mine == nil || outside.Mine.Rank != 103 || other.Mine == nil || other.Mine.Rank != 102 ||
		!slices.Equal(outside.Entries, other.Entries) {
		t.Fatalf("outside-top-100 viewers did not get their own full placement: first=%+v second=%+v", outside.Mine, other.Mine)
	}
	t.Logf("exact score fixture distinguished %d and %d on SQL fallback and Redis hit; ties used time then role ID; top 100 and separate own ranks 102/103 remained visible", large, large+1)
}

func fixtureOutsideTop100(t *testing.T, ctx context.Context, db *sql.DB, sample deliverySeasonRole, baseScore int64) {
	t.Helper()
	deps := newDeliverySeasonDependencies(t, db)
	version := deps.teams.RankCatalogVersion()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := int64(1); i <= 101; i++ {
		id, err := deps.ids.Next()
		if err != nil {
			t.Fatal(err)
		}
		name := "榜验" + strconv.FormatInt(id, 36)
		server := sample.card.ServerID
		_, err = tx.ExecContext(ctx, `INSERT INTO players(player_id,server_id,origin_server_id,account_id,nickname,nickname_key,avatar,level)
			VALUES(?,?,?,?,?,?,?,1)`, id, server, server, "leaderboard-fixture-"+strconv.FormatInt(id, 36), name, name, "officer")
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO leaderboard_player_power(origin_server_id,role_id,strongest,primary_power,catalog_version)
				VALUES(?,?,?,0,?)`, server, id, baseScore+i, version)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO leaderboard_reached(board,scope_id,entity_id,score,reached_micros)
				VALUES('power',?,?,?,20)`, server, id, baseScore+i)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestRealShejiLeaderboardCurrentAndFrozen(t *testing.T) {
	base, db, rdb := openDeliveryLeaderboards(t)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	const realm = 902
	if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO game_servers(server_id,server_name,status,opened_at)
		VALUES(902,'排行榜-隔离原区',1,DATE_SUB(UTC_TIMESTAMP(),INTERVAL 10 DAY))`); err != nil {
		t.Fatal(err)
	}
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := sheji.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}
	monday := clock.WeekStart(clock.Now()).AddDate(0, 0, 7)
	var storedWeek int
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(week_key),0) FROM sheji_seasons WHERE server_id=?", realm).Scan(&storedWeek); err != nil {
		t.Fatal(err)
	}
	if storedWeek > 0 {
		prior, err := time.ParseInLocation("20060102", strconv.Itoa(storedWeek), clock.Location())
		if err != nil {
			t.Fatal(err)
		}
		if !prior.Before(monday) {
			monday = prior.AddDate(0, 0, 7)
		}
	}
	at := &deliverySeasonClock{}
	at.set(monday.Add(time.Hour))
	mode := sheji.NewService(rules, sheji.NewMySQLRepo(db, deps.ids), cache.NewRedisLocker(rdb),
		deps.teams, deps.accounts, account.NewMySQLRepo(db), deps.assets, deps.mailbox, deps.catalog.EncounterCatalog, at.now)
	board := leaderboard.NewService(db, rdb, deps.teams, mode, nil, at.now)
	harness := deps.handler(t, sheji.NewHandler(mode), board)
	var active [2]deliverySeasonRole
	for i, tier := range []string{"rare", "normal"} {
		player := deliveryBoardRole(t, db, base, realm, "ranksh", []int{6101, 6201, 6301, 6401, 6102, 6202})
		active[i] = player
		copyDeliveryConflictFormation(t, player.route, formation.Sheji, 6, "board-sheji-defense")
		c := player.use(harness)
		var listed sheji.Result
		c.post("sheji.command", sheji.Command{Action: "list"}).decode(t, http.StatusOK, 0, &listed)
		pos := slices.IndexFunc(listed.Cities, func(city sheji.CityView) bool { return city.Tier == tier && city.Owner == nil })
		if pos < 0 {
			t.Fatalf("no neutral %s city for new leaderboard character", tier)
		}
		city := listed.Cities[pos]
		var won sheji.Result
		c.post("sheji.command", sheji.Command{Action: "challenge", City: city.ID, Version: &city.Version,
			RequestID: "leaderboard-sheji-capture"}).decode(t, http.StatusOK, 0, &won)
		if won.Outcome != "win" || won.Replay == nil || won.City == nil || won.City.Owner == nil || *won.City.Owner != player.card.Role {
			t.Fatal("authoritative city conquest did not reach the leaderboard origin")
		}
	}
	at.set(monday.Add(3 * time.Hour))
	current := readDeliveryLeaderboard(t, active[1].use(harness), leaderboard.Sheji, 0)
	if current.ServerID != realm || current.Frozen || len(current.Entries) != 2 || current.Mine == nil || current.Mine.Rank != 2 ||
		current.Entries[0].ID != strconv.FormatInt(active[0].card.RoleID, 10) || current.Entries[0].Name != active[0].card.Nickname ||
		current.Entries[0].Score != "40" || current.Entries[1].Score != "20" ||
		current.StartsAt == nil || !current.StartsAt.Equal(monday) || current.EndsAt == nil {
		t.Fatalf("active sheji ranks did not use actual unclaimed city accrual: %+v", current)
	}
	topView := readDeliveryLeaderboard(t, active[0].use(harness), leaderboard.Sheji, 0)
	if !reflect.DeepEqual(current.Entries, topView.Entries) || current.UpdatedAt != topView.UpdatedAt ||
		topView.Mine == nil || topView.Mine.Rank != 1 {
		t.Fatal("shared board leaked another player's cached mine field")
	}
	outside, _, _ := createDeliveryRole(t, base, 1001, "rankout")
	native := readDeliveryLeaderboard(t, outside, leaderboard.Sheji, 0)
	if native.ServerID != 1001 || native.Week == current.Week || len(native.Entries) != 0 {
		t.Fatalf("test week standings incorrectly appeared on another realm: %+v", native)
	}
	cutoff := monday.AddDate(0, 0, 7)
	at.set(cutoff)
	if err := mode.SettleDue(ctx, realm, cutoff); err != nil {
		t.Fatal(err)
	}
	frozen := readDeliveryLeaderboard(t, active[0].use(harness), leaderboard.Sheji, current.Week)
	next := readDeliveryLeaderboard(t, active[0].use(harness), leaderboard.Sheji, 0)
	if !frozen.Frozen || len(frozen.Entries) != 2 || frozen.Entries[0].Score != "3340" || frozen.Entries[1].Score != "1670" ||
		next.Frozen || next.Week == frozen.Week || len(next.Entries) != 0 || next.Mine != nil {
		t.Fatalf("weekly cutoff reused active cache or leaked previous standings: frozen=%+v new=%+v", frozen, next)
	}
	t.Logf("sheji server=%d week=%d real city capture accrued unclaimed points 40/20, one shared Redis snapshot with correct per-role mine; Monday history frozen 3340/1670 and next week empty",
		realm, frozen.Week)
}

func TestRealSandtableLeaderboardShardAndHistory(t *testing.T) {
	base, db, rdb := openDeliveryLeaderboards(t)
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		deps := newDeliverySeasonDependencies(t, db)
		board := leaderboard.NewService(db, rdb, deps.teams, nil, run.service, run.clock.now)
		rankHarness := deps.handler(t, board)
		player := run.roles[0]
		actor := player.use(run.harness)
		view := runDeliverySandtable(t, actor, sandtable.Command{Action: "status"})
		const supply, forest, basePoint = 101, 102, 153
		stageDeliverySandtableTactics(t, run, func(state *sandtable.ShardState) {
			seat := &state.Seats[view.Seat-1]
			state.Nodes[seat.Base-1] = sandtable.NodeState{}
			seat.Base, seat.VirtualBase = basePoint, true
			for _, node := range []uint8{basePoint, supply} {
				state.Nodes[node-1] = sandtable.NodeState{Owner: uint8(view.Seat), CapturedAt: state.Start}
			}
			seat.Teams[0].Position, seat.Teams[0].LastSafe, seat.Teams[0].Connected = supply, supply, true
			state.Nodes[forest-1] = sandtable.NodeState{Bandit: 1}
		})
		march := runDeliverySandtable(t, actor, sandtable.Command{Action: "march", Team: 1, Node: forest, RequestID: "leaderboard-real-bandit"})
		run.clock.set(run.clock.now().Add(time.Duration(march.TravelSeconds+10*len(march.Route)+1) * time.Second))
		current := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, 0)
		domain := runDeliverySandtable(t, actor, sandtable.Command{Action: "rank"})
		if current.Frozen || current.Shard != domain.Shard || current.Week != domain.Window.Week || current.Mine == nil ||
			len(current.Entries) != len(domain.Standings) || current.Mine.Score != strconv.FormatInt(domain.Player.Score, 10) {
			t.Fatalf("board did not match a real ranked bandit victory: %+v", current)
		}
		other := run.roles[1]
		peer := readDeliveryLeaderboard(t, other.use(rankHarness), leaderboard.Sandtable, 0)
		if peer.Mine != nil || !slices.Equal(current.Entries, peer.Entries) || !current.UpdatedAt.Equal(peer.UpdatedAt) {
			t.Fatal("shard cache did not preserve the viewer boundary for an unscored participant")
		}
		visitor, _, visitorCard := createDeliveryRole(t, base, 1001, "rankvis")
		visitor.base = rankHarness.URL
		unregistered := readDeliveryLeaderboard(t, visitor, leaderboard.Sandtable, 0)
		if unregistered.LockedReason != "not_registered" || unregistered.Shard != 0 || unregistered.Mine != nil || len(unregistered.Entries) != 0 {
			t.Fatal("an account without a ticket read another shard")
		}
		// The fixture's actual signup count opens shard 1. Provision a second
		// durable ticket and a finished shard to verify same-week cross-shard isolation.
		if err := run.repo.Within(run.ctx, func(tx context.Context) error {
			key := sandtable.MapKey{Server: run.key.Server, Week: run.key.Week, Number: 2}
			state := &sandtable.ShardState{Server: key.Server, Week: key.Week, Number: key.Number, Start: domain.Window.Start.Unix(),
				End: domain.Window.End.Unix(), Now: domain.Window.End.Unix(), Settled: true}
			state.Seats[0] = sandtable.Seat{Role: visitorCard.Role, Name: visitorCard.Nickname, Score: 777, Reached: domain.Window.Start.Unix() + 60}
			if err := run.repo.CreateMap(tx, state); err != nil {
				return err
			}
			if err := run.repo.SaveSignup(tx, key.Week, sandtable.Signup{Role: visitorCard.Role, Name: visitorCard.Nickname}); err != nil {
				return err
			}
			ticket, err := run.repo.Ticket(tx, visitorCard.Role, key.Week)
			if err != nil {
				return err
			}
			return run.repo.Assign(tx, key, []int64{ticket.ID})
		}); err != nil {
			t.Fatal(err)
		}
		shardTwo := readDeliveryLeaderboard(t, visitor, leaderboard.Sandtable, 0)
		shardOne := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, 0)
		if shardTwo.Week != shardOne.Week || shardTwo.Shard != 2 || !shardTwo.Frozen || shardTwo.Mine == nil ||
			len(shardTwo.Entries) != 1 || shardTwo.Mine.Score != "777" || !slices.Equal(current.Entries, shardOne.Entries) {
			t.Fatalf("the second ticketed shard read from the first shard's cache: first=%+v second=%+v", shardOne, shardTwo)
		}
		cutoff := domain.Window.End
		for _, target := range []time.Time{domain.Window.Start.Add(24 * time.Hour), domain.Window.Start.Add(48 * time.Hour), cutoff} {
			advanceDeliveryTacticalTime(t, run, target)
		}
		archived := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, current.Week)
		if !archived.Frozen || archived.Mine == nil || archived.Week != current.Week {
			t.Fatalf("sandtable did not use authoritative settled shard: %+v", archived)
		}
		run.clock.set(domain.Window.Start.AddDate(0, 0, 7))
		next := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, 0)
		history := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, current.Week)
		if next.Week == current.Week || next.LockedReason != "not_registered" || len(next.Entries) != 0 ||
			!history.Frozen || !slices.Equal(history.Entries, archived.Entries) || !reflect.DeepEqual(history.Mine, archived.Mine) {
			t.Fatalf("next week read leaked previous shard standings: next=%+v historical=%+v", next, history)
		}
		nextMonday := clock.WeekStart(run.clock.now())
		run.clock.set(nextMonday.Add(time.Hour))
		registered := runDeliverySandtable(t, actor, sandtable.Command{Action: "register", RequestID: "leaderboard-next-season-register"})
		waiting := readDeliveryLeaderboard(t, player.use(rankHarness), leaderboard.Sandtable, 0)
		if !registered.Registered || waiting.LockedReason != "waiting_for_shard" || waiting.Shard != 0 || len(waiting.Entries) != 0 {
			t.Fatalf("registered player read standings before allocation: %+v", waiting)
		}
		t.Logf("sandtable real bandit score=%s was advanced by the board read on week=%d shard=%d; separate ticketed fixture showed 777 in shard 2 only; no ticket and waiting for allocation returned empty; 60-hour settlement froze %d humans",
			current.Mine.Score, current.Week, current.Shard, len(history.Entries))
	})
}
