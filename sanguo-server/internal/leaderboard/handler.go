package leaderboard

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

func (s *Service) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/leaderboard.list", authenticated(s.list))
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请先登录并选择角色")
		return
	}
	var input Request
	if !gamehttp.Decode(w, r, &input) {
		return
	}
	board, err := s.Read(r.Context(), role, input)
	switch {
	case err == nil:
		response.OK(w, board)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 40901, ErrInvalid.Error())
	default:
		slog.ErrorContext(r.Context(), "read leaderboard", "board", input.Board, "err", err)
		response.Fail(w, http.StatusInternalServerError, 50901, "排行榜暂不可用")
	}
}
