package game

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Authenticator interface {
	Authenticate(context.Context, string) (model.Role, error)
}

type RoleRoutes interface {
	Register(*http.ServeMux, func(http.HandlerFunc) http.HandlerFunc)
}

type RealmGuard func(context.Context, int64, string, time.Time) (bool, error)

func (s *Server) WithRealmGuard(guard RealmGuard) *Server { s.realmGuard = guard; return s }

// WithGameplay assembles the domain routes before the server starts accepting requests.
func (s *Server) WithGameplay(auth Authenticator, unauthorized error, domains ...RoleRoutes) *Server {
	s.roleAuth = roleMiddleware(auth, unauthorized, s.realmGuard)
	s.routes = append(s.routes, domains...)
	return s
}

func roleMiddleware(auth Authenticator, unauthorized error, guards ...RealmGuard) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, ok := gamehttp.Bearer(r.Header.Get("Authorization"))
			if !ok {
				response.Fail(w, http.StatusUnauthorized, 40101, "需要有效游戏会话")
				return
			}
			authCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			role, err := auth.Authenticate(authCtx, token)
			cancel()
			if err != nil {
				if errors.Is(err, unauthorized) {
					response.Fail(w, http.StatusUnauthorized, 40101, "游戏会话已失效")
					return
				}
				log.Printf("game role session lookup: %v", err)
				response.Fail(w, http.StatusServiceUnavailable, 50301, "游戏会话服务暂不可用")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			for _, guard := range guards {
				if guard == nil {
					continue
				}
				path := strings.TrimPrefix(r.URL.Path, "/api/game/v1/")
				mode, _, _ := strings.Cut(path, ".")
				allowed, err := guard(ctx, role.ServerID, mode, clock.Now())
				if err != nil {
					log.Printf("game realm guard lookup: %v", err)
					response.Fail(w, http.StatusServiceUnavailable, 50301, "区服状态暂不可用")
					return
				}
				if !allowed {
					response.Fail(w, http.StatusConflict, 40902, "该区服玩法正在等待合服窗口结束")
					return
				}
			}
			next(w, r.WithContext(gamehttp.WithRole(ctx, role)))
		}
	}
}
