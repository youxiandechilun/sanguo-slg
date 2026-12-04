package main

import (
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/arena"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pve"
)

type deliveryDailyTier struct {
	Tier     int               `json:"tier"`
	Level    int               `json:"unlock_level"`
	Unlocked bool              `json:"unlocked"`
	Cleared  bool              `json:"cleared"`
	Drops    []inventory.Delta `json:"drops"`
}

type deliveryDailyDungeon struct {
	Key        string              `json:"dungeon"`
	Unlocked   bool                `json:"unlocked"`
	Remaining  int                 `json:"remaining_attempts"`
	Bought     int                 `json:"bought_attempts"`
	BuyLimit   int                 `json:"purchases_remaining"`
	NextPrice  int64               `json:"next_price"`
	Tiers      []deliveryDailyTier `json:"tiers"`
	Completion int                 `json:"completed_tier"`
}

type deliveryTowerView struct {
	Unlocked       bool `json:"unlocked"`
	Won            bool `json:"won"`
	Highest        int  `json:"highest_floor"`
	SweepTarget    int  `json:"sweep_target"`
	SweepRemaining int  `json:"sweep_remaining"`
}

func TestRealDailyTowerAndArenaWithFixtures(t *testing.T) {
	upstream := deliveryTarget(t)
	db := openDeliveryDailyFixtures(t)
	base := deliveryRequestClient{client: &http.Client{Timeout: 15 * time.Second}, base: upstream.String()}
	low, _, lowRole := createDeliveryRole(t, base, 1001, "dlylow")
	seedDeliveryDailyRole(t, db, lowRole.Role, 18, 0, []int{6401})
	available := 0
	for _, dungeon := range readDeliveryDaily(t, low) {
		if dungeon.Unlocked {
			available++
		}
		if dungeon.Tiers[11].Unlocked {
			t.Fatalf("highest tier of %s unlocked at level 18", dungeon.Key)
		}
	}
	if available != 3 {
		t.Fatalf("level 18/VIP0 fixture exposed %d resource dungeons instead of 3", available)
	}
	low.post("pve.command", pve.Command{Mode: "daily", Action: "challenge", Key: "library", Difficulty: 1, RequestID: "daily-locked"}).
		decode(t, http.StatusConflict, 43002, nil)
	low.post("pve.command", pve.Command{Mode: "daily", Action: "buy", Key: "treasury", RequestID: "daily-vip-locked"}).
		decode(t, http.StatusConflict, 43002, nil)
	low.post("pve.command", pve.Command{Mode: "tower", Action: "challenge", Stage: 1, RequestID: "tower-locked"}).
		decode(t, http.StatusConflict, 43002, nil)
	checkDeliveryArenaPractice(t, low)

	high, login, highRole := createDeliveryRole(t, base, deliveryFixtureRealm, "dlyhigh")
	seedDeliveryDailyRole(t, db, highRole.Role, 190, 2, []int{6101, 6201, 6301, 6401, 6102, 6202})
	saveDeliveryFormation(t, high, "daily-formation", 6, 6401)
	keys := []string{"treasury", "training", "forge", "library", "pasture", "excavation", "soul_foundry", "relic_vault", "weapon_tomb"}
	catalog := readDeliveryDaily(t, high)
	for _, key := range keys {
		index := slices.IndexFunc(catalog, func(dungeon deliveryDailyDungeon) bool { return dungeon.Key == key })
		if index < 0 {
			t.Fatalf("missing resource dungeon %s", key)
		}
		dungeon := catalog[index]
		if !dungeon.Unlocked || dungeon.Remaining != 2 ||
			!slices.ContainsFunc(dungeon.Tiers, func(tier deliveryDailyTier) bool { return tier.Tier == 12 && tier.Level == 190 && tier.Unlocked }) {
			t.Fatalf("expected all tiers open for %s in the high-stage fixture", key)
		}
		checkDeliveryDailyFightAndSweep(t, high, dungeon)
	}
	checkDeliveryDailyBuy(t, high)
	checkDeliveryTowerFloors(t, high)

	moveDeliveryProgressToYesterday(t, db, highRole.Role)
	high = reloginTutorialRole(t, high, login, highRole)
	for _, dungeon := range readDeliveryDaily(t, high) {
		if dungeon.Remaining != 2 || dungeon.Bought != 0 || !dungeon.Tiers[0].Cleared {
			t.Fatalf("daily rollover did not restore attempts and retain clear in %s", dungeon.Key)
		}
	}
	nextDayDaily := pve.Command{Mode: "daily", Action: "sweep", Key: "treasury", Difficulty: 1, RequestID: "daily-next-day"}
	var nextDayResult pve.Result
	high.post("pve.command", nextDayDaily).decode(t, http.StatusOK, 0, &nextDayResult)
	requireDailyMutation(t, nextDayResult, "treasury", 1)

	tower := deliveryTower(t, high, pve.Command{Mode: "tower", Action: "status"})
	if tower.Highest != 6 || tower.SweepTarget != 1 || tower.SweepRemaining != 1 {
		t.Fatalf("tower rollover: %+v", tower)
	}
	sweep := pve.Command{Mode: "tower", Action: "sweep", RequestID: "tower-next-day"}
	var result, replay pve.Result
	high.post("pve.command", sweep).decode(t, http.StatusOK, 0, &result)
	high.post("pve.command", sweep).decode(t, http.StatusOK, 0, &replay)
	if !reflect.DeepEqual(result, replay) || len(result.Rewards) == 0 {
		t.Fatal("tower sweep did not retain the paid result on retry")
	}
	sweep.RequestID = "tower-next-day-exhausted"
	high.post("pve.command", sweep).decode(t, http.StatusConflict, 43003, nil)
	t.Logf("previous-day fixture to current server day: restored daily attempts, retained nine clears, tower swept floor %d once", tower.SweepTarget)
}

func readDeliveryDaily(t *testing.T, c deliveryRequestClient) []deliveryDailyDungeon {
	t.Helper()
	var reply pve.Result
	c.post("pve.command", pve.Command{Mode: "daily", Action: "list"}).decode(t, http.StatusOK, 0, &reply)
	var list []deliveryDailyDungeon
	decodeTutorialData(t, reply, &list)
	if len(list) != 9 {
		t.Fatalf("resource dungeon list has %d modes", len(list))
	}
	for _, dungeon := range list {
		if len(dungeon.Tiers) != 12 {
			t.Fatalf("%s lists %d tiers", dungeon.Key, len(dungeon.Tiers))
		}
		for i, tier := range dungeon.Tiers {
			if tier.Tier != i+1 || len(tier.Drops) == 0 {
				t.Fatalf("invalid tier listing in %s: %+v", dungeon.Key, tier)
			}
		}
	}
	return list
}

func requireDailyMutation(t *testing.T, reply pve.Result, key string, remaining int) {
	t.Helper()
	var entries []deliveryDailyDungeon
	decodeTutorialData(t, reply, &entries)
	if len(entries) != 1 || entries[0].Key != key || entries[0].Remaining != remaining || entries[0].Completion != 1 || len(reply.Rewards) == 0 {
		t.Fatalf("unexpected daily mutation of %s: %+v rewards=%+v", key, entries, reply.Rewards)
	}
}

func checkDeliveryDailyFightAndSweep(t *testing.T, c deliveryRequestClient, dungeon deliveryDailyDungeon) {
	t.Helper()
	before := c.balances(t)
	challenge := pve.Command{Mode: "daily", Action: "challenge", Key: dungeon.Key, Difficulty: 1, RequestID: "daily-fight-" + dungeon.Key}
	sweep := pve.Command{Mode: "daily", Action: "sweep", Key: dungeon.Key, Difficulty: 1, RequestID: "daily-sweep-" + dungeon.Key}
	var fought, swept, retry pve.Result
	c.post("pve.command", sweep).decode(t, http.StatusConflict, 43002, nil)
	c.post("pve.command", challenge).decode(t, http.StatusOK, 0, &fought)
	requireDailyMutation(t, fought, dungeon.Key, 1)
	if fought.Replay == nil || fought.Replay.WinnerSide != 0 || fought.Presentation == nil {
		t.Fatalf("%s won without a valid daily replay", dungeon.Key)
	}
	c.post("pve.command", challenge).decode(t, http.StatusOK, 0, &retry)
	if !reflect.DeepEqual(fought, retry) {
		t.Fatalf("%s challenge retry changed its receipt", dungeon.Key)
	}
	c.post("pve.command", sweep).decode(t, http.StatusOK, 0, &swept)
	requireDailyMutation(t, swept, dungeon.Key, 0)
	retry = pve.Result{}
	c.post("pve.command", sweep).decode(t, http.StatusOK, 0, &retry)
	if !reflect.DeepEqual(swept, retry) || !slices.Equal(swept.Rewards, fought.Rewards) {
		t.Fatalf("%s sweep retry or reward differs from the original", dungeon.Key)
	}
	sweep.RequestID = "daily-exhausted-" + dungeon.Key
	c.post("pve.command", sweep).decode(t, http.StatusConflict, 43003, nil)
	after := c.balances(t)
	for _, reward := range fought.Rewards {
		if after[reward.Asset] != before[reward.Asset]+2*reward.Amount {
			t.Fatalf("%s %s: challenges and sweeps did not credit exactly once each", dungeon.Key, reward.Asset)
		}
	}
	if after["stamina"] != before["stamina"] {
		t.Fatalf("%s changed stamina", dungeon.Key)
	}
	t.Logf("daily %s: 12 tiers listed; tier 1 challenge and sweep with identical retries, attempts 2→1→0, rewards=%+v", dungeon.Key, fought.Rewards)
}

func checkDeliveryDailyBuy(t *testing.T, c deliveryRequestClient) {
	t.Helper()
	var list pve.Result
	c.post("pve.command", pve.Command{Mode: "daily", Action: "list", Key: "treasury"}).decode(t, http.StatusOK, 0, &list)
	var before []deliveryDailyDungeon
	decodeTutorialData(t, list, &before)
	if len(before) != 1 || before[0].BuyLimit != 1 || before[0].NextPrice != 50 || before[0].Remaining != 0 {
		t.Fatalf("unexpected treasury purchase offer: %+v", before)
	}
	gold := c.balances(t)["gold"]
	buy := pve.Command{Mode: "daily", Action: "buy", Key: "treasury", RequestID: "daily-treasury-buy"}
	var result, replay pve.Result
	c.post("pve.command", buy).decode(t, http.StatusOK, 0, &result)
	c.post("pve.command", buy).decode(t, http.StatusOK, 0, &replay)
	var purchased deliveryDailyDungeon
	decodeTutorialData(t, result, &purchased)
	if purchased.Bought != 1 || purchased.Remaining != 1 || purchased.BuyLimit != 0 ||
		!reflect.DeepEqual(result, replay) || c.balances(t)["gold"] != gold-before[0].NextPrice {
		t.Fatalf("treasury purchase did not settle once: %+v", purchased)
	}
	buy.RequestID = "daily-treasury-buy-limit"
	c.post("pve.command", buy).decode(t, http.StatusConflict, 43003, nil)
	t.Logf("VIP2 treasury purchase consumed %d gold exactly once, daily limit rejected the second purchase", before[0].NextPrice)
}

func deliveryTower(t *testing.T, c deliveryRequestClient, command pve.Command) deliveryTowerView {
	t.Helper()
	var reply pve.Result
	c.post("pve.command", command).decode(t, http.StatusOK, 0, &reply)
	var record deliveryTowerView
	decodeTutorialData(t, reply, &record)
	if command.Action == "challenge" && (reply.Replay == nil || reply.Replay.WinnerSide != 0 || len(reply.Rewards) == 0) {
		t.Fatalf("tower floor %d did not settle as a victory", command.Stage)
	}
	return record
}

func checkDeliveryTowerFloors(t *testing.T, c deliveryRequestClient) {
	t.Helper()
	for floor := 1; floor <= 6; floor++ {
		record := deliveryTower(t, c, pve.Command{Mode: "tower", Action: "challenge", Stage: floor,
			RequestID: "tower-floor-" + strconv.Itoa(floor)})
		if !record.Unlocked || !record.Won || record.Highest != floor {
			t.Fatalf("tower floor %d returned %+v", floor, record)
		}
	}
	c.post("pve.command", pve.Command{Mode: "tower", Action: "sweep", RequestID: "tower-before-rollover"}).
		decode(t, http.StatusConflict, 43003, nil)
	t.Log("tower floors 1–6 won through the real challenge route; same-day sweep rejected")
}

func checkDeliveryArenaPractice(t *testing.T, c deliveryRequestClient) {
	t.Helper()
	type request struct {
		RequestID string `json:"request_id"`
	}
	c.post("arena.practice", request{"arena-missing-formations"}).decode(t, http.StatusConflict, 40961, nil)
	saveDeliveryFormation(t, c, "practice-campaign-formation", 1, 6401)
	var practice, retry, status arena.Result
	input := request{"arena-practice-campaign-formation"}
	c.post("arena.practice", input).decode(t, http.StatusOK, 0, &practice)
	c.post("arena.practice", input).decode(t, http.StatusOK, 0, &retry)
	c.post("arena.status", struct{}{}).decode(t, http.StatusOK, 0, &status)
	if !practice.Practice || practice.Remaining != 0 || practice.Replay == nil || practice.Seat != nil || status.Seat != nil ||
		!reflect.DeepEqual(practice, retry) || !slices.ContainsFunc(practice.Replay.FinalUnits, func(unit battle.UnitResult) bool {
		return unit.Side == 1 && strings.HasPrefix(unit.UnitID, "arena-practice:")
	}) {
		t.Fatal("arena practice did not use the fallback campaign mirror or created a ranked seat")
	}
	t.Log("arena practice at level 18: missing both presets returned 40961; campaign-only lineup played a one-unit self mirror without ranking")
}
