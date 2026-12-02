package sheji

import (
	"context"

	"sanguo-server/internal/model"
)

type seasonLock uint8

const (
	noLock seasonLock = iota
	shareSeason
	writeSeason
)

type repository interface {
	Next() (int64, error)
	Within(context.Context, func(context.Context) error) error
	Season(context.Context, int64, seasonLock) (int, error)
	Init(context.Context, int64, int, []cityRule) error
	SetWeek(context.Context, int64, int) error
	LockRole(context.Context, model.Role) error
	Cities(context.Context, int64, bool) ([]City, error)
	City(context.Context, int64, int, bool) (City, error)
	Owned(context.Context, model.Role) (City, error)
	PutCity(context.Context, int64, City) error
	ClearCities(context.Context, int64, int64) error
	Orders(context.Context, model.Role) (Orders, error)
	PutOrders(context.Context, model.Role, Orders) error
	Receipt(context.Context, model.Role, string) ([32]byte, Result, bool, error)
	PutReceipt(context.Context, model.Role, string, [32]byte, Result) error
	AddScore(context.Context, model.Role, int, int64, int64) error
	StandingPage(context.Context, int64, int, int, int) ([]Standing, error)
	MarkRank(context.Context, model.Role, int, int) error
	Rankings(context.Context, model.Role, int, int64, bool) ([]Standing, error)
}
