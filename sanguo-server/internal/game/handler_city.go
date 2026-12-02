package game

import (
	"net/http"

	"sanguo-server/internal/pkg/response"
)

// handleShejiCities 返回当前服务器社稷百城品质配置与占位快照（后续接入 Redis Hash + MySQL）
func (s *Server) handleShejiCities(w http.ResponseWriter, r *http.Request) {
	response.OK(w, map[string]any{
		"server_id":        s.cfg.ServerID,
		"max_city_per_uid": 1,
		"shield_minutes":   30,
		"fatigue_hours":    4,
		"tiers":            s.store.Cities(),
	})
}
