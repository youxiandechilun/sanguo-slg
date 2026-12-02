package liveops

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type mergeIntegrationIDs struct{ last atomic.Int64 }

func (s *mergeIntegrationIDs) Next() (int64, error) { return s.last.Add(1), nil }

func TestMergeMySQLDisposable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := disposableMergeDB(t, ctx)
	rules := loadMergeTestRules(t)
	source, target, batchKey := chooseMergeFixture(t, ctx, db)
	ids := &mergeIntegrationIDs{}
	ids.last.Store(int64(6_000_000_000_000_000_000) + source*1_000_000)
	const sameName = "明月"
	old := model.Role{ServerID: source, OriginServerID: source, RoleID: nextFixtureID(t, ids)}
	newer := model.Role{ServerID: target, OriginServerID: target, RoleID: nextFixtureID(t, ids)}
	sleeper := model.Role{ServerID: source, OriginServerID: source, RoleID: nextFixtureID(t, ids)}
	when := time.Date(2026, 12, 7, 2, 0, 0, 0, clock.Location())
	accountFor := func(role model.Role) string { return batchKey + ":" + strconv.FormatInt(role.RoleID, 10) }
	fixtureExec(t, ctx, db, `INSERT INTO game_servers(server_id,server_name,status,opened_at) VALUES(?,?,1,?),(?,?,1,?)`,
		source, "Fixture old", when.AddDate(0, 0, -90).UTC(), target, "Fixture retained", when.AddDate(0, 0, -85).UTC())
	for _, actor := range []struct {
		role                model.Role
		name                string
		level               int
		power, gold, copper int64
		login               time.Time
		rank, pity          int
	}{{old, sameName, 20, 900, 120, 1500, when.AddDate(0, 0, -1), 1, 133},
		{newer, sameName, 22, 500, 180, 5000, when.AddDate(0, 0, -1), 1, 71},
		{sleeper, "清谷", 8, 100, 90, 300, when.AddDate(0, 0, -31), 2, 5}} {
		p := actor.role
		fixtureExec(t, ctx, db, `INSERT INTO players(player_id,server_id,origin_server_id,account_id,nickname,nickname_key,level,power,gold,copper,created_at,last_login_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, p.RoleID, p.ServerID, p.OriginServerID, accountFor(p), actor.name, mergeNameKey(actor.name), actor.level,
			actor.power, actor.gold, actor.copper, when.AddDate(0, 0, -60).UTC(), actor.login.UTC())
		fixtureExec(t, ctx, db, `INSERT INTO inventory_stacks(id,server_id,origin_server_id,player_id,asset_code,amount) VALUES(?,?,?,?,?,?)`,
			nextFixtureID(t, ids), p.ServerID, p.OriginServerID, p.RoleID, "expbook", int64(actor.pity))
		fixtureExec(t, ctx, db, `INSERT INTO recruit_hall_state(id,server_id,origin_server_id,role_id,hall_id,pity_red) VALUES(?,?,?,?,?,?)`,
			nextFixtureID(t, ids), p.ServerID, p.OriginServerID, p.RoleID, "advanced_recruit", actor.pity)
		fixtureExec(t, ctx, db, `INSERT INTO arena_seats(id,server_id,origin_server_id,role_id,seat_rank,best_rank,revision) VALUES(?,?,?,?,?,?,1)`,
			nextFixtureID(t, ids), p.ServerID, p.OriginServerID, p.RoleID, actor.rank, actor.rank)
		fixtureExec(t, ctx, db, `INSERT INTO currency_ledger(server_id,player_id,origin_server_id,currency_type,delta,balance_after,reason,request_id,line_no)
			VALUES(?,?,?,?,?,?,?,?,1)`, p.ServerID, p.RoleID, p.OriginServerID, "gold", actor.gold, actor.gold, "merge.fixture", batchKey)
		if actor.level > 15 {
			fixtureExec(t, ctx, db, `INSERT INTO game_role_activity_days(id,server_id,origin_server_id,role_id,day_key) VALUES(?,?,?,?,?)`,
				nextFixtureID(t, ids), p.ServerID, p.OriginServerID, p.RoleID, mergeDay(actor.login))
		}
	}
	for node := 1; node <= rules.cityCount; node++ {
		fixtureExec(t, ctx, db, `INSERT INTO sheji_cities(server_id,city_id,tier) VALUES(?,?,'normal')`, target, node)
	}
	mailbox := mail.NewService(mail.NewMySQLRepo(db), mailboxFixtureLedger{}, ids, func() time.Time { return when })
	if err := mailbox.Enqueue(ctx, old, batchKey+":existing", "旧邮件", []inventory.Delta{{Asset: inventory.Copper, Amount: 5}}); err != nil {
		t.Fatalf("seed disposable mail: %v", err)
	}
	commerce := NewCommercialRepo(db, ids)
	engine := NewMergeService(db, rules, ids, mailbox, func() time.Time { return when }).WithMergedBoard(
		func(ctx context.Context, server, id int64, at time.Time) error {
			return commerce.InsertMergeWindow(ctx, server, MergeWindow{ID: id, Opened: at})
		})
	request := MergeRequest{BatchID: batchKey, Target: target, Sources: []int64{target, source}, ConfirmNeighborhood: true}
	preview, err := engine.Preview(ctx, request)
	if err != nil || len(preview.Blockers) != 0 || preview.ID != 0 || preview.Servers[0].ActivitySum != 1 {
		t.Fatalf("dry-run %+v, %v", preview, err)
	}
	var prepared int
	scanFixture(t, ctx, db, `SELECT COUNT(*) FROM merge_batches WHERE request_id=?`, []any{batchKey}, &prepared)
	if prepared != 0 {
		t.Fatal("preview wrote a merge batch")
	}

	// An unfinished match must cause the explicit apply to reopen both sources and preserve the roles.
	badMap := nextFixtureID(t, ids)
	fixtureExec(t, ctx, db, `INSERT INTO sandtable_maps(id,server_id,week_key,shard_number,settled,body) VALUES(?,?,?,1,FALSE,'{}')`, badMap, source, mergeDay(when.AddDate(0, 0, -7)))
	if _, err := engine.Apply(ctx, request); !errors.Is(err, ErrMergeUnsettled) {
		t.Fatalf("unfinished disposable map did not block cutover: %v", err)
	}
	var status int
	scanFixture(t, ctx, db, `SELECT status FROM game_servers WHERE server_id=?`, []any{source}, &status)
	if status != 1 {
		t.Fatalf("source remained frozen after rollback: %d", status)
	}
	fixtureExec(t, ctx, db, `UPDATE sandtable_maps SET settled=TRUE WHERE id=? AND server_id=?`, badMap, source)

	plan, err := engine.Apply(ctx, request)
	if err != nil || plan.Stage != "committed" || plan.Archived != 1 || plan.RenamedRoles != 1 || plan.Before == nil || plan.After == nil {
		t.Fatalf("real apply %+v, %v", plan, err)
	}
	if plan.Before.Hot != 3 || plan.After.Hot != 2 || plan.After.Cold != 1 || plan.After.Wallet[1] != "390" || plan.After.Wallet[2] != "6800" || plan.After.LedgerRows != 3 {
		t.Fatalf("balance or archive reconciliation before=%+v after=%+v", plan.Before, plan.After)
	}
	if retry, err := engine.Apply(ctx, request); err != nil || retry.ID != plan.ID || retry.RenamedRoles != 1 {
		t.Fatalf("committed retry %+v, %v", retry, err)
	}
	var destination int64
	scanFixture(t, ctx, db, `SELECT status,merged_into_server_id FROM game_servers WHERE server_id=?`, []any{source}, &status, &destination)
	if status != 3 || destination != target {
		t.Fatalf("wrong source route: %d -> %d", status, destination)
	}
	var display string
	var origin int64
	scanFixture(t, ctx, db, `SELECT server_id,origin_server_id,nickname FROM players WHERE player_id=?`, []any{old.RoleID}, &destination, &origin, &display)
	if destination != target || origin != source || display != sameName {
		t.Fatalf("older actor did not keep name or origin: %d %d %q", destination, origin, display)
	}
	scanFixture(t, ctx, db, `SELECT nickname FROM players WHERE player_id=?`, []any{newer.RoleID}, &display)
	if display != sameName+".S"+strconv.FormatInt(target, 10) {
		t.Fatalf("deterministic collision suffix %q", display)
	}
	var couponCount int
	scanFixture(t, ctx, db, `SELECT COUNT(*) FROM game_mail WHERE origin_server_id=? AND role_id=? AND request_id=?`,
		[]any{target, newer.RoleID, fmt.Sprintf("merge:%d:role:%d", plan.ID, newer.RoleID)}, &couponCount)
	var raw []byte
	scanFixture(t, ctx, db, `SELECT grants_json FROM game_mail WHERE origin_server_id=? AND role_id=? AND request_id=?`,
		[]any{target, newer.RoleID, fmt.Sprintf("merge:%d:role:%d", plan.ID, newer.RoleID)}, &raw)
	var coupon []inventory.Delta
	if err := json.Unmarshal(raw, &coupon); err != nil || couponCount != 1 || len(coupon) != 1 || coupon[0] != (inventory.Delta{Asset: "rename_card", Amount: 1}) {
		t.Fatalf("wrong rename compensation %s count=%d: %v", raw, couponCount, err)
	}
	var archived int64
	scanFixture(t, ctx, db, `SELECT player_id FROM merge_cold_players WHERE origin_server_id=? AND account_id=?`, []any{source, accountFor(sleeper)}, &archived)
	if archived != sleeper.RoleID {
		t.Fatalf("archived unrelated actor %d", archived)
	}
	for range [2]struct{}{} {
		if err := engine.RestoreIfArchived(ctx, accountFor(sleeper), source); err != nil {
			t.Fatal(err)
		}
	}
	var gold int64
	scanFixture(t, ctx, db, `SELECT server_id,origin_server_id,gold FROM players WHERE player_id=?`, []any{sleeper.RoleID}, &destination, &origin, &gold)
	if destination != target || origin != source || gold != 90 {
		t.Fatalf("wrong restored route/origin/assets: %d %d %d", destination, origin, gold)
	}
	var rank, best, pity int
	scanFixture(t, ctx, db, `SELECT seat_rank,best_rank FROM arena_seats WHERE role_id=?`, []any{sleeper.RoleID}, &rank, &best)
	scanFixture(t, ctx, db, `SELECT pity_red FROM recruit_hall_state WHERE origin_server_id=? AND role_id=?`, []any{source, sleeper.RoleID}, &pity)
	if rank != 3 || best != 2 || pity != 5 {
		t.Fatalf("wrong restored ladder, record or lifetime pity: %d %d %d", rank, best, pity)
	}
}

type mailboxFixtureLedger struct{}

func (mailboxFixtureLedger) ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error {
	return errors.New("this integration test does not claim mail")
}

func chooseMergeFixture(t *testing.T, ctx context.Context, db *sql.DB) (int64, int64, string) {
	t.Helper()
	for i := 0; i < 12; i++ {
		var seed [8]byte
		if _, err := rand.Read(seed[:]); err != nil {
			t.Fatal(err)
		}
		slot := (int64(seed[0])<<16 | int64(seed[1])<<8 | int64(seed[2])) * 2
		source := int64(2_050_000_000) + slot
		target := source + 1
		var exists bool
		scanFixture(t, ctx, db, `SELECT EXISTS (SELECT 1 FROM game_servers WHERE server_id IN (?,?))`, []any{source, target}, &exists)
		if !exists {
			return source, target, "fixture-merge-" + hex.EncodeToString(seed[:])
		}
	}
	t.Fatal("failed to reserve isolated high-ID test servers")
	return 0, 0, ""
}

func nextFixtureID(t *testing.T, ids *mergeIntegrationIDs) int64 {
	t.Helper()
	id, err := ids.Next()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func fixtureExec(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
}

func scanFixture(t *testing.T, ctx context.Context, db *sql.DB, query string, args []any, output ...any) {
	t.Helper()
	if err := db.QueryRowContext(ctx, query, args...).Scan(output...); err != nil {
		t.Fatal(err)
	}
}

func disposableMergeDB(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	dsn, expected := os.Getenv("SANGUO_MERGE_TEST_DSN"), os.Getenv("SANGUO_MERGE_TEST_DATADIR")
	if dsn == "" && expected == "" {
		t.Skip("requires isolated SANGUO_MERGE_TEST_DSN and SANGUO_MERGE_TEST_DATADIR")
	}
	if dsn == "" || expected == "" {
		t.Fatal("set both disposable test variables")
	}
	expected, err := canonicalFixturePath(expected)
	if err != nil || !temporaryFixturePath(expected) {
		t.Fatal("configured datadir must exist under a temporary fixture directory")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" || cfg.DBName != "sanguo_slg" {
		t.Fatal("require TCP and the migrated sanguo_slg scratch schema")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	ip := net.ParseIP(host)
	if err != nil || !(strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()) {
		t.Fatal("disposable MySQL must listen on loopback")
	}
	cfg.ParseTime, cfg.Loc = true, time.UTC
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	cfg.Params["time_zone"] = "'+00:00'"
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("could not open disposable MySQL")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	db.SetMaxOpenConns(4)
	var actual, schema string
	scanFixture(t, ctx, db, `SELECT @@datadir,DATABASE()`, nil, &actual, &schema)
	actual, err = canonicalFixturePath(actual)
	if err != nil || !sameFixturePath(expected, actual) || schema != "sanguo_slg" {
		t.Fatal("disposable MySQL datadir/schema guard rejected the connection")
	}
	return db
}

func canonicalFixturePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("datadir is not absolute")
	}
	return filepath.EvalSymlinks(filepath.Clean(path))
}

func sameFixturePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func temporaryFixturePath(path string) bool {
	roots := []string{os.TempDir()}
	if runtime.GOOS == "windows" && os.Getenv("SystemRoot") != "" {
		roots = append(roots, filepath.Join(os.Getenv("SystemRoot"), "Temp"))
	}
	for _, item := range roots {
		root, err := canonicalFixturePath(item)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(root, path)
		if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
