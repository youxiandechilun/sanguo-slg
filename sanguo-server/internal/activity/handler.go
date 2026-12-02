package activity

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticate func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/activity.command", authenticate(h.command))
}

func (h *Handler) command(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 49401, "请选择已登录的角色")
		return
	}
	var cmd Command
	if !gamehttp.Decode(w, r, &cmd) {
		return
	}
	switch cmd.Action {
	case "list":
		if cmd.ActivityID != "" || cmd.RequestID != "" || cmd.Key != "" || cmd.Quantity != 0 {
			sendActivity(w, r, cmd.RequestID, ListResult{}, ErrInvalid)
			return
		}
		out, err := h.service.List(r.Context(), role)
		sendActivity(w, r, cmd.RequestID, out, err)
	case "receipt":
		if cmd.ActivityID != "" || cmd.Key != "" || cmd.Quantity != 0 {
			sendActivity(w, r, cmd.RequestID, ActionResult{}, ErrInvalid)
			return
		}
		out, err := h.service.Receipt(r.Context(), role, cmd.RequestID)
		sendActivity(w, r, cmd.RequestID, out, err)
	default:
		out, err := h.service.Execute(r.Context(), role, cmd)
		sendActivity(w, r, cmd.RequestID, out, err)
	}
}

func sendActivity[T any](w http.ResponseWriter, r *http.Request, requestID string, data T, err error) {
	switch {
	case err == nil:
		response.OK(w, data)
	case errors.Is(err, ErrInvalid), errors.Is(err, inventory.ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 49402, "活动请求无效")
	case errors.Is(err, ErrLocked):
		response.Fail(w, http.StatusConflict, 49403, "活动未开放或条件未满足")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 49404, "活动或回执不存在")
	case errors.Is(err, ErrConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 49405, "活动请求冲突或已处理")
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 49406, "活动所需资产不足")
	default:
		slog.ErrorContext(r.Context(), "activity operation failed", "request_id", requestID, "err", err)
		response.Fail(w, http.StatusInternalServerError, 49499, "活动暂不可用")
	}
}
