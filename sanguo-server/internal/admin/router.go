package admin

import (
	"net/http"

	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/response"
)

type Server struct {
	cfg   *config.Config
	store *gamedata.Store
}

func NewServer(cfg *config.Config, store *gamedata.Store) *Server {
	return &Server{cfg: cfg, store: store}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		response.OK(w, map[string]any{
			"service":   "adminserver",
			"server_id": s.cfg.ServerID,
		})
	})

	// 仅限内网/VPN 调用的管理端接口，与游戏服共享配置与模型
	mux.HandleFunc("GET /api/admin/v1/dashboard", s.withAuth(s.handleDashboard))
	mux.HandleFunc("POST /api/admin/v1/config.reload", s.withAuth(s.handleReloadConfig))
	mux.HandleFunc("POST /api/admin/v1/gm.grant", s.withAuth(s.handleGMGrantPlaceholder))

	return s.withCORS(mux)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	response.OK(w, map[string]any{
		"server_id":      s.cfg.ServerID,
		"config_summary": s.store.Summary(),
		"status":         "running",
	})
}

func (s *Server) handleReloadConfig(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Reload(); err != nil {
		response.Fail(w, http.StatusInternalServerError, 50001, err.Error())
		return
	}
	response.OK(w, map[string]any{
		"reloaded": true,
		"summary":  s.store.Summary(),
	})
}

func (s *Server) handleGMGrantPlaceholder(w http.ResponseWriter, r *http.Request) {
	// TODO: 接入 MySQL 事务写道具/武将 + Redis Pub/Sub 通知游戏服刷新玩家缓存
	response.OK(w, map[string]any{
		"status": "placeholder_ready",
		"note":   "connect MySQL transaction & Redis Pub/Sub before production",
	})
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Admin-Key") != s.cfg.AdminAPIKey {
			response.Fail(w, http.StatusUnauthorized, 40100, "unauthorized admin request")
			return
		}
		next(w, r)
	}
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Admin-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
