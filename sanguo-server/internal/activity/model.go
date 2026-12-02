package activity

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid activity request")
	ErrLocked   = errors.New("activity condition not met")
	ErrConflict = errors.New("activity request conflicts with existing state")
	ErrNotFound = errors.New("activity or receipt not found")
)

type Definition struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"template"`
	Cycle   Cycle           `json:"cycle"`
	Gate    *ConditionExpr  `json:"activity_gate,omitempty"`
	Options json.RawMessage `json:"options"`
}

type Cycle struct {
	Type     string     `json:"type"`
	StartDay int        `json:"start_day,omitempty"`
	EndDay   int        `json:"end_day,omitempty"`
	StartAt  *time.Time `json:"start_at,omitempty"`
	EndAt    *time.Time `json:"end_at,omitempty"`
}

type Window struct {
	Key   string    `json:"key"`
	Start time.Time `json:"start_at"`
	End   time.Time `json:"end_at"`
}

type Command struct {
	Action     string `json:"action"`
	ActivityID string `json:"activity_id,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
	Key        string `json:"key,omitempty"`
	Quantity   int64  `json:"quantity,omitempty"`
}

type ActivityView struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Template       string           `json:"template"`
	Window         Window           `json:"window"`
	Gate           *ConditionResult `json:"activity_gate,omitempty"`
	ClaimableCount int              `json:"claimable_count"`
	Data           any              `json:"data"`
}

type ListResult struct {
	Activities     []ActivityView `json:"activities"`
	ClaimableCount int            `json:"claimable_count"`
}

type ActionResult struct {
	RequestID  string          `json:"request_id"`
	ActivityID string          `json:"activity_id"`
	Action     string          `json:"action"`
	CycleKey   string          `json:"cycle_key"`
	Data       json.RawMessage `json:"data"`
}

type stateKey struct {
	ActivityID string
	CycleKey   string
}

type playerState struct {
	ID         int64                `json:"-"`
	Aggregates map[string]aggregate `json:"aggregates,omitempty"`
	Data       json.RawMessage      `json:"data,omitempty"`
}

type aggregate struct {
	Value int64           `json:"value,omitempty"`
	Days  map[int64]int64 `json:"days,omitempty"`
}
