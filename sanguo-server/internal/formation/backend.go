package formation

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/config"
)

// Backend only opens pooled connections on the first saved-match request.
type Backend struct {
	DB          *sql.DB
	Sessions    *redis.Client
	ServerID    int32
	roleSession func(context.Context, string) (model.Role, bool, error)
	snapshots   *Service
}

// WithSnapshots selects the canonical deployment path for authenticated game role sessions.
func (b *Backend) WithSnapshots(service *Service) *Backend {
	b.snapshots = service
	return b
}

func Open(cfg *config.Config) (*Backend, error) {
	db, err := sql.Open("mysql", cfg.MySQLDSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(4 * time.Minute)
	sessions := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr, Password: cfg.RedisPass, DB: cfg.RedisDB,
		DialTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second,
		PoolSize: 12, MaxIdleConns: 4, ConnMaxLifetime: 4 * time.Minute,
	})
	return &Backend{DB: db, Sessions: sessions, ServerID: cfg.ServerID}, nil
}

func (b *Backend) Close() error { return errors.Join(b.DB.Close(), b.Sessions.Close()) }

// WithRoleSession installs the game account session lookup at startup.
func (b *Backend) WithRoleSession(lookup func(context.Context, string) (model.Role, bool, error)) *Backend {
	b.roleSession = lookup
	return b
}

// SessionKey is shared with the login service. Redis holds the authenticated role ID and its login TTL.
func SessionKey(serverID int32, token string) string {
	digest := sha256.Sum256([]byte(token))
	return fmt.Sprintf("sg:%d:session:%s", serverID, hex.EncodeToString(digest[:]))
}

func (b *Backend) ReadMatch(ctx context.Context, token string, opponent int64, mode string) ([2]Team, error) {
	var empty [2]Team
	if b.roleSession != nil {
		role, handled, err := b.roleSession(ctx, token)
		if handled {
			if err != nil {
				return empty, err
			}
			if opponent == role.RoleID {
				return empty, ErrNotFound
			}
			if b.snapshots != nil {
				return b.snapshots.match(ctx, role, opponent, Mode(mode))
			}
			return readMatch(ctx, b.DB, int32(role.ServerID), role.RoleID, opponent, mode)
		}
	}
	raw, err := b.Sessions.Get(ctx, SessionKey(b.ServerID, token)).Result()
	if errors.Is(err, redis.Nil) {
		return empty, ErrSession
	}
	if err != nil {
		return empty, err
	}
	player, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || player <= 0 {
		return empty, ErrSession
	}
	if opponent == player {
		return empty, ErrNotFound
	}
	return readMatch(ctx, b.DB, b.ServerID, player, opponent, mode)
}
