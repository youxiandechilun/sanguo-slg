package formation

import (
	"errors"
	"maps"
	"slices"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/model"
)

var (
	ErrInvalid   = errors.New("编队数据无效")
	ErrOwnership = errors.New("编队包含未持有的武将或物品")
	ErrStale     = errors.New("编队版本已更新，请刷新后重试")
	ErrConflict  = errors.New("请求号已用于另一项操作")
	ErrNotReady  = errors.New("编队尚未满足出战或驻防条件")
)

type Mode string

const (
	PVE       Mode = "pve"
	Arena     Mode = "arena"
	Sheji     Mode = "sheji"
	Sandtable Mode = "sandtable"
	Imperial  Mode = "imperial"
)

type Selection struct {
	Row                 int   `json:"row"`
	Col                 int   `json:"col"`
	GeneralInstanceID   int64 `json:"general_instance_id"`
	StratagemInstanceID int64 `json:"stratagem_instance_id,omitempty"`
}

type OwnedGeneral struct {
	InstanceID int64 `json:"general_instance_id"`
	GeneralID  int   `json:"general_id"`
	Stars      int   `json:"stars"`
}

type Squad struct {
	Members             []Selection `json:"slots"`
	FormationID         int         `json:"formation_id,omitempty"`
	CommanderInstanceID int64       `json:"commander_instance_id,omitempty"`
	VanguardInstanceID  int64       `json:"vanguard_instance_id,omitempty"`
	TreasureID          string      `json:"treasure_id,omitempty"`
	MountTrait          int         `json:"mount_trait,omitempty"`
}

type Draft struct {
	Squads []Squad `json:"squads"`
}

type Preset struct {
	Mode    Mode  `json:"mode"`
	Version int64 `json:"version"`
	Draft   Draft `json:"draft"`
	legacy  *lineup
}

type SaveRequest struct {
	RequestID string `json:"request_id"`
	Mode      Mode   `json:"mode"`
	Version   int64  `json:"version"`
	Draft     Draft  `json:"draft"`
}

type PublishRequest struct {
	RequestID string `json:"request_id"`
	Version   int64  `json:"version"`
}

type WriteResult struct {
	Version int64 `json:"version"`
}

type SnapshotSource struct {
	GrowthRevision int64  `json:"growth_revision"`
	CatalogVersion string `json:"catalog_version"`
	ServerDay      int    `json:"server_day"`
	Level          int    `json:"level"`
	VIP            int    `json:"vip_level"`
	MainClears     int    `json:"main_clears"`
}

type Snapshot struct {
	ID            int64           `json:"snapshot_id"`
	Role          model.Role      `json:"role"`
	Mode          Mode            `json:"mode"`
	PresetVersion int64           `json:"preset_version"`
	Source        SnapshotSource  `json:"source"`
	Squads        []growth.Result `json:"squads"`
	Power         []int64         `json:"squad_power"`
}

// BattleUnits returns detached units per independent deployment. Downstream battle
// state may update team side, carry state and conditional modifiers.
func (s Snapshot) BattleUnits(subteam, side int) ([]battle.SquadUnit, error) {
	if subteam < 0 || subteam >= len(s.Squads) || side < 0 || side > 1 || len(s.Squads[subteam].Units) == 0 {
		return nil, ErrNotReady
	}
	squad := s.Squads[subteam]
	units := slices.Clone(squad.Units)
	for i := range units {
		units[i].Side = side
		units[i].Carry = nil
		units[i].Modifiers = maps.Clone(squad.Conditional[units[i].UnitID])
	}
	return units, nil
}

type roleState struct {
	source  SnapshotSource
	account growth.Account
	heroes  map[int64]growth.Hero
}

type defense struct {
	Preset   Preset
	Snapshot Snapshot
}

type receipt struct {
	ID          int64
	Fingerprint [32]byte
	Result      WriteResult
}
