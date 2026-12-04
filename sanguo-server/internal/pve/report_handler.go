package pve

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
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	if !gamehttp.Decode(w, r, &struct{}{}) {
		return
	}
	list, err := h.service.Reports(r.Context(), role)
	writeReportResult(w, r, list, err)
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40101, "请选择已登录的角色")
		return
	}
	var request struct {
		ID int64 `json:"report_id,string"`
	}
	if !gamehttp.Decode(w, r, &request) {
		return
	}
	report, err := h.service.Report(r.Context(), role, request.ID)
	writeReportResult(w, r, report, err)
}

func writeReportResult[T any](w http.ResponseWriter, r *http.Request, result T, err error) {
	switch {
	case err == nil:
		response.OK(w, result)
	case errors.Is(err, ErrInvalid):
		response.Fail(w, http.StatusBadRequest, 43001, "战报请求无效")
	case errors.Is(err, ErrNotFound):
		response.Fail(w, http.StatusNotFound, 43004, "战报不存在或已离开最近战报")
	case errors.Is(err, ErrLocked):
		response.Fail(w, http.StatusServiceUnavailable, 53999, "战报暂不可用")
	default:
		slog.ErrorContext(r.Context(), "PVE report read failed", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 53999, "战报暂不可用")
	}
}
