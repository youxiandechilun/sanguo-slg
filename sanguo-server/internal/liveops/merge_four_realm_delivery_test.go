package liveops

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
)

func TestMergeMySQLFourRealmDelivery(t *testing.T) {
	verifyMergeMySQLRealmDelivery(t, 4)
}

func TestMergeMySQLThreeRealmDelivery(t *testing.T) {
	verifyMergeMySQLRealmDelivery(t, 3)
}

func verifyMergeMySQLRealmDelivery(t *testing.T, realmCount int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db := disposableMergeDB(t, ctx)
	rules := loadMergeTestRules(t)
	start, _, key := chooseMergeFixture(t, ctx, db)
	sources := make([]int64, realmCount)
	for i := range sources {
		sources[i] = start + int64(i)
	}
	target := sources[realmCount/2]
	last := sources[realmCount-1]
	var occupied int
	scanFixture(t, ctx, db, `SELECT COUNT(*) FROM game_servers WHERE server_id BETWEEN ? AND ?`,
		[]any{start, last}, &occupied)
	if occupied != 0 {
		t.Fatal("the randomly selected merge fixture interval is already used")
	}
	at := time.Date(2026, 12, 7, 2, 0, 0, 0, clock.Location())
	ids := &mergeIntegrationIDs{}
	ids.last.Store(int64(6_100_000_000_000_000_000) + start*1_000_000)
	roles := make([]model.Role, len(sources))
	var expectedGold int64
	for i, server := range sources {
		fixtureExec(t, ctx, db, `INSERT INTO game_servers(server_id,server_name,status,opened_at) VALUES(?,?,1,?)`,
			server, fmt.Sprintf("合服验收区%d", i+1), at.AddDate(0, 0, -85).UTC())
		role := model.Role{ServerID: server, OriginServerID: server, RoleID: nextFixtureID(t, ids)}
		roles[i] = role
		name := "合服" + strconv.Itoa(i+1)
		wallet := int64(100 + 10*i)
		expectedGold += wallet
		login := at.AddDate(0, 0, -1).UTC()
		level := 20
		if i == 0 {
			login = at.AddDate(0, 0, -45).UTC()
			level = 8
		}
		fixtureExec(t, ctx, db, `INSERT INTO players(player_id,server_id,origin_server_id,account_id,nickname,nickname_key,level,power,gold,copper,created_at,last_login_at)
			VALUES(?,?,?,?,?,?,?,800,?,?,?,?)`, role.RoleID, server, server, key+":"+strconv.Itoa(i), name, mergeNameKey(name), level, wallet,
			10*wallet, at.AddDate(0, 0, -60).UTC(), login)
		fixtureExec(t, ctx, db, `INSERT INTO currency_ledger(server_id,player_id,origin_server_id,currency_type,delta,balance_after,reason,request_id,line_no)
			VALUES(?,?,?,?,?,?,?,?,1)`, server, role.RoleID, server, "gold", wallet, wallet, "merge.fixture", key)
	}
	for city := 1; city <= rules.cityCount; city++ {
		fixtureExec(t, ctx, db, `INSERT INTO sheji_cities(server_id,city_id,tier) VALUES(?,?,'normal')`, target, city)
	}
	mailbox := mail.NewService(mail.NewMySQLRepo(db), mailboxFixtureLedger{}, ids, func() time.Time { return at })
	commercial := NewCommercialRepo(db, ids)
	service := NewMergeService(db, rules, ids, mailbox, func() time.Time { return at }).
		WithMergedBoard(func(ctx context.Context, server, mergeID int64, opened time.Time) error {
			return commercial.InsertMergeWindow(ctx, server, MergeWindow{ID: mergeID, Opened: opened})
		})
	request := MergeRequest{BatchID: key, Sources: sources, Target: target, ConfirmNeighborhood: true}
	verifyBI := os.Getenv("SANGUO_TEST_BI_MERGE") == "1"
	preview, err := service.Preview(ctx, request)
	if err != nil || len(preview.Blockers) != 0 || len(preview.Servers) != realmCount || preview.ID != 0 {
		t.Fatalf("%d-realm dry-run=%+v: %v", realmCount, preview, err)
	}
	if verifyBI {
		checkWorldMergeBI(t, db, at, request, false)
	}
	merged, err := service.Apply(ctx, request)
	if err != nil || merged.Stage != "committed" || merged.Archived != 1 || merged.Before == nil || merged.After == nil ||
		merged.Before.Hot != int64(realmCount) || merged.After.Hot != int64(realmCount-1) || merged.After.Cold != 1 ||
		merged.After.LedgerRows != int64(realmCount) || merged.After.Wallet[1] != strconv.FormatInt(expectedGold, 10) {
		t.Fatalf("%d-realm commit stayed inconsistent: plan=%+v error=%v", realmCount, merged, err)
	}
	retry, err := service.Apply(ctx, request)
	if err != nil || retry.ID != merged.ID {
		t.Fatalf("%d-realm retry=%+v: %v", realmCount, retry, err)
	}
	if verifyBI {
		checkWorldMergeBI(t, db, at, request, true)
	}
	var redirects, boards int
	scanFixture(t, ctx, db, `SELECT COUNT(*) FROM game_servers WHERE server_id BETWEEN ? AND ? AND status=3 AND merged_into_server_id=?`,
		[]any{start, last, target}, &redirects)
	scanFixture(t, ctx, db, `SELECT COUNT(*) FROM commercial_merge_windows WHERE server_id=? AND opened_micros>0`, []any{target}, &boards)
	if redirects != realmCount-1 || boards != 1 {
		t.Fatalf("%d-realm redirect count=%d settlement board count=%d", realmCount, redirects, boards)
	}
	if err := service.RestoreIfArchived(ctx, key+":0", sources[0]); err != nil {
		t.Fatal(err)
	}
	for i, role := range roles {
		var route, origin, gold int64
		scanFixture(t, ctx, db, `SELECT server_id,origin_server_id,gold FROM players WHERE player_id=?`, []any{role.RoleID}, &route, &origin, &gold)
		if route != target || origin != role.OriginServerID || gold != int64(100+10*i) {
			t.Fatalf("%d-realm role=%d route=%d origin=%d gold=%d", realmCount, role.RoleID, route, origin, gold)
		}
	}
	t.Logf("%d sources=%v target=%d: retry kept batch=%d, %d redirects, %d gold and %d ledger rows reconciled, archived role restored with original origin, one merged recharge period",
		realmCount, sources, target, merged.ID, redirects, expectedGold, realmCount)
}

func checkWorldMergeBI(t *testing.T, db *sql.DB, at time.Time, request MergeRequest, committed bool) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"logical_server_id": request.Target, "day": at.Format(time.DateOnly), "event_kind": "merge_commit"})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	operations.WorldBIRoute(db).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/ops/v1/bi.world", bytes.NewReader(body)))
	var result struct {
		Data struct {
			Events []struct {
				Kind    string    `json:"event_kind"`
				At      time.Time `json:"server_time_utc"`
				Logical int64     `json:"logical_server_id"`
				Version string    `json:"config_version"`
				Facts   struct {
					Batch   string  `json:"batch_id"`
					Sources []int64 `json:"source_ids"`
					Target  int64   `json:"target_id"`
					Delta   string  `json:"ledger_delta"`
				} `json:"facts"`
			} `json:"events"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != http.StatusOK {
		t.Fatalf("world BI merge response HTTP=%d err=%v", w.Code, err)
	}
	if !committed {
		if len(result.Data.Events) != 0 {
			t.Fatal("an uncommitted merge appeared in world BI")
		}
		return
	}
	if len(result.Data.Events) != 1 {
		t.Fatalf("world BI merge after exact retry contains %d events", len(result.Data.Events))
	}
	event := result.Data.Events[0]
	if event.Kind != "merge_commit" || event.Logical != request.Target || !event.At.Equal(at) || len(event.Version) != 64 || event.Facts.Batch != request.BatchID ||
		event.Facts.Target != request.Target || event.Facts.Delta != "0" || !slices.Equal(event.Facts.Sources, request.Sources) {
		t.Fatalf("world BI event differs from the committed plan: %+v", event)
	}
	t.Logf("true %d-realm merge exposed one actual commit, matching source and target regions and ledger delta 0; preview returned no event and apply replay stayed unique", len(request.Sources))
}
