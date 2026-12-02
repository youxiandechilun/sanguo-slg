package pve

import (
	"context"
	"sanguo-server/internal/model"
)

// HighestTowerFloor returns the durable high-water mark without advancing the daily sweep clock.
func (r *MySQLRepo) HighestTowerFloor(ctx context.Context, role model.Role) (int, error) {
	state, found, err := LoadState[towerProgress](ctx, r, role, towerMode, "progress")
	if err != nil || !found {
		return 0, err
	}
	if state.Highest < 0 {
		return 0, ErrConflict
	}
	return state.Highest, nil
}
