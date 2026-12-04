package account

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/pkg/gamehttp"
)

func TestPasswordHashAndVerify(t *testing.T) {
	h1, err := HashPassword("sanguo_2026")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	h2, err := HashPassword("sanguo_2026")
	if err != nil {
		t.Fatalf("HashPassword second error: %v", err)
	}
	if h1 == h2 {
		t.Fatalf("expected unique random salt per hash, got identical %q", h1)
	}
	if !VerifyPassword("sanguo_2026", h1) || !VerifyPassword("sanguo_2026", h2) {
		t.Fatalf("expected valid password to verify")
	}
	if VerifyPassword("wrong_pass", h1) {
		t.Fatalf("expected wrong password to fail verification")
	}
}

func TestPasswordRegisterLoginAndSessionFlow(t *testing.T) {
	s, _, _, _ := fixture(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	provider, err := NewSignedIdentityProvider([]byte(strings.Repeat("k", 32)), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	s.provider = provider
	s.now = func() time.Time { return now }
	s.WithPasswordAuth(NewMemoryPasswordStore(), provider)

	mux := http.NewServeMux()
	NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, _ := gamehttp.Bearer(r.Header.Get("Authorization"))
			role, err := s.Authenticate(r.Context(), token)
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next(w, r.WithContext(gamehttp.WithRole(r.Context(), role)))
		}
	})

	post := func(path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/game/v1/"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. 公开拉取区服列表
	res := post("account.servers", `{}`, "")
	if res.Code != http.StatusOK {
		t.Fatalf("account.servers = %d %s", res.Code, res.Body)
	}
	var srvEnv struct {
		Code int           `json:"code"`
		Data ServersResult `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &srvEnv); err != nil || srvEnv.Code != 0 || len(srvEnv.Data.Servers) == 0 {
		t.Fatalf("unexpected servers payload: %s err=%v", res.Body, err)
	}

	// 2. 合法账号密码注册
	res = post("account.register", `{"account":"ZhaoYun01","password":"secret123"}`, "")
	if res.Code != http.StatusOK {
		t.Fatalf("account.register = %d %s", res.Code, res.Body)
	}
	var authEnv struct {
		Code int                `json:"code"`
		Data PasswordAuthResult `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &authEnv); err != nil || authEnv.Code != 0 {
		t.Fatalf("decode register response: %s err=%v", res.Body, err)
	}
	if authEnv.Data.Account != "zhaoyun01" || !strings.HasPrefix(authEnv.Data.Credential, "ch1.") || len(authEnv.Data.Servers) == 0 {
		t.Fatalf("unexpected register result: %+v", authEnv.Data)
	}

	// 3. 重复注册同一账号（大小写不敏感）应返回 409 / 1112
	res = post("account.register", `{"account":"zhaoyun01","password":"secret123"}`, "")
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"code":1112`) {
		t.Fatalf("duplicate register = %d %s; want 409 code 1112", res.Code, res.Body)
	}

	// 4. 错误密码登录应返回 401 / 1113
	res = post("account.password_login", `{"account":"zhaoyun01","password":"badpassword"}`, "")
	if res.Code != http.StatusUnauthorized || !strings.Contains(res.Body.String(), `"code":1113`) {
		t.Fatalf("bad password login = %d %s; want 401 code 1113", res.Code, res.Body)
	}

	// 5. 正确密码登录获取 ch1 凭证
	res = post("account.password_login", `{"account":"ZhaoYun01","password":"secret123"}`, "")
	if res.Code != http.StatusOK {
		t.Fatalf("password_login = %d %s", res.Code, res.Body)
	}
	if err := json.Unmarshal(res.Body.Bytes(), &authEnv); err != nil || !strings.HasPrefix(authEnv.Data.Credential, "ch1.") {
		t.Fatalf("decode login response: %s err=%v", res.Body, err)
	}

	// 6. 使用签发的 ch1 凭证无缝走既有创角 -> 选角 -> 拿 Bearer 角色令牌 -> 调受鉴权 account.status
	createBody, _ := json.Marshal(map[string]any{
		"credential":       authEnv.Data.Credential,
		"origin_server_id": int64(1001),
		"nickname":         "常山赵子龙",
		"request_id":       "reg-create-role-1",
	})
	res = post("account.role.create", string(createBody), "")
	if res.Code != http.StatusOK {
		t.Fatalf("role.create with issued credential = %d %s", res.Code, res.Body)
	}

	selectBody, _ := json.Marshal(map[string]any{
		"credential":       authEnv.Data.Credential,
		"origin_server_id": int64(1001),
	})
	res = post("account.role.select", string(selectBody), "")
	var selEnv struct {
		Data SelectedRole `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &selEnv); err != nil || res.Code != http.StatusOK || !IsRoleToken(selEnv.Data.Token) {
		t.Fatalf("role.select = %d %s err=%v", res.Code, res.Body, err)
	}

	res = post("account.status", `{}`, selEnv.Data.Token)
	if res.Code != http.StatusOK {
		t.Fatalf("account.status after password login = %d %s", res.Code, res.Body)
	}
}
