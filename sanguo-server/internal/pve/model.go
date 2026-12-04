package pve

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

var (
	ErrInvalid  = errors.New("无效的副本请求")
	ErrLocked   = errors.New("尚未达到玩法条件或次数不足")
	ErrConflict = errors.New("副本请求与已有记录冲突")
	ErrNotFound = errors.New("副本记录不存在")
)

type Player struct {
	account.State
	Now  time.Time
	Seed int64
}

type Command struct {
	RequestID  string `json:"request_id,omitempty"`
	Mode       string `json:"mode"`
	Action     string `json:"action"`
	Key        string `json:"key,omitempty"`
	Reference  string `json:"reference,omitempty"`
	Stage      int    `json:"stage,omitempty"`
	Difficulty int    `json:"difficulty,omitempty"`
	Count      int    `json:"count,omitempty"`
	Choice     int    `json:"choice,omitempty"`
	GeneralID  int    `json:"general_id,omitempty"`
	Target     int    `json:"target,omitempty"`
	GeneralIDs []int  `json:"general_ids,omitempty"`
}

type Result struct {
	Data         json.RawMessage      `json:"data,omitempty"`
	Rewards      []inventory.Delta    `json:"rewards,omitempty"`
	Replay       *battle.BattleReplay `json:"replay,omitempty"`
	Presentation *BattlePresentation  `json:"presentation,omitempty"`
	progress     []model.ProgressFact
}

type BattlePresentation struct {
	SceneType     string              `json:"scene_type"`
	Terrain       string              `json:"terrain,omitempty"`
	ConfigVersion string              `json:"config_version"`
	InitialUnits  []BattleInitialUnit `json:"initial_units"`
}

type BattleInitialUnit struct {
	UnitID    string           `json:"unit_id"`
	GeneralID int              `json:"general_id"`
	Name      string           `json:"name"`
	Side      int              `json:"side"`
	Row       int              `json:"row"`
	Col       int              `json:"col"`
	Troop     battle.TroopType `json:"troop"`
}

func ResultData[T any](value T) (Result, error) {
	data, err := json.Marshal(value)
	return Result{Data: data}, err
}

type NPC struct {
	GeneralID, Level, Row, Col  int
	StratagemID, StratagemLevel int
	PassiveLevel, UltimateLevel int
	Troop                       battle.TroopType
	Stats                       battle.StatBlock
	Commander                   bool
}

type Encounter struct {
	Scene, Terrain, Weather, Mechanic                    string
	ConfigVersion                                        string
	Seed, Power                                          int64
	Defenders                                            []NPC
	DefenderUnits, Attackers                             []battle.SquadUnit
	Conditional                                          map[string]map[string]float64
	LoanStratagemID, LoanStratagemLevel, DurationSeconds int
	InfiniteHealth, Ignite                               bool
}

type Outcome struct {
	Replay       battle.BattleReplay
	Attackers    []battle.SquadUnit
	Damage       int64
	Won          bool
	Presentation *BattlePresentation
}

type Team struct {
	Units         []battle.SquadUnit
	Power         int64
	ConfigVersion string
	Conditional   map[string]map[string]float64
}

type PlayerTeams interface {
	Capture(context.Context, model.Role) (Team, error)
	Reserves(context.Context, model.Role, []int) (Team, error)
}

type AccountProgress interface {
	Progress(context.Context, model.Role) (account.State, error)
	SettlePVE(context.Context, model.Role, string, account.PVESettlement) (account.MutationResult, error)
	RecordTutorialTerrain(context.Context, model.Role, string, int) (account.MutationResult, error)
	CompleteTutorialTrial(context.Context, model.Role, string) (account.MutationResult, error)
	SyncStamina(context.Context, model.Role) error
}

type AssetLedger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
	Balance(context.Context, model.Role, string) (int64, error)
}

type IDGenerator interface {
	Next() (int64, error)
}

type BattleRunner interface {
	Run(context.Context, Player, Encounter) (Outcome, error)
}

type Dependencies struct {
	State    StateStore
	Accounts AccountProgress
	Assets   AssetLedger
	Teams    PlayerTeams
	IDs      IDGenerator
}

type DungeonMode interface {
	ID() string
	Validate(context.Context, Player, Command) error
	BuildEncounter(context.Context, Player, Command) (*Encounter, error)
	SettleRewards(context.Context, Player, Command, *Outcome) (Result, error)
}
