package model

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

type ProgressFact struct {
	Metric  string
	Amount  int64
	Subject string
}

type ActivityFact struct {
	Metric  string
	Amount  int64
	Subject string
}

type GameNotice struct {
	Kind, Subject, Text, Entry string
}

type ContestFact struct {
	Metric   string
	Score    int64
	Absolute bool
}

type RoleAnalytics struct {
	AccountLevel int
	OccupiedCity int
}

type RechargeRankFact struct {
	Board     string
	Period    string
	Position  int
	TotalJade int64
}

// GameEvent is emitted by a game domain after it verifies the underlying progress.
type GameEvent struct {
	ID               string
	At               time.Time
	Progress         []ProgressFact
	Activities       []ActivityFact
	Contests         []ContestFact
	MeasureFormation bool
	Notice           *GameNotice
	Analytics        RoleAnalytics
}

type EventRecorder interface {
	RecordGameEvent(context.Context, Role, GameEvent) error
}

func EventKey(domain, request string) string {
	hash := sha256.Sum256([]byte(domain + "\x00" + request))
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
