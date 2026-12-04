package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/activity"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/game"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/liveops"
	"sanguo-server/internal/mail"
	"sanguo-server/internal/model"
	"sanguo-server/internal/operations"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/snowflake"
	"sanguo-server/internal/recruit"
)

type realmJob struct {
	name string
	run  func(context.Context, int64, time.Time) error
}

type realmOperations struct {
	commercial       *liveops.Commercial
	merge            *liveops.MergeService
	chat             *liveops.ChatDispatcher
	chatNotices      *liveops.ChatService
	reloadActivities func(context.Context) error
	events           model.EventRecorder
	tasks            *liveops.TaskService
	routes           []game.RoleRoutes
	jobs             []realmJob
}

type roleDirectory struct {
	accounts *account.MySQLRepo
	teams    *formation.MySQLRepo
}

func (d roleDirectory) RoleOnServer(ctx context.Context, server, role int64) (model.Role, error) {
	value, err := d.teams.RoleOnServer(ctx, server, role)
	if errors.Is(err, formation.ErrNotFound) {
		return model.Role{}, account.ErrNotFound
	}
	return value, err
}

func (d roleDirectory) LegionAudience(ctx context.Context, server, legion int64) ([]int64, error) {
	return d.accounts.LegionAudience(ctx, server, legion)
}

func registerLiveOps(cfg *config.Config, backend *formation.Backend, ids *snowflake.Generator, accountRepo *account.MySQLRepo,
	accounts *account.Service, assets *inventory.Service, mailbox *mail.Service, roster *recruit.Service,
	teams *formation.Service, heroUpgrades liveops.RedPointReader) (realmOperations, error) {
	db := backend.DB
	commercialRules, err := liveops.LoadCommercialRules(cfg.ConfigDir)
	if err != nil {
		return realmOperations{}, err
	}
	taskRules, err := liveops.LoadTaskRules(cfg.ConfigDir)
	if err != nil {
		return realmOperations{}, err
	}
	chatRules, err := liveops.LoadChatRules(cfg.ConfigDir)
	if err != nil {
		return realmOperations{}, err
	}
	mergeRules, err := liveops.LoadMergeRules(cfg.ConfigDir)
	if err != nil {
		return realmOperations{}, err
	}
	paymentKey, reviewKey := os.Getenv("GAME_PAYMENT_SIGNING_KEY"), os.Getenv("GAME_CHAT_REVIEW_KEY")
	if paymentKey != "" && len(paymentKey) < 32 {
		return realmOperations{}, errors.New("GAME_PAYMENT_SIGNING_KEY must contain at least 32 bytes")
	}
	if reviewKey != "" && len(reviewKey) < 32 {
		return realmOperations{}, errors.New("GAME_CHAT_REVIEW_KEY must contain at least 32 bytes")
	}
	commercial := liveops.NewCommercial(commercialRules, liveops.NewCommercialRepo(db, ids), accounts, assets, roster, mailbox, []byte(paymentKey), clock.Now)
	wireOpeningRankTitles(commercial, db, teams)
	tasks := liveops.NewTaskService(taskRules, liveops.NewTaskMySQLRepo(db, ids), accounts, assets, mailbox, clock.Now).WithActivitySink(commercial)
	wireTaskBackfill(tasks, db, ids, assets)
	chatRepo := liveops.NewChatMySQLRepo(db, ids)
	dispatcher := liveops.NewChatDispatcher(chatRepo, backend.Sessions, chatRules.Notices.Queue)
	chat := liveops.NewChatService(chatRules, chatRepo, accounts, roleDirectory{accounts: accountRepo, teams: formation.NewMySQLRepo(db)}, ids, clock.Now, dispatcher.Wake)
	if err := wireRedPoints(tasks, accounts, mailbox, chatRepo, chat, commercial); err != nil {
		return realmOperations{}, err
	}
	if err := tasks.RegisterRedPointSource("hero_upgrade", 15*time.Second, heroUpgrades); err != nil {
		return realmOperations{}, err
	}
	merge := liveops.NewMergeService(db, mergeRules, ids, mailbox, clock.Now).WithMergedBoard(commercial.OpenMergedBoard)
	activities, reloadActivities, err := activityService(cfg.ConfigDir, db, ids, accounts, assets, commercial)
	if err != nil {
		return realmOperations{}, err
	}
	events := liveops.NewGameEventRecorder(db, tasks, commercial, chat, accounts, teams).WithActivitySink(activities)
	if os.Getenv("GAME_OPERATIONS_ADDR") != "" {
		analytics := operations.NewRoleAnalytics(db)
		events.WithAnalyticsSink(analytics)
		accounts.WithTutorialTiming(analytics)
		commercial.WithRechargeRankAnalytics(analytics)
	}
	commercial.WithGameEvents(events)
	return realmOperations{commercial: commercial, merge: merge, chat: dispatcher, chatNotices: chat, reloadActivities: reloadActivities, events: events, tasks: tasks,
		routes: []game.RoleRoutes{commercial, liveops.NewTaskHandler(tasks), liveops.NewChatHandler(chat, dispatcher, []byte(reviewKey)), activity.NewHandler(activities)},
		jobs:   []realmJob{{"liveops_tasks", tasks.SettleDue}, {"liveops_commercial", commercial.Tick}}}, nil
}

func wireOpeningRankTitles(commercial *liveops.Commercial, db *sql.DB, invalidator growth.GrowthInvalidator) {
	titles := growth.NewMySQLRepo(db)
	commercial.WithOpeningRankTitles(func(ctx context.Context, role model.Role, ids []string) error {
		return titles.GrantProfileTitles(ctx, role, ids, invalidator)
	}, mail.NewMySQLRepo(db).RankedReward)
}

func wireRedPoints(tasks *liveops.TaskService, accounts *account.Service, mailbox *mail.Service, chatRepo *liveops.ChatMySQLRepo, chat *liveops.ChatService, commercial *liveops.Commercial) error {
	const recheck = 15 * time.Second
	for _, source := range []struct {
		key      string
		interval time.Duration
		read     liveops.RedPointReader
	}{
		{"meal", 0, accounts.MealRedPoint},
		{"mail_unread", recheck, func(ctx context.Context, state account.State, _ time.Time) (int, error) {
			return mailbox.UnreadCount(ctx, state.Role)
		}},
		{"rank_mail", recheck, func(ctx context.Context, state account.State, _ time.Time) (int, error) {
			return mailbox.RankUnreadCount(ctx, state.Role)
		}},
		{"friend_request", recheck, func(ctx context.Context, state account.State, _ time.Time) (int, error) {
			return chatRepo.PendingFriendCount(ctx, state.Role)
		}},
		{"pass_reward", recheck, commercial.PassRedPoint},
	} {
		if err := tasks.RegisterRedPointSource(source.key, source.interval, source.read); err != nil {
			return err
		}
	}
	mailbox.WithMailboxInvalidator(func(ctx context.Context, role model.Role, ranked bool) {
		key := "mail_unread"
		if ranked {
			key = "rank_mail"
		}
		tasks.InvalidateRedPoint(ctx, role, key)
	})
	chat.WithSocialInvalidator(func(ctx context.Context, role model.Role) { tasks.InvalidateRedPoint(ctx, role, "friend_request") })
	commercial.WithPassInvalidator(func(ctx context.Context, role model.Role) { tasks.InvalidateRedPoint(ctx, role, "pass_reward") })
	return nil
}
