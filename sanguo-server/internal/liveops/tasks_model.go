package liveops

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var (
	ErrTaskInvalid  = errors.New("任务参数无效")
	ErrTaskLocked   = errors.New("任务尚未开放或尚未完成")
	ErrTaskConflict = errors.New("相同任务请求已用于其他操作")
	ErrTaskNotFound = errors.New("未找到任务奖励或角色")
)

type TaskMetric string

type TaskProgress struct {
	Metric  TaskMetric
	Amount  int64
	Subject string
}

type RedPointUpdate struct {
	Key   string
	Count int
}

// TaskEvent is emitted by authoritative successful operations. Its ID must
// survive retries and remain unique across sources for the original role.
type TaskEvent struct {
	ID        string
	At        time.Time
	Progress  []TaskProgress
	RedPoints []RedPointUpdate
}

type TaskActivitySink interface {
	CreditActivity(context.Context, model.Role, time.Time, string, int64) error
}

type taskAccounts interface {
	Progress(context.Context, model.Role) (account.State, error)
}

type taskAssets interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}

type taskMailbox interface {
	Enqueue(context.Context, model.Role, string, string, []inventory.Delta) error
}

type TaskClaim struct {
	RequestID string `json:"request_id"`
	Scope     string `json:"scope"`
	Key       string `json:"key"`
	Day       int    `json:"day,omitempty"`
}

const (
	TaskDailyChest       = "daily_chest"
	TaskOpeningGoal      = "opening_task"
	TaskOpeningMilestone = "opening_milestone"
	TaskAchievement      = "achievement"
)

type TaskClaimResult struct {
	Scope   string            `json:"scope"`
	Key     string            `json:"key"`
	Day     int               `json:"day,omitempty"`
	Already bool              `json:"already_claimed,omitempty"`
	Grants  []inventory.Delta `json:"grants,omitempty"`
	Claims  []string          `json:"claims,omitempty"`
}

type TaskView struct {
	ID       string            `json:"id"`
	Name     string            `json:"name,omitempty"`
	Metric   TaskMetric        `json:"metric,omitempty"`
	Progress int64             `json:"progress"`
	Target   int64             `json:"target"`
	Points   int               `json:"points,omitempty"`
	OpensDay int               `json:"opens_day,omitempty"`
	Complete bool              `json:"complete"`
	Open     bool              `json:"open"`
	Claimed  bool              `json:"claimed"`
	Grants   []inventory.Delta `json:"grants,omitempty"`
}

type TasksStatus struct {
	BusinessDay       int            `json:"business_day"`
	DailyPoints       int            `json:"daily_points"`
	DailyTasks        []TaskView     `json:"daily_tasks"`
	DailyChests       []TaskView     `json:"daily_chests"`
	OpeningDay        int            `json:"opening_day"`
	OpeningEnd        time.Time      `json:"opening_end"`
	OpeningCompleted  int            `json:"opening_completed"`
	OpeningTasks      []TaskView     `json:"opening_tasks"`
	OpeningMilestones []TaskView     `json:"opening_milestones"`
	Achievements      []TaskView     `json:"achievements"`
	RedPoints         RedPointStatus `json:"red_points"`
}

type taskProfile struct {
	ID                      int64                `json:"-"`
	EndUnix                 int64                `json:"-"`
	Closed                  bool                 `json:"-"`
	Opening                 map[TaskMetric]int64 `json:"opening"`
	Life                    map[TaskMetric]int64 `json:"lifetime"`
	Claimed                 map[string]bool      `json:"claimed"`
	OpeningCount            int                  `json:"opening_count"`
	VerifiedHistoryImported bool                 `json:"verified_history_imported,omitempty"`
	Dots                    taskRedState         `json:"dots"`
}

type taskDaily struct {
	ID      int64                `json:"-"`
	Counts  map[TaskMetric]int64 `json:"counts"`
	Done    map[string]bool      `json:"done"`
	Claimed map[string]bool      `json:"claimed"`
	Points  int                  `json:"points"`
}

type taskTransaction func(context.Context, time.Time) error

type taskRepository interface {
	WithTaskRole(context.Context, model.Role, taskTransaction) error
	TaskProfile(context.Context, model.Role) (taskProfile, error)
	PutTaskProfile(context.Context, model.Role, taskProfile) error
	TaskDay(context.Context, model.Role, int) (taskDaily, error)
	PutTaskDay(context.Context, model.Role, int, taskDaily) error
	TaskEvent(context.Context, model.Role, string) ([32]byte, bool, error)
	PutTaskEvent(context.Context, model.Role, string, time.Time, [32]byte) error
	NewTaskSubject(context.Context, model.Role, TaskMetric, string) (bool, error)
	TaskReceipt(context.Context, model.Role, string) ([32]byte, TaskClaimResult, bool, error)
	PutTaskReceipt(context.Context, model.Role, string, [32]byte, TaskClaimResult) error
	DueTaskRoles(context.Context, int64, int64, int64, int) ([]model.Role, error)
}
