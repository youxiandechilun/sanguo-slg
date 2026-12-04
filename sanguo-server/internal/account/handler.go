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
	service  *Service
	versions *VersionCatalog
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service, versions: NewDefaultVersionCatalog()}
}

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/client.version", h.checkClientVersion)
	mux.HandleFunc("GET /api/game/v1/client.patch/", h.downloadClientPatch)
	mux.HandleFunc("POST /api/game/v1/account.servers", h.servers)
	mux.HandleFunc("POST /api/game/v1/account.register", h.registerPassword)
	mux.HandleFunc("POST /api/game/v1/account.password_login", h.loginPassword)
	mux.HandleFunc("POST /api/game/v1/account.login", h.login)
	mux.HandleFunc("POST /api/game/v1/account.role.create", h.createRole)
	mux.HandleFunc("POST /api/game/v1/account.role.select", h.selectRole)
	mux.HandleFunc("POST /api/game/v1/account.status", authenticated(h.status))
	mux.HandleFunc("POST /api/game/v1/account.profile.rename", authenticated(h.rename))
	mux.HandleFunc("POST /api/game/v1/account.profile.avatars", authenticated(h.avatarChoices))
	mux.HandleFunc("POST /api/game/v1/account.profile.avatar", authenticated(h.setAvatar))
	mux.HandleFunc("POST /api/game/v1/account.profile.appearance", authenticated(h.appearanceChoices))
	mux.HandleFunc("POST /api/game/v1/account.profile.appearance.set", authenticated(h.setAppearance))
	mux.HandleFunc("POST /api/game/v1/account.stamina.meal", authenticated(h.claimMeal))
	mux.HandleFunc("POST /api/game/v1/account.stamina.buy", authenticated(h.buyStamina))
	mux.HandleFunc("POST /api/game/v1/account.tutorial.skip", authenticated(h.skipTrial))
	mux.HandleFunc("POST /api/game/v1/account.opening_offer.ack", authenticated(h.ackOpeningOffer))
}

func (h *Handler) servers(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.ListServers(r.Context())
	writeResult(w, r, result, err)
}

func (h *Handler) registerPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account  string `json:"account"`
		Password string `json:"password"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.RegisterPassword(r.Context(), req.Account, req.Password)
	writeResult(w, r, result, err)
}

func (h *Handler) loginPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account  string `json:"account"`
		Password string `json:"password"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.LoginPassword(r.Context(), req.Account, req.Password)
	writeResult(w, r, result, err)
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

func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
		Nickname  string `json:"nickname"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.RenameRole(r.Context(), role, req.RequestID, req.Nickname)
	writeResult(w, r, result, err)
}

func (h *Handler) avatarChoices(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	if !gamehttp.Decode(w, r, &struct{}{}) {
		return
	}
	result, err := h.service.AvatarChoices(r.Context(), role)
	writeResult(w, r, result, err)
}

func (h *Handler) setAvatar(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
		Avatar    string `json:"avatar"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.SetAvatar(r.Context(), role, req.RequestID, req.Avatar)
	writeResult(w, r, result, err)
}

func (h *Handler) appearanceChoices(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok || !gamehttp.Decode(w, r, &struct{}{}) {
		return
	}
	result, err := h.service.AppearanceChoices(r.Context(), role)
	writeResult(w, r, result, err)
}

func (h *Handler) setAppearance(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID string `json:"request_id"`
		AppearanceUpdate
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	result, err := h.service.SetAppearance(r.Context(), role, req.RequestID, req.AppearanceUpdate)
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
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var req struct {
		RequestID    string `json:"request_id"`
		ExpectedGold *int64 `json:"expected_gold"`
	}
	if !gamehttp.Decode(w, r, &req) {
		return
	}
	if req.ExpectedGold != nil {
		result, err := h.service.BuyStaminaAtPrice(r.Context(), role, req.RequestID, *req.ExpectedGold)
		writeResult(w, r, result, err)
		return
	}
	result, err := h.service.BuyStamina(r.Context(), role, req.RequestID)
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
	case errors.Is(err, ErrAccountExists):
		response.Fail(w, http.StatusConflict, 1112, ErrAccountExists.Error())
	case errors.Is(err, ErrInvalidCredentials):
		response.Fail(w, http.StatusUnauthorized, 1113, ErrInvalidCredentials.Error())
	case errors.Is(err, ErrStaminaQuote):
		response.Fail(w, http.StatusConflict, 1114, ErrStaminaQuote.Error())
	default:
		slog.ErrorContext(r.Context(), "account operation failed", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 1199, "账号操作暂不可用")
	}
}
