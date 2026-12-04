package imperial

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var (
	ErrInvalid    = errors.New("皇城或军团参数无效")
	ErrLocked     = errors.New("当前尚未满足军团、时间或活动条件")
	ErrPermission = errors.New("该操作需要军团职务或参赛资格")
	ErrConflict   = errors.New("当前状态已改变或请求编号已被使用")
	ErrNotFound   = errors.New("军团或赛事记录不存在")
)

const (
	memberRole = 1
	deputyRole = 2
	leaderRole = 3
)

type Command struct {
	Action    string  `json:"action"`
	RequestID string  `json:"request_id,omitempty"`
	Legion    int64   `json:"legion_id,string,omitempty"`
	Target    int64   `json:"target_role_id,string,omitempty"`
	Amount    int64   `json:"amount,omitempty"`
	Key       string  `json:"key,omitempty"`
	Name      string  `json:"name,omitempty"`
	Text      string  `json:"text,omitempty"`
	Index     int     `json:"index,omitempty"`
	Open      bool    `json:"open,omitempty"`
	Buyout    bool    `json:"buyout,omitempty"`
	Members   []int64 `json:"members,omitempty"`
}

type Result struct {
	Data         json.RawMessage      `json:"data,omitempty"`
	Replay       *battle.BattleReplay `json:"replay,omitempty"`
	Presentation *battle.Presentation `json:"presentation,omitempty"`
}

func resultData[T any](value T) (Result, error) {
	data, err := json.Marshal(value)
	return Result{Data: data}, err
}

type Legion struct {
	ID       int64  `json:"legion_id,string"`
	ServerID int64  `json:"server_id"`
	Name     string `json:"name"`
	Leader   int64  `json:"leader_id,string"`
	Capacity int    `json:"capacity"`
	Power    int64  `json:"power"`
}

type Member struct {
	model.Role
	Nickname     string    `json:"nickname,omitempty"`
	Office       int       `json:"office"`
	AccountLevel int       `json:"level"`
	Power        int64     `json:"power"`
	Joined       time.Time `json:"joined"`
	Active       time.Time `json:"last_login_at"`
}

type LegionApplication struct {
	ServerID       int64  `json:"server_id"`
	OriginServerID int64  `json:"origin_server_id"`
	RoleID         int64  `json:"role_id,string"`
	Nickname       string `json:"nickname"`
	Level          int    `json:"level"`
	Power          int64  `json:"power"`
}

type AccountProgress interface {
	Progress(context.Context, model.Role) (account.State, error)
	SetLegion(ctx context.Context, role model.Role, previousID, nextID int64) error
}

type TeamSnapshots interface {
	Capture(context.Context, model.Role, formation.Mode) (formation.Snapshot, error)
}
type Ledger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}
type Mailbox interface {
	Enqueue(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueuePurchase(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueueSocial(context.Context, model.Role, string, string, []inventory.Delta) error
}
type IDGenerator interface{ Next() (int64, error) }

type Repository interface {
	Within(context.Context, func(context.Context) error) error
	Lock(context.Context, int64, string) error
	Role(context.Context, int64, int64) (model.Role, error)
	Merged(context.Context, int64) (bool, error)
	Get(context.Context, int64, int64, string) ([]byte, error)
	Put(context.Context, int64, int64, string, []byte) error
	Drop(context.Context, int64, int64, string) error
	Receipt(context.Context, model.Role, string) ([32]byte, Result, bool, error)
	SaveReceipt(context.Context, model.Role, string, [32]byte, Result) error
	SaveBattleReport(context.Context, string, BattleReport) error
	RecentBattleReports(context.Context, model.Role, time.Time, int) ([]BattleReportSummary, error)
	RecentBattleReport(context.Context, model.Role, int64, time.Time, int) (BattleReport, error)
	Legion(context.Context, int64, int64) (Legion, error)
	Legions(context.Context, int64, int64, int) ([]Legion, error)
	Members(context.Context, Legion, int) ([]Member, error)
	Applications(ctx context.Context, legion Legion, officerRoleID, after int64, limit int) ([]LegionApplication, error)
	PendingApplicationCount(ctx context.Context, server, legion, officer int64) (int, error)
	CreateLegion(context.Context, Legion) error
	UpdateLegion(context.Context, Legion) error
	AddMember(context.Context, Legion, model.Role, int, time.Time) error
	SetOffice(context.Context, Legion, int64, int) error
	DropMember(context.Context, Legion, int64) error
	DropLegion(context.Context, Legion) error
}
