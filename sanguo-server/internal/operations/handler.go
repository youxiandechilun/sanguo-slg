package operations

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type Handler struct {
	service  *Service
	keyHash  [sha256.Size]byte
	operator string
}

func NewHandler(service *Service, key, operator string) (*Handler, error) {
	if service == nil || len(key) < 32 || strings.TrimSpace(key) != key || !validText(operator, 64) || strings.TrimSpace(operator) != operator || operator == "" {
		return nil, ErrInvalid
	}
	return &Handler{service: service, keyHash: sha256.Sum256([]byte(key)), operator: operator}, nil
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/ops/v1/batches.preview", h.Authorize(h.preview))
	mux.HandleFunc("POST /api/ops/v1/batches.commit", h.Authorize(h.commit))
	mux.HandleFunc("POST /api/ops/v1/batches.receipt", h.Authorize(h.receipt))
	return mux
}

func (h *Handler) Authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, ok := gamehttp.Bearer(r.Header.Get("Authorization"))
		got := sha256.Sum256([]byte(key))
		if !ok || subtle.ConstantTimeCompare(h.keyHash[:], got[:]) != 1 {
			response.Fail(w, http.StatusUnauthorized, 40199, "未授权的运营请求")
			return
		}
		next(w, r)
	}
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	var input Batch
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Preview(r.Context(), input)
	respond(w, r, result, err)
}

func (h *Handler) commit(w http.ResponseWriter, r *http.Request) {
	var input Commit
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Commit(r.Context(), input, h.operator)
	respond(w, r, result, err)
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ServerID int64  `json:"server_id"`
		BatchID  string `json:"batch_id"`
	}
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	result, err := h.service.Receipt(r.Context(), input.ServerID, input.BatchID)
	respond(w, r, result, err)
}

func respond(w http.ResponseWriter, r *http.Request, result any, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 40099, err.Error())
	case errors.Is(err, ErrTarget):
		response.Fail(w, http.StatusConflict, 40997, err.Error())
	case errors.Is(err, ErrConflict):
		response.Fail(w, http.StatusConflict, 40999, err.Error())
	case errors.Is(err, ErrMissing):
		response.Fail(w, http.StatusNotFound, 40499, err.Error())
	default:
		slog.ErrorContext(r.Context(), "game operations request", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 50099, "运营服务暂不可用")
	}
}
