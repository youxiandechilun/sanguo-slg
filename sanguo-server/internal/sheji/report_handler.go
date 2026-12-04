package sheji

import (
	"errors"
	"log/slog"
	"net/http"

	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

func (h *Handler) reports(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 47001, "请选择已登录的角色")
		return
	}
	if !gamehttp.Decode(w, r, &struct{}{}) {
		return
	}
	result, err := h.service.Reports(r.Context(), role)
	writeReportResult(w, r, result, err)
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 47001, "请选择已登录的角色")
		return
	}
	var request struct {
		ID int64 `json:"report_id,string"`
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	result, err := h.service.Report(r.Context(), role, request.ID)
	writeReportResult(w, r, result, err)
}

func writeReportResult[T any](w http.ResponseWriter, r *http.Request, result T, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 47002, "战报请求无效")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 47007, "战报不存在或已离开最近战报")
	case errors.Is(err, ErrLocked):
		response.Fail(w, http.StatusServiceUnavailable, 47999, "战报暂不可用")
	default:
		slog.ErrorContext(r.Context(), "社稷战报读取失败", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 47999, "战报暂不可用")
	}
}
