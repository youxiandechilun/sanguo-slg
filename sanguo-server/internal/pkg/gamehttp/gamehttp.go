package gamehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/response"
)

type roleKey struct{}

func WithRole(ctx context.Context, role model.Role) context.Context {
	return context.WithValue(ctx, roleKey{}, role)
}

func Role(ctx context.Context) (model.Role, bool) {
	role, ok := ctx.Value(roleKey{}).(model.Role)
	return role, ok && role.ServerID > 0 && role.OriginServerID > 0 && role.RoleID > 0
}

func Bearer(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || len(token) == 0 || len(token) > 512 {
		return "", false
	}
	return token, !strings.ContainsAny(token, " \t\r\n,")
}

// Decode accepts a single non-null JSON object and bounds the request before parsing.
func Decode[T any](w http.ResponseWriter, r *http.Request, target *T) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	value := target
	if err := decoder.Decode(&value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Fail(w, http.StatusRequestEntityTooLarge, 41301, "请求内容过大")
			return false
		}
		response.Fail(w, http.StatusBadRequest, 40001, "请求格式无效")
		return false
	}
	if value == nil || decoder.Decode(&json.RawMessage{}) != io.EOF {
		response.Fail(w, http.StatusBadRequest, 40001, "请求格式无效")
		return false
	}
	return true
}
