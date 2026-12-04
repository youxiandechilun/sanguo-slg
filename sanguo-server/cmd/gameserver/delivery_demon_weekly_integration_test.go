package main

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

const weeklyPVEDemon = "demon_boss"

var weeklyPVERoster = []int{6101, 6201, 6301, 6401, 6102, 6202}

func openDeliveryWeeklyPVE(t *testing.T) (deliveryRequestClient, *sql.DB) {
	t.Helper()
	return openDeliveryIsolatedRealm(t, "SANGUO_TEST_WEEKLY_PVE_", "http://127.0.0.1:18132", "sanguo_delivery_weekly_pve_test")
}

func TestRealDemonSevenDayRotation(t *testing.T) {
	base, db := openDeliveryWeeklyPVE(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	// The second origin has its own rank period and uses real roles and battles.
	if _, err := db.ExecContext(ctx, `INSERT INTO game_servers(server_id,server_name,status,opened_at)
VALUES(902,'魔将榜隔离验收',1,DATE_SUB(UTC_TIMESTAMP(), INTERVAL 8 DAY)) ON DUPLICATE KEY UPDATE server_id=server_id`); err != nil {
		t.Fatal(err)
	}
	player, login, card := createDeliveryRole(t, base, 1001, "dweek")
	peer, _, peerCard := createDeliveryRole(t, base, 902, "dpeer")
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, weeklyPVERoster)
	seedDeliveryDailyRole(t, db, peerCard.Role, 190, 2, weeklyPVERoster)
	saveDeliveryFormation(t, player, "demon-week-formation", 6, 6401)
	saveDeliveryFormation(t, peer, "demon-peer-formation", 6, 6401)
	t.Logf("real roles %d and %d in independent origins 1001 and 902", card.RoleID, peerCard.RoleID)

	deps := newDeliverySeasonDependencies(t, db)
	timer := &deliverySeasonClock{}
	store := pve.NewMySQLRepo(db, deps.ids)
	ranking := pve.NewDemonMySQLRepo(db, deps.ids)
	teams := dungeonTeams{deps.teams}
	demon, err := pve.LoadDemon(deps.configDir, pve.Dependencies{State: store, Accounts: deps.accounts, Assets: deps.assets, Teams: teams, IDs: deps.ids}, ranking)
	if err != nil {
		t.Fatal(err)
	}
	demon.WithRankedMailbox(mail.NewService(mail.NewMySQLRepo(db), deps.assets, deps.ids, timer.now))
	service, err := pve.NewService(store, deps.accounts, pve.NewEngineRunner(deps.catalog.EncounterCatalog, teams), timer.now, demon)
	if err != nil {
		t.Fatal(err)
	}
	harness := deps.handler(t, pve.NewHandler(service))
	use := func(c deliveryRequestClient) deliveryRequestClient { return deliverySeasonRole{route: c}.use(harness) }
	actor, participant := use(player), use(peer)
	week := firstUnusedDemonWeek(t, ctx, db)
	type opponent struct {
		id, name, label string
		troop           battle.TroopType
	}
	dong := opponent{"boss_dongzhuo", "血狱修罗·魔董卓", "", battle.TroopShield}
	zhou := opponent{"boss_zhouyu", "赤壁炎龙·魔周瑜", "永续业火", battle.TroopArcher}
	lubu := opponent{"boss_lvbu", "虎牢魔神·魔吕布", "狂暴横扫", battle.TroopCav}
	sequence := []opponent{dong, zhou, lubu, dong, zhou, lubu, lubu}
	rankLoot := []inventory.Delta{{Asset: "weapon_soul", Amount: 5}, {Asset: "wushuang_stone", Amount: 25},
		{Asset: "wash_stone", Amount: 30}, {Asset: "gold", Amount: 150}}
	var firstBattle, finalBattle pve.Result
	var firstCmd, finalCmd pve.Command
	for i, expected := range sequence {
		date := week.AddDate(0, 0, i)
		cutoff := date.Add(22 * time.Hour)
		day := deliveryWeeklyDate(t, date)
		timer.set(date.Add(10 * time.Hour))
		fresh := readWeeklyDemon(t, actor)
		if fresh.Date != day || fresh.Boss.ID != expected.id || !fresh.Cutoff.Equal(cutoff) || fresh.Remaining != 3 ||
			fresh.deliveryDemonProgress != (deliveryDemonProgress{}) || len(fresh.Milestones) != 12 || fresh.Milestones[0].Minimum != 500000 {
			t.Fatalf("daily boss or reset didn't match the published rotation at %s: %+v", date, fresh)
		}
		if i > 0 {
			verifyDeliverySpecialReceipt(t, actor, firstCmd, firstBattle)
			if !reflect.DeepEqual(readWeeklyDemon(t, actor), fresh) {
				t.Fatal("reading the preceding day's battle altered the active daily state")
			}
		}
		prefix := "demon-week-" + strconv.Itoa(i+1)
		personal := pve.Command{Mode: weeklyPVEDemon, Action: "claim", Stage: 1, RequestID: prefix + "-personal"}
		actor.post("pve.command", personal).decode(t, http.StatusConflict, 43002, nil)
		cmd := pve.Command{Mode: weeklyPVEDemon, Action: "challenge", RequestID: prefix + "-fight"}
		battleResult := readDeliverySpecialPVE(t, actor, cmd)
		verifyDeliverySpecialRetry(t, actor, cmd, battleResult)
		mechanics, reflects := checkWeeklyDemonReplay(t, battleResult, expected.id, expected.name, expected.troop, expected.label)
		if i == 0 {
			firstCmd, firstBattle = cmd, battleResult
		}
		finalCmd, finalBattle = cmd, battleResult
		var scored deliveryDemonView
		decodeTutorialData(t, battleResult, &scored)
		if scored.Used != 1 || scored.Remaining != 2 || scored.Total <= 0 || scored.Best != scored.Total {
			t.Fatalf("day %d did not settle exactly one battle: %+v", day, scored)
		}
		if scored.Total < fresh.Milestones[0].Minimum {
			t.Fatalf("real battle on day %d earned %d, below the first milestone", day, scored.Total)
		}
		board := readWeeklyDemonRank(t, actor)
		if len(board) != 1 || board[0].PlayerID != card.RoleID || board[0].Position != 1 || board[0].Damage != scored.Best {
			t.Fatalf("day %d leaderboard did not record this day's best damage: %+v", day, board)
		}
		before := player.balances(t)
		granted := readDeliverySpecialPVE(t, actor, personal)
		verifyDeliverySpecialRetry(t, actor, personal, granted)
		if !slices.Equal(granted.Rewards, fresh.Milestones[0].Grants) {
			t.Fatalf("day %d milestone rewards diverged from the advertised tier: %v", day, granted.Rewards)
		}
		verifyDeliverySpecialGrants(t, before, player.balances(t), granted.Rewards)
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(weeklyPVEDemon, personal.RequestID, "milestone"), granted.Rewards)
		duplicate := personal
		duplicate.RequestID += "-repeat"
		actor.post("pve.command", duplicate).decode(t, http.StatusConflict, 43003, nil)

		if i == 0 {
			peerFight := pve.Command{Mode: weeklyPVEDemon, Action: "challenge", RequestID: "demon-week-peer-fight"}
			peerResult := readDeliverySpecialPVE(t, participant, peerFight)
			checkWeeklyDemonReplay(t, peerResult, expected.id, expected.name, expected.troop, expected.label)
			peerBoard := readWeeklyDemonRank(t, participant)
			if len(peerBoard) != 1 || peerBoard[0].PlayerID != peerCard.RoleID || !reflect.DeepEqual(board, readWeeklyDemonRank(t, actor)) {
				t.Fatal("current-day rank queries leaked across the two logical realms")
			}
		}
		wallet := player.balances(t)
		peerWallet := peer.balances(t)
		timer.set(cutoff.Add(-time.Second))
		if err := demon.SettleDue(ctx, 1001, timer.now()); err != nil {
			t.Fatal(err)
		}
		verifyDeliveryDemonPeriod(t, ctx, db, 1001, day, false, false, 0)
		if !maps.Equal(wallet, player.balances(t)) {
			t.Fatal("rank settlement changed the wallet before the Shanghai cutoff")
		}
		timer.set(cutoff)
		for range 2 {
			if err := demon.SettleDue(ctx, 1001, timer.now()); err != nil {
				t.Fatal(err)
			}
		}
		verifyDeliveryDemonPeriod(t, ctx, db, 1001, day, true, true, 1)
		verifyDeliverySpecialGrants(t, wallet, player.balances(t), rankLoot)
		checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey(weeklyPVEDemon, fmt.Sprintf("1001:%d", day), "rank"), rankLoot)
		if i == 0 {
			verifyDeliveryDemonPeriod(t, ctx, db, 902, day, false, false, 0)
			if !maps.Equal(peerWallet, peer.balances(t)) {
				t.Fatal("settling realm 1001 changed realm 902 assets")
			}
			if err := demon.SettleDue(ctx, 902, timer.now()); err != nil {
				t.Fatal(err)
			}
			verifyDeliveryDemonPeriod(t, ctx, db, 902, day, true, true, 1)
			verifyDeliverySpecialGrants(t, peerWallet, peer.balances(t), rankLoot)
			checkDeliverySpecialLedger(t, db, peerCard.Role, pve.LedgerKey(weeklyPVEDemon, fmt.Sprintf("902:%d", day), "rank"), rankLoot)

			late := readDeliverySpecialPVE(t, actor, pve.Command{Mode: weeklyPVEDemon, Action: "challenge", RequestID: "demon-week-after-cutoff"})
			var personalAfter deliveryDemonView
			decodeTutorialData(t, late, &personalAfter)
			if personalAfter.Used != 2 || personalAfter.Total <= scored.Total || !reflect.DeepEqual(board, readWeeklyDemonRank(t, actor)) {
				t.Fatal("post-cutoff combat did not separately advance personal damage and preserve the sealed ranks")
			}
		}
		stored := readWeeklyDemon(t, actor)
		var fromDB deliveryDemonProgress
		readDeliverySpecialState(t, db, card.Role, weeklyPVEDemon, strconv.Itoa(day), &fromDB)
		if fromDB != stored.deliveryDemonProgress || stored.Claimed&1 == 0 {
			t.Fatalf("day %d lost the official individual milestone", day)
		}
		t.Logf("day %d %s %s replay %d ticks with %d periodic mechanics and %d boss reflection events; best %d, first milestone and signed-off rank rewards posted once",
			day, expected.id, expected.troop, battleResult.Replay.TotalTicks, mechanics, reflects, scored.Best)
	}

	player = reloginTutorialRole(t, player, login, card)
	actor = use(player)
	verifyDeliverySpecialReceipt(t, actor, firstCmd, firstBattle)
	verifyDeliverySpecialReceipt(t, actor, finalCmd, finalBattle)
	var inbox mail.Page
	player.post("mail.list", struct{}{}).decode(t, http.StatusOK, 0, &inbox)
	notices := 0
	for _, letter := range inbox.Letters {
		if letter.Subject == "魔将讨伐第1名，奖励已发放" && letter.Ranked && letter.Category == mail.CategoryRankReward {
			notices++
		}
	}
	if notices != 7 {
		t.Fatalf("seven personally completed days should leave seven rank notices, got %d", notices)
	}
	timer.set(week.AddDate(0, 0, 7))
	rolled := readWeeklyDemon(t, actor)
	if rolled.Boss.ID != dong.id || rolled.Remaining != 3 || rolled.deliveryDemonProgress != (deliveryDemonProgress{}) || len(readWeeklyDemonRank(t, actor)) != 0 {
		t.Fatal("next Monday did not restart rotation, personal progress and ranking independently")
	}
	t.Log("all seven days had real combat and independent personal/rank settlements; post-cutoff combat was personal only, realm 902 was isolated, seven notices and old receipts survived relogin, the following Monday restarted")
}

func readWeeklyDemon(t *testing.T, player deliveryRequestClient) deliveryDemonView {
	t.Helper()
	var state deliveryDemonView
	decodeTutorialData(t, readDeliverySpecialPVE(t, player, pve.Command{Mode: weeklyPVEDemon, Action: "status"}), &state)
	return state
}

func readWeeklyDemonRank(t *testing.T, player deliveryRequestClient) []pve.DemonRank {
	t.Helper()
	var ranks []pve.DemonRank
	decodeTutorialData(t, readDeliverySpecialPVE(t, player, pve.Command{Mode: weeklyPVEDemon, Action: "rank"}), &ranks)
	return ranks
}

func checkWeeklyDemonReplay(t *testing.T, result pve.Result, id, name string, troop battle.TroopType, label string) (int, int) {
	t.Helper()
	if result.Replay == nil || result.Presentation == nil || result.Presentation.SceneType != weeklyPVEDemon ||
		result.Replay.TotalTicks != 60*result.Replay.TickRateHz || len(result.Presentation.InitialUnits) != 7 {
		t.Fatal("the day's boss did not produce a full 60-second authoritative battle")
	}
	npcs := 0
	for _, unit := range result.Presentation.InitialUnits {
		if unit.Side != 1 {
			continue
		}
		npcs++
		if unit.UnitID != id || unit.Name != name || unit.Troop != troop {
			t.Fatalf("unexpected daily boss in battle presentation: %+v", unit)
		}
	}
	if npcs != 1 {
		t.Fatalf("expected one enemy boss, got %d", npcs)
	}
	mechanics, reflections := 0, 0
	for _, event := range result.Replay.Events {
		if label != "" && event.ActorID == id && strings.Contains(event.SkillLabel, label) {
			mechanics++
		}
		if id == "boss_dongzhuo" && event.ActorID != id && event.Type == "rage" && event.Tick > 0 && event.Tick%(15*result.Replay.TickRateHz) == 0 {
			mechanics++
		}
		if event.ActorID == id && strings.Contains(event.SkillLabel, "反伤") {
			reflections++
		}
	}
	if mechanics == 0 {
		t.Fatalf("the official boss replay did not execute periodic mechanic %s/%s", id, label)
	}
	return mechanics, reflections
}

func firstUnusedDemonWeek(t *testing.T, ctx context.Context, db *sql.DB) time.Time {
	t.Helper()
	var last int
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(day_key),0) FROM pve_demon_periods WHERE server_id IN (1001,902)").Scan(&last); err != nil {
		t.Fatal(err)
	}
	next := clock.WeekStart(clock.Now()).AddDate(0, 0, 7)
	if last >= deliveryWeeklyDate(t, next) {
		previous, err := time.ParseInLocation("20060102", strconv.Itoa(last), clock.Location())
		if err != nil {
			t.Fatal(err)
		}
		next = clock.WeekStart(previous).AddDate(0, 0, 7)
	}
	return next
}

func deliveryWeeklyDate(t *testing.T, at time.Time) int {
	t.Helper()
	day, err := strconv.Atoi(at.In(clock.Location()).Format("20060102"))
	if err != nil {
		t.Fatal(err)
	}
	return day
}
