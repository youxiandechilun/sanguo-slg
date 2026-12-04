package growth

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/growth.status", authenticated(h.status))
	mux.HandleFunc("POST /api/game/v1/growth.items", authenticated(h.items))
	mux.HandleFunc("POST /api/game/v1/growth.apply", authenticated(h.apply))
	mux.HandleFunc("POST /api/game/v1/growth.rebirthPreview", authenticated(h.rebirthPreview))
	mux.HandleFunc("POST /api/game/v1/growth.inheritancePreview", authenticated(h.inheritancePreview))
}

func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	role, ok := growthRole(w, r)
	if !ok {
		return
	}
	var input struct {
		AfterID int64 `json:"after_id,string,omitempty"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	page, err := h.service.ListItems(r.Context(), role, input.AfterID)
	if err != nil {
		writeGrowthError(w, r, "", err)
		return
	}
	response.OK(w, page)
}

type growthQuery struct {
	GeneralID  int    `json:"general_id,omitempty"`
	InstanceID string `json:"instance_id,omitempty"`
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	role, ok := growthRole(w, r)
	if !ok {
		return
	}
	var input growthQuery
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	if input.GeneralID < 0 || len(input.InstanceID) > 64 {
		writeGrowthError(w, r, "", ErrOperationInvalid)
		return
	}
	result, err := h.service.Status(r.Context(), role, input.GeneralID, input.InstanceID)
	if err != nil {
		writeGrowthError(w, r, "", err)
		return
	}
	response.OK(w, result)
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	role, ok := growthRole(w, r)
	if !ok {
		return
	}
	var input OperationRequest
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Execute(r.Context(), role, input)
	if err != nil {
		writeGrowthError(w, r, input.RequestID, err)
		return
	}
	response.OK(w, result)
}

func (h *Handler) rebirthPreview(w http.ResponseWriter, r *http.Request) {
	role, ok := growthRole(w, r)
	if !ok {
		return
	}
	var input struct {
		GeneralID int `json:"general_id"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.PreviewRebirth(r.Context(), role, input.GeneralID)
	if err != nil {
		writeGrowthError(w, r, "", err)
		return
	}
	response.OK(w, result)
}

func (h *Handler) inheritancePreview(w http.ResponseWriter, r *http.Request) {
	role, ok := growthRole(w, r)
	if !ok {
		return
	}
	var input struct {
		GeneralID       int `json:"general_id"`
		TargetGeneralID int `json:"target_general_id"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.PreviewInheritance(r.Context(), role, input.GeneralID, input.TargetGeneralID)
	if err != nil {
		if errors.Is(err, ErrOperationInvalid) {
			response.Fail(w, http.StatusBadRequest, 42001, "请选择两名不同武将")
			return
		}
		writeGrowthError(w, r, "", err)
		return
	}
	response.OK(w, result)
}

func growthRole(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
	}
	return role, ok
}

func writeGrowthError(w http.ResponseWriter, r *http.Request, requestID string, err error) {
	switch {
	case errors.Is(err, ErrOperationInvalid), errors.Is(err, inventory.ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 42001, "养成请求无效")
	case errors.Is(err, ErrOperationLocked):
		response.Fail(w, http.StatusConflict, 42002, "未满足养成条件")
	case errors.Is(err, ErrGrowthRefundUnverified):
		response.Fail(w, http.StatusConflict, 40929, "武将历史投入需要核对，暂时无法安全重生")
	case errors.Is(err, ErrOperationConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 42003, "请求编号或目标状态冲突")
	case errors.Is(err, ErrGrowthVersion):
		response.Fail(w, http.StatusConflict, 42004, "养成版本已更新，请刷新")
	case errors.Is(err, ErrGrowthOwner):
		response.Fail(w, http.StatusNotFound, 42005, "未找到该角色、武将或养成实体")
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 42006, "所需货币或道具不足")
	default:
		slog.ErrorContext(r.Context(), "养成请求处理失败", "request_id", requestID, "error", err)
		response.Fail(w, http.StatusInternalServerError, 50001, "养成暂时无法完成")
	}
}
