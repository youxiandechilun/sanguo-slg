package account

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/account.login", h.login)
	mux.HandleFunc("POST /api/game/v1/account.role.create", h.createRole)
	mux.HandleFunc("POST /api/game/v1/account.role.select", h.selectRole)
	mux.HandleFunc("POST /api/game/v1/account.status", authenticated(h.status))
	mux.HandleFunc("POST /api/game/v1/account.stamina.meal", authenticated(h.claimMeal))
	mux.HandleFunc("POST /api/game/v1/account.stamina.buy", authenticated(h.buyStamina))
	mux.HandleFunc("POST /api/game/v1/account.tutorial.skip", authenticated(h.skipTrial))
	mux.HandleFunc("POST /api/game/v1/account.opening_offer.ack", authenticated(h.ackOpeningOffer))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential string `json:"credential"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.Login(r.Context(), req.Credential)
	writeResult(w, r, result, err)
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential string `json:"credential"`
		OriginID   int64  `json:"origin_server_id"`
		Nickname   string `json:"nickname"`
		RequestID  string `json:"request_id"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.CreateRole(r.Context(), req.Credential, req.OriginID, req.Nickname, req.RequestID)
	writeResult(w, r, result, err)
}

func (h *Handler) selectRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Credential string `json:"credential"`
		OriginID   int64  `json:"origin_server_id"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.SelectRole(r.Context(), req.Credential, req.OriginID)
	writeResult(w, r, result, err)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	result, err := h.service.Status(r.Context(), role)
	writeResult(w, r, result, err)
}

func (h *Handler) claimMeal(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
		Meal      int    `json:"meal"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.ClaimMeal(r.Context(), role, req.RequestID, req.Meal)
	writeResult(w, r, result, err)
}

func (h *Handler) buyStamina(w http.ResponseWriter, r *http.Request) {
	role, requestID, ok := readCommand(w, r)
	if !ok {
		return
	}
	result, err := h.service.BuyStamina(r.Context(), role, requestID)
	writeResult(w, r, result, err)
}

func (h *Handler) skipTrial(w http.ResponseWriter, r *http.Request) {
	role, requestID, ok := readCommand(w, r)
	if !ok {
		return
	}
	result, err := h.service.CompleteTutorialTrial(r.Context(), role, requestID)
	writeResult(w, r, result, err)
}

func (h *Handler) ackOpeningOffer(w http.ResponseWriter, r *http.Request) {
	role, requestID, ok := readCommand(w, r)
	if !ok {
		return
	}
	result, err := h.service.AcknowledgeOpeningOffer(r.Context(), role, requestID)
	writeResult(w, r, result, err)
}

func readCommand(w http.ResponseWriter, r *http.Request) (model.Role, string, bool) {
	role, ok := requestRole(w, r)
	if !ok {
		return model.Role{}, "", false
	}
	var req struct {
		RequestID string `json:"request_id"`
	}
	ok = gamehttp.Decode(w, r, &req)
	return role, req.RequestID, ok
}

func requestRole(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 1102, ErrUnauthorized.Error())
	}
	return role, ok
}

func writeResult[T any](w http.ResponseWriter, r *http.Request, result T, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 1101, ErrInvalid.Error())
	case errors.Is(err, ErrUnauthorized):
		response.Fail(w, http.StatusUnauthorized, 1102, ErrUnauthorized.Error())
	case errors.Is(err, ErrQualification):
		response.Fail(w, http.StatusForbidden, 1103, ErrQualification.Error())
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 1104, ErrNotFound.Error())
	case errors.Is(err, ErrMaintenance):
		response.Fail(w, http.StatusServiceUnavailable, 1105, ErrMaintenance.Error())
	case errors.Is(err, ErrRoleConflict):
		response.Fail(w, http.StatusConflict, 1106, ErrRoleConflict.Error())
	case errors.Is(err, ErrRequestConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 1107, ErrRequestConflict.Error())
	case errors.Is(err, ErrUnavailable):
		response.Fail(w, http.StatusConflict, 1108, ErrUnavailable.Error())
	case errors.Is(err, ErrTutorial):
		response.Fail(w, http.StatusConflict, 1109, ErrTutorial.Error())
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 1110, "资产余额不足")
	case errors.Is(err, inventory.ErrOverflow):
		response.Fail(w, http.StatusConflict, 1111, "资产达到上限")
	default:
		slog.ErrorContext(r.Context(), "account operation failed", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 1199, "账号操作暂不可用")
	}
}
