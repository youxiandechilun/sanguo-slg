package liveops

import (
	"context"
	"database/sql"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

type openingFormationReader interface {
	OpeningMetric(context.Context, model.Role, int) (string, int64, error)
}

type ActivityEventSink interface {
	RecordActivity(context.Context, model.Role, string, time.Time, []model.ActivityFact) error
}

type GameAnalyticsSink interface {
	RecordGameAnalytics(context.Context, model.Role, string, time.Time, model.RoleAnalytics) error
}

type GameEventRecorder struct {
	db         *sql.DB
	tasks      *TaskService
	commercial *Commercial
	chat       *ChatService
	accounts   taskAccounts
	formations openingFormationReader
	activity   ActivityEventSink
	analytics  GameAnalyticsSink
}

func (e *GameEventRecorder) WithActivitySink(sink ActivityEventSink) *GameEventRecorder {
	e.activity = sink
	return e
}

func (e *GameEventRecorder) WithAnalyticsSink(sink GameAnalyticsSink) *GameEventRecorder {
	e.analytics = sink
	return e
}

func NewGameEventRecorder(db *sql.DB, tasks *TaskService, commercial *Commercial, chat *ChatService,
	accounts taskAccounts, formations openingFormationReader) *GameEventRecorder {
	return &GameEventRecorder{db: db, tasks: tasks, commercial: commercial, chat: chat, accounts: accounts, formations: formations}
}

func (e *GameEventRecorder) RecordGameEvent(ctx context.Context, role model.Role, event model.GameEvent) error {
	at := event.At
	if at.IsZero() {
		at = clock.Now()
	}
	return dbtx.Within(ctx, e.db, func(ctx context.Context) error {
		if e.analytics != nil && event.Analytics != (model.RoleAnalytics{}) {
			if err := e.analytics.RecordGameAnalytics(ctx, role, event.ID, at, event.Analytics); err != nil {
				return err
			}
		}
		if len(event.Progress) > 0 {
			facts := make([]TaskProgress, len(event.Progress))
			var heroUpgradeDirty bool
			for i, row := range event.Progress {
				facts[i] = TaskProgress{Metric: TaskMetric(row.Metric), Amount: row.Amount, Subject: row.Subject}
				switch row.Metric {
				case "account_level", "general_level_up", "first_obtain_general":
					heroUpgradeDirty = true
				}
			}
			if err := e.tasks.Record(ctx, role, TaskEvent{ID: event.ID, At: event.At, Progress: facts}); err != nil {
				return err
			}
			if heroUpgradeDirty {
				e.tasks.InvalidateRedPoint(ctx, role, "hero_upgrade")
			}
		}
		for _, fact := range event.Contests {
			if err := e.commercial.RecordContest(ctx, role, fact.Metric, event.ID, fact.Score, at, fact.Absolute); err != nil {
				return err
			}
		}
		for _, fact := range event.Progress {
			if fact.Metric == "tower_highest_floor" {
				if err := e.commercial.RecordContest(ctx, role, fact.Metric, event.ID, fact.Amount, at, true); err != nil {
					return err
				}
			}
		}
		if event.MeasureFormation {
			state, err := e.accounts.Progress(ctx, role)
			if err != nil {
				return err
			}
			day := taskLocalDay(state.OpenedAt, at)
			metric, value, err := e.formations.OpeningMetric(ctx, role, day)
			if err != nil {
				return err
			}
			if metric != "" {
				if err := e.commercial.RecordContest(ctx, role, metric, event.ID, value, at, true); err != nil {
					return err
				}
			}
		}
		if event.Notice != nil {
			key := event.ID
			if event.Notice.Kind == "gear_highlight" {
				key = model.EventKey("notice.gear_highlight", event.Notice.Subject)
			}
			if err := e.chat.RecordNotice(ctx, role, key, at, *event.Notice); err != nil {
				return err
			}
		}
		return e.recordActivities(ctx, role, event, at)
	})
}

func (e *GameEventRecorder) recordActivities(ctx context.Context, role model.Role, event model.GameEvent, at time.Time) error {
	if e.activity == nil || len(event.Progress)+len(event.Activities) == 0 {
		return nil
	}
	facts := event.Activities
	if len(event.Progress) > 0 {
		facts = make([]model.ActivityFact, 0, len(event.Progress)+len(event.Activities))
		for _, fact := range event.Progress {
			facts = append(facts, model.ActivityFact(fact))
		}
		facts = append(facts, event.Activities...)
	}
	return e.activity.RecordActivity(ctx, role, event.ID, at, facts)
}
