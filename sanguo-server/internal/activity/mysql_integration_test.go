package activity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/model"
)

type activityFixtureIDs struct{ next int64 }

func (i *activityFixtureIDs) Next() (int64, error) {
	i.next++
	return i.next, nil
}

func TestActivityMySQLDisposable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := openActivityFixtureDB(t, ctx)
	actor, other, ids, opened := seedActivityFixture(t, ctx, db)
	store := NewMySQLRepo(db, ids)
	at := time.Date(2026, 12, 12, 7, 8, 9, 123456000, time.UTC)
	first := stateKey{ActivityID: "fixture_task", CycleKey: "daily:20261212"}
	second := stateKey{ActivityID: "fixture_task", CycleKey: "daily:20261213"}
	missing := stateKey{ActivityID: "fixture_task", CycleKey: "daily:20261214"}
	keys := []stateKey{first, second, missing}
	eventDigest := sha256.Sum256([]byte("fixture event"))
	command := actionReceipt{Digest: sha256.Sum256([]byte("fixture action")), Result: ActionResult{
		RequestID: "fixture_claim", ActivityID: first.ActivityID, CycleKey: first.CycleKey, Action: "claim", Data: json.RawMessage(`{"amount":600}`),
	}}
	initial := playerState{Aggregates: map[string]aggregate{"recharge_fen": {Value: 600, Days: map[int64]int64{20261212: 600}}}}
	historical := playerState{Aggregates: map[string]aggregate{"recharge_fen": {Value: 1200}}}
	const eventID = "fixture_order"
	if err := store.WithRole(ctx, actor, func(tx context.Context, actual time.Time) error {
		if !actual.Equal(opened) {
			return fmt.Errorf("opening timestamp %v, want %v from the original server", actual, opened)
		}
		if err := store.SaveStates(tx, actor, map[stateKey]playerState{first: initial, second: historical}, at); err != nil {
			return err
		}
		if err := store.SaveEventReceipt(tx, actor, eventID, eventDigest, at); err != nil {
			return err
		}
		return store.SaveActionReceipt(tx, actor, command, at)
	}); err != nil {
		t.Fatal(err)
	}
	states, err := store.LoadStates(ctx, actor, keys)
	if err != nil || len(states) != 2 || states[first].ID == 0 || states[second].ID == states[first].ID ||
		states[first].Aggregates["recharge_fen"].Days[20261212] != 600 || states[second].Aggregates["recharge_fen"].Value != 1200 {
		t.Fatalf("persisted state %+v, %v", states, err)
	}
	assertActivityReceipts(t, ctx, store, actor, eventID, eventDigest, command)
	wrongOrigin := actor
	wrongOrigin.OriginServerID = other.OriginServerID
	staleServer := actor
	staleServer.ServerID = actor.OriginServerID
	for _, stale := range []model.Role{wrongOrigin, staleServer} {
		if err := store.WithRole(ctx, stale, func(context.Context, time.Time) error {
			return errors.New("callback reached with stale role coordinates")
		}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("stale coordinates %+v produced %v", stale, err)
		}
	}
	if states, err := store.LoadStates(ctx, wrongOrigin, keys); err != nil || len(states) != 0 {
		t.Fatalf("another origin could read states %+v, %v", states, err)
	}
	assertMissingActivityReceipts(t, ctx, store, wrongOrigin, eventID, command.Result.RequestID)

	// A different role on the same logical server can reuse both business receipt keys.
	otherDigest := sha256.Sum256([]byte("other origin order"))
	otherCommand := command
	otherCommand.Digest = otherDigest
	if err := store.WithRole(ctx, other, func(tx context.Context, _ time.Time) error {
		if err := store.SaveStates(tx, other, map[stateKey]playerState{first: historical}, at); err != nil {
			return err
		}
		if err := store.SaveEventReceipt(tx, other, eventID, otherDigest, at); err != nil {
			return err
		}
		return store.SaveActionReceipt(tx, other, otherCommand, at)
	}); err != nil {
		t.Fatal(err)
	}
	assertActivityReceipts(t, ctx, store, other, eventID, otherDigest, otherCommand)
	assertActivityReceipts(t, ctx, store, actor, eventID, eventDigest, command)

	const failedEvent = "rolled_back_order"
	rolledBack := command
	rolledBack.Result.RequestID = "rolled_back_claim"
	failure := errors.New("force activity transaction rollback")
	if err := store.WithRole(ctx, actor, func(tx context.Context, _ time.Time) error {
		if err := store.SaveStates(tx, actor, map[stateKey]playerState{first: historical, missing: initial}, at.Add(time.Second)); err != nil {
			return err
		}
		if err := store.SaveEventReceipt(tx, actor, failedEvent, eventDigest, at); err != nil {
			return err
		}
		if err := store.SaveActionReceipt(tx, actor, rolledBack, at); err != nil {
			return err
		}
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("activity rollback result %v", err)
	}
	retained, err := store.LoadStates(ctx, actor, keys)
	if err != nil || len(retained) != 2 || retained[first].ID != states[first].ID || retained[first].Aggregates["recharge_fen"].Value != 600 {
		t.Fatalf("rolled back state became visible %+v, %v", retained, err)
	}
	assertMissingActivityReceipts(t, ctx, store, actor, failedEvent, rolledBack.Result.RequestID)
	assertActivityReceipts(t, ctx, store, actor, eventID, eventDigest, command)

	for _, duplicate := range []roleWork{
		func(tx context.Context, _ time.Time) error {
			return store.SaveEventReceipt(tx, actor, eventID, otherDigest, at)
		},
		func(tx context.Context, _ time.Time) error {
			return store.SaveActionReceipt(tx, actor, otherCommand, at)
		},
	} {
		var mysqlErr *mysql.MySQLError
		if err := store.WithRole(ctx, actor, duplicate); !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
			t.Fatalf("expected unique receipt key error, got %v", err)
		}
	}
	assertActivityReceipts(t, ctx, store, actor, eventID, eventDigest, command)
}

func assertActivityReceipts(t *testing.T, ctx context.Context, store *MySQLRepo, role model.Role, eventID string, eventDigest [32]byte, command actionReceipt) {
	t.Helper()
	if digest, found, err := store.EventReceipt(ctx, role, eventID); err != nil || !found || digest != eventDigest {
		t.Fatalf("event receipt present=%v, digest=%x, err=%v", found, digest, err)
	}
	result, found, err := store.ActionReceipt(ctx, role, command.Result.RequestID)
	if err != nil || !found || result.Digest != command.Digest || result.Result.RequestID != command.Result.RequestID ||
		result.Result.CycleKey != command.Result.CycleKey || result.Result.ActivityID != command.Result.ActivityID || result.Result.Action != command.Result.Action {
		t.Fatalf("action receipt %+v, present=%v, err=%v", result, found, err)
	}
	var data struct {
		Amount int64 `json:"amount"`
	}
	if err := json.Unmarshal(result.Result.Data, &data); err != nil || data.Amount != 600 {
		t.Fatalf("action receipt data %s, err=%v", result.Result.Data, err)
	}
}

func assertMissingActivityReceipts(t *testing.T, ctx context.Context, store *MySQLRepo, role model.Role, eventID, requestID string) {
	t.Helper()
	if _, found, err := store.EventReceipt(ctx, role, eventID); err != nil || found {
		t.Fatalf("unexpected event receipt present=%v, err=%v", found, err)
	}
	if _, found, err := store.ActionReceipt(ctx, role, requestID); err != nil || found {
		t.Fatalf("unexpected action receipt present=%v, err=%v", found, err)
	}
}

func seedActivityFixture(t *testing.T, ctx context.Context, db *sql.DB) (model.Role, model.Role, *activityFixtureIDs, time.Time) {
	t.Helper()
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
	nonce := binary.BigEndian.Uint64(entropy[:])
	server := int64(2_100_000_000) + int64(nonce%20_000_000)*2
	ids := &activityFixtureIDs{next: int64(7_000_000_000_000_000_000 + (nonce%1_000_000_000_000_000)*128)}
	first := model.Role{ServerID: server, OriginServerID: server + 1, RoleID: ids.next + 1}
	second := model.Role{ServerID: server, OriginServerID: server, RoleID: ids.next + 2}
	ids.next += 2
	opened := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Error(err)
		}
	}()
	if _, err := tx.ExecContext(ctx, `INSERT INTO game_servers(server_id,server_name,status,opened_at,merged_into_server_id)
		VALUES(?, 'Activity fixture live', 1, ?, NULL), (?, 'Activity fixture origin', 3, ?, ?)`, server, opened.AddDate(0, 0, 4), server+1, opened, server); err != nil {
		t.Fatal(err)
	}
	for _, p := range [2]model.Role{first, second} {
		name := fmt.Sprintf("activity_fixture_%x", p.RoleID)
		if _, err := tx.ExecContext(ctx, `INSERT INTO players(player_id,server_id,origin_server_id,account_id,nickname,nickname_key)
			VALUES(?,?,?,?,?,?)`, p.RoleID, p.ServerID, p.OriginServerID, name, name, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, query := range []string{
			`DELETE FROM activity_player_states WHERE role_id IN (?,?) AND origin_server_id IN (?,?)`,
			`DELETE FROM activity_event_receipts WHERE role_id IN (?,?) AND origin_server_id IN (?,?)`,
			`DELETE FROM activity_action_receipts WHERE role_id IN (?,?) AND origin_server_id IN (?,?)`,
			`DELETE FROM players WHERE player_id IN (?,?) AND origin_server_id IN (?,?)`,
		} {
			if _, err := db.ExecContext(cleanup, query, first.RoleID, second.RoleID, first.OriginServerID, second.OriginServerID); err != nil {
				t.Errorf("clean activity fixture: %v", err)
			}
		}
		if _, err := db.ExecContext(cleanup, `DELETE FROM game_servers WHERE server_id IN (?,?)`, first.OriginServerID, second.OriginServerID); err != nil {
			t.Errorf("clean activity fixture servers: %v", err)
		}
	})
	return first, second, ids, opened
}

func openActivityFixtureDB(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	dsn, expected := os.Getenv("SANGUO_ACTIVITY_TEST_DSN"), os.Getenv("SANGUO_ACTIVITY_TEST_DATADIR")
	if dsn == "" && expected == "" {
		t.Skip("requires isolated SANGUO_ACTIVITY_TEST_DSN and SANGUO_ACTIVITY_TEST_DATADIR")
	}
	if dsn == "" || expected == "" {
		t.Fatal("set both disposable activity MySQL variables")
	}
	expected, err := activityFixturePath(expected)
	if err != nil || !isActivityFixtureDirectory(expected) {
		t.Fatal("configured activity MySQL datadir must be under a temporary fixture directory")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" || cfg.DBName != "sanguo_slg" {
		t.Fatal("activity fixture requires TCP and the migrated sanguo_slg scratch schema")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		t.Fatal("disposable activity MySQL requires an explicit loopback host and port")
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
		cfg.Addr = net.JoinHostPort(host, port)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		t.Fatal("disposable activity MySQL must listen on a loopback address")
	}
	cfg.ParseTime, cfg.Loc = true, time.UTC
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	cfg.Params["time_zone"] = "'+00:00'"
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("could not open disposable activity MySQL")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	db.SetMaxOpenConns(4)
	var actual, schema string
	if err := db.QueryRowContext(ctx, `SELECT @@datadir,DATABASE()`).Scan(&actual, &schema); err != nil {
		t.Fatalf("read disposable activity MySQL path: %v", err)
	}
	actual, err = activityFixturePath(actual)
	match := actual == expected || runtime.GOOS == "windows" && strings.EqualFold(actual, expected)
	if err != nil || !match || schema != "sanguo_slg" {
		t.Fatal("disposable activity MySQL datadir/schema guard rejected the connection")
	}
	return db
}

func activityFixturePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("datadir is not absolute")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("datadir is not a directory")
	}
	return resolved, nil
}

func isActivityFixtureDirectory(path string) bool {
	roots := []string{os.TempDir()}
	if runtime.GOOS == "windows" && os.Getenv("SystemRoot") != "" {
		roots = append(roots, filepath.Join(os.Getenv("SystemRoot"), "Temp"))
	}
	for _, base := range roots {
		root, err := activityFixturePath(base)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(root, path)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
