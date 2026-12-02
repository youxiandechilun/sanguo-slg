package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/pkg/gamehttp"
)

func channelCredential(t *testing.T, claims channelClaims, key []byte) string {
	t.Helper()
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	token := "ch1." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, key)
	if _, err := mac.Write([]byte(token)); err != nil {
		t.Fatal(err)
	}
	return token + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestSignedIdentityProvider(t *testing.T) {
	now := time.Date(2026, 12, 2, 4, 0, 0, 0, time.UTC)
	key := []byte(strings.Repeat("a", 32))
	provider, err := NewSignedIdentityProvider(key, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, issuer string
		qualified    bool
		expires      time.Time
		key          []byte
		want         error
	}{
		{"trusted issuer", "publisher", true, now.Add(time.Hour), key, nil},
		{"ineligible", "publisher", false, now.Add(time.Hour), key, ErrQualification},
		{"expired", "publisher", true, now, key, ErrUnauthorized},
		{"untrusted", "publisher", true, now.Add(time.Hour), []byte(strings.Repeat("b", 32)), ErrUnauthorized},
		{"missing issuer", "", true, now.Add(time.Hour), key, ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := channelCredential(t, channelClaims{Issuer: tc.issuer, Subject: "same_subject", ExpiresAt: tc.expires.Unix(), Qualified: tc.qualified}, tc.key)
			identity, err := provider.Verify(context.Background(), token)
			if !errors.Is(err, tc.want) {
				t.Fatalf("verify = %v; want %v", err, tc.want)
			}
			if err == nil && (identity.AccountID == "" || identity.AccountID == "same_subject" || !identity.ExpiresAt.Equal(tc.expires)) {
				t.Fatalf("identity = %+v", identity)
			}
		})
	}
}

func TestAuthenticatedAccountRoutes(t *testing.T) {
	s, _, _, _ := fixture(t)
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
	request := func(path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/game/v1/"+path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, r)
		return result
	}
	if out := request("account.status", "{}", ""); out.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous HTTP code = %d", out.Code)
	}
	out := request("account.role.select", `{"credential":"fixture-account","origin_server_id":1001}`, "")
	var selection struct {
		Data SelectedRole `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &selection); err != nil || out.Code != http.StatusOK || !IsRoleToken(selection.Data.Token) {
		t.Fatalf("select response = %d %s, err %v", out.Code, out.Body, err)
	}
	if out := request("account.stamina.meal", `{"request_id":"http-lunch","meal":1,"role_id":777}`, selection.Data.Token); out.Code != http.StatusBadRequest {
		t.Fatalf("unexpected cross-role field HTTP code = %d", out.Code)
	}
	if out := request("account.stamina.meal", `{"request_id":"http-lunch","meal":1}`, selection.Data.Token); out.Code != http.StatusOK {
		t.Fatalf("meal HTTP response = %d %s", out.Code, out.Body)
	}
	out = request("account.status", "{}", selection.Data.Token)
	var envelope struct {
		Data Status `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &envelope); err != nil || out.Code != http.StatusOK || envelope.Data.Stamina != 180 {
		t.Fatalf("status HTTP response = %d %s, err %v", out.Code, out.Body, err)
	}
}
