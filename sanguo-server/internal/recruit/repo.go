package recruit

import (
	"context"

	"sanguo-server/internal/model"
)

type Repo interface {
	Transact(ctx context.Context, role model.Role, run func(context.Context, int) error) error
	FindReceipt(ctx context.Context, role model.Role, scope requestScope, requestID string) (Receipt, bool, error)
	FindTutorialReceipt(ctx context.Context, role model.Role, hall HallID, tutorial string) (Receipt, bool, error)
	SaveReceipt(ctx context.Context, role model.Role, receipt Receipt) error
	LoadHall(ctx context.Context, role model.Role, hall HallID) (HallState, error)
	SaveHall(ctx context.Context, role model.Role, hall HallID, state HallState, first bool) error
	FindOwned(ctx context.Context, role model.Role, generalIDs []int) (map[int]OwnedGeneral, error)
	InsertGenerals(ctx context.Context, role model.Role, generals []OwnedGeneral) error
	UpdateStars(ctx context.Context, role model.Role, generalID, previous, target int) error
}
