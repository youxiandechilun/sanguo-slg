package main

import (
	"context"
	"os"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/cache"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/leaderboard"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/pve"
	"sanguo-server/internal/sandtable"
	"sanguo-server/internal/sheji"
)

func registerConflicts(cfg *config.Config, store *gamedata.Store, backend *formation.Backend, ids *snowflake.Generator,
	accountRepo *account.MySQLRepo, accounts *account.Service, assets *inventory.Service, teams *formation.Service, mailbox *mail.Service, live realmOperations) ([]game.RoleRoutes, []realmJob, error) {
	cityRules, err := sheji.LoadRules(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	reportSettings, err := pve.LoadReportSettings(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	sandRules, err := sandtable.LoadRules(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	palaceRules, err := imperial.LoadRules(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	db := backend.DB
	cities := sheji.NewService(cityRules, sheji.NewMySQLRepo(db, ids), cache.NewRedisLocker(backend.Sessions), teams, accounts,
		accountRepo, assets, mailbox, store.EncounterCatalog, clock.Now).WithGameEvents(live.events).
		WithReportWindow(time.Duration(reportSettings.RetentionDays)*24*time.Hour, reportSettings.Limit)
	cities.WithMonthlyBonus(func(ctx context.Context, role model.Role, from, until time.Time) ([]sheji.MonthlyWindow, error) {
		windows, err := live.commercial.MonthlyWindows(ctx, role, from, until)
		if err != nil {
			return nil, err
		}
		var out []sheji.MonthlyWindow
		for _, entry := range windows {
			if entry.BonusBP > 0 {
				out = append(out, sheji.MonthlyWindow{From: entry.Start, Until: entry.End})
			}
		}
		return out, nil
	})
	live.merge.WithCityClear(cities.ClearForMerge)
	sand := sandtable.NewService(sandRules, sandtable.NewMySQLRepo(db, ids), accounts, teams, assets, mailbox, store.EncounterCatalog, clock.Now).WithGameEvents(live.events)
	palace := imperial.NewService(palaceRules, imperial.NewMySQLRepo(db, ids), teams, accounts, assets, mailbox, ids, func() (string, *battle.RuleSet) {
		published := store.Battle()
		return published.Version, published.Rules
	}, clock.Now).WithGameEvents(live.events).
		WithReportWindow(time.Duration(reportSettings.RetentionDays)*24*time.Hour, reportSettings.Limit)
	if err := live.tasks.RegisterRedPointSource("legion_invite", 15*time.Second, palace.ApplicationRedPoint); err != nil {
		return nil, nil, err
	}
	palace.WithApplicationInvalidator(func(ctx context.Context, role model.Role) {
		live.tasks.InvalidateRedPoint(ctx, role, "legion_invite")
	})
	if os.Getenv("GAME_OPERATIONS_ADDR") != "" {
		world, err := operations.NewWorldAnalytics(db, cfg.ConfigDir)
		if err != nil {
			return nil, nil, err
		}
		palace.WithWorldAnalytics(world)
		sand.WithWorldAnalytics(world)
	}
	accounts.WithImperialAvailability(palace)
	ranks := leaderboard.NewService(db, backend.Sessions, teams, cities, sand, clock.Now)
	teams.WithRankProjection(ranks.ProjectPlayer)
	accounts.WithLegionRankProjection(ranks.ProjectMembership)
	routes := []game.RoleRoutes{sheji.NewHandler(cities), sandtable.NewHandler(sand), imperial.NewHandler(palace), ranks}
	jobs := []realmJob{
		{name: "sheji_week", run: cities.SettleDue},
		{name: "sandtable_phase", run: sand.Tick},
		{name: "imperial_phase", run: palace.Tick},
	}
	return routes, jobs, nil
}
