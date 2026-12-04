package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"sanguo-server/internal/pkg/clock"
)

type Identity struct {
	AccountID string
	ExpiresAt time.Time
}

// IdentityProvider verifies a channel's eligibility decision before exposing the account identity.
type IdentityProvider interface {
	Verify(context.Context, string) (Identity, error)
}

type SignedIdentityProvider struct {
	key []byte
	now func() time.Time
}

type channelClaims struct {
	Issuer    string `json:"iss"`
	Subject   string `json:"sub"`
	ExpiresAt int64  `json:"exp"`
	Qualified bool   `json:"eligible"`
}

// NewSignedIdentityProvider accepts ch1.<base64url payload>.<base64url HMAC-SHA256>.
// The trusted channel signs the ASCII "ch1.<payload>" with a protected shared key.
func NewSignedIdentityProvider(key []byte, now func() time.Time) (*SignedIdentityProvider, error) {
	if len(key) < 32 {
		return nil, fmt.Errorf("game channel signing key must contain at least 32 bytes")
	}
	if now == nil {
		now = clock.Now
	}
	return &SignedIdentityProvider{key: append([]byte(nil), key...), now: now}, nil
}

func (p *SignedIdentityProvider) Verify(ctx context.Context, raw string) (Identity, error) {
	if err := ctx.Err(); err != nil {
		return Identity{}, err
	}
	if len(raw) > 2048 {
		return Identity{}, ErrUnauthorized
	}
	version, rest, hasVersion := strings.Cut(raw, ".")
	payload, signature, hasSignature := strings.Cut(rest, ".")
	if !hasVersion || !hasSignature || version != "ch1" {
		return Identity{}, ErrUnauthorized
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	if err != nil || len(sig) != sha256.Size {
		return Identity{}, ErrUnauthorized
	}
	mac := hmac.New(sha256.New, p.key)
	_, err = mac.Write([]byte(raw[:len(version)+1+len(payload)]))
	if err != nil {
		return Identity{}, err
	}
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return Identity{}, ErrUnauthorized
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(payload)
	if err != nil {
		return Identity{}, ErrUnauthorized
	}
	var claims channelClaims
	if err := json.Unmarshal(data, &claims); err != nil {
		return Identity{}, ErrUnauthorized
	}
	expiresAt := time.Unix(claims.ExpiresAt, 0).UTC()
	if !validChannelID(claims.Issuer) || !validChannelID(claims.Subject) ||
		!expiresAt.After(p.now()) || expiresAt.Year() > 9999 {
		return Identity{}, ErrUnauthorized
	}
	if !claims.Qualified {
		return Identity{}, ErrQualification
	}
	sum := sha256.Sum256([]byte(claims.Issuer + "\x00" + claims.Subject))
	return Identity{AccountID: base64.RawURLEncoding.EncodeToString(sum[:]), ExpiresAt: expiresAt}, nil
}

// Issue signs a ch1.<base64url payload>.<base64url HMAC-SHA256> credential accepted by Verify.
func (p *SignedIdentityProvider) Issue(issuer, subject string, ttl time.Duration) (string, time.Time, error) {
	if !validChannelID(issuer) || !validChannelID(subject) || ttl <= 0 {
		return "", time.Time{}, ErrInvalid
	}
	expiresAt := p.now().UTC().Add(ttl).Truncate(time.Second)
	claims := channelClaims{
		Issuer:    issuer,
		Subject:   subject,
		ExpiresAt: expiresAt.Unix(),
		Qualified: true,
	}
	data, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, err
	}
	headerAndPayload := "ch1." + base64.RawURLEncoding.EncodeToString(data)
	mac := hmac.New(sha256.New, p.key)
	if _, err := mac.Write([]byte(headerAndPayload)); err != nil {
		return "", time.Time{}, err
	}
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return headerAndPayload + "." + sig, expiresAt, nil
}

func validChannelID(value string) bool {
	return value != "" && len(value) <= 128 && strings.TrimSpace(value) == value && !strings.ContainsRune(value, 0)
}
