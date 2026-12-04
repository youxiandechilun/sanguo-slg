package main

import (
	"bytes"
	"context"
	"database/sql"
	"maps"
	"net/http"
	"reflect"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

const weeklyPVEMaze = "bagua_maze"

func TestRealBaguaShanghaiWeeklyResetAndOldReceipt(t *testing.T) {
	base, db := openDeliveryWeeklyPVE(t)
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	player, login, card := createDeliveryRole(t, base, 1001, "mawweek")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, weeklyPVERoster)
	saveDeliveryFormation(t, player, "maze-week-old-formation", 6, 6401)

	deps := newDeliverySeasonDependencies(t, db)
	timer := &deliverySeasonClock{}
	store := pve.NewMySQLRepo(db, deps.ids)
	teams := dungeonTeams{deps.teams}
	maze, err := pve.LoadBagua(deps.configDir, pve.Dependencies{State: store, Accounts: deps.accounts, Assets: deps.assets, Teams: teams, IDs: deps.ids})
	if err != nil {
		t.Fatal(err)
	}
	service, err := pve.NewService(store, deps.accounts, pve.NewEngineRunner(deps.catalog.EncounterCatalog, teams), timer.now, maze)
	if err != nil {
		t.Fatal(err)
	}
	harness := deps.handler(t, pve.NewHandler(service), inventory.NewHandler(deps.assets))
	use := func(c deliveryRequestClient) deliveryRequestClient { return deliverySeasonRole{route: c}.use(harness) }
	actor := use(player)
	job := weeklySnapshotJob(account.NewMySQLRepo(db), maze, card.ServerID)
	boundary := clock.WeekStart(clock.Now()).AddDate(0, 0, 14)
	oldWeek := deliveryWeeklyDate(t, boundary.AddDate(0, 0, -7))
	newWeek := deliveryWeeklyDate(t, boundary)
	timer.set(boundary.Add(-time.Second))
	old := readWeeklyBagua(t, actor)
	if old.Week != oldWeek || old.Floor != 1 || !old.Resets.Equal(boundary) || old.Power <= 0 || old.FreeUsed != 0 || old.PaidUsed != 0 {
		t.Fatalf("old weekly window did not open with a valid snapshot: %+v", old)
	}
	oldPower := old.Power
	first, firstCmd, firstBattle := playWeeklyBaguaFloor(t, db, actor, card.Role, old, "maze-old-first", true)
	first = useDeliveryBaguaRevive(t, actor, db, card.Role, first, "free")
	second, _, _ := playWeeklyBaguaFloor(t, db, actor, card.Role, first, "maze-old-second", true)
	second = useDeliveryBaguaRevive(t, actor, db, card.Role, second, "paid")
	last, _, _ := playWeeklyBaguaFloor(t, db, actor, card.Role, second, "maze-old-third", false)
	if last.Week != oldWeek || last.Floor != 4 || last.Power != oldPower || last.FreeUsed != 1 || last.PaidUsed != 1 ||
		len(last.Relics) == 0 || len(last.Health) == 0 {
		t.Fatalf("old week must retain actual health, relics, and both used revivals: %+v", last)
	}
	player = reloginTutorialRole(t, player, login, card)
	actor = use(player)
	if reopened := readWeeklyBagua(t, actor); !reflect.DeepEqual(reopened, last) {
		t.Fatal("relogin before the weekly cut lost health, relics, the quoted power or usage")
	}
	before := player.balances(t)
	oldBytes, ok := readWeeklyBaguaRow(t, ctx, db, card.Role, oldWeek)
	if !ok {
		t.Fatal("the old progress was not persisted")
	}
	saveDeliveryFormation(t, player, "maze-week-reduced-formation", 1, 6401)
	lower, err := deps.teams.Capture(ctx, card.Role, formation.PVE)
	if err != nil || len(lower.Power) != 1 || lower.Power[0] <= 0 || lower.Power[0] >= oldPower {
		t.Fatalf("saved one-unit PVE squad should have strictly lower power: %v, %v", lower.Power, err)
	}
	if err := job(ctx, timer.now()); err != nil {
		t.Fatal(err)
	}
	if _, premature := readWeeklyBaguaRow(t, ctx, db, card.Role, newWeek); premature || readWeeklyBagua(t, actor).Power != oldPower {
		t.Fatal("23:59:59 created a new record or re-priced the locked old-week snapshot")
	}

	timer.set(boundary)
	if err := job(ctx, timer.now()); err != nil {
		t.Fatal(err)
	}
	if _, found := readWeeklyBaguaRow(t, ctx, db, card.Role, newWeek); !found {
		t.Fatal("Monday's production weekly job did not persist a snapshot before the first player status read")
	}
	rolled := readWeeklyBagua(t, actor)
	if rolled.Week != newWeek || rolled.Floor != 1 || rolled.Power != lower.Power[0] || !rolled.Resets.Equal(boundary.AddDate(0, 0, 7)) ||
		rolled.FreeUsed != 0 || rolled.PaidUsed != 0 || rolled.Selected != 0 || rolled.Wares != nil || len(rolled.Health)+len(rolled.Pending)+len(rolled.Relics) != 0 {
		t.Fatalf("Monday did not fully reset the route and retain the newly frozen power: %+v", rolled)
	}
	saveDeliveryFormation(t, player, "maze-week-larger-formation", 6, 6401)
	if err := job(ctx, timer.now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	verifyDeliverySpecialReceipt(t, actor, firstCmd, firstBattle)
	verifyDeliverySpecialRetry(t, actor, firstCmd, firstBattle)
	if restored := readWeeklyBagua(t, actor); !reflect.DeepEqual(restored, rolled) || !maps.Equal(before, player.balances(t)) {
		t.Fatal("rerunning the weekly job, resizing the lineup or replaying an old battle altered Monday's snapshot or paid twice")
	}
	actor.post("pve.command", pve.Command{Mode: weeklyPVEMaze, Action: "relic", Stage: 1, Choice: 1, RequestID: "maze-new-stale-relic"}).
		decode(t, http.StatusBadRequest, 43001, nil)
	actor.post("pve.command", pve.Command{Mode: weeklyPVEMaze, Action: "revive", Stage: 1, Key: "paid", RequestID: "maze-new-paid-too-early"}).
		decode(t, http.StatusConflict, 43002, nil)

	current, _, _ := playWeeklyBaguaFloor(t, db, actor, card.Role, rolled, "maze-new-first", true)
	current = useDeliveryBaguaReviveWithNewRequest(t, actor, current)
	player = reloginTutorialRole(t, player, login, card)
	actor = use(player)
	if resumed := readWeeklyBagua(t, actor); !reflect.DeepEqual(resumed, current) || resumed.Week != newWeek || resumed.FreeUsed != 1 || resumed.PaidUsed != 0 {
		t.Fatal("weekly relogin did not restore the new progress and newly used free revive")
	}
	if latestOld, found := readWeeklyBaguaRow(t, ctx, db, card.Role, oldWeek); !found || !bytes.Equal(latestOld, oldBytes) {
		t.Fatal("the previous week changed after new-week combat and relogin")
	}
	t.Logf("official role %d: Sunday 23:59:59 week %d floor 4, health %d, relics %d, revivals 1/1; Monday 00:00 new week %d floor 1, frozen power %d→%d; old battle and receipt replay stable, new attempt rewarded and week records stayed separate",
		card.RoleID, oldWeek, len(last.Health), len(last.Relics), newWeek, oldPower, rolled.Power)
}

func readWeeklyBagua(t *testing.T, player deliveryRequestClient) deliveryBaguaFullView {
	t.Helper()
	var state deliveryBaguaFullView
	decodeTutorialData(t, readDeliverySpecialPVE(t, player, pve.Command{Mode: weeklyPVEMaze, Action: "status"}), &state)
	return state
}

func readWeeklyBaguaRow(t *testing.T, ctx context.Context, db *sql.DB, role model.Role, week int) ([]byte, bool) {
	t.Helper()
	var state []byte
	err := db.QueryRowContext(ctx, `SELECT state_json FROM pve_records WHERE server_id=? AND origin_server_id=? AND role_id=? AND mode=? AND record_key=?`,
		role.ServerID, role.OriginServerID, role.RoleID, weeklyPVEMaze, strconv.Itoa(week)).Scan(&state)
	if err == sql.ErrNoRows {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return state, true
}

func playWeeklyBaguaFloor(t *testing.T, db *sql.DB, player deliveryRequestClient, role model.Role, state deliveryBaguaFullView,
	key string, resolveRelic bool) (deliveryBaguaFullView, pve.Command, pve.Result) {
	t.Helper()
	choice := chooseDeliveryBaguaNode(t, state.deliveryBaguaView, false)
	before := player.balances(t)
	cmd := pve.Command{Mode: weeklyPVEMaze, Action: "challenge", Stage: state.Floor, Choice: choice.Index, RequestID: key}
	result := readDeliverySpecialPVE(t, player, cmd)
	verifyDeliverySpecialRetry(t, player, cmd, result)
	var next deliveryBaguaFullView
	decodeTutorialData(t, result, &next)
	if result.Presentation == nil || result.Replay == nil || result.Replay.WinnerSide != 0 || result.Presentation.SceneType != weeklyPVEMaze ||
		next.Floor != state.Floor+1 || len(next.Health) == 0 || next.Power != state.Power || len(result.Rewards) == 0 {
		t.Fatalf("weekly maze battle did not settle a winning floor %d and carry its units: %+v", state.Floor, next)
	}
	verifyDeliverySpecialGrants(t, before, player.balances(t), result.Rewards)
	checkDeliverySpecialLedger(t, db, role, pve.LedgerKey(weeklyPVEMaze, cmd.RequestID, "floor"), result.Rewards)
	if resolveRelic && len(next.Pending) > 0 {
		relic := pve.Command{Mode: weeklyPVEMaze, Action: "relic", Stage: next.Floor, Choice: 1, RequestID: key + "-relic"}
		chosen := readDeliverySpecialPVE(t, player, relic)
		verifyDeliverySpecialRetry(t, player, relic, chosen)
		next = deliveryBaguaFullView{}
		decodeTutorialData(t, chosen, &next)
	}
	return next, cmd, result
}

func useDeliveryBaguaReviveWithNewRequest(t *testing.T, player deliveryRequestClient, state deliveryBaguaFullView) deliveryBaguaFullView {
	t.Helper()
	before := player.balances(t)
	cmd := pve.Command{Mode: weeklyPVEMaze, Action: "revive", Stage: state.Floor, Key: "free", RequestID: "maze-new-free-revive"}
	result := readDeliverySpecialPVE(t, player, cmd)
	verifyDeliverySpecialRetry(t, player, cmd, result)
	var next deliveryBaguaFullView
	decodeTutorialData(t, result, &next)
	if len(next.Health) != 0 || next.Floor != state.Floor || next.FreeUsed != 1 || next.PaidUsed != 0 || !maps.Equal(before, player.balances(t)) {
		t.Fatal("new week did not restore an independent free revive")
	}
	return next
}
