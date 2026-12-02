package liveops

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

func (s *Commercial) Register(mux *http.ServeMux, authenticated func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/game/v1/liveops.commercial", authenticated(s.handleCommercial))
	mux.HandleFunc("POST /api/game/v1/liveops.payment", s.handlePayment)
}

func (s *Commercial) handleCommercial(w http.ResponseWriter, r *http.Request) {
	role, ok := gamehttp.Role(r.Context())
	if !ok {
		response.Fail(w, http.StatusUnauthorized, 40191, "请先登录游戏")
		return
	}
	var c CommercialCommand
	if !gamehttp.Decode(w, r, &c) {
		return
	}
	out, err := s.Execute(r.Context(), role, c)
	commercialHTTP(w, r, out, err)
}

func (s *Commercial) handlePayment(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			response.Fail(w, http.StatusRequestEntityTooLarge, 41391, "支付通知超过长度上限")
		} else {
			response.Fail(w, http.StatusBadRequest, 40091, "无法读取支付通知")
		}
		return
	}
	out, err := s.HandlePayment(r.Context(), raw, r.Header.Get("X-Game-Payment-Signature"))
	commercialHTTP(w, r, out, err)
}

func commercialHTTP(w http.ResponseWriter, r *http.Request, out CommercialResult, err error) {
	switch {
	case err == nil:
		response.OK(w, out.Data)
	case errors.Is(err, ErrCommercialInvalid):
		response.Fail(w, http.StatusBadRequest, 40091, "商业化请求参数无效")
	case errors.Is(err, ErrPaymentSignature):
		response.Fail(w, http.StatusUnauthorized, 40192, "支付通知签名无效")
	case errors.Is(err, ErrPaymentDisabled), errors.Is(err, ErrCommercialMaintenance):
		response.Fail(w, http.StatusServiceUnavailable, 50391, "支付服务暂不可用，请稍后重试")
	case errors.Is(err, ErrCommercialLocked):
		response.Fail(w, http.StatusConflict, 40991, "领取、购买或活动条件未达成")
	case errors.Is(err, ErrCommercialConflict), errors.Is(err, inventory.ErrConflict):
		response.Fail(w, http.StatusConflict, 40992, "订单或请求已使用")
	case errors.Is(err, ErrCommercialMissing):
		response.Fail(w, http.StatusNotFound, 40491, "商业化记录不存在")
	case errors.Is(err, inventory.ErrInsufficient):
		response.Fail(w, http.StatusConflict, 40993, "资产余额不足")
	default:
		slog.ErrorContext(r.Context(), "商业化接口处理失败", "path", r.URL.Path, "err", err)
		response.Fail(w, http.StatusInternalServerError, 50091, "商业化服务暂不可用")
	}
}
