package account

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pbkdf2Iterations = 60000
	pbkdf2SaltBytes  = 16
	pbkdf2KeyBytes   = 32
	passwordIssuer   = "pwd"
	passwordTTL      = 24 * time.Hour
)

var (
	ErrAccountExists      = errors.New("账号已被注册")
	ErrInvalidCredentials = errors.New("账号或密码错误")

	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{4,20}$`)
)

// PasswordAccount represents a registered username/password credential record.
type PasswordAccount struct {
	Username     string
	AccountID    string
	PasswordHash string
	CreatedAt    time.Time
}

// PasswordStore persists username/password credentials independently from channel providers.
type PasswordStore interface {
	CreatePasswordAccount(ctx context.Context, record PasswordAccount) error
	FindPasswordAccount(ctx context.Context, username string) (PasswordAccount, error)
}

// CredentialIssuer issues a verified ch1 credential compatible with SignedIdentityProvider.
type CredentialIssuer interface {
	Issue(issuer, subject string, ttl time.Duration) (string, time.Time, error)
}

// PasswordAuthResult is returned by account.register and account.password_login.
type PasswordAuthResult struct {
	Account    string     `json:"account"`
	Credential string     `json:"credential"`
	ExpiresAt  time.Time  `json:"expires_at"`
	Servers    []Server   `json:"servers"`
	Roles      []RoleCard `json:"roles"`
}

// ServersResult is returned by the public account.servers route.
type ServersResult struct {
	Servers []Server `json:"servers"`
}

// WithPasswordAuth enables username/password registration and login backed by store and issuer.
func (s *Service) WithPasswordAuth(store PasswordStore, issuer CredentialIssuer) *Service {
	s.passwords = store
	s.issuer = issuer
	return s
}

// ListServers returns the public server catalog before sign-in.
func (s *Service) ListServers(ctx context.Context) (ServersResult, error) {
	servers, err := s.repo.Servers(ctx)
	if err != nil {
		return ServersResult{}, err
	}
	return ServersResult{Servers: servers}, nil
}

// RegisterPassword registers a new username/password account, issues a ch1 credential,
// and returns the current server list and role cards.
func (s *Service) RegisterPassword(ctx context.Context, username, password string) (PasswordAuthResult, error) {
	if s.passwords == nil || s.issuer == nil {
		return PasswordAuthResult{}, ErrUnavailable
	}
	clean, err := validateUsername(username)
	if err != nil {
		return PasswordAuthResult{}, err
	}
	if !validPassword(password) {
		return PasswordAuthResult{}, ErrInvalid
	}
	hash, err := HashPassword(password)
	if err != nil {
		return PasswordAuthResult{}, err
	}
	accountID := deriveAccountID(passwordIssuer, clean)
	record := PasswordAccount{
		Username:     clean,
		AccountID:    accountID,
		PasswordHash: hash,
		CreatedAt:    s.now().UTC(),
	}
	if err := s.passwords.CreatePasswordAccount(ctx, record); err != nil {
		return PasswordAuthResult{}, err
	}
	return s.completePasswordAuth(ctx, clean, accountID)
}

// LoginPassword authenticates an existing username/password account, issues a ch1 credential,
// and returns the current server list and role cards.
func (s *Service) LoginPassword(ctx context.Context, username, password string) (PasswordAuthResult, error) {
	if s.passwords == nil || s.issuer == nil {
		return PasswordAuthResult{}, ErrUnavailable
	}
	clean, err := validateUsername(username)
	if err != nil {
		return PasswordAuthResult{}, ErrInvalidCredentials
	}
	if password == "" || len(password) > 64 {
		return PasswordAuthResult{}, ErrInvalidCredentials
	}
	record, err := s.passwords.FindPasswordAccount(ctx, clean)
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidCredentials) {
			return PasswordAuthResult{}, ErrInvalidCredentials
		}
		return PasswordAuthResult{}, err
	}
	if !VerifyPassword(password, record.PasswordHash) {
		return PasswordAuthResult{}, ErrInvalidCredentials
	}
	return s.completePasswordAuth(ctx, clean, record.AccountID)
}

func (s *Service) completePasswordAuth(ctx context.Context, username, accountID string) (PasswordAuthResult, error) {
	credential, expiresAt, err := s.issuer.Issue(passwordIssuer, username, passwordTTL)
	if err != nil {
		return PasswordAuthResult{}, err
	}
	servers, err := s.repo.Servers(ctx)
	if err != nil {
		return PasswordAuthResult{}, err
	}
	roles, err := s.repo.Roles(ctx, accountID)
	if err != nil {
		return PasswordAuthResult{}, err
	}
	if s.restorer != nil {
		archived, err := s.restorer.ArchivedRoleCards(ctx, accountID)
		if err != nil {
			return PasswordAuthResult{}, err
		}
		roles = append(roles, archived...)
	}
	return PasswordAuthResult{
		Account:    username,
		Credential: credential,
		ExpiresAt:  expiresAt,
		Servers:    servers,
		Roles:      roles,
	}, nil
}

func validateUsername(raw string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if !usernamePattern.MatchString(clean) {
		return "", ErrInvalid
	}
	return clean, nil
}

func validPassword(password string) bool {
	n := len(password)
	return n >= 6 && n <= 24 && !strings.ContainsRune(password, 0)
}

func deriveAccountID(issuer, subject string) string {
	sum := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// HashPassword hashes a plaintext password with a random 16-byte salt using PBKDF2-HMAC-SHA256.
func HashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(password), salt, pbkdf2Iterations, pbkdf2KeyBytes)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		pbkdf2Iterations,
		base64.RawURLEncoding.EncodeToString(salt),
		base64.RawURLEncoding.EncodeToString(dk)), nil
}

// VerifyPassword verifies a plaintext password against a PBKDF2-HMAC-SHA256 encoded hash in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 || iter > 500000 {
		return false
	}
	salt, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil || len(salt) < 8 {
		return false
	}
	expected, err := base64.RawURLEncoding.Strict().DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual := pbkdf2SHA256([]byte(password), salt, iter, len(expected))
	return hmac.Equal(actual, expected)
}

// pbkdf2SHA256 implements RFC 2898 PBKDF2 with HMAC-SHA256 using Go standard library only.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	out := make([]byte, 0, numBlocks*hashLen)
	var blockBuf [4]byte

	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(blockBuf[:], uint32(block))
		mac.Write(blockBuf[:])
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)

		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// MemoryPasswordStore is a thread-safe in-memory PasswordStore for tests and local dev servers.
type MemoryPasswordStore struct {
	mu      sync.RWMutex
	records map[string]PasswordAccount
}

func NewMemoryPasswordStore() *MemoryPasswordStore {
	return &MemoryPasswordStore{records: make(map[string]PasswordAccount)}
}

func (m *MemoryPasswordStore) CreatePasswordAccount(_ context.Context, record PasswordAccount) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.records[record.Username]; exists {
		return ErrAccountExists
	}
	m.records[record.Username] = record
	return nil
}

func (m *MemoryPasswordStore) FindPasswordAccount(_ context.Context, username string) (PasswordAccount, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.records[username]
	if !ok {
		return PasswordAccount{}, ErrInvalidCredentials
	}
	return rec, nil
}
