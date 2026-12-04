package battle

// Presentation records the starting formation used by a replay.
type Presentation struct {
	SceneType     string        `json:"scene_type"`
	Terrain       string        `json:"terrain,omitempty"`
	ConfigVersion string        `json:"config_version"`
	InitialUnits  []InitialUnit `json:"initial_units"`
}

type InitialUnit struct {
	UnitID    string    `json:"unit_id"`
	GeneralID int       `json:"general_id"`
	Name      string    `json:"name"`
	Side      int       `json:"side"`
	Row       int       `json:"row"`
	Col       int       `json:"col"`
	Troop     TroopType `json:"troop"`
}

func (req BattleRequest) Presentation(configVersion string) *Presentation {
	initial := make([]InitialUnit, 0, len(req.Attackers)+len(req.Defenders))
	for side, team := range [2][]SquadUnit{req.Attackers, req.Defenders} {
		for _, unit := range team {
			initial = append(initial, InitialUnit{
				UnitID: unit.UnitID, GeneralID: unit.GeneralID, Name: unit.Name, Side: side,
				Row: unit.Row, Col: unit.Col, Troop: unit.Troop,
			})
		}
	}
	return &Presentation{SceneType: req.SceneType, Terrain: req.Terrain, ConfigVersion: configVersion, InitialUnits: initial}
}
