package sandtable

import (
	"errors"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
)

const (
	NodeCount    = 180
	SeatCount    = 100
	TeamCount    = 3
	UnitsPerTeam = 6
)

var (
	ErrInvalid  = errors.New("九州沙盘参数无效")
	ErrLocked   = errors.New("该赛期或部队当前无法执行指令")
	ErrConflict = errors.New("沙盘请求键或目标状态冲突")
	ErrNotFound = errors.New("未找到对应九州赛区或记录")
	ErrPending  = errors.New("赛区正在补处理到点事件")
)

type Kind uint8

const (
	Spawn Kind = iota + 1
	Supply
	Forest
	Dam
	Town
	Pass
	Capital
	Fort
	Throne
)

var kindNames = [...]string{"", "spawn", "supply", "forest", "dam", "town", "pass", "capital", "fort", "throne"}

type Node struct {
	ID   uint8  `json:"id"`
	Kind Kind   `json:"kind"`
	Ring string `json:"ring"`
	Name string `json:"name"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type Route struct {
	Nodes   [NodeCount]uint8 `json:"-"`
	Len     int              `json:"-"`
	Seconds int              `json:"seconds"`
	Grain   int64            `json:"grain"`
}

type Window struct {
	Open  time.Time `json:"registration_opens_at"`
	Close time.Time `json:"registration_closes_at"`
	Start time.Time `json:"starts_at"`
	End   time.Time `json:"ends_at"`
	Week  int       `json:"week"`
}

type Phase string

const (
	Registration   Phase = "registration"
	Preparing      Phase = "preparing"
	Frontier       Phase = "frontier"
	OddAbandoned   Phase = "frontier_odd_abandoned"
	OuterAbandoned Phase = "frontier_all_abandoned"
	LastLife       Phase = "throne_open_last_life"
	FinalRush      Phase = "final_rush"
	Finished       Phase = "settled"
)

type Fighter struct {
	Unit      battle.SquadUnit   `json:"unit"`
	Modifiers map[string]float64 `json:"modifiers,omitempty"`
	HP        int64              `json:"hp"`
	Rage      float64            `json:"rage"`
}

type Army struct {
	Units        []Fighter `json:"units,omitempty"`
	Position     uint8     `json:"position"`
	EnteredAt    int64     `json:"entered_at"`
	LastSafe     uint8     `json:"last_safe"`
	Path         []uint8   `json:"path,omitempty"`
	PathIndex    int       `json:"path_index,omitempty"`
	Arrival      int64     `json:"arrival_at,omitempty"`
	Sequence     int64     `json:"sequence,omitempty"`
	EdgeGrain    int64     `json:"edge_grain,omitempty"`
	VIPMarchBP   int       `json:"vip_march_bp,omitempty"`
	CutUntil     int64     `json:"cut_until,omitempty"`
	RestoreAfter int64     `json:"restore_after,omitempty"`
	Connected    bool      `json:"connected"`
	Occupying    bool      `json:"occupying,omitempty"`
	PendingCamp  bool      `json:"building_camp,omitempty"`
	TargetSeat   uint8     `json:"target_seat,omitempty"`
}

type Seat struct {
	Role            model.Role      `json:"role"`
	Name            string          `json:"name"`
	Power           int64           `json:"power"`
	AI              uint8           `json:"ai_tier,omitempty"`
	Base            uint8           `json:"base"`
	VirtualBase     bool            `json:"virtual_base,omitempty"`
	Eliminated      bool            `json:"eliminated,omitempty"`
	Exiles          int             `json:"exiles_used,omitempty"`
	ShieldUntil     int64           `json:"shield_until,omitempty"`
	Grain           int64           `json:"grain"`
	LastGrain       int64           `json:"last_grain_at,omitempty"`
	Tokens          int64           `json:"tactic_tokens"`
	BanditDay       int             `json:"bandit_day,omitempty"`
	RewardedBandits int             `json:"rewarded_bandits,omitempty"`
	Score           int64           `json:"score"`
	ThroneSeconds   int64           `json:"throne_seconds,omitempty"`
	Reached         int64           `json:"reached_at,omitempty"`
	Teams           [TeamCount]Army `json:"teams"`
	FirstCaptures   [3]uint64       `json:"first_captures"`
	DefeatDay       int             `json:"defeat_day,omitempty"`
	Defeats         []uint8         `json:"defeats,omitempty"`
	Assists         []TacticAssist  `json:"assists,omitempty"`
	Scouted         uint8           `json:"scouted_node,omitempty"`
	ScoutedUntil    int64           `json:"scouted_until,omitempty"`
	ScoutAfter      int64           `json:"scout_after,omitempty"`
}

type TacticAssist struct {
	Target uint8 `json:"target"`
	Tactic uint8 `json:"tactic"`
	At     int64 `json:"at"`
}

type NodeState struct {
	Owner          uint8     `json:"owner,omitempty"`
	CapturedAt     int64     `json:"captured_at,omitempty"`
	HoldAt         int64     `json:"hold_at,omitempty"`
	Bandit         uint8     `json:"bandit,omitempty"`
	BanditCarry    []Fighter `json:"bandit_carry,omitempty"`
	Camp           bool      `json:"camp,omitempty"`
	CampGuardSpent bool      `json:"camp_guard_spent,omitempty"`
	BurnUntil      int64     `json:"burn_until,omitempty"`
	BurnSince      int64     `json:"burn_since,omitempty"`
	BurnBy         uint8     `json:"burn_by,omitempty"`
	BurnPower      int64     `json:"burn_power_bp,omitempty"`
	FloodUntil     int64     `json:"flood_until,omitempty"`
	FloodBy        uint8     `json:"flood_by,omitempty"`
	AmbushUntil    int64     `json:"ambush_until,omitempty"`
	AmbushBy       uint8     `json:"ambush_by,omitempty"`
	AmbushTeam     uint8     `json:"ambush_team,omitempty"`
}

type ShardState struct {
	ID                int64                `json:"-"`
	Server            int64                `json:"server_id"`
	Number            int                  `json:"shard"`
	Week              int                  `json:"week"`
	Start             int64                `json:"start"`
	End               int64                `json:"end"`
	Now               int64                `json:"now"`
	NextAI            int64                `json:"next_ai"`
	NextBandits       int64                `json:"next_bandits"`
	NextHazard        int64                `json:"next_hazard"`
	MedianPower       int64                `json:"median_power"`
	Sequence          int64                `json:"sequence"`
	ScoreFactSequence int64                `json:"score_fact_sequence,omitempty"`
	Settled           bool                 `json:"settled,omitempty"`
	FinalAnnounced    bool                 `json:"final_announced,omitempty"`
	Seats             [SeatCount]Seat      `json:"seats"`
	Nodes             [NodeCount]NodeState `json:"nodes"`
	captureWorld      bool
	worldScores       []worldScore
}

type worldScore struct {
	Seat     uint8
	Reason   string
	Points   int64
	At       int64
	Sequence int64
}

type Signup struct {
	Role  model.Role      `json:"role"`
	Name  string          `json:"name"`
	Power int64           `json:"power"`
	Teams [TeamCount]Army `json:"teams"`
}

type Command struct {
	RequestID  string `json:"request_id,omitempty"`
	Action     string `json:"action"`
	Team       int    `json:"team,omitempty"`
	Node       int    `json:"node,omitempty"`
	TargetSeat int    `json:"target_seat,omitempty"`
	Tactic     string `json:"tactic,omitempty"`
	ReportID   int64  `json:"report_id,string,omitempty"`
}

type Standing struct {
	OriginServerID int64  `json:"origin_server_id,omitempty"`
	RoleID         int64  `json:"role_id,string"`
	Rank           int    `json:"rank"`
	Name           string `json:"name"`
	Score          int64  `json:"score"`
	ThroneSeconds  int64  `json:"throne_seconds"`
	Reached        int64  `json:"first_reached_at"`
}

type WeatherWindow struct {
	From    time.Time `json:"from"`
	Until   time.Time `json:"until"`
	Weather string    `json:"weather"`
}

type Report struct {
	ID           int64                `json:"id,string"`
	At           int64                `json:"resolved_at"`
	Node         uint8                `json:"node"`
	Attacker     uint8                `json:"attacker"`
	Defender     uint8                `json:"defender"`
	Bandit       uint8                `json:"bandit"`
	Score        int64                `json:"score"`
	Merit        int64                `json:"sandtable_merit,omitempty"`
	Grain        int64                `json:"grain_reward,omitempty"`
	Tokens       int64                `json:"tactic_tokens,omitempty"`
	Replay       battle.BattleReplay  `json:"replay"`
	Presentation *battle.Presentation `json:"presentation,omitempty"`
}

type ReportSummary struct {
	ID         int64 `json:"id,string"`
	At         int64 `json:"resolved_at"`
	Node       uint8 `json:"node"`
	Attacker   uint8 `json:"attacker"`
	Defender   uint8 `json:"defender"`
	Bandit     uint8 `json:"bandit"`
	Score      int64 `json:"score"`
	WinnerSide int   `json:"winner_side"`
}

type ReportPage struct {
	Entries    []ReportSummary `json:"entries"`
	NextBefore int64           `json:"next_before,string,omitempty"`
}

type ViewNode struct {
	Node
	Owner      uint8              `json:"owner,omitempty"`
	Abandoned  bool               `json:"abandoned,omitempty"`
	Bandit     uint8              `json:"bandit,omitempty"`
	Camp       bool               `json:"camp,omitempty"`
	FireUntil  int64              `json:"fire_until,omitempty"`
	FloodUntil int64              `json:"flood_until,omitempty"`
	Garrison   []battle.TroopType `json:"scouted_troops,omitempty"`
	Camps      []uint8            `json:"exile_camps,omitempty"`
}

type Result struct {
	Phase         Phase           `json:"phase"`
	Window        Window          `json:"window"`
	MapID         string          `json:"map_id"`
	Shard         int             `json:"shard,omitempty"`
	Revision      int64           `json:"revision,omitempty"`
	Registered    bool            `json:"registered"`
	Cancelled     bool            `json:"cancelled,omitempty"`
	Seat          int             `json:"seat,omitempty"`
	Player        *Seat           `json:"player,omitempty"`
	Nodes         []ViewNode      `json:"nodes,omitempty"`
	Forecast      []WeatherWindow `json:"forecast,omitempty"`
	WarningAt     *time.Time      `json:"evacuation_at,omitempty"`
	Standings     []Standing      `json:"standings,omitempty"`
	Route         []uint8         `json:"route,omitempty"`
	TravelSeconds int             `json:"travel_seconds,omitempty"`
	GrainCost     int64           `json:"grain_cost,omitempty"`
	Report        *Report         `json:"report,omitempty"`
	Reports       *ReportPage     `json:"reports,omitempty"`
}
