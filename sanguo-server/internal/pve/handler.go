package pve

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/pve.command", authenticated(h.execute))
	mux.HandleFunc("POST /api/game/v1/pve.reports", authenticated(h.reports))
	mux.HandleFunc("POST /api/game/v1/pve.report", authenticated(h.report))
}

func (h *Handler) execute(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var cmd Command
	if !gamehttp.Decode(w, r, &cmd) {
		return
	}
	result, err := h.service.Execute(r.Context(), role, cmd)
	if err == nil {
		response.OK(w, result)
		return
	}
	switch {
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 43001, ErrInvalid.Error())
	case errors.Is(err, ErrLocked), errors.Is(err, account.ErrUnavailable), errors.Is(err, account.ErrTutorial), errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 43002, ErrLocked.Error())
	case errors.Is(err, ErrConflict), errors.Is(err, inventory.ErrConflict), errors.Is(err, account.ErrRequestConflict):
		response.Fail(w, http.StatusConflict, 43003, ErrConflict.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, account.ErrNotFound):
		response.Fail(w, http.StatusNotFound, 43004, ErrNotFound.Error())
	default:
		slog.ErrorContext(r.Context(), "副本请求失败", "mode", cmd.Mode, "request_id", cmd.RequestID, "err", err)
		response.Fail(w, http.StatusInternalServerError, 53999, "副本暂不可用")
	}
}
