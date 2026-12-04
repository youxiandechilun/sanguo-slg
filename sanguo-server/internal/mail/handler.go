package mail

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/mail.list", authenticated(h.list))
	mux.HandleFunc("POST /api/game/v1/mail.claim", authenticated(h.claim))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请先登录并选择角色")
		return
	}
	var input struct {
		Before string `json:"before,omitempty"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	var before int64
	var err error
	if input.Before != "" {
		before, err = strconv.ParseInt(input.Before, 10, 64)
		if err != nil || before <= 0 {
			send(w, r, Page{}, ErrInvalid)
			return
		}
	}
	result, err := h.service.List(r.Context(), role, before)
	send(w, r, result, err)
}

func (h *Handler) claim(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请先登录并选择角色")
		return
	}
	var input struct {
		ID string `json:"mail_id"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	id, err := strconv.ParseInt(input.ID, 10, 64)
	if err != nil || id <= 0 {
		send(w, r, Letter{}, ErrInvalid)
		return
	}
	letter, err := h.service.Claim(r.Context(), role, id)
	send(w, r, letter, err)
}

func send[T any](w http.ResponseWriter, r *http.Request, data T, err error) {
	switch {
	case err == nil:
		response.OK(w, data)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 44001, ErrInvalid.Error())
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 44004, ErrNotFound.Error())
	case errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 44009, ErrConflict.Error())
	case errors.Is(err, ErrCapacity):
		response.Fail(w, http.StatusConflict, 44010, ErrCapacity.Error())
	default:
		slog.ErrorContext(r.Context(), "mail gameplay operation failed", "err", err)
		response.Fail(w, http.StatusInternalServerError, 54999, "邮件暂不可用")
	}
}
