package response

import (
	"encoding/json"
	"net/http"
	"time"
)

// Envelope 统一 HTTPS POST 游戏接口响应结构
type Envelope struct {
	Code       int    `json:"code"`
	Msg        string `json:"msg"`
	ServerTime int64  `json:"server_time"` // 服务端时间戳（毫秒），用于客户端对齐倒计时与保护罩
	Data       any    `json:"data,omitempty"`
}

func OK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, Envelope{
		Code:       0,
		Msg:        "ok",
		ServerTime: time.Now().UnixMilli(),
		Data:       data,
	})
}

func Fail(w http.ResponseWriter, httpStatus int, code int, msg string) {
	writeJSON(w, httpStatus, Envelope{
		Code:       code,
		Msg:        msg,
		ServerTime: time.Now().UnixMilli(),
	})
}

func writeJSON(w http.ResponseWriter, httpStatus int, payload Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(payload)
}
