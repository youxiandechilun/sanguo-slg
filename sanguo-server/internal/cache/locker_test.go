package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisLeaseDoesNotReleaseSuccessor(t *testing.T) {
	addr := os.Getenv("SANGUO_LOCK_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set an isolated Redis fixture address")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	key := "sanguo:test:lease:" + hex.EncodeToString(suffix[:])
	locker := NewRedisLocker(client)
	old, ok, err := locker.Acquire(ctx, key, 3*time.Second)
	if err != nil || !ok {
		t.Fatalf("first lease: %v %v", ok, err)
	}
	if ttl, err := client.TTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 3*time.Second {
		t.Fatalf("lease expiry: %v %v", ttl, err)
	}
	if _, ok, err := locker.Acquire(ctx, key, time.Second); err != nil || ok {
		t.Fatalf("contended lease: %v %v", ok, err)
	}
	if err := client.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	next, ok, err := locker.Acquire(ctx, key, 3*time.Second)
	if err != nil || !ok {
		t.Fatalf("successor lease: %v %v", ok, err)
	}
	if err := old(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := locker.Acquire(ctx, key, time.Second); err != nil || ok {
		t.Fatalf("old owner released successor: %v %v", ok, err)
	}
	if err := next(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := client.Exists(ctx, key).Result(); err != nil || n != 0 {
		t.Fatalf("lease was not released: %d %v", n, err)
	}
}
