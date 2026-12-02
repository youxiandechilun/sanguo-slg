package formation

import (
	"context"

	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
)

type Repository interface {
	Within(context.Context, func(context.Context) error) error
	LockSource(context.Context, model.Role) (SnapshotSource, error)
	RoleOnServer(context.Context, int64, int64) (model.Role, error)
	LoadGrowth(context.Context, model.Role, SnapshotSource) (roleState, error)
	Owned(context.Context, model.Role, int) ([]OwnedGeneral, error)
	Presets(context.Context, model.Role) ([]Preset, error)
	Preset(context.Context, model.Role, Mode) (Preset, error)
	PutPreset(context.Context, model.Role, Preset) error
	Defense(context.Context, model.Role, Mode) (defense, error)
	PutDefense(context.Context, model.Role, defense) error
	Command(context.Context, model.Role, string) (receipt, bool, error)
	PutCommand(context.Context, model.Role, string, receipt) error
	MarkGrowthDirty(context.Context, model.Role, int64) error
}

type StratagemReader interface {
	Stratagems(context.Context, model.Role, []int64) (map[int64]growth.PhysicalStratagem, error)
}

type IDGenerator interface {
	Next() (int64, error)
}
