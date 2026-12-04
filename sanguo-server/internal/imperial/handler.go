package imperial

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }
func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/imperial.command", authenticated(h.handle))
	mux.HandleFunc("POST /api/game/v1/imperial.reports", authenticated(h.reports))
	mux.HandleFunc("POST /api/game/v1/imperial.report", authenticated(h.report))
}
func (h *Handler) handle(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40185, "请先登录游戏")
		return
	}
	var c Command
	if !gamehttp.Decode(w, r, &c) {
		return
	}
	out, err := h.service.Execute(r.Context(), role, c)
	switch {
	case err == nil:
		response.OK(w, out)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 40085, "军团或皇城参数无效")
	case errors.Is(err, ErrPermission):
		response.Fail(w, http.StatusForbidden, 40385, "没有军团操作或参赛资格")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 40485, "找不到军团或赛事记录")
	case errors.Is(err, ErrLocked), errors.Is(err, formation.ErrNotReady):
		response.Fail(w, http.StatusConflict, 40985, "尚未达到军团、编队或赛事条件")
	case errors.Is(err, ErrConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 40986, "请求编号或赛事状态发生变化")
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 40987, "资产余额不足")
	default:
		slog.ErrorContext(r.Context(), "军团或皇城操作失败", "action", c.Action, "err", err)
		response.Fail(w, http.StatusInternalServerError, 50085, "军团服务暂不可用")
	}
}
