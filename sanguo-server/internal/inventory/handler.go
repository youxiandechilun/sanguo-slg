package inventory

import (
	"errors"
	"net/http"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/inventory.list", authenticated(h.list))
	mux.HandleFunc("POST /api/game/v1/inventory.open", authenticated(h.open))
	mux.HandleFunc("POST /api/game/v1/inventory.exchange", authenticated(h.exchange))
	mux.HandleFunc("POST /api/game/v1/inventory.salvage", authenticated(h.salvage))
	mux.HandleFunc("POST /api/game/v1/inventory.claim_overflow", authenticated(h.claimOverflow))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	role, ok := authenticatedRole(w, r)
	if !ok {
		return
	}
	var request struct {
		After int64 `json:"overflow_after_id,string"`
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	bag, err := h.service.List(r.Context(), role, request.After)
	if err != nil {
		writeError(w, err)
		return
	}
	response.OK(w, bag)
}

func (h *Handler) open(w http.ResponseWriter, r *http.Request) {
	role, ok := authenticatedRole(w, r)
	if !ok {
		return
	}
	var request struct {
		RequestID string `json:"request_id"`
		OpenRequest
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	id, ok := clientRequestID(w, request.RequestID)
	if !ok {
		return
	}
	respond(w, h.service.Open(r.Context(), role, id, request.OpenRequest))
}

func (h *Handler) exchange(w http.ResponseWriter, r *http.Request) {
	role, ok := authenticatedRole(w, r)
	if !ok {
		return
	}
	var request struct {
		RequestID string `json:"request_id"`
		ExchangeRequest
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	id, ok := clientRequestID(w, request.RequestID)
	if !ok {
		return
	}
	respond(w, h.service.Exchange(r.Context(), role, id, request.ExchangeRequest))
}

func (h *Handler) salvage(w http.ResponseWriter, r *http.Request) {
	role, ok := authenticatedRole(w, r)
	if !ok {
		return
	}
	var request struct {
		RequestID string `json:"request_id"`
		SalvageRequest
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	id, ok := clientRequestID(w, request.RequestID)
	if !ok {
		return
	}
	if request.InstanceID != "" {
		receipt, err := h.service.SalvageLegacyEquipment(r.Context(), role, id, request.SalvageRequest)
		if err != nil {
			writeError(w, err)
			return
		}
		response.OK(w, receipt)
		return
	}
	respond(w, h.service.Salvage(r.Context(), role, id, request.SalvageRequest))
}

func (h *Handler) claimOverflow(w http.ResponseWriter, r *http.Request) {
	role, ok := authenticatedRole(w, r)
	if !ok {
		return
	}
	var request struct {
		RequestID string `json:"request_id"`
		ParcelID  int64  `json:"parcel_id,string"`
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	id, ok := clientRequestID(w, request.RequestID)
	if !ok {
		return
	}
	respond(w, h.service.ClaimOverflow(r.Context(), role, id, request.ParcelID))
}

func authenticatedRole(w http.ResponseWriter, r *http.Request) (Role, bool) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40141, "登录后才能操作背包")
	}
	return role, ok
}

func clientRequestID(w http.ResponseWriter, id string) (string, bool) {
	if !validKey(id, 64) {
		writeError(w, ErrInvalid)
		return "", false
	}
	return "inventory.client:" + id, true
}

func respond(w http.ResponseWriter, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	response.OK(w, nil)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 40041, "背包操作参数无效")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 40441, "背包记录不存在或已过期")
	case errors.Is(err, ErrInsufficient):
		response.Fail(w, http.StatusConflict, 40941, "资产余额不足")
	case errors.Is(err, ErrOverflow):
		response.Fail(w, http.StatusConflict, 40942, "数量超过可存放上限")
	case errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 40943, "请求编号已用于其他操作或当前对象无法领取")
	case errors.Is(err, ErrLegacyEquipmentEquipped):
		response.Fail(w, http.StatusConflict, 40943, "装备已穿戴、绑定或有待确认的洗练")
	case errors.Is(err, ErrLegacyEquipmentUnverified):
		response.Fail(w, http.StatusConflict, 40944, "历史装备投入无法核实，未熔炼")
	case errors.Is(err, ErrUnavailable):
		response.Fail(w, http.StatusServiceUnavailable, 50341, "此背包操作暂不可用")
	default:
		response.Fail(w, http.StatusInternalServerError, 50041, "背包操作失败")
	}
}
