package main

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/sheji"
)

func TestRealShejiShieldExpiryTransfersOccupation(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_SHEJI_TRANSFER_", "http://127.0.0.1:18108", "sanguo_delivery_sheji_transfer_test")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	redisConn := redis.NewClient(&redis.Options{Addr: "127.0.0.1:16432"})
	t.Cleanup(func() { _ = redisConn.Close() })
	if err := redisConn.Ping(ctx).Err(); err != nil {
		t.Fatalf("dedicated Redis 16432 was not reachable: %v", err)
	}
	locks := cache.NewRedisLocker(redisConn)
	deps := newDeliverySeasonDependencies(t, db)
	rules, err := sheji.LoadRules(deps.configDir)
	if err != nil {
		t.Fatal(err)
	}

	season := &deliverySeasonClock{}
	wall := clock.Now().Truncate(time.Second)
	started := wall.Add(-31 * time.Minute)
	if clock.WeekStart(wall).After(started) {
		t.Skip("the shield interval must fit inside the native server's current Shanghai week")
	}
	season.set(started)
	service := sheji.NewService(rules, sheji.NewMySQLRepo(db, deps.ids), locks, deps.teams, deps.accounts,
		account.NewMySQLRepo(db), deps.assets, deps.mailbox, deps.catalog.EncounterCatalog, season.now)
	handler := deps.handler(t, sheji.NewHandler(service))
	var players [2]deliverySeasonRole
	var route [2]deliveryRequestClient
	for i, level := range [2]int{65, 190} {
		client, login, card := createDeliveryRole(t, base, 1001, "citypvp")
		seedDeliveryDailyRole(t, db, card.Role, level, 0, []int{6401, 6101, 6201, 6301, 6102, 6202})
		saveDeliveryFormation(t, client, "sheji-transfer-campaign", 6, 6401)
		copyDeliveryConflictFormation(t, client, formation.Sheji, 6, "sheji-transfer-squad")
		players[i] = deliverySeasonRole{client, login, card}
		route[i] = players[i].use(handler)
	}
	run := func(client deliveryRequestClient, request sheji.Command) sheji.Result {
		t.Helper()
		var result sheji.Result
		client.post("sheji.command", request).decode(t, http.StatusOK, 0, &result)
		return result
	}
	list := run(route[0], sheji.Command{Action: "list"})
	normal := slices.DeleteFunc(list.Cities, func(city sheji.CityView) bool { return city.Tier != "normal" || city.Owner != nil })
	if len(normal) < 2 {
		t.Fatal("the isolated test needs two neutral normal cities")
	}
	for i := range players {
		settled := run(route[i], sheji.Command{Action: "challenge", City: normal[i].ID, Version: &normal[i].Version, RequestID: "sheji-transfer-neutral"})
		if settled.Outcome != "win" || settled.City == nil || settled.City.Owner == nil || *settled.City.Owner != players[i].card.Role ||
			settled.City.ShieldUntil == nil || !settled.City.ShieldUntil.Equal(started.Add(30*time.Minute)) ||
			settled.Orders == nil || !settled.Orders.FreeNormalUsed || settled.Orders.Quantity != 6 || settled.OrdersSpent != 0 {
			t.Fatalf("neutral preparation %d: result=%s city=%+v orders=%+v", i, settled.Outcome, settled.City, settled.Orders)
		}
		normal[i] = *settled.City
	}
	target, previous := normal[0], normal[1]

	// Changing the old owner's draft must leave the occupied city's six-unit mirror intact.
	defense, err := deps.teams.Capture(ctx, players[0].card.Role, formation.Sheji)
	if err != nil {
		t.Fatal(err)
	}
	units, err := defense.BattleUnits(0, 1)
	if err != nil || len(units) != 6 {
		t.Fatalf("prepared defense mirror has %d units: %v", len(units), err)
	}
	copyDeliveryConflictFormation(t, players[0].route, formation.Sheji, 4, "sheji-unsaved-city-mirror")
	before := [2]map[string]int64{players[0].route.balances(t), players[1].route.balances(t)}
	attack := sheji.Command{Action: "challenge", City: target.ID, Version: &target.Version, RequestID: "sheji-transfer-player"}

	season.set(target.ShieldUntil.Add(-time.Second))
	route[1].post("sheji.command", attack).decode(t, http.StatusConflict, 47005, nil)
	if state := run(route[1], sheji.Command{Action: "status"}); state.Orders == nil || state.Orders.Quantity != 6 ||
		state.City == nil || state.City.ID != previous.ID {
		t.Fatal("an active-shield attempt changed troop orders or previous occupation")
	}
	for i, role := range players {
		if !reflect.DeepEqual(before[i], role.route.balances(t)) {
			t.Fatalf("shield denial changed role %d's balance", i)
		}
	}
	t.Logf("Shanghai %s: protected city %d rejected original command HTTP 409/47005 one second before cutoff; old holding and six orders remained",
		season.now().Format(time.RFC3339), target.ID)

	season.set(*target.ShieldUntil)
	expected := run(route[0], sheji.Command{Action: "status"}).Rewards
	previousYield := run(route[1], sheji.Command{Action: "status"}).Rewards
	if len(expected) == 0 || len(previousYield) == 0 {
		t.Fatal("the two existing city income previews are empty at the cutoff")
	}
	lockKey := cache.KeyLockShejiCity(1001, int32(target.ID))
	release, acquired, err := locks.Acquire(ctx, lockKey, 10*time.Second)
	if err != nil || !acquired {
		t.Fatalf("could not acquire actual city Redis lease: %v", err)
	}
	defer func() { _ = release(ctx) }()
	route[1].post("sheji.command", attack).decode(t, http.StatusConflict, 47004, nil)
	if err := release(ctx); err != nil {
		t.Fatal(err)
	}
	won := run(route[1], attack)
	if won.Outcome != "win" || won.City == nil || won.City.Owner == nil || *won.City.Owner != players[1].card.Role ||
		won.City.Version == target.Version || won.City.ShieldUntil == nil || !won.City.ShieldUntil.Equal(season.now().Add(30*time.Minute)) ||
		won.Orders == nil || won.Orders.Quantity != 5 || won.OrdersSpent != 1 || won.Replay == nil || won.Replay.WinnerSide != 0 {
		t.Fatalf("city transfer did not charge once or install the winner's city: outcome=%s city=%+v orders=%+v", won.Outcome, won.City, won.Orders)
	}
	for _, original := range units {
		if !slices.ContainsFunc(won.Replay.FinalUnits, func(unit battle.UnitResult) bool {
			return unit.Side == 1 && unit.UnitID == original.UnitID
		}) {
			t.Fatalf("PvP replay did not include original city defender %s", original.UnitID)
		}
	}
	if replay := run(route[1], attack); !reflect.DeepEqual(replay, won) {
		t.Fatal("retry at cutoff changed the stored PvP battle")
	}
	expired := sheji.Command{Action: "challenge", City: target.ID, Version: &target.Version, RequestID: "sheji-transfer-old-version"}
	route[0].post("sheji.command", expired).decode(t, http.StatusConflict, 47004, nil)
	expired.Version, expired.RequestID = &won.City.Version, "sheji-transfer-winner-protected"
	route[0].post("sheji.command", expired).decode(t, http.StatusConflict, 47005, nil)
	if nowNeutral := run(route[0], sheji.Command{Action: "city", City: previous.ID}).City; nowNeutral == nil ||
		nowNeutral.Owner != nil || nowNeutral.ShieldUntil != nil || nowNeutral.Version == previous.Version {
		t.Fatal("the attacker's previous city was not cleared to neutral with a fresh revision")
	}
	if !slices.Equal(won.Rewards, previousYield) {
		t.Fatalf("previous holding income=%+v expected=%+v", won.Rewards, previousYield)
	}
	t.Logf("Shanghai %s: shield expired and Redis lease blocked an overlapping challenge HTTP 409/47004; release allowed PvP win in %d ticks",
		season.now().Format(time.RFC3339), won.Replay.TotalTicks)
	t.Logf("old owner lost city %d and was paid %+v; new owner spent one order, left %d neutral, claimed %+v and received a new 30-minute shield",
		target.ID, expected, previous.ID, previousYield)

	var owner, version int64
	if err := db.QueryRow("SELECT owner_player_id,revision FROM sheji_cities WHERE server_id=1001 AND city_id=?", target.ID).
		Scan(&owner, &version); err != nil || owner != players[1].card.RoleID || version != won.City.Version {
		t.Fatalf("MySQL city owner=%d revision=%d error=%v", owner, version, err)
	}
	for i, role := range players {
		fresh := reloginTutorialRole(t, role.route, role.login, role.card)
		live := run(fresh, sheji.Command{Action: "status"})
		payout := expected
		if i == 1 {
			payout = previousYield
			if live.City == nil || live.City.ID != target.ID || live.City.Version != version || live.Orders == nil || live.Orders.Quantity != 5 {
				t.Fatalf("new owner position not restored after login: city=%+v orders=%+v", live.City, live.Orders)
			}
			id := readDeliveryStoredReport(t, db, "sheji_receipts", role.card.Role, attack.RequestID).ID
			var report sheji.Result
			fresh.post("sheji.report", encodeDeliveryReportID(id)).decode(t, http.StatusOK, 0, &report)
			if !reflect.DeepEqual(won, report) {
				t.Fatal("former city transfer report changed after native re-login")
			}
			t.Logf("native password re-login restored new city, orders=5 and PvP report=%d", id)
		} else if live.City != nil || live.Orders == nil || live.Orders.Quantity != 6 {
			t.Fatalf("prior owner still shows a city or lost orders: city=%+v orders=%+v", live.City, live.Orders)
		}
		verifyDeliverySpecialGrants(t, before[i], fresh.balances(t), payout)
		var credits int
		err := db.QueryRow(`SELECT COUNT(DISTINCT request_id) FROM currency_ledger WHERE server_id=1001 AND origin_server_id=1001
			AND player_id=? AND reason='sheji.city.production'`, role.card.RoleID).Scan(&credits)
		if err != nil || credits != 1 {
			t.Fatalf("owner %d should have a single accumulated payout receipt: %d %v", i, credits, err)
		}
	}
}
