package sandtable

import (
	"context"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type WeekRecord struct {
	ID, Server          int64
	Week, Shards        int
	Prepared, Cancelled bool
}
type Ticket struct {
	ID, Server int64
	Shard      int
	Signup
}
type MapKey struct {
	Server       int64
	Week, Number int
}
type Delivery struct {
	ID, MapID    int64
	Role         model.Role
	Key, Subject string
	Grants       []inventory.Delta
	Mail         bool
	Ranked       bool `json:",omitempty"`
}
type RequestRecord struct {
	Hash   [32]byte
	Result Result
}

type Repository interface {
	Within(context.Context, func(context.Context) error) error
	Week(context.Context, int64, int, bool) (WeekRecord, error)
	SaveWeek(context.Context, WeekRecord) error
	Ticket(context.Context, model.Role, int) (Ticket, error)
	SaveSignup(context.Context, int, Signup) error
	SignupCount(context.Context, int64, int) (int, error)
	Signups(context.Context, int64, int, int64, int) ([]Ticket, error)
	ShardSignups(context.Context, int64, int, int, int) ([]Ticket, error)
	Assign(context.Context, MapKey, []int64) error
	Map(context.Context, MapKey) (*ShardState, error)
	CreateMap(context.Context, *ShardState) error
	SaveMap(context.Context, *ShardState) error
	ActiveMaps(context.Context, int64, int) ([]MapKey, error)
	Request(context.Context, model.Role, string) (RequestRecord, bool, error)
	SaveRequest(context.Context, model.Role, string, RequestRecord) error
	SaveReport(context.Context, *ShardState, *Report) error
	Report(context.Context, model.Role, int64) (Report, error)
	ReportSummaries(ctx context.Context, role model.Role, week int, before int64, limit int) ([]ReportSummary, error)
	Enqueue(context.Context, Delivery) error
	Pending(context.Context, int64, int) ([]Delivery, error)
	Acknowledge(context.Context, int64) error
}

type IDGenerator interface{ Next() (int64, error) }
