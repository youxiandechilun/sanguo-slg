package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/account"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/imperial"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/recruit"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("[gameserver] %v", err)
	}
}

func run() (err error) {
	cfg := config.Load()
	store, err := gamedata.NewStore(cfg.ConfigDir)
	if err != nil {
		return fmt.Errorf("load game configs: %w", err)
	}
	if err := configureGameDatabase(cfg); err != nil {
		return err
	}
	battleStore, err := formation.Open(cfg)
	if err != nil {
		return errors.New("invalid battle storage configuration")
	}
	defer func() { err = errors.Join(err, battleStore.Close()) }()
	idDB, err := sql.Open("mysql", cfg.MySQLDSN)
	if err != nil {
		return errors.New("invalid snowflake storage configuration")
	}
	defer func() { err = errors.Join(err, idDB.Close()) }()
	idDB.SetMaxOpenConns(2)
	idDB.SetMaxIdleConns(1)
	idDB.SetConnMaxLifetime(4 * time.Minute)
	ids, err := gameIDs(cfg.ServerID, idDB)
	if err != nil {
		return err
	}
	components, err := gameplay(cfg, store, battleStore, ids)
	if err != nil {
		return err
	}
	schemaCtx, cancelSchema := context.WithTimeout(context.Background(), 5*time.Second)
	err = account.NewMySQLRepo(battleStore.DB).CheckPasswordSchema(schemaCtx)
	cancelSchema()
	if err != nil {
		return fmt.Errorf("check password account schema (migration 0009): %w", err)
	}
	if len(os.Args) > 1 {
		if os.Args[1] != "merge" {
			return fmt.Errorf("unknown gameserver subcommand %q", os.Args[1])
		}
		return runMergeCommand(components.merge, os.Args[2:])
	}
	battleStore.WithRoleSession(func(ctx context.Context, token string) (model.Role, bool, error) {
		if !account.IsRoleToken(token) {
			return model.Role{}, false, nil
		}
		role, err := components.accounts.Authenticate(ctx, token)
		if errors.Is(err, account.ErrUnauthorized) {
			return role, true, formation.ErrSession
		}
		return role, true, err
	})
	srv := game.NewServer(cfg, store).WithSavedTeams(battleStore).WithRealmGuard(components.merge.AllowGameplay).
		WithReadiness(func(ctx context.Context) error {
			if err := battleStore.DB.PingContext(ctx); err != nil {
				return err
			}
			return battleStore.Sessions.Ping(ctx).Err()
		}).WithGameplay(components.accounts, account.ErrUnauthorized, components.routes...)
	workers := []func(context.Context) error{components.chat.Run, components.reloadActivities}
	routes := srv.Routes()
	var handler http.Handler = routes
	ops, err := startPrivateOperations(components.operations, battleStore, cfg.MySQLDSN)
	if err != nil {
		return err
	}
	if ops != nil {
		defer ops.listener.Close()
		defer ops.reports.Close()
		handler = ops.metrics.Wrap(routes)
		ops.observeJobs(components.jobs)
		workers = append(workers, ops.run)
	}
	log.Printf("[gameserver] server_id=%d listening on %s (configs=%v)", cfg.ServerID, cfg.GameAddr, store.Summary())
	server := &http.Server{
		Addr: cfg.GameAddr, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 90 * time.Second,
	}
	return serve(server, components.jobs, workers...)
}

func serve(server *http.Server, jobs []game.Job, workers ...func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopped := make(chan error, 1)
	var background sync.WaitGroup
	background.Add(1)
	go func() {
		defer background.Done()
		game.RunSchedules(ctx, time.Minute, clock.Now, jobs)
	}()
	for _, worker := range workers {
		background.Add(1)
		go func(run func(context.Context) error) {
			defer background.Done()
			if err := run(ctx); err != nil && ctx.Err() == nil {
				log.Printf("[gameserver] background service: %v", err)
			}
		}(worker)
	}
	go func() { stopped <- server.ListenAndServe() }()
	var err error
	select {
	case err = <-stopped:
		stop()
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = server.Shutdown(shutdownCtx)
		cancel()
		if err != nil {
			err = errors.Join(err, server.Close())
		}
		if listenErr := <-stopped; !errors.Is(listenErr, http.ErrServerClosed) {
			err = errors.Join(err, listenErr)
		}
	}
	background.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func configureGameDatabase(cfg *config.Config) error {
	parsed, err := mysql.ParseDSN(cfg.MySQLDSN)
	if err != nil {
		return errors.New("invalid MySQL DSN")
	}
	parsed.ParseTime, parsed.Loc = true, time.UTC
	parsed.InterpolateParams = false
	if parsed.Params == nil {
		parsed.Params = make(map[string]string)
	}
	parsed.Params["time_zone"] = "'+00:00'"
	cfg.MySQLDSN = parsed.FormatDSN()
	return nil
}

func gameIDs(serverID int32, db *sql.DB) (*snowflake.Generator, error) {
	node := int64(serverID)
	if setting := os.Getenv("GAME_SNOWFLAKE_NODE"); setting != "" {
		value, err := strconv.ParseUint(setting, 10, 10)
		if err != nil {
			return nil, errors.New("GAME_SNOWFLAKE_NODE must be a worker number between 0 and 1023")
		}
		node = int64(value)
	}
	if node < 0 || node > snowflake.MaxNode {
		return nil, errors.New("GAME_SNOWFLAKE_NODE is required for this server ID")
	}
	return snowflake.New(uint16(node), clock.Now, snowflake.NewMySQLRepo(db, int64(serverID)).Reserve)
}

type gameplayComponents struct {
	operations       *operations.Service
	accounts         *account.Service
	routes           []game.RoleRoutes
	jobs             []game.Job
	merge            *liveops.MergeService
	chat             *liveops.ChatDispatcher
	reloadActivities func(context.Context) error
}

func gameplay(cfg *config.Config, store *gamedata.Store, backend *formation.Backend, ids *snowflake.Generator) (gameplayComponents, error) {
	db := backend.DB
	accountRules, err := account.LoadRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	appearanceRules, err := account.LoadAppearanceRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	mailRules, err := mail.LoadRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	items, err := inventory.LoadCatalog(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	recruitRules, err := recruit.LoadRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	formationRules, err := formation.LoadRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	growthRules, err := growth.LoadOperationRules(cfg.ConfigDir)
	if err != nil {
		return gameplayComponents{}, err
	}
	provider, err := account.NewSignedIdentityProvider([]byte(os.Getenv("GAME_CHANNEL_SIGNING_KEY")), clock.Now)
	if err != nil {
		return gameplayComponents{}, fmt.Errorf("invalid GAME_CHANNEL_SIGNING_KEY: %w", err)
	}
	assets := inventory.NewService(inventory.NewMySQLRepo(db, ids), items)
	mailbox := mail.NewService(mail.NewMySQLRepo(db), assets, ids, clock.Now).WithRules(mailRules)
	accountRepo := account.NewMySQLRepo(db)
	accounts := account.NewService(accountRepo, assets, provider, ids, clock.Now, accountRules).
		WithPasswordAuth(accountRepo, provider).
		WithNicknameWriter(accountRepo)
	recruitment := recruit.NewService(recruitRules, recruit.NewMySQLRepo(db), assets, ids, clock.Now, accountTutorial{accounts})
	growthRepo := growth.NewMySQLRepo(db)
	assets.WithLegacyEquipmentSalvage(growth.NewLegacyEquipmentSalvage(growthRepo, growthRules))
	accounts.WithAppearanceProfile(appearanceRules, accountRepo, growthRepo.ReadProfileTitles, imperial.NewMySQLRepo(db, ids).WonTopDivision)
	formations := formation.NewService(formation.NewMySQLRepo(db), formationRules, func() (string, *growth.Baker) {
		published := store.Battle()
		return published.Version, published.Baker
	}, ids, growthRepo)
	accounts.WithAvatarProfile(accountRepo, func(ctx context.Context, role model.Role) ([]int, error) {
		owned, err := formations.Owned(ctx, role)
		if err != nil {
			return nil, err
		}
		catalog := store.Roster()
		generals := make([]int, 0, len(owned))
		for _, general := range owned {
			if _, exists := catalog[general.GeneralID]; exists {
				generals = append(generals, general.GeneralID)
			}
		}
		return generals, nil
	})
	progression := growth.NewService(growthRules, growthRepo, assets, ids, formations, clock.Now)
	progression.WithStaminaCap(func(ctx context.Context, role model.Role, requestID string, bonus int64) error {
		_, err := accounts.SetStaminaBonus(ctx, role, requestID, bonus)
		return err
	})
	accounts.WithPanelInvalidator(formations)
	recruitment.WithPanelInvalidator(formations)
	backend.WithSnapshots(formations)
	assets.WithGeneralGranter(inventoryRoster{recruitment}).WithStaminaRefresh(accounts)
	live, err := registerLiveOps(cfg, backend, ids, accountRepo, accounts, assets, mailbox, recruitment, formations, heroUpgradeReader(growthRules, growthRepo, assets))
	if err != nil {
		return gameplayComponents{}, err
	}
	accounts.WithGameEvents(live.events).WithRoleRestorer(live.merge)
	recruitment.WithGameEvents(live.events)
	assets.WithGameEvents(live.events).WithBalanceInvalidator(growthRules.HeroUpgradeAssets(), func(ctx context.Context, role model.Role) {
		live.tasks.InvalidateRedPoint(ctx, role, "hero_upgrade")
	})
	progression.WithGameEvents(live.events)
	formations.WithGameEvents(live.events)
	routes := []game.RoleRoutes{
		account.NewHandler(accounts), inventory.NewHandler(assets), recruit.NewHandler(recruitment),
		growth.NewHandler(progression), formation.NewHandler(formations),
	}
	dungeonRoutes, jobs, err := registerDungeons(cfg, store, db, ids, accountRepo, accounts, assets, formations, mailbox, live.events, live.tasks)
	if err != nil {
		return gameplayComponents{}, err
	}
	warRoutes, warJobs, err := registerConflicts(cfg, store, backend, ids, accountRepo, accounts, assets, formations, mailbox, live)
	if err != nil {
		return gameplayComponents{}, err
	}
	routes = append(routes, mail.NewHandler(mailbox))
	routes = append(routes, dungeonRoutes...)
	routes = append(routes, warRoutes...)
	routes = append(routes, live.routes...)
	jobs = append(jobs, warJobs...)
	live.merge.WithBoundary(mergeBoundary(jobs))
	ops := operations.NewService(db, accountRepo, mailbox, recruitment, live.chatNotices, assets.CanMoveAsset, func(id int) bool {
		_, ok := store.Roster()[id]
		return ok
	}, clock.Now)
	return gameplayComponents{accounts: accounts, routes: routes, jobs: bindRealmJobs(live, int64(cfg.ServerID), append(jobs, live.jobs...)),
		merge: live.merge, chat: live.chat, operations: ops, reloadActivities: live.reloadActivities}, nil
}

type inventoryRoster struct {
	service *recruit.Service
}

type accountTutorial struct {
	service *account.Service
}

func (a accountTutorial) CheckRecruitTutorial(ctx context.Context, role model.Role, trigger string) error {
	return recruitTutorialResult(a.service.CheckRecruitTutorial(ctx, role, trigger))
}

func (a accountTutorial) CompleteRecruitTutorial(ctx context.Context, role model.Role, trigger string) error {
	return recruitTutorialResult(a.service.CompleteRecruitTutorial(ctx, role, trigger))
}

func recruitTutorialResult(err error) error {
	if errors.Is(err, account.ErrTutorial) {
		return recruit.ErrTutorial
	}
	return err
}

func (r inventoryRoster) GrantGenerals(ctx context.Context, role model.Role, requestID string, generalID int, quantity int64) error {
	return inventoryRecruitResult(r.service.GrantGenerals(ctx, role, requestID, generalID, quantity))
}

func (r inventoryRoster) GrantGeneralStars(ctx context.Context, role model.Role, requestID string, generalID, targetStar int) error {
	return inventoryRecruitResult(r.service.GrantGeneralStars(ctx, role, requestID, generalID, targetStar))
}

func inventoryRecruitResult(err error) error {
	switch {
	case errors.Is(err, recruit.ErrInvalid):
		return inventory.ErrInvalid
	case errors.Is(err, recruit.ErrAlreadyAtTarget), errors.Is(err, recruit.ErrConflict):
		return inventory.ErrConflict
	default:
		return err
	}
}
