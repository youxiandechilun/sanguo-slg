package recruit

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/recruit.status", authenticated(h.status))
	mux.HandleFunc("POST /api/game/v1/recruit.draw", authenticated(h.draw))
	mux.HandleFunc("POST /api/game/v1/recruit.synthesize", authenticated(h.synthesize))
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	if !gamehttp.Decode(w, r, &struct{}{}) {
		return
	}
	status, err := h.service.Status(r.Context(), role)
	if err != nil {
		writeError(w, r, "", err)
		return
	}
	response.OK(w, status)
}

func (h *Handler) draw(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var req DrawRequest
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	receipt, err := h.service.Draw(r.Context(), role, req)
	if err != nil {
		writeError(w, r, req.RequestID, err)
		return
	}
	response.OK(w, receipt)
}

func (h *Handler) synthesize(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var req SynthesizeRequest
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	receipt, err := h.service.Synthesize(r.Context(), role, req)
	if err != nil {
		writeError(w, r, req.RequestID, err)
		return
	}
	response.OK(w, receipt)
}

func writeError(w http.ResponseWriter, r *http.Request, requestID string, err error) {
	switch {
	case errors.Is(err, ErrInvalid), errors.Is(err, inventory.ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 41001, "招募参数无效")
	case errors.Is(err, ErrConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 41002, "该请求编号已用于其他招募操作")
	case errors.Is(err, ErrDailyLimit):
		response.Fail(w, http.StatusConflict, 41003, "今日铜钱招募次数已用完")
	case errors.Is(err, ErrTutorial):
		response.Fail(w, http.StatusConflict, 41004, "尚未满足招募教学条件")
	case errors.Is(err, ErrAlreadyOwned):
		response.Fail(w, http.StatusConflict, 41005, "已拥有该武将")
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 41006, "所需货币或道具不足")
	case errors.Is(err, ErrRoleUnavailable), errors.Is(err, inventory.ErrNotFound):
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
	default:
		slog.ErrorContext(r.Context(), "招募请求处理失败", "request_id", requestID, "error", err)
		response.Fail(w, http.StatusInternalServerError, 50001, "招募暂时无法完成")
	}
}
