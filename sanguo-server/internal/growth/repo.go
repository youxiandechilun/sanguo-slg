package growth

import (
	"context"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type OperationRepo interface {
	Transact(ctx context.Context, role model.Role, fn func(context.Context, roleState) error) error
	LoadMeta(ctx context.Context, role model.Role) (growthMeta, error)
	SaveMeta(ctx context.Context, role model.Role, meta growthMeta, first bool) error
	LoadHeroes(ctx context.Context, role model.Role, first, second int) (hero, other *Hero, err error)
	LoadCollection(ctx context.Context, role model.Role, account *Account) error
	SaveAccount(ctx context.Context, role model.Role, account Account) error
	SaveHero(ctx context.Context, role model.Role, hero Hero) error
	LoadItems(ctx context.Context, role model.Role, request OperationRequest) (map[string]PhysicalItem, error)
	ListBag(ctx context.Context, role model.Role, afterID int64, limit int) (GrowthItemPage, error)
	SaveItems(ctx context.Context, role model.Role, items map[string]PhysicalItem, loaded map[string]bool, ids GrowthIDGenerator) error
	FindReceipt(ctx context.Context, role model.Role, key string) (growthReceipt, bool, error)
	SaveReceipt(ctx context.Context, role model.Role, key string, receipt growthReceipt) error
	RecordSpend(ctx context.Context, role model.Role, spendID int64, generalID int, amounts []inventory.Delta) error
	Refundable(ctx context.Context, role model.Role, generalID int) ([]inventory.Delta, error)
	CloseSpends(ctx context.Context, role model.Role, generalID int, resetID int64) error
	TransferSpends(ctx context.Context, role model.Role, source, target int) error
}

type GrowthLedger interface {
	ApplyWithReason(ctx context.Context, role model.Role, requestID, reason string, deltas []inventory.Delta) error
	RecordGeneralStars(ctx context.Context, role model.Role, requestID string, generalID, delta, after int) error
	List(ctx context.Context, role model.Role, afterID int64) (inventory.Bag, error)
}

type GrowthIDGenerator interface{ Next() (int64, error) }

type GrowthInvalidator interface {
	MarkGrowthDirty(context.Context, model.Role) error
}
