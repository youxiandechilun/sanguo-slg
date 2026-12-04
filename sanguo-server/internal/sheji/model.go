package sheji

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamedata"
)

var (
	ErrInvalid  = errors.New("社稷请求无效")
	ErrLocked   = errors.New("尚未开放社稷")
	ErrConflict = errors.New("社稷请求或城池状态发生变化")
	ErrShield   = errors.New("城池处于免战保护期")
	ErrOrders   = errors.New("军令不足")
	ErrNotFound = errors.New("没有可用的城池或记录")
)

type Command struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	City      int    `json:"city_id,omitempty"`
	Version   *int64 `json:"version,string,omitempty"`
	Week      int    `json:"week,omitempty"`
}

type City struct {
	ID                                  int
	Tier                                string
	Owner                               model.Role
	Version                             int64
	Occupied, Shield, Fatigue, LastPaid time.Time
	ResourceRemainder                   [4]int64
	ScoreRemainder                      int64
	ScoreRate                           int64
	Defense                             *formation.Snapshot
	DefensePower                        int64
}

type CityView struct {
	ID              int               `json:"city_id"`
	Name            string            `json:"name"`
	Tier            string            `json:"tier"`
	Owner           *model.Role       `json:"owner,omitempty"`
	Version         int64             `json:"version,string"`
	DefensePower    int64             `json:"defense_power"`
	ShieldUntil     *time.Time        `json:"shield_until,omitempty"`
	FatigueAt       *time.Time        `json:"fatigue_at,omitempty"`
	FatigueStacks   int64             `json:"fatigue_stacks"`
	CopperPerHour   int64             `json:"copper_per_hour"`
	MaterialPerHour int64             `json:"material_each_per_hour"`
	ScorePerHour    int64             `json:"score_per_hour"`
	Rare            []inventory.Delta `json:"rare_per_cycle"`
}

type Orders struct {
	id               int64
	Quantity         int64 `json:"quantity"`
	ResumeAt         int64 `json:"resume_at_seconds"`
	FreeNormalUsed   bool  `json:"free_normal_used"`
	TutorialFinished bool  `json:"tutorial_finished"`
}

type Standing struct {
	Role    model.Role `json:"role"`
	Rank    int        `json:"rank"`
	Score   int64      `json:"score"`
	Reached int64      `json:"reached_seconds"`
}

type Result struct {
	Week        int                  `json:"week"`
	Cities      []CityView           `json:"cities,omitempty"`
	Rankings    []Standing           `json:"rankings,omitempty"`
	Mine        *Standing            `json:"mine,omitempty"`
	City        *CityView            `json:"city,omitempty"`
	Orders      *Orders              `json:"orders,omitempty"`
	OrderCap    int64                `json:"order_cap,omitempty"`
	OrdersSpent int64                `json:"orders_spent,omitempty"`
	Outcome     string               `json:"outcome,omitempty"`
	Rewards     []inventory.Delta    `json:"rewards,omitempty"`
	Replay      *battle.BattleReplay `json:"replay,omitempty"`
}

type MonthlyWindow struct{ From, Until time.Time }

type MonthlyBonus func(context.Context, model.Role, time.Time, time.Time) ([]MonthlyWindow, error)

type Locker interface {
	Acquire(context.Context, string, time.Duration) (func(context.Context) error, bool, error)
}
type Teams interface {
	Capture(context.Context, model.Role, formation.Mode) (formation.Snapshot, error)
}
type Accounts interface {
	Progress(context.Context, model.Role) (account.State, error)
	RecordTutorialCity(context.Context, model.Role, string) (account.MutationResult, error)
}
type Servers interface {
	Server(context.Context, int64) (account.Server, error)
}
type Ledger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}
type Mailbox interface {
	Enqueue(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
}
type CatalogSource func() (gamedata.BattleTables, map[int]gamedata.GeneralCfg)

type IDGenerator interface{ Next() (int64, error) }

type cityRule struct {
	Tier                           string
	ID, Score                      int
	Name                           string
	Ratio                          float64
	Copper, Material               int64
	Shield, Fatigue                time.Duration
	DefStep, DefCap, DRStep, DRCap float64
	Rare                           []inventory.Delta
}
