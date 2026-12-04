package account

import (
	"context"
	"time"

	"sanguo-server/internal/model"
)

type commandReceipt struct {
	ID          int64
	Fingerprint [32]byte
	Result      MutationResult
	RenamedRole *RoleCard
	AvatarRole  *RoleCard
	Appearance  *AppearanceSelection
}

type Repository interface {
	Within(context.Context, func(context.Context) error) error
	Servers(context.Context) ([]Server, error)
	Server(context.Context, int64) (Server, error)
	Roles(context.Context, string) ([]RoleCard, error)
	Role(context.Context, string, int64) (RoleCard, string, error)
	CreateRole(context.Context, string, string, State) error
	PutSession(context.Context, Session) error
	SessionRole(context.Context, [32]byte, time.Time) (model.Role, error)
	State(context.Context, model.Role) (State, error)
	LockState(context.Context, model.Role) (State, error)
	SaveState(context.Context, State) error
	Command(context.Context, model.Role, string) (commandReceipt, bool, error)
	PutCommand(context.Context, model.Role, string, commandReceipt) error
}
