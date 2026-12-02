package main

import (
	"context"
	"database/sql"

	"sanguo-server/internal/account"
	"sanguo-server/internal/activity"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/snowflake"
)

func activityService(dir string, db *sql.DB, ids *snowflake.Generator, accounts *account.Service,
	assets *inventory.Service, commercial *liveops.Commercial) (*activity.Service, error) {
	var templates activity.TemplateRegistry
	if err := activity.RegisterBuiltins(&templates); err != nil {
		return nil, err
	}
	var states activity.StateRegistry
	for _, reader := range []struct {
		key   string
		value func(account.State) int
	}{
		{"account_level", func(s account.State) int { return s.Level }},
		{"vip_level", func(s account.State) int { return s.VIP }},
		{"main_clears", func(s account.State) int { return s.MainClears }},
	} {
		if err := states.Register(reader.key, func(ctx context.Context, role model.Role, _ string) (int64, error) {
			state, err := accounts.Progress(ctx, role)
			return int64(reader.value(state)), err
		}, withoutActivitySubject); err != nil {
			return nil, err
		}
	}
	if err := states.Register("lifetime_paid_fen", func(ctx context.Context, role model.Role, _ string) (int64, error) {
		return commercial.LifetimePaidFen(ctx, role)
	}, withoutActivitySubject); err != nil {
		return nil, err
	}
	if err := states.Register("item_balance", assets.Balance, assets.CanMoveAsset); err != nil {
		return nil, err
	}
	catalog, err := activity.LoadCatalog(dir, &templates, &states, assets.CanMoveAsset)
	if err != nil {
		return nil, err
	}
	return activity.NewService(catalog, activity.NewMySQLRepo(db, ids), assets, clock.Now), nil
}

func withoutActivitySubject(subject string) bool { return subject == "" }
