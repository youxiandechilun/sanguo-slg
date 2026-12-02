package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/snowflake"
)

type routeOnlyConnector struct{ attempts *atomic.Int64 }

func (c routeOnlyConnector) Connect(context.Context) (driver.Conn, error) {
	c.attempts.Add(1)
	return nil, errors.New("route smoke does not access SQL")
}

func (c routeOnlyConnector) Driver() driver.Driver { return c }

func (c routeOnlyConnector) Open(string) (driver.Conn, error) {
	return c.Connect(context.Background())
}

func TestGameServerRoutesAndAuthentication(t *testing.T) {
	t.Setenv("GAME_CHANNEL_SIGNING_KEY", strings.Repeat("a", 32))
	t.Setenv("GAME_PAYMENT_SIGNING_KEY", strings.Repeat("b", 32))
	t.Setenv("GAME_CHAT_REVIEW_KEY", strings.Repeat("c", 32))
	cfg := &config.Config{ServerID: 1001, ConfigDir: filepath.Join("..", "..", "configs")}
	store, err := gamedata.NewStore(cfg.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	var sqlCalls, redisCalls, idCalls atomic.Int64
	backend := &formation.Backend{
		ServerID: cfg.ServerID,
		DB:       sql.OpenDB(routeOnlyConnector{attempts: &sqlCalls}),
		Sessions: redis.NewClient(&redis.Options{
			Addr: "disabled",
			Dialer: func(context.Context, string, string) (net.Conn, error) {
				redisCalls.Add(1)
				return nil, errors.New("route smoke does not access Redis")
			},
		}),
	}
	t.Cleanup(func() {
		if err := backend.Close(); err != nil {
			t.Error(err)
		}
	})
	ids, err := snowflake.New(7, clock.Now, func(context.Context, uint16, int64) (int64, int64, error) {
		idCalls.Add(1)
		return 0, 0, errors.New("route smoke does not allocate IDs")
	})
	if err != nil {
		t.Fatal(err)
	}
	domains, err := gameplay(cfg, store, backend, ids)
	if err != nil {
		t.Fatal(err)
	}
	handler := game.NewServer(cfg, store).WithSavedTeams(backend).
		WithGameplay(domains.accounts, account.ErrUnauthorized, domains.routes...).Routes()
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var envelope struct {
		Code int `json:"code"`
		Data struct {
			Service  string         `json:"service"`
			ServerID int32          `json:"server_id"`
			Configs  map[string]int `json:"configs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(health.Body.Bytes(), &envelope); err != nil || health.Code != http.StatusOK ||
		envelope.Code != 0 || envelope.Data.Service != "gameserver" || envelope.Data.ServerID != cfg.ServerID ||
		envelope.Data.Configs["generals"] != len(store.Roster()) || envelope.Data.Configs["generals"] == 0 {
		t.Fatalf("health response %d %s, decode error %v", health.Code, health.Body, err)
	}
	tests := []struct {
		method, path string
	}{
		{http.MethodPost, "account.status"},
		{http.MethodPost, "inventory.list"},
		{http.MethodPost, "recruit.draw"},
		{http.MethodPost, "growth.status"},
		{http.MethodPost, "formation.list"},
		{http.MethodPost, "pve.command"},
		{http.MethodPost, "arena.status"},
		{http.MethodPost, "mail.list"},
		{http.MethodPost, "sheji.command"},
		{http.MethodPost, "sandtable.command"},
		{http.MethodPost, "imperial.command"},
		{http.MethodPost, "liveops.commercial"},
		{http.MethodPost, "liveops.payment"},
		{http.MethodPost, "liveops.chat"},
		{http.MethodPost, "liveops.tasks.status"},
		{http.MethodPost, "liveops.redpoints.status"},
		{http.MethodPost, "activity.command"},
		{http.MethodGet, "liveops.stream"},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			out := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, "/api/game/v1/"+test.path, strings.NewReader("{}"))
			handler.ServeHTTP(out, request)
			if out.Code != http.StatusUnauthorized {
				t.Fatalf("%s without credentials returned %d: %s", test.path, out.Code, out.Body)
			}
		})
	}
	if sqlCalls.Load() != 0 || redisCalls.Load() != 0 || idCalls.Load() != 0 {
		t.Fatalf("route composition accessed services: SQL=%d Redis=%d IDs=%d", sqlCalls.Load(), redisCalls.Load(), idCalls.Load())
	}
}
