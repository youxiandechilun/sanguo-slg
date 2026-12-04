package game

import (
	"context"
	"net/http"
	"time"

	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/response"
)

type Server struct {
	cfg        *config.Config
	store      *gamedata.Store
	saved      SavedTeams
	routes     []RoleRoutes
	roleAuth   func(http.HandlerFunc) http.HandlerFunc
	realmGuard RealmGuard
	readiness  func(context.Context) error
}

func NewServer(cfg *config.Config, store *gamedata.Store) *Server {
	return &Server{cfg: cfg, store: store}
}

// WithSavedTeams attaches the server-side role/session store at startup.
func (s *Server) WithSavedTeams(saved SavedTeams) *Server {
	s.saved = saved
	return s
}

func (s *Server) WithReadiness(check func(context.Context) error) *Server {
	s.readiness = check
	return s
}

func (s *Server) Routes() *http.ServeMux {
	mux := http.NewServeMux()

	// 健康检查
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		response.OK(w, map[string]any{
			"service":   "gameserver",
			"server_id": s.cfg.ServerID,
			"configs":   s.store.Summary(),
		})
	})
	if s.readiness != nil {
		mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if err := s.readiness(ctx); err != nil {
				response.Fail(w, http.StatusServiceUnavailable, 50301, "游戏依赖尚未就绪")
				return
			}
			response.OK(w, struct {
				Ready bool `json:"ready"`
			}{true})
		})
	}

	// 统一 HTTPS POST 游戏协议入口（生产环境经由 Nginx/LB 终结 TLS）
	mux.HandleFunc("POST /api/game/v1/battle.simulate", s.handleBattleSimulate)
	mux.HandleFunc("POST /api/game/v1/sheji.cities", s.handleShejiCities)
	mux.HandleFunc("POST /api/game/v1/config.generals", s.handleListGenerals)
	for _, domain := range s.routes {
		domain.Register(mux, s.roleAuth)
	}

	return mux
}

func (s *Server) handleListGenerals(w http.ResponseWriter, r *http.Request) {
	response.OK(w, s.store.Roster())
}
