package liveops

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type ChatHandler struct {
	service    *ChatService
	dispatcher *ChatDispatcher
	reviewKey  []byte
}

func NewChatHandler(service *ChatService, dispatcher *ChatDispatcher, reviewKey []byte) *ChatHandler {
	return &ChatHandler{service: service, dispatcher: dispatcher, reviewKey: append([]byte(nil), reviewKey...)}
}

func (h *ChatHandler) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/liveops.chat", authenticated(h.chat))
	mux.HandleFunc("GET /api/game/v1/liveops.stream", authenticated(h.stream))
	mux.HandleFunc("POST /api/game/v1/liveops.chat.review", h.review)
}

func (h *ChatHandler) chat(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var command ChatCommand
	if !gamehttp.Decode(w, r, &command) {
		return
	}
	out, err := h.service.Execute(r.Context(), role, command)
	h.chatResponse(w, r, out, err)
}

func (h *ChatHandler) review(w http.ResponseWriter, r *http.Request) {
	if len(h.reviewKey) < 32 {
		response.Fail(w, http.StatusServiceUnavailable, 56000, "审核签名未配置")
		return
	}
	var command ChatReview
	if !gamehttp.Decode(w, r, &command) {
		return
	}
	if !h.verifyReview(command, r.Header.Get("X-Review-Signature")) {
		response.Fail(w, http.StatusUnauthorized, 40101, "审核签名无效")
		return
	}
	err := h.service.Review(r.Context(), command)
	h.chatResponse(w, r, ChatResult{Status: "reviewed"}, err)
}

func (h *ChatHandler) verifyReview(command ChatReview, header string) bool {
	at := h.service.now().Unix()
	if command.ValidThrough < at || command.ValidThrough-at > 300 {
		return false
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(header)
	if err != nil || len(signature) != sha256.Size {
		return false
	}
	payload, err := json.Marshal(command)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, h.reviewKey)
	if _, err = mac.Write(append([]byte("sanguo:chat-review\n"), payload...)); err != nil {
		return false
	}
	return hmac.Equal(signature, mac.Sum(nil))
}

func (h *ChatHandler) chatResponse(w http.ResponseWriter, r *http.Request, result ChatResult, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrChatInvalid):
		response.Fail(w, http.StatusBadRequest, 46001, ErrChatInvalid.Error())
	case errors.Is(err, ErrChatPermission):
		response.Fail(w, http.StatusForbidden, 46003, ErrChatPermission.Error())
	case errors.Is(err, ErrChatLimited):
		response.Fail(w, http.StatusTooManyRequests, 46009, ErrChatLimited.Error())
	case errors.Is(err, ErrChatNotFound):
		response.Fail(w, http.StatusNotFound, 46004, ErrChatNotFound.Error())
	case errors.Is(err, ErrChatConflict):
		response.Fail(w, http.StatusConflict, 46005, ErrChatConflict.Error())
	default:
		slog.ErrorContext(r.Context(), "chat command failed", "kind", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 56999, "聊天暂不可用")
	}
}
