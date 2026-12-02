package game

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

type authStub func(context.Context, string) (model.Role, error)

func (f authStub) Authenticate(ctx context.Context, token string) (model.Role, error) {
	return f(ctx, token)
}

func TestRoleMiddleware(t *testing.T) {
	unauthorized := errors.New("session invalid")
	role := model.Role{ServerID: 2, OriginServerID: 1, RoleID: 5}
	for _, tt := range []struct {
		name, header string
		code         int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"ambiguous", "Bearer game token", http.StatusUnauthorized},
		{"invalid", "Bearer expired", http.StatusUnauthorized},
		{"unavailable", "Bearer fail", http.StatusServiceUnavailable},
		{"authenticated", "bearer valid", http.StatusNoContent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := roleMiddleware(authStub(func(ctx context.Context, token string) (model.Role, error) {
				if _, exists := ctx.Deadline(); !exists {
					t.Fatal("session lookup has no deadline")
				}
				switch token {
				case "valid":
					return role, nil
				case "expired":
					return model.Role{}, unauthorized
				case "fail":
					return model.Role{}, errors.New("service unavailable")
				default:
					t.Fatalf("unexpected token %q", token)
					return model.Role{}, unauthorized
				}
			}), unauthorized)(func(w http.ResponseWriter, r *http.Request) {
				got, ok := gamehttp.Role(r.Context())
				if !ok || got != role {
					t.Fatalf("got role %#v, present=%t", got, ok)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			r := httptest.NewRequest(http.MethodPost, "/api/game/v1/inventory.list", nil)
			r.Header.Set("Authorization", tt.header)
			w := httptest.NewRecorder()
			h(w, r)
			if w.Code != tt.code {
				t.Fatalf("status %d, want %d", w.Code, tt.code)
			}
		})
	}
}
