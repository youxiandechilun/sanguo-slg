package main

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/arena"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
	"sanguo-server/internal/pve"
)

type dungeonTeams struct{ service *formation.Service }

func (teams dungeonTeams) Capture(ctx context.Context, role model.Role) (pve.Team, error) {
	snapshot, err := teams.service.Capture(ctx, role, formation.PVE)
	return dungeonTeam(snapshot, err)
}

func (teams dungeonTeams) Reserves(ctx context.Context, role model.Role, generals []int) (pve.Team, error) {
	snapshot, err := teams.service.CaptureReserves(ctx, role, generals)
	return dungeonTeam(snapshot, err)
}

func dungeonTeam(snapshot formation.Snapshot, err error) (pve.Team, error) {
	if errors.Is(err, formation.ErrNotReady) || errors.Is(err, formation.ErrNotFound) {
		return pve.Team{}, pve.ErrLocked
	}
	if errors.Is(err, formation.ErrInvalid) || errors.Is(err, formation.ErrOwnership) {
		return pve.Team{}, pve.ErrInvalid
	}
	if err != nil {
		return pve.Team{}, err
	}
	units, err := snapshot.BattleUnits(0, 0)
	if err != nil {
		return pve.Team{}, err
	}
	return pve.Team{Units: units, Power: snapshot.Power[0], ConfigVersion: snapshot.Source.CatalogVersion, Conditional: snapshot.Squads[0].Conditional}, nil
}

func registerDungeons(cfg *config.Config, store *gamedata.Store, db *sql.DB, ids pve.IDGenerator, accountRepo *account.MySQLRepo,
	accounts *account.Service, assets *inventory.Service, teams *formation.Service, mailbox *mail.Service, events model.EventRecorder,
	tasks *liveops.TaskService) ([]game.RoleRoutes, []realmJob, error) {
	repo := pve.NewMySQLRepo(db, ids)
	dep := pve.Dependencies{State: repo, Accounts: accounts, Assets: assets, Teams: dungeonTeams{teams}, IDs: ids}
	var modes []pve.DungeonMode
	for _, load := range []func(string, pve.Dependencies) (pve.DungeonMode, error){pve.LoadCampaign, pve.LoadAFK, pve.LoadElite, pve.LoadDaily, pve.LoadTower} {
		mode, err := load(cfg.ConfigDir, dep)
		if err != nil {
			return nil, nil, err
		}
		modes = append(modes, mode)
	}
	demon, err := pve.LoadDemon(cfg.ConfigDir, dep, pve.NewDemonMySQLRepo(db, ids))
	if err != nil {
		return nil, nil, err
	}
	demon.WithRankedMailbox(mailbox)
	bagua, err := pve.LoadBagua(cfg.ConfigDir, dep)
	if err != nil {
		return nil, nil, err
	}
	dungeons, err := pve.NewService(repo, accounts, pve.NewEngineRunner(store.EncounterCatalog, dep.Teams), clock.Now, append(modes, demon, bagua)...)
	if err != nil {
		return nil, nil, err
	}
	reportSettings, err := pve.LoadReportSettings(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	dungeons.WithGameEvents(events).WithReports(repo, reportSettings)
	if err := tasks.RegisterRedPointSource("dungeon_attempts", 0, dungeons.DailyAttempts); err != nil {
		return nil, nil, err
	}
	arenaRules, err := arena.LoadRules(cfg.ConfigDir)
	if err != nil {
		return nil, nil, err
	}
	relations := liveops.NewChatMySQLRepo(db, ids)
	publicRoles := formation.NewMySQLRepo(db)
	arenaService := arena.NewService(arenaRules, arena.NewMySQLRepo(db, ids), teams, accounts, assets, mailbox, func() (string, *battle.RuleSet) {
		tables := store.Battle()
		return tables.Version, tables.Rules
	}, clock.Now).WithGameEvents(events).
		WithFriendMirror(func(ctx context.Context, actor model.Role, target int64) (model.Role, error) {
			friend, err := relations.AcceptedFriend(ctx, actor, target)
			if err != nil {
				return model.Role{}, err
			}
			if !friend {
				return model.Role{}, arena.ErrSparForbidden
			}
			peer, err := publicRoles.RoleOnServer(ctx, actor.ServerID, target)
			if errors.Is(err, formation.ErrNotFound) {
				return model.Role{}, arena.ErrSparForbidden
			}
			return peer, err
		}).
		WithReportWindow(time.Duration(reportSettings.RetentionDays)*24*time.Hour, reportSettings.Limit)
	serverID := int64(cfg.ServerID)
	routes := []game.RoleRoutes{pve.NewHandler(dungeons), arena.NewHandler(arenaService)}
	weekly := weeklySnapshotJob(accountRepo, bagua, serverID)
	jobs := []realmJob{
		{name: "demon_rank", run: demon.SettleDue},
		{name: "arena_rank", run: arenaService.Settle},
		{name: "bagua_week", run: func(ctx context.Context, _ int64, at time.Time) error { return weekly(ctx, at) }},
	}
	return routes, jobs, nil
}

func weeklySnapshotJob(repo *account.MySQLRepo, bagua *pve.BaguaMode, serverID int64) func(context.Context, time.Time) error {
	var completed time.Time
	return func(ctx context.Context, at time.Time) error {
		week := clock.WeekStart(at)
		if completed.Equal(week) {
			return nil
		}
		var cursor int64
		for {
			page, err := repo.PlayableRoles(ctx, serverID, bagua.UnlockLevel(), cursor, 64)
			if err != nil {
				return err
			}
			for _, role := range page {
				err := bagua.SnapshotWeek(ctx, role, at)
				if err != nil && !errors.Is(err, pve.ErrLocked) && !errors.Is(err, pve.ErrNotFound) {
					return err
				}
				cursor = role.RoleID
			}
			if len(page) < 64 {
				break
			}
		}
		completed = week
		return nil
	}
}
