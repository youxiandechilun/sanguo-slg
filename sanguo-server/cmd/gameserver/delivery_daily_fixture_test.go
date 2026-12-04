package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/recruit"
)

const (
	deliveryFixtureRealm = 902
	deliveryFixtureName  = "交付测试·资源副本夹具"
)

func openDeliveryDailyFixtures(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("SANGUO_TEST_DELIVERY_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set SANGUO_TEST_DELIVERY_MYSQL_DSN for the isolated PvE fixture database")
	}
	parsed, err := mysql.ParseDSN(dsn)
	if err != nil || parsed.DBName != "sanguo_delivery_batch1_test" || parsed.Net != "tcp" {
		t.Fatal("PvE fixtures require the dedicated sanguo_delivery_batch1_test MySQL database")
	}
	host, port, err := net.SplitHostPort(parsed.Addr)
	if err != nil || !net.ParseIP(host).IsLoopback() || port != "3306" {
		t.Fatal("PvE fixtures require the local isolated MySQL endpoint on port 3306")
	}
	settings := &config.Config{MySQLDSN: dsn}
	if err := configureGameDatabase(settings); err != nil {
		t.Fatal("invalid fixture connection configuration")
	}
	db, err := sql.Open("mysql", settings.MySQLDSN)
	if err != nil {
		t.Fatal("failed to open the fixture database")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var schema string
	if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&schema); err != nil || schema != parsed.DBName {
		t.Fatalf("fixture database verification: schema=%q error=%v", schema, err)
	}
	var name string
	var status int
	var opened time.Time
	err = db.QueryRowContext(ctx, "SELECT server_name,status,opened_at FROM game_servers WHERE server_id=?", deliveryFixtureRealm).Scan(&name, &status, &opened)
	day12 := clock.DayStart(time.Now()).AddDate(0, 0, -11).UTC()
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := db.ExecContext(ctx, "INSERT INTO game_servers(server_id,server_name,status,opened_at) VALUES(?,?,1,?)",
			deliveryFixtureRealm, deliveryFixtureName, day12); err != nil {
			t.Fatal(err)
		}
	} else if err != nil || name != deliveryFixtureName || status != 1 || opened.After(day12) {
		t.Fatalf("existing fixture realm failed validation: name=%q status=%d opens=%s error=%v", name, status, opened, err)
	}
	return db
}

func seedDeliveryDailyRole(t *testing.T, db *sql.DB, role model.Role, level, vip int, roster []int) {
	t.Helper()
	if role.RoleID <= 0 || (role.ServerID != 1001 && role.ServerID != deliveryFixtureRealm) || role.OriginServerID != role.ServerID {
		t.Fatal("unexpected fixture role")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dir := filepath.Join("..", "..", "configs")
	raw, err := os.ReadFile(filepath.Join(dir, "pve_dungeons.json"))
	if err != nil {
		t.Fatal(err)
	}
	var chart struct {
		Expenses []int64 `json:"account_exp_to_next"`
	}
	if err := json.Unmarshal(raw, &chart); err != nil || level < 1 || level > len(chart.Expenses)+1 {
		t.Fatalf("invalid fixture account level %d: %v", level, err)
	}
	var total int64
	for _, cost := range chart.Expenses[:level-1] {
		total += cost
	}
	update, err := db.ExecContext(ctx, "UPDATE players SET level=?, account_exp=?, vip_level=? WHERE server_id=? AND origin_server_id=? AND player_id=? AND level=1 AND main_clears=0",
		level, total, vip, role.ServerID, role.OriginServerID, role.RoleID)
	checkFixtureRows(t, update, err, 1)
	ids, err := snowflake.New(1021, clock.Now, snowflake.NewMySQLRepo(db, deliveryFixtureRealm).Reserve)
	if err != nil {
		t.Fatal(err)
	}
	items, err := inventory.LoadCatalog(dir)
	if err != nil {
		t.Fatal(err)
	}
	assets := inventory.NewService(inventory.NewMySQLRepo(db, ids), items)
	recruitRules, err := recruit.LoadRules(dir)
	if err != nil {
		t.Fatal(err)
	}
	rosterGrants := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, nil)
	for _, general := range roster {
		if err := rosterGrants.GrantGenerals(ctx, role, "delivery-daily-"+strconv.Itoa(general), general, 1); err != nil {
			t.Fatal(err)
		}
	}
	if vip > 0 {
		if err := assets.ApplyWithReason(ctx, role, "delivery:daily-seed", "delivery.fixture", []inventory.Delta{{Asset: inventory.Gold, Amount: 500}}); err != nil {
			t.Fatal(err)
		}
	}
	update, err = db.ExecContext(ctx, "UPDATE player_generals SET level=?, star=5, cultivation=15, passive_lv=15, ult_lv=15 WHERE server_id=? AND player_id=?",
		level, role.ServerID, role.RoleID)
	checkFixtureRows(t, update, err, int64(len(roster)))
	t.Logf("fixture only: role=%d origin=%d level=%d vip=%d roster=%v", role.RoleID, role.OriginServerID, level, vip, roster)
}

func moveDeliveryProgressToYesterday(t *testing.T, db *sql.DB, role model.Role) {
	t.Helper()
	if role.OriginServerID != deliveryFixtureRealm || role.ServerID != deliveryFixtureRealm || role.RoleID <= 0 {
		t.Fatal("only the dedicated PvE fixture role may have a historical daily record prepared")
	}
	yesterday := clock.DayStart(time.Now()).AddDate(0, 0, -1)
	day := yesterday.Year()*10000 + int(yesterday.Month())*100 + yesterday.Day()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	update, err := db.ExecContext(ctx, "UPDATE pve_records SET state_json=JSON_SET(state_json,'$.day',?) WHERE server_id=? AND origin_server_id=? AND role_id=? AND mode IN ('daily','tower') AND record_key='progress'",
		day, role.ServerID, role.OriginServerID, role.RoleID)
	checkFixtureRows(t, update, err, 2)
	t.Logf("fixture only: re-dated the same role's daily and tower progress to %d; no service clock changed", day)
}

func checkFixtureRows(t *testing.T, result sql.Result, err error, expected int64) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected != expected {
		t.Fatalf("fixture rows affected=%d (want %d), error=%v", affected, expected, err)
	}
}
