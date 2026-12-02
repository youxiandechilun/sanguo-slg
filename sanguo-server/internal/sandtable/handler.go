package sandtable

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/sandtable.command", authenticated(h.command))
}

func (h *Handler) command(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var command Command
	if !gamehttp.Decode(w, r, &command) {
		return
	}
	out, err := h.service.Execute(r.Context(), role, command)
	switch {
	case err == nil:
		response.OK(w, out)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 47001, err.Error())
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 47004, err.Error())
	case errors.Is(err, ErrLocked), errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 47009, err.Error())
	case errors.Is(err, ErrPending):
		response.Fail(w, http.StatusServiceUnavailable, 47012, err.Error())
	default:
		slog.ErrorContext(r.Context(), "九州沙盘处理失败", "request_id", command.RequestID, "error", err)
		response.Fail(w, http.StatusInternalServerError, 50001, "九州沙盘暂不可用")
	}
}
