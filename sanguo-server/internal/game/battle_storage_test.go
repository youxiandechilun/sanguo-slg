package game

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/pkg/config"
)

// Opt in only on a new, dedicated database initialized with the project migrations.
func TestSavedMatchRealMySQLRedis(t *testing.T) {
	dsn, addr := os.Getenv("SANGUO_TEST_MYSQL_DSN"), os.Getenv("SANGUO_TEST_REDIS_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("set dedicated MySQL/Redis fixture endpoints")
	}
	const originServer int32 = 19701001
	db, err := formation.Open(&config.Config{ServerID: originServer, MySQLDSN: dsn, RedisAddr: addr})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var schema string
	if err = db.DB.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&schema); err != nil || schema != "sanguo_battle_integration_test" {
		t.Fatal("test requires isolated sanguo_battle_integration_test schema", err)
	}
	_, err = db.DB.ExecContext(ctx, "INSERT INTO game_servers (server_id,server_name,opened_at) VALUES (?, '战斗集成区',DATE_SUB(UTC_TIMESTAMP(),INTERVAL 100 DAY))", originServer)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.ExecContext(context.Background(), "DELETE FROM game_servers WHERE server_id=?", originServer)
	id := time.Now().UnixMicro()
	opponent := id + 1
	for i, role := range []int64{id, opponent} {
		gid := 3201
		if i == 1 {
			gid = 3101
		}
		_, err = db.DB.ExecContext(ctx, `INSERT INTO players (player_id,server_id,account_id,nickname,level,main_stage_id,global_growth) VALUES (?,?,?, '战斗集成测试',60,50,JSON_OBJECT())`, role, originServer, role)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.ExecContext(context.Background(), "DELETE FROM players WHERE player_id=?", role)
		_, err = db.DB.ExecContext(ctx, `INSERT INTO player_generals (id,server_id,player_id,general_cfg_id,star,level) VALUES (?,?,?,?,2,30)`, role, originServer, role, gid)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.ExecContext(context.Background(), "DELETE FROM player_generals WHERE id=?", role)
		_, err = db.DB.ExecContext(ctx, `INSERT INTO player_formations (id,server_id,player_id,mode,slots_json) VALUES (?,?,?,'arena',JSON_ARRAY(JSON_OBJECT('row',0,'col',2,'general_cfg_id',?)))`, role, originServer, role, gid)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.ExecContext(context.Background(), "DELETE FROM player_formations WHERE id=?", role)
	}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(secret)
	sessionKey := formation.SessionKey(originServer, token)
	if err = db.Sessions.Set(ctx, sessionKey, id, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	defer db.Sessions.Del(context.Background(), sessionKey)
	service := testService(t)
	service.cfg.ServerID = originServer
	srv := httptest.NewServer(service.WithSavedTeams(db).Routes())
	defer srv.Close()
	payload := fmtSaved(opponent)
	if code, _ := postBattle(t, srv.URL, "invalid", payload); code != 401 {
		t.Fatal("invalid saved-session accepted", code)
	}
	status, before := postBattle(t, srv.URL, token, payload)
	if status != 200 || before.Source != "saved" || len(before.FinalUnits) != 2 {
		t.Fatalf("saved match: %d", status)
	}
	// Only persisted account progression changes between requests. The identical HTTP input must rebuild the panel.
	if _, err = db.DB.ExecContext(ctx, `UPDATE players SET global_growth=JSON_OBJECT('banner_stars',5,'soul_level',40) WHERE player_id=?`, id); err != nil {
		t.Fatal(err)
	}
	status, after := postBattle(t, srv.URL, token, payload)
	if status != 200 || reflect.DeepEqual(before.Events, after.Events) {
		t.Fatal("stored growth not applied", status)
	}
	if _, err = db.DB.ExecContext(ctx, `UPDATE player_generals SET stratagem_id=201 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	status, scroll := postBattle(t, srv.URL, token, payload)
	if status != 200 || reflect.DeepEqual(after.Events, scroll.Events) {
		t.Fatal("stored equipped scroll not applied", status)
	}
}

func fmtSaved(opponent int64) string {
	return fmt.Sprintf(`{"source":"saved","scene_type":"arena","defender_player_id":%d,"seed":71}`, opponent)
}
