package arena

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	for _, action := range []string{"status", "enter", "refresh", "challenge", "practice", "spar"} {
		mux.HandleFunc("POST /api/game/v1/arena."+action, authenticated(func(w http.ResponseWriter, r *http.Request) { h.run(w, r, action) }))
	}
	mux.HandleFunc("POST /api/game/v1/arena.reports", authenticated(h.reports))
	mux.HandleFunc("POST /api/game/v1/arena.report", authenticated(h.report))
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request, action string) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40161, "请先登录游戏")
		return
	}
	var request struct {
		RequestID string `json:"request_id"`
		Target    int64  `json:"target_role_id,string"`
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	out, err := h.service.Execute(r.Context(), role, Command{Action: action, RequestID: request.RequestID, Target: request.Target})
	switch {
	case err == nil:
		response.OK(w, out)
	case errors.Is(err, ErrInvalid), errors.Is(err, formation.ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 40061, "校场请求参数无效")
	case errors.Is(err, ErrSparForbidden):
		response.Fail(w, http.StatusForbidden, 40361, "仅能和同服好友切磋")
	case action == "spar" && errors.Is(err, ErrLocked):
		response.Fail(w, http.StatusConflict, 40961, "请准备出战队伍，并请好友发布校场防守镜像")
	case errors.Is(err, ErrLocked), errors.Is(err, formation.ErrNotReady):
		response.Fail(w, http.StatusConflict, 40961, "尚未满足校场挑战或防守编队条件")
	case errors.Is(err, ErrConflict), errors.Is(err, formation.ErrStale):
		response.Fail(w, http.StatusConflict, 40962, "请求编号或席位版本已变化")
	case errors.Is(err, ErrAttempts):
		response.Fail(w, http.StatusConflict, 40963, "今日挑战次数已用完")
	case errors.Is(err, ErrRefresh):
		response.Fail(w, http.StatusTooManyRequests, 42961, "尚未到下次候选刷新时间")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 40461, "校场席位不存在")
	default:
		slog.ErrorContext(r.Context(), "校场请求处理失败", "action", action, "err", err)
		response.Fail(w, http.StatusInternalServerError, 50061, "校场请求暂不可用")
	}
}
