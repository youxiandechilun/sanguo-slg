package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

var releaseOwnedKey = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
end
return 0`)

type RedisLocker struct{ client *redis.Client }

func NewRedisLocker(client *redis.Client) *RedisLocker { return &RedisLocker{client: client} }

// Acquire takes an exclusive lease. Release never deletes a successor's lease.
func (l *RedisLocker) Acquire(ctx context.Context, key string, ttl time.Duration) (func(context.Context) error, bool, error) {
	if len(key) == 0 || ttl <= 0 {
		return nil, false, errors.New("invalid Redis lease")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, false, err
	}
	token := hex.EncodeToString(random[:])
	seconds := int64(1 + (ttl-1)/time.Second)
	if err := l.client.Do(ctx, "SET", key, token, "NX", "EX", seconds).Err(); err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func(ctx context.Context) error {
		return releaseOwnedKey.Run(ctx, l.client, []string{key}, token).Err()
	}, true, nil
}
