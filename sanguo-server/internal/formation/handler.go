package formation

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/formation.list", authenticated(h.list))
	mux.HandleFunc("POST /api/game/v1/formation.owned", authenticated(h.owned))
	mux.HandleFunc("POST /api/game/v1/formation.save", authenticated(h.save))
	mux.HandleFunc("POST /api/game/v1/formation.defense.publish", authenticated(h.publish))
	mux.HandleFunc("POST /api/game/v1/formation.defense.get", authenticated(h.defense))
}

func (h *Handler) owned(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	result, err := h.service.Owned(r.Context(), role)
	writeResult(w, r, result, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	result, err := h.service.List(r.Context(), role)
	writeResult(w, r, result, err)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var input SaveRequest
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Save(r.Context(), role, input)
	writeResult(w, r, result, err)
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	var input PublishRequest
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.PublishArena(r.Context(), role, input)
	writeResult(w, r, result, err)
}

func (h *Handler) defense(w http.ResponseWriter, r *http.Request) {
	role, ok := requestRole(w, r)
	if !ok {
		return
	}
	result, err := h.service.Defense(r.Context(), role, Arena)
	writeResult(w, r, result, err)
}

func requestRole(w http.ResponseWriter, r *http.Request) (model.Role, bool) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 2101, "请先登录并选择角色")
	}
	return role, ok
}

func writeResult[T any](w http.ResponseWriter, r *http.Request, result T, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 2102, ErrInvalid.Error())
	case errors.Is(err, ErrOwnership):
		response.Fail(w, http.StatusForbidden, 2103, ErrOwnership.Error())
	case errors.Is(err, ErrStale):
		response.Fail(w, http.StatusConflict, 2104, ErrStale.Error())
	case errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 2105, ErrConflict.Error())
	case errors.Is(err, ErrNotReady):
		response.Fail(w, http.StatusConflict, 2106, ErrNotReady.Error())
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 2107, "未保存对应编队")
	default:
		slog.ErrorContext(r.Context(), "formation operation failed", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 2199, "编队暂不可用")
	}
}
