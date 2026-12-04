package liveops

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var (
	ErrCommercialInvalid     = errors.New("商业化请求参数无效")
	ErrCommercialLocked      = errors.New("领取、购买或活动条件未达成")
	ErrCommercialConflict    = errors.New("订单或请求已使用")
	ErrPaymentSignature      = errors.New("支付通知签名无效")
	ErrPaymentDisabled       = errors.New("支付渠道通知暂未配置")
	ErrCommercialMaintenance = errors.New("区服处于维护切换中")
	ErrCommercialMissing     = errors.New("商业化记录不存在")
)

type CommercialIDGenerator interface{ Next() (int64, error) }
type CommercialAccounts interface {
	Progress(context.Context, model.Role) (account.State, error)
	UpdateVIP(context.Context, model.Role, string, int) (account.MutationResult, error)
}
type CommercialLedger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}
type CommercialRoster interface {
	GrantGenerals(context.Context, model.Role, string, int, int64) error
}
type CommercialMail interface {
	EnqueuePurchase(context.Context, model.Role, string, string, []inventory.Delta) error
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
}

type commercialProfile struct {
	PaidFen         int64
	FirstPaidMicros int64
	PointDebt       int64
	Debt            map[string]int64
}

type PaymentNotice struct {
	Event    string     `json:"event"`
	Channel  string     `json:"channel"`
	Order    string     `json:"order_id"`
	SKU      string     `json:"sku_id"`
	Role     model.Role `json:"role"`
	PaidFen  int64      `json:"paid_fen"`
	PaidAt   time.Time  `json:"paid_at"`
	IssuedAt time.Time  `json:"issued_at"`
	RefundAt *time.Time `json:"refund_at,omitempty"`
}

type paymentRow struct {
	Role                                                      model.Role
	Channel, Order, SKU                                       string
	PaidFen, Score                                            int64
	PaidMicros, PostedMicros, RefundMicros, RefundEventMicros int64
	Delivered, Repaid                                         []inventory.Delta
}

type orderFulfillment struct {
	Delivered []inventory.Delta `json:"delivered"`
	Repaid    []inventory.Delta `json:"debt_repaid,omitempty"`
}

type MonthlyWindow struct {
	Start   time.Time
	End     time.Time
	BonusBP int64
}

type CommercialCommand struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id,omitempty"`
	Key       string `json:"key,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Tier      int    `json:"tier,omitempty"`
	Day       int    `json:"day,omitempty"`
	Count     int64  `json:"count,omitempty"`
}

type CommercialResult struct {
	Data json.RawMessage `json:"data,omitempty"`
}

func commercialResult[T any](value T) (CommercialResult, error) {
	out, err := json.Marshal(value)
	return CommercialResult{Data: out}, err
}

type commercialMetric struct {
	Role           model.Role
	Source, Metric string
	Value          int64
	At             int64
	Absolute       bool
}

type rechargeRow struct {
	Role  model.Role `json:"role"`
	Score int64      `json:"score"`
	At    int64      `json:"reached_micros"`
	Rank  int        `json:"rank,omitempty"`
}

type rechargeWindow struct {
	Key        string
	Board      string
	Metric     string
	Server     int64
	Start, End time.Time
	Ready      time.Time
	Featured   []int
	Contest    int
}

type MergeWindow struct {
	ID     int64
	Opened time.Time
}

type CommercialRepository interface {
	Within(context.Context, func(context.Context) error) error
	LockRole(context.Context, model.Role) error
	CurrentRole(context.Context, int64, int64) (model.Role, error)
	Profile(context.Context, model.Role) (commercialProfile, error)
	SaveProfile(context.Context, model.Role, commercialProfile) error
	Order(context.Context, string, string) (paymentRow, bool, error)
	InsertOrder(context.Context, paymentRow) error
	RefundOrder(context.Context, paymentRow) error
	CardOrders(context.Context, model.Role) ([]paymentRow, error)
	PaidEntitlements(context.Context, model.Role, time.Time, time.Time) (map[string]bool, error)
	RecentPaidDays(context.Context, model.Role, time.Time, time.Time) (map[string]int64, error)
	FirstRechargeFollowups(context.Context, int64, int64, int) ([]model.Role, error)
	Bucket(context.Context, model.Role, string, string) (int64, error)
	PutBucket(context.Context, model.Role, string, string, int64) error
	Buckets(context.Context, model.Role, string) (map[string]int64, error)
	Receipt(context.Context, model.Role, string) ([32]byte, CommercialResult, bool, error)
	SaveReceipt(context.Context, model.Role, string, [32]byte, CommercialResult) error
	MergeWindows(context.Context, int64) ([]MergeWindow, error)
	InsertMergeWindow(context.Context, int64, MergeWindow) error
	ServerOpened(context.Context, int64) (time.Time, error)
	RecordMetric(context.Context, commercialMetric) error
	HasMetric(context.Context, int64, string, time.Time, time.Time) (bool, error)
	Ranking(context.Context, rechargeWindow, int, int) ([]rechargeRow, error)
	LockSettlement(context.Context, int64, string) (bool, error)
	FrozenRanking(context.Context, int64, string) ([]rechargeRow, bool, error)
	FreezeRanking(context.Context, int64, string, []rechargeRow) error
	MarkSettlement(context.Context, int64, string) error
}
