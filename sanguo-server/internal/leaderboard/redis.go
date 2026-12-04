package leaderboard

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	cacheTTL    = 3 * time.Second
	cacheBudget = 80 * time.Millisecond
)

// Redis orders by the already determined ordinal. Exact score strings and tie
// ordering come from the authoritative source and never pass through float64.
type redisRanks struct{ client *redis.Client }

func (r redisRanks) read(ctx context.Context, key string) (Result, bool) {
	if r.client == nil {
		return Result{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, cacheBudget)
	defer cancel()
	data, err := r.client.ZRangeWithScores(ctx, key, 0, entryLimit).Result()
	if err != nil || len(data) == 0 || data[0].Score != 0 {
		return Result{}, false
	}
	var result Result
	header, ok := data[0].Member.(string)
	if !ok || json.Unmarshal([]byte(header), &result) != nil {
		return Result{}, false
	}
	result.Entries = make([]Entry, 0, len(data)-1)
	for i, row := range data[1:] {
		var next Entry
		value, ok := row.Member.(string)
		if !ok || row.Score != float64(i+1) || json.Unmarshal([]byte(value), &next) != nil || next.Rank != i+1 {
			return Result{}, false
		}
		result.Entries = append(result.Entries, next)
	}
	return result, true
}

func (r redisRanks) write(ctx context.Context, key string, board Result) {
	if r.client == nil {
		return
	}
	entries := board.Entries
	board.Entries, board.Mine = nil, nil
	header, err := json.Marshal(board)
	if err != nil {
		return
	}
	items := []redis.Z{{Score: 0, Member: string(header)}}
	for _, row := range entries {
		value, err := json.Marshal(row)
		if err != nil {
			return
		}
		items = append(items, redis.Z{Score: float64(row.Rank), Member: string(value)})
	}
	ctx, cancel := context.WithTimeout(ctx, cacheBudget)
	defer cancel()
	_, _ = r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, key)
		pipe.ZAdd(ctx, key, items...)
		pipe.Expire(ctx, key, cacheTTL)
		return nil
	})
}

func (r redisRanks) invalidate(ctx context.Context, keys ...string) {
	if r.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, cacheBudget)
	defer cancel()
	_ = r.client.Del(ctx, keys...).Err()
}
