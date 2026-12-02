package inventory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sanguo-server/internal/pkg/gamehttp"
)

func TestHTTPInventoryUsesAuthenticatedRoleAndIgnoresNoFields(t *testing.T) {
	service, _ := testService(t)
	ctx := context.Background()
	if err := service.Apply(ctx, testRole, "setup-box", []Delta{{"gem_choice_1", 1}}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(service).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	for _, tt := range []struct {
		name, route, body string
		auth              bool
		status            int
	}{
		{"no login", "open", `{"request_id":"a","item_id":"gem_choice_1","quantity":1,"choice":"gem_ruby_1"}`, false, http.StatusUnauthorized},
		{"cannot spoof a role", "open", `{"role_id":"777","request_id":"a","item_id":"gem_choice_1","quantity":1,"choice":"gem_ruby_1"}`, true, http.StatusBadRequest},
		{"authenticated selector open", "open", `{"request_id":"a","item_id":"gem_choice_1","quantity":1,"choice":"gem_ruby_1"}`, true, http.StatusOK},
		{"exact retry", "open", `{"request_id":"a","item_id":"gem_choice_1","quantity":1,"choice":"gem_ruby_1"}`, true, http.StatusOK},
		{"changed choice same id", "open", `{"request_id":"a","item_id":"gem_choice_1","quantity":1,"choice":"gem_sun_1"}`, true, http.StatusConflict},
		{"different wallet action using the same key", "exchange", `{"request_id":"a","from":"dragon_jade","to":"gold","quantity":1}`, true, http.StatusConflict},
		{"free player cannot trade unowned paid currency", "exchange", `{"request_id":"b","from":"dragon_jade","to":"gold","quantity":1}`, true, http.StatusConflict},
		{"list", "list", `{}`, true, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/game/v1/inventory."+tt.route, strings.NewReader(tt.body))
			if tt.auth {
				req = req.WithContext(gamehttp.WithRole(req.Context(), testRole))
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("HTTP %d, want %d: %s", rec.Code, tt.status, rec.Body.String())
			}
		})
	}
	assertBalance(t, service, "gem_ruby_1", 1)
	assertBalance(t, service, Gold, 0)
}
