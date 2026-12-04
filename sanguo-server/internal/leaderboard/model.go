package leaderboard

import (
	"errors"
	"time"
)

const (
	Power     = "power"
	Sheji     = "sheji"
	Sandtable = "sandtable"
	Legion    = "legion"
)

const entryLimit = 100

var ErrInvalid = errors.New("无效的排行榜请求")

type Request struct {
	Board string `json:"board"`
	Week  int    `json:"week,omitempty"`
}

type Entry struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Rank           int    `json:"rank"`
	Score          string `json:"score"`
	OriginServerID int64  `json:"origin_server_id,omitempty"`
}

type Result struct {
	Board        string     `json:"board"`
	ServerID     int64      `json:"server_id"`
	Week         int        `json:"week"`
	Shard        int        `json:"shard"`
	Frozen       bool       `json:"frozen"`
	UpdatedAt    time.Time  `json:"updated_at"`
	StartsAt     *time.Time `json:"starts_at,omitempty"`
	EndsAt       *time.Time `json:"ends_at,omitempty"`
	LockedReason string     `json:"locked_reason,omitempty"`
	Entries      []Entry    `json:"entries"`
	Mine         *Entry     `json:"mine,omitempty"`
}
