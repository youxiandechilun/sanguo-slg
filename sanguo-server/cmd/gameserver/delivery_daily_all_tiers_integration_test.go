package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pve"
)

type deliveryResourceConfig struct {
	Dungeons []struct {
		ID    string `json:"id"`
		Level int    `json:"unlock_acc_lv"`
		Day   int    `json:"unlock_day"`
	} `json:"daily_dungeons"`
	Tiers []struct {
		Tier  int `json:"tier"`
		Level int `json:"unlock_acc_lv"`
	} `json:"daily_dungeon_tiers"`
	Experience []int64 `json:"account_exp_to_next"`
	Tower      struct {
		Floors    int               `json:"max_floors"`
		BossEvery int               `json:"boss_interval"`
		Offset    int               `json:"sweep_floor_offset"`
		Boss      []inventory.Delta `json:"boss_extra"`
		Normal    []inventory.Delta `json:"per_floor"`
		Copper    struct {
			Base int64 `json:"base"`
			Step int64 `json:"per_floor"`
		} `json:"floor_copper"`
	} `json:"tower"`
}

func TestRealAllDailyResourceTiersAndRollovers(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_IMPERIAL_", "http://127.0.0.1:18089", "sanguo_delivery_batch6_imperial_test")
	c, login, card := createDeliveryRole(t, base, 1001, "alldly")
	roster := []int{6101, 6201, 6301, 6401, 6102, 6202}
	seedDeliveryDailyRole(t, db, card.Role, 190, 2, roster)
	saveDeliveryFormation(t, c, "alldaily-main-formation", 6, 6401)
	deps := newDeliverySeasonDependencies(t, db)
	cfg := readDeliveryResourceConfig(t, deps.configDir)
	if len(cfg.Dungeons) != 9 || len(cfg.Tiers) != 12 {
		t.Fatal("the candidate does not have the expected nine by twelve resource catalog")
	}
	season := &deliverySeasonClock{}
	first := deliveryFixtureRealmStart(t, db, card.Role)
	season.set(first)
	handler := newDeliveryResourceHandler(t, db, deps, season)
	actor := c
	actor.base = handler
	probe, _, probeCard := createDeliveryRole(t, base, 1001, "dlygate")
	probe.base = handler
	checkDeliveryResourceOpenDays(t, season, first, actor, cfg)
	start := first.AddDate(0, 0, 11)
	season.set(start)
	checkDeliveryResourceLevelGates(t, db, probe, probeCard.Role, cfg)
	t.Logf("authoritative PVE Handler+Engine and MySQL, UTC database and injected Shanghai business clock; simulated realm age day 12 begins %s",
		start.Format(time.RFC3339))
	totalChallenges, totalSweeps := 0, 0
	var firstFight, firstSweep pve.Result
	for index, row := range cfg.Tiers {
		day := start.AddDate(0, 0, index)
		if index > 0 {
			day = clock.DayStart(day)
			season.set(day.Add(-time.Second))
			for _, dungeon := range readDeliveryDaily(t, actor) {
				if dungeon.Remaining != 0 {
					t.Fatalf("%s regained attempts before Shanghai midnight at %s", dungeon.Key, season.now())
				}
			}
		}
		season.set(day)
		catalog := readDeliveryDaily(t, actor)
		for _, dungeon := range catalog {
			tier := dungeon.Tiers[row.Tier-1]
			if !dungeon.Unlocked || dungeon.Remaining != 2 || dungeon.Bought != 0 ||
				!tier.Unlocked || tier.Cleared || index > 0 && !dungeon.Tiers[index-1].Cleared {
				t.Fatalf("%s tier %d failed daily rollover or persisted progression: %+v", dungeon.Key, row.Tier, dungeon)
			}
			checkDeliveryResourceTier(t, db, actor, card.Role, dungeon, tier, &firstFight, &firstSweep)
			totalChallenges++
			totalSweeps++
		}
		t.Logf("Shanghai %s tier %d: all 9 battles and 9 same-tier sweeps settled, full grant list and 2→1→0 checked for each dungeon",
			season.now().Format(time.DateOnly), row.Tier)
	}

	buy := pve.Command{Mode: "daily", Action: "buy", Key: "treasury", RequestID: "dlyall-buy-last-day"}
	beforeBuy := c.balances(t)
	bought := readDeliverySpecialPVE(t, actor, buy)
	verifyDeliverySpecialRetry(t, actor, buy, bought)
	verifyDeliverySpecialGrants(t, beforeBuy, c.balances(t), []inventory.Delta{{Asset: "gold", Amount: -50}})
	checkDeliverySpecialLedger(t, db, card.Role, pve.LedgerKey("daily", buy.RequestID, "buy"), []inventory.Delta{{Asset: "gold", Amount: -50}})
	season.set(season.now().AddDate(0, 0, 1))
	c = reloginTutorialRole(t, c, login, card)
	actor.token = c.token
	for _, dungeon := range readDeliveryDaily(t, actor) {
		if dungeon.Remaining != 2 || dungeon.Bought != 0 {
			t.Fatalf("dungeon %s failed to reset purchased and spent attempts", dungeon.Key)
		}
		for _, tier := range dungeon.Tiers {
			if !tier.Cleared {
				t.Fatalf("%s tier %d lost its real first-clear mark at relogin", dungeon.Key, tier.Tier)
			}
		}
	}
	firstChallenge := pve.Command{Mode: "daily", Action: "challenge", Key: "treasury", Difficulty: 1, RequestID: "dlyall-treasury-1-challenge"}
	firstSweepCommand := pve.Command{Mode: "daily", Action: "sweep", Key: "treasury", Difficulty: 1, RequestID: "dlyall-treasury-1-sweep"}
	verifyDeliverySpecialReceipt(t, actor, firstChallenge, firstFight)
	verifyDeliverySpecialReceipt(t, actor, firstSweepCommand, firstSweep)
	var count, cleared int
	err := db.QueryRow(`SELECT JSON_LENGTH(JSON_EXTRACT(state_json,'$.dungeons')),
		JSON_UNQUOTE(JSON_EXTRACT(state_json,'$.dungeons.treasury.cleared_tiers'))
		FROM pve_records WHERE origin_server_id=? AND role_id=? AND mode='daily' AND record_key='progress'`,
		card.Role.OriginServerID, card.Role.RoleID).Scan(&count, &cleared)
	if err != nil || count != 9 || cleared != (1<<12)-1 || totalChallenges != 108 || totalSweeps != 108 {
		t.Fatalf("MySQL daily records=%d treasury mask=%d challenges=%d sweeps=%d: %v", count, cleared, totalChallenges, totalSweeps, err)
	}
	t.Logf("role=%d verified %d actual victories and %d exact-tier sweeps; all clear marks retained after new Shanghai day and relogin; VIP2 ticket bought once for 50 gold and removed at the next daily reset",
		card.Role.RoleID, totalChallenges, totalSweeps)
}

func readDeliveryResourceConfig(t *testing.T, path string) deliveryResourceConfig {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(path, "pve_dungeons.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg deliveryResourceConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func deliveryFixtureRealmStart(t *testing.T, db *sql.DB, role model.Role) time.Time {
	t.Helper()
	var opened time.Time
	if err := db.QueryRow("SELECT opened_at FROM game_servers WHERE server_id=?", role.OriginServerID).Scan(&opened); err != nil {
		t.Fatal(err)
	}
	return opened.In(clock.Location())
}

func newDeliveryResourceHandler(t *testing.T, db *sql.DB, deps deliverySeasonDependencies, at *deliverySeasonClock) string {
	t.Helper()
	repo := pve.NewMySQLRepo(db, deps.ids)
	teams := dungeonTeams{deps.teams}
	dependencies := pve.Dependencies{State: repo, Accounts: deps.accounts, Assets: deps.assets, Teams: teams, IDs: deps.ids}
	daily, err := pve.LoadDaily(deps.configDir, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	tower, err := pve.LoadTower(deps.configDir, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	service, err := pve.NewService(repo, deps.accounts, pve.NewEngineRunner(deps.catalog.EncounterCatalog, teams), at.now, daily, tower)
	if err != nil {
		t.Fatal(err)
	}
	return deps.handler(t, pve.NewHandler(service), inventory.NewHandler(deps.assets)).URL
}

func checkDeliveryResourceOpenDays(t *testing.T, at *deliverySeasonClock, first time.Time,
	c deliveryRequestClient, cfg deliveryResourceConfig) {
	t.Helper()
	for businessDay := 1; businessDay <= 12; businessDay++ {
		at.set(first.AddDate(0, 0, businessDay-1))
		entries := readDeliveryDaily(t, c)
		for _, def := range cfg.Dungeons {
			i := slices.IndexFunc(entries, func(entry deliveryDailyDungeon) bool { return entry.Key == def.ID })
			allowed := businessDay >= def.Day
			if i < 0 || entries[i].Unlocked != allowed || entries[i].Tiers[11].Unlocked != allowed {
				t.Fatalf("day %d gate for %s differs from config day %d", businessDay, def.ID, def.Day)
			}
			if businessDay == def.Day-1 {
				denied := pve.Command{Mode: "daily", Action: "challenge", Key: def.ID, Difficulty: 1, RequestID: "dlyall-early-day-" + def.ID}
				c.post("pve.command", denied).decode(t, http.StatusConflict, 43002, nil)
			}
		}
	}
	t.Log("opening gates validated from realm day 1 through 12, with real preceding-day HTTP 409/43002 on every gated dungeon")
}

func checkDeliveryResourceLevelGates(t *testing.T, db *sql.DB, c deliveryRequestClient, role model.Role, cfg deliveryResourceConfig) {
	t.Helper()
	wantLevels := make(map[int]bool)
	for _, def := range cfg.Dungeons {
		wantLevels[def.Level-1], wantLevels[def.Level] = true, true
	}
	for _, tier := range cfg.Tiers {
		wantLevels[tier.Level-1], wantLevels[tier.Level] = true, true
	}
	levels := make([]int, 0, len(wantLevels))
	for level := range wantLevels {
		levels = append(levels, level)
	}
	slices.Sort(levels)
	prior := 1
	for _, level := range levels {
		var experience int64
		for _, exp := range cfg.Experience[:level-1] {
			experience += exp
		}
		res, err := db.Exec(`UPDATE players SET level=?,account_exp=? WHERE server_id=? AND origin_server_id=?
			AND player_id=? AND level=? AND main_clears=0`, level, experience, role.ServerID, role.OriginServerID, role.RoleID, prior)
		checkFixtureRows(t, res, err, 1)
		prior = level
		catalog := readDeliveryDaily(t, c)
		for _, def := range cfg.Dungeons {
			i := slices.IndexFunc(catalog, func(entry deliveryDailyDungeon) bool { return entry.Key == def.ID })
			if i < 0 || catalog[i].Unlocked != (level >= def.Level) {
				t.Fatalf("%s base entrance disagrees at level %d", def.ID, level)
			}
			for _, tier := range cfg.Tiers {
				gate := max(tier.Level, def.Level)
				actual := catalog[i].Tiers[tier.Tier-1]
				if actual.Level != gate || actual.Unlocked != (level >= gate) {
					t.Fatalf("%s tier %d gate at level %d differs from configured %d: %+v", def.ID, tier.Tier, level, gate, actual)
				}
				if level == gate-1 {
					denied := pve.Command{Mode: "daily", Action: "challenge", Key: def.ID, Difficulty: tier.Tier, RequestID: fmt.Sprintf("dlyall-level-denied-%s-%d", def.ID, tier.Tier)}
					c.post("pve.command", denied).decode(t, http.StatusConflict, 43002, nil)
				}
			}
		}
	}
	t.Logf("separate new level-probe role %d changed level and its corresponding configured account XP only; tested %d before/at threshold levels and all 108 below-level challenge rejections",
		role.RoleID, len(levels))
}

func checkDeliveryResourceTier(t *testing.T, db *sql.DB, c deliveryRequestClient, role model.Role,
	dungeon deliveryDailyDungeon, tier deliveryDailyTier, firstFight, firstSweep *pve.Result) {
	t.Helper()
	key := "dlyall-" + dungeon.Key + "-" + strconv.Itoa(tier.Tier)
	sweep := pve.Command{Mode: "daily", Action: "sweep", Key: dungeon.Key, Difficulty: tier.Tier, RequestID: key + "-sweep"}
	c.post("pve.command", sweep).decode(t, http.StatusConflict, 43002, nil)
	before := c.balances(t)
	battle := sweep
	battle.Action, battle.RequestID = "challenge", key+"-challenge"
	fought := readDeliverySpecialPVE(t, c, battle)
	checkDeliveryResourceTierReceipt(t, fought, dungeon.Key, tier.Tier, 1)
	if fought.Replay == nil || fought.Replay.WinnerSide != 0 || fought.Presentation == nil ||
		fought.Presentation.SceneType != "pve_daily" || !slices.Equal(fought.Rewards, tier.Drops) {
		t.Fatalf("%s tier %d failed victory, playback or listed reward comparison", dungeon.Key, tier.Tier)
	}
	verifyDeliverySpecialRetry(t, c, battle, fought)
	swept := readDeliverySpecialPVE(t, c, sweep)
	checkDeliveryResourceTierReceipt(t, swept, dungeon.Key, tier.Tier, 0)
	if swept.Replay != nil || !slices.Equal(swept.Rewards, fought.Rewards) {
		t.Fatalf("%s tier %d sweep did not match the win reward", dungeon.Key, tier.Tier)
	}
	verifyDeliverySpecialRetry(t, c, sweep, swept)
	for _, command := range []pve.Command{battle, sweep} {
		checkDeliverySpecialLedger(t, db, role, pve.LedgerKey("daily", command.RequestID, "reward"), tier.Drops)
		command.RequestID += "-exhausted"
		c.post("pve.command", command).decode(t, http.StatusConflict, 43003, nil)
	}
	verifyDeliverySpecialGrants(t, before, c.balances(t), append(slices.Clone(fought.Rewards), swept.Rewards...))
	if dungeon.Key == "treasury" && tier.Tier == 1 {
		*firstFight, *firstSweep = fought, swept
	}
}

func checkDeliveryResourceTierReceipt(t *testing.T, result pve.Result, key string, tier, remaining int) {
	t.Helper()
	var entries []deliveryDailyDungeon
	decodeTutorialData(t, result, &entries)
	if len(entries) != 1 || entries[0].Key != key || entries[0].Completion != tier || entries[0].Remaining != remaining {
		t.Fatalf("expected %s tier %d and %d remaining attempts; received %+v", key, tier, remaining, entries)
	}
}
