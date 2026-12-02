package pve

import (
	"context"
	"encoding/json"
	"fmt"

	"sanguo-server/internal/model"
)

type StateStore interface {
	Get(context.Context, model.Role, string, string) ([]byte, error)
	Put(context.Context, model.Role, string, string, []byte) error
}

type Receipt struct {
	Mode        string
	Fingerprint [32]byte
	Result      Result
}

type Repository interface {
	StateStore
	Transact(context.Context, model.Role, func(context.Context) error) error
	FindReceipt(context.Context, model.Role, string) (Receipt, bool, error)
	SaveReceipt(context.Context, model.Role, string, Receipt) error
}

func LoadState[T any](ctx context.Context, store StateStore, role model.Role, mode, key string) (value T, found bool, err error) {
	raw, err := store.Get(ctx, role, mode, key)
	if err != nil || len(raw) == 0 {
		return value, false, err
	}
	if err = json.Unmarshal(raw, &value); err != nil {
		return value, false, fmt.Errorf("load %s state: %w", mode, err)
	}
	return value, true, nil
}

func SaveState[T any](ctx context.Context, store StateStore, role model.Role, mode, key string, value T) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s state: %w", mode, err)
	}
	return store.Put(ctx, role, mode, key, raw)
}
