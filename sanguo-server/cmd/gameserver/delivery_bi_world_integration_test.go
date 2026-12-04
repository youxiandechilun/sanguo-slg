package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type deliveryWorldRow struct {
	ID      string          `json:"event_id"`
	At      time.Time       `json:"server_time_utc"`
	Server  int64           `json:"logical_server_id"`
	Origin  int64           `json:"origin_server_id"`
	Kind    string          `json:"event_kind"`
	Version string          `json:"config_version"`
	Facts   json.RawMessage `json:"facts"`
}

func TestRealBIWorldSandtable(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	t.Setenv("SANGUO_TEST_BI_SANDTABLE", "1")
	runDeliverySandtableSeason(t, base, db, nil, func(run deliverySandtableRun) {
		playDeliverySandtableFlood(t, run)
		verifyDeliveryWorldSandtableScoreAndTactics(t, base, db, run)
	})
}

func readDeliveryWorldRows(t *testing.T, base deliveryRequestClient, day, kind string) []deliveryWorldRow {
	t.Helper()
	key := os.Getenv("SANGUO_TEST_BI_KEY")
	if len(key) < 32 {
		t.Fatal("isolated operations test credential is required")
	}
	ops := deliveryRequestClient{base: "http://127.0.0.1:28097", client: base.client, token: key}
	var page struct {
		Events []deliveryWorldRow `json:"events"`
	}
	reply := ops.do(http.MethodPost, "/api/ops/v1/bi.world", map[string]any{"logical_server_id": 1001, "day": day, "event_kind": kind})
	reply.decode(t, http.StatusOK, 0, &page)
	for _, field := range []string{`"role_id"`, `"player_id"`, `"nickname"`, `"body_json"`} {
		if strings.Contains(string(reply.Data), field) {
			t.Fatalf("world BI exposed private field %s", field)
		}
	}
	return page.Events
}

func verifyDeliveryWorldSandtableSignup(t *testing.T, base deliveryRequestClient, on time.Time, week, expectedShard int) {
	t.Helper()
	rows := readDeliveryWorldRows(t, base, on.In(clock.Location()).Format(time.DateOnly), "sandtable_register")
	if len(rows) != 10 {
		t.Fatalf("10 unique signups expected, actual world facts %d", len(rows))
	}
	for _, row := range rows {
		var fact struct {
			Season int  `json:"season_id"`
			Shard  *int `json:"shard_id"`
		}
		if err := json.Unmarshal(row.Facts, &fact); err != nil || fact.Season != week || row.Origin != 1001 || len(row.Version) != 64 {
			t.Fatalf("wrong signup fact for current week %d: %+v error=%v", week, fact, err)
		}
		if expectedShard == 0 && fact.Shard != nil || expectedShard > 0 && (fact.Shard == nil || *fact.Shard != expectedShard) {
			t.Fatalf("signup had wrong shard phase for expected shard %d: %s", expectedShard, row.Facts)
		}
	}
	t.Logf("world BI week %d: 10 signup facts with repeated and new-key registration, projected shard phase %d", week, expectedShard)
}

func verifyDeliveryWorldSandtableScoreAndTactics(t *testing.T, base deliveryRequestClient, db *sql.DB, run deliverySandtableRun) {
	t.Helper()
	day := run.clock.now().In(clock.Location()).Format(time.DateOnly)
	tactics := readDeliveryWorldRows(t, base, day, "sandtable_tactic")
	if len(tactics) != 2 {
		t.Fatalf("rejected flood and exact replays should leave just two accepted tactic facts, got %d", len(tactics))
	}
	casts := make(map[string]model.SandtableTactic)
	for _, row := range tactics {
		var fact model.SandtableTactic
		if err := json.Unmarshal(row.Facts, &fact); err != nil || fact.Season != run.key.Week || fact.Shard != run.key.Number || row.Origin != 1001 {
			t.Fatalf("wrong world tactic payload: %+v, %v", fact, err)
		}
		casts[fact.Tactic] = fact
	}
	if casts["fire"].SourceNode != 106 || casts["flood"].SourceNode != 103 || casts["flood"].CasterNode != 105 || casts["flood"].AffectedUnits <= 0 {
		t.Fatalf("tactic terrain and affected units did not match real flood: %+v", casts)
	}
	state := readDeliveryTacticalMap(t, run)
	role := run.roles[0].card.Role
	var actualScore int64
	for _, seat := range state.Seats {
		if seat.Role == role {
			actualScore = seat.Score
			break
		}
	}
	var sum int64
	var rows, sources, reasons int
	const query = `SELECT SUM(CAST(JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.score_delta')) AS SIGNED)),COUNT(*),
	 COUNT(DISTINCT JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.source_event_id'))),COUNT(DISTINCT JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.reason')))
	 FROM game_bi_world_events WHERE logical_server_id=? AND origin_server_id=? AND role_id=? AND event_kind='sandtable_score'
	 AND CAST(JSON_UNQUOTE(JSON_EXTRACT(fact_json,'$.season_id')) AS UNSIGNED)=?`
	if err := db.QueryRow(query, role.ServerID, role.OriginServerID, role.RoleID, run.key.Week).Scan(&sum, &rows, &sources, &reasons); err != nil ||
		actualScore <= 0 || sum != actualScore || rows != sources || reasons < 2 {
		t.Fatalf("world score mismatch actual=%d outbox=%d rows=%d sources=%d reasons=%d: %v", actualScore, sum, rows, sources, reasons, err)
	}
	if reported := readDeliveryWorldRows(t, base, day, "sandtable_score"); len(reported) == 0 {
		t.Fatal("recorded score events were absent from the private API")
	}
	t.Logf("world BI play day %s: accepted fire and dam flood only, flood affected %d live units; %d unique score sources across %d reasons sum exactly %d", day, casts["flood"].AffectedUnits, rows, reasons, sum)
}

func TestRealBIWorldImperialAndAuction(t *testing.T) {
	base, db := openDeliveryIsolatedRealm(t, "SANGUO_TEST_BI_", "http://127.0.0.1:18097", deliveryBISchema)
	t.Setenv("SANGUO_TEST_BI_IMPERIAL", "1")
	runDeliveryImperialRankedFinalInRealm(t, base, db, nil)
}

func verifyDeliveryWorldImperial(t *testing.T, base deliveryRequestClient, at time.Time, season int, winner, rival int64) {
	t.Helper()
	key := os.Getenv("SANGUO_TEST_BI_KEY")
	if len(key) < 32 {
		t.Fatal("isolated operations test credential is required")
	}
	ops := deliveryRequestClient{base: "http://127.0.0.1:28097", client: base.client, token: key}
	guest := ops
	guest.token = ""
	day := at.In(clock.Location()).Format(time.DateOnly)
	input := map[string]any{"logical_server_id": 1001, "day": day, "event_kind": "imperial_result", "limit": 1}
	const route = "/api/ops/v1/bi.world"
	if got := base.do(http.MethodPost, route, input); got.status != http.StatusNotFound {
		t.Fatalf("world BI public exposure: HTTP=%d", got.status)
	}
	guest.do(http.MethodPost, route, input).decode(t, http.StatusUnauthorized, 40199, nil)
	read := func() (out struct {
		Events []deliveryWorldRow `json:"events"`
		Next   json.RawMessage    `json:"next_before"`
	}) {
		r := ops.do(http.MethodPost, route, input)
		r.decode(t, http.StatusOK, 0, &out)
		for _, field := range []string{`"role_id"`, `"player_id"`, `"nickname"`, `"orders"`, `"text"`} {
			if strings.Contains(string(r.Data), field) {
				t.Fatalf("world BI exposed private field %s", field)
			}
		}
		return out
	}
	p1 := read()
	if len(p1.Events) != 1 || len(p1.Next) == 0 {
		t.Fatal("first Imperial page must have one result and a cursor")
	}
	input["before"] = p1.Next
	p2 := read()
	if len(p2.Events) != 1 || len(p2.Next) != 0 || p2.Events[0].ID == p1.Events[0].ID {
		t.Fatal("Imperial cursor duplicated or skipped the second result")
	}
	placements := make(map[int64]model.ImperialPlacement)
	for _, row := range []deliveryWorldRow{p1.Events[0], p2.Events[0]} {
		var fact model.ImperialPlacement
		if err := json.Unmarshal(row.Facts, &fact); err != nil || fact.Season != season || fact.Division != "top" || row.Server != 1001 ||
			row.Origin != 0 || len(row.Version) != 64 || row.At.Location() != time.UTC {
			t.Fatalf("invalid Imperial fact: %+v, %v", fact, err)
		}
		placements[fact.LegionID] = fact
	}
	if placements[winner].Rank != 1 || placements[winner].Contribution <= 0 || placements[rival].Rank != 2 {
		t.Fatalf("BI placements differ from actual settlement: %+v", placements)
	}
	delete(input, "before")
	input["event_kind"] = "auction_settle"
	input["limit"] = 2
	a := read()
	if len(a.Events) != 2 || len(a.Next) != 0 {
		t.Fatal("outbid, retries, one buyout and a scheduled close must produce two auction facts")
	}
	byLot := make(map[string]model.AuctionSettlement)
	for _, row := range a.Events {
		var fact model.AuctionSettlement
		if err := json.Unmarshal(row.Facts, &fact); err != nil || fact.Season != season || fact.LotSlot <= 0 || row.Origin != 1001 ||
			!strings.HasSuffix(fact.AuctionID, ":"+strconv.FormatInt(winner, 10)) || len(row.Version) != 64 {
			t.Fatalf("auction fact does not match actual mail settlement: %+v, %v", fact, err)
		}
		byLot[fact.LotID] = fact
	}
	if tally, mount := byLot["tally"], byLot["mount"]; tally.PriceGold != 1200 || tally.TaxGold != 120 || tally.PaidGold != 1080 ||
		mount.PriceGold != 600 || mount.TaxGold != 60 || mount.PaidGold != 540 {
		t.Fatalf("two real auction price, tax and paid distributions differ: %+v", byLot)
	}
	t.Logf("world BI logical server 1001, Shanghai date %s: two ranked legions with real contributions; buyout 1200/120/1080 and scheduled 600/60/540 price/tax/paid", day)
}
