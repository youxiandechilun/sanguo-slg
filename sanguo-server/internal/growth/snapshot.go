// Package growth builds authoritative battle panels from stored progression and immutable design tables.
package growth

// Account belongs to one original character. Only earned ranks, IDs and choices are accepted.
type Account struct {
	Level         int                  `json:"level"`
	VIP           int                  `json:"vip,omitempty"`
	Titles        []string             `json:"titles,omitempty"`
	ServerDay     int                  `json:"server_day,omitempty"`
	ClearedStage  int                  `json:"cleared_stage,omitempty"`
	Barracks      map[string]int       `json:"barracks,omitempty"`
	EliteRanks    map[string]int       `json:"elite_ranks,omitempty"`
	Siege         map[string]int       `json:"siege,omitempty"`
	Formations    map[int]int          `json:"formations,omitempty"`
	OwnedStars    map[int]int          `json:"owned_stars,omitempty"`
	PeakAwakening map[int]int          `json:"peak_awakening,omitempty"`
	MountRank     int                  `json:"mount_rank,omitempty"`
	Mounts        []int                `json:"mounts,omitempty"`
	TreasureRank  int                  `json:"treasure_rank,omitempty"`
	Treasures     []string             `json:"treasures,omitempty"`
	NobilityRank  int                  `json:"nobility_rank,omitempty"`
	Honors        []string             `json:"honors,omitempty"`
	Residence     map[int]int          `json:"residence,omitempty"`
	AdvisorID     int                  `json:"advisor_id,omitempty"`
	AdvisorRank   int                  `json:"advisor_rank,omitempty"`
	LordEquipment map[string]LordPiece `json:"lord_equipment,omitempty"`
	BannerStars   int                  `json:"banner_stars,omitempty"`
	SoulLevel     int                  `json:"soul_level,omitempty"`
	Artifacts     map[string]int       `json:"artifacts,omitempty"`
	Antiques      map[string]int       `json:"antiques,omitempty"`
	Technology    map[string]string    `json:"technology,omitempty"`
	MountTack     map[string]int       `json:"mount_tack,omitempty"`
}

type Formation struct {
	CommanderGeneralID  int    `json:"commander_general_id,omitempty"`
	Side                int    `json:"side"`
	FormationID         int    `json:"formation_id,omitempty"`
	Heroes              []Hero `json:"heroes"`
	TreasureID          string `json:"treasure_id,omitempty"`
	TreasureLegacyStars int    `json:"treasure_legacy_stars,omitempty"`
	MountTrait          int    `json:"mount_trait,omitempty"`
	VanguardGeneralID   int    `json:"vanguard_general_id,omitempty"`
}

type Hero struct {
	GemSlots            []GemSlot        `json:"gem_slots,omitempty"`
	WeaponInstanceID    string           `json:"weapon_instance_id,omitempty"`
	SealInstanceID      string           `json:"seal_instance_id,omitempty"`
	StratagemInstanceID string           `json:"stratagem_instance_id,omitempty"`
	UnitID              string           `json:"unit_id"`
	GeneralID           int              `json:"general_id"`
	Level               int              `json:"level"`
	Stars               int              `json:"stars"`
	Potential           int              `json:"potential,omitempty"`
	Divine              int              `json:"divine,omitempty"`
	Awakening           int              `json:"awakening,omitempty"`
	Slot                int              `json:"slot"` // lane*4+column, both sides from their own rear.
	PassiveLevel        int              `json:"passive_level,omitempty"`
	UltimateLevel       int              `json:"ultimate_level,omitempty"`
	StratagemID         int              `json:"stratagem_id,omitempty"`
	StratagemLevel      int              `json:"stratagem_level,omitempty"`
	WeaponRank          int              `json:"weapon_rank,omitempty"`
	WeaponForm          string           `json:"weapon_form,omitempty"` // "exclusive" or a generic shape ID
	Gems                []string         `json:"gems,omitempty"`        // owned physical items resolved to their template IDs
	LegacyGemFloor      int              `json:"legacy_gem_floor,omitempty"`
	Equipment           map[string]Piece `json:"equipment,omitempty"`
	Talents             map[string][]int `json:"talents,omitempty"`
	SealID              string           `json:"seal_id,omitempty"`
	SealRank            int              `json:"seal_rank,omitempty"`
	EliteTroop          string           `json:"elite_troop,omitempty"`
	EliteRank           int              `json:"elite_rank,omitempty"`
}

type Piece struct {
	InstanceID string  `json:"instance_id,omitempty"`
	Quality    string  `json:"quality"`
	Enhance    int     `json:"enhance"`
	Refine     int     `json:"refine"`
	Affixes    []Affix `json:"affixes,omitempty"`
}

type GemSlot struct {
	Slot       int    `json:"slot"` // one-based
	InstanceID string `json:"instance_id"`
	ItemID     string `json:"item_id"`
}

// Roll is the stored zero-based step within the configured tier interval, never a floating stat value.
type Affix struct {
	Stat string `json:"stat"`
	Tier int    `json:"tier"`
	Roll int    `json:"roll"`
}

type LordPiece struct {
	Enhance          int    `json:"enhance"`
	Refine           int    `json:"refine"`
	GemID            string `json:"gem_id,omitempty"`
	GemLevel         int    `json:"gem_level,omitempty"`
	InscriptionID    string `json:"inscription_id,omitempty"`
	InscriptionLevel int    `json:"inscription_level,omitempty"`
}
