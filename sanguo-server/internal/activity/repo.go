package activity

import (
	"context"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type roleWork func(context.Context, time.Time) error

type actionReceipt struct {
	Digest [32]byte
	Result ActionResult
}

type Repository interface {
	WithRole(context.Context, model.Role, roleWork) error
	LoadStates(context.Context, model.Role, []stateKey) (map[stateKey]playerState, error)
	SaveStates(context.Context, model.Role, map[stateKey]playerState, time.Time) error
	EventReceipt(context.Context, model.Role, string) ([32]byte, bool, error)
	SaveEventReceipt(context.Context, model.Role, string, [32]byte, time.Time) error
	ActionReceipt(context.Context, model.Role, string) (actionReceipt, bool, error)
	SaveActionReceipt(context.Context, model.Role, actionReceipt, time.Time) error
}

type AssetLedger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}

type IDGenerator interface {
	Next() (int64, error)
}
