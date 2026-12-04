package arena

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var (
	ErrInvalid       = errors.New("校场请求无效")
	ErrLocked        = errors.New("校场条件尚未达成")
	ErrConflict      = errors.New("校场请求编号已使用或席位已变化")
	ErrNotFound      = errors.New("校场席位或记录不存在")
	ErrAttempts      = errors.New("今日演武挑战次数已用完")
	ErrRefresh       = errors.New("候选刷新冷却中")
	ErrSparForbidden = errors.New("仅能和同服好友切磋")
)

type Command struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	Target    int64  `json:"target_role_id,string,omitempty"`
}

type Seat struct {
	model.Role
	ID          int64 `json:"-"`
	Rank        int   `json:"rank"`
	Best        int   `json:"best_rank"`
	Revision    int64 `json:"revision,string"`
	Day         int   `json:"-"`
	Used        int   `json:"-"`
	NextRefresh int64 `json:"-"`
}

type Ladder struct {
	Tail      int
	StartedMS int64
}

type Result struct {
	Seat          *Seat                `json:"seat,omitempty"`
	Candidates    []Seat               `json:"candidates,omitempty"`
	Remaining     int                  `json:"remaining_attempts"`
	RefreshAt     *time.Time           `json:"next_refresh_at,omitempty"`
	HistoryGold   int64                `json:"history_gold,omitempty"`
	Practice      bool                 `json:"practice,omitempty"`
	SparRequestID string               `json:"spar_request_id,omitempty"`
	Stale         bool                 `json:"stale,omitempty"`
	Replay        *battle.BattleReplay `json:"replay,omitempty"`
	Presentation  *battle.Presentation `json:"presentation,omitempty"`
}

type RewardRow struct {
	Role model.Role `json:"role"`
	Rank int        `json:"rank"`
	Gold int64      `json:"gold"`
}

type DayRow struct {
	Day     int
	Rewards []RewardRow
}

type TeamSnapshots interface {
	Capture(context.Context, model.Role, formation.Mode) (formation.Snapshot, error)
	Defense(context.Context, model.Role, formation.Mode) (formation.Snapshot, error)
}

type AccountProgress interface {
	Progress(context.Context, model.Role) (account.State, error)
}

type AssetLedger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}

type Mailbox interface {
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
}

type IDGenerator interface{ Next() (int64, error) }

type Repository interface {
	Within(context.Context, func(context.Context) error) error
	LockRole(context.Context, model.Role) error
	LockLadder(context.Context, int64, int64) (Ladder, bool, error)
	SetTail(context.Context, int64, int) error
	FindSeat(context.Context, int64, int64) (Seat, bool, error)
	InsertSeat(context.Context, Seat) error
	SaveSeat(context.Context, Seat) error
	SwapSeats(context.Context, Seat, Seat) error
	SeatsByRank(context.Context, int64, []int) ([]Seat, error)
	TopSeats(context.Context, int64, int) ([]Seat, error)
	FindReceipt(context.Context, model.Role, string) ([32]byte, Result, bool, error)
	SaveReceipt(context.Context, model.Role, string, [32]byte, Result) error
	LatestDay(context.Context, int64) (int, error)
	SaveDay(context.Context, int64, DayRow) error
	PendingDays(context.Context, int64, int) ([]DayRow, error)
	MarkDelivered(context.Context, int64, int) error
}
