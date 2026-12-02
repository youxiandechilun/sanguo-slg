package inventory

import (
	"context"
	"time"
)

type Repository interface {
	Within(ctx context.Context, fn func(context.Context) error) error
	LockWallet(ctx context.Context, role Role) (Wallet, error)
	FindReceipt(ctx context.Context, role Role, requestID string) ([32]byte, bool, error)
	Stacks(ctx context.Context, role Role, assets []string) ([]Balance, error)
	ListOverflow(ctx context.Context, role Role, now time.Time, afterID int64, limit int) ([]Parcel, error)
	Overflow(ctx context.Context, role Role, now time.Time, parcelID int64) (Parcel, error)
	Store(ctx context.Context, role Role, receipt Receipt, change Mutation) error
}

type IDGenerator interface {
	Next() (int64, error)
}
