package sheji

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
	mux.HandleFunc("POST /api/game/v1/sheji.command", authenticated(h.execute))
	mux.HandleFunc("POST /api/game/v1/sheji.reports", authenticated(h.reports))
	mux.HandleFunc("POST /api/game/v1/sheji.report", authenticated(h.report))
}

func (h *Handler) execute(w http.ResponseWriter, r *http.Request) {
	role, found := gamehttp.Role(r.Context())
	if !found {
		response.Fail(w, http.StatusUnauthorized, 47001, "请先登录并选择角色")
		return
	}
	var input Command
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Execute(r.Context(), role, input)
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 47002, ErrInvalid.Error())
	case errors.Is(err, ErrLocked), errors.Is(err, formation.ErrNotReady):
		response.Fail(w, http.StatusConflict, 47003, ErrLocked.Error())
	case errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 47004, ErrConflict.Error())
	case errors.Is(err, ErrShield):
		response.Fail(w, http.StatusConflict, 47005, ErrShield.Error())
	case errors.Is(err, ErrOrders):
		response.Fail(w, http.StatusConflict, 47006, ErrOrders.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, formation.ErrNotFound):
		response.Fail(w, http.StatusNotFound, 47007, ErrNotFound.Error())
	default:
		slog.ErrorContext(r.Context(), "sheji operation failed", "action", input.Action, "request_id", input.RequestID, "err", err)
		response.Fail(w, http.StatusInternalServerError, 47999, "社稷服务暂不可用")
	}
}
