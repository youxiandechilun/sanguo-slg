package model

import (
	"context"
	"time"
)

type WorldFact struct {
	ID      string
	Role    Role
	At      time.Time
	Payload WorldFactPayload
}

type WorldFactSink interface {
	RecordWorldFact(context.Context, WorldFact) error
	RecordWorldFacts(context.Context, []WorldFact) error
}

type WorldFactPayload interface {
	WorldKind() string
}

type AuctionSettlement struct {
	Season    int    `json:"season_id"`
	AuctionID string `json:"auction_id"`
	LotID     string `json:"lot_id"`
	LotSlot   int    `json:"lot_slot"`
	PriceGold int64  `json:"price_gold,string"`
	TaxGold   int64  `json:"tax_gold,string"`
	PaidGold  int64  `json:"paid_gold,string"`
}

func (AuctionSettlement) WorldKind() string { return "auction_settle" }

type ImperialPlacement struct {
	Season       int    `json:"season_id"`
	LegionID     int64  `json:"legion_id,string"`
	Division     string `json:"division"`
	Rank         int    `json:"rank"`
	Contribution int64  `json:"contribution,string"`
}

func (ImperialPlacement) WorldKind() string { return "imperial_result" }

type SandtableRegistration struct {
	Season int `json:"season_id"`
}

func (SandtableRegistration) WorldKind() string { return "sandtable_register" }

type SandtableTactic struct {
	Season        int    `json:"season_id"`
	Shard         int    `json:"shard_id"`
	Tactic        string `json:"tactic"`
	SourceNode    int    `json:"source_node"`
	CasterNode    int    `json:"caster_node"`
	AffectedUnits int    `json:"affected_units"`
}

func (SandtableTactic) WorldKind() string { return "sandtable_tactic" }

type SandtableScore struct {
	SourceEventID string `json:"source_event_id"`
	Season        int    `json:"season_id"`
	Shard         int    `json:"shard_id"`
	Reason        string `json:"reason"`
	Delta         int64  `json:"score_delta,string"`
}

func (SandtableScore) WorldKind() string { return "sandtable_score" }
