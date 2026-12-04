package growth

import (
	"errors"
	"time"

	"sanguo-server/internal/inventory"
)

var (
	ErrOperationInvalid       = errors.New("invalid growth operation")
	ErrOperationLocked        = errors.New("growth operation prerequisites not met")
	ErrOperationConflict      = errors.New("growth operation conflicts with existing data")
	ErrGrowthVersion          = errors.New("growth state version changed")
	ErrGrowthOwner            = errors.New("growth role or character unavailable")
	ErrGrowthRefundUnverified = errors.New("legacy growth spend coverage could not be verified")
)

type OperationRequest struct {
	RequestID       string       `json:"request_id"`
	Action          string       `json:"action"`
	Key             string       `json:"key,omitempty"`
	Slot            string       `json:"slot,omitempty"`
	ItemID          string       `json:"item_id,omitempty"`
	ProjectID       string       `json:"project_id,omitempty"`
	InstanceID      string       `json:"instance_id,omitempty"`
	Quote           string       `json:"quote,omitempty"`
	ModuleID        int          `json:"module_id,omitempty"`
	GeneralID       int          `json:"general_id,omitempty"`
	TargetGeneralID int          `json:"target_general_id,omitempty"`
	TargetRank      int          `json:"target_rank,omitempty"`
	Count           int          `json:"count,omitempty"`
	Choice          int          `json:"choice,omitempty"`
	ExpectedVersion int64        `json:"expected_version"`
	Ingredients     []Ingredient `json:"ingredients,omitempty"`
	KeepSlots       []int        `json:"keep_slots,omitempty"`
}

type Ingredient struct {
	Asset       string `json:"asset"`
	Quantity    int64  `json:"quantity"`
	UseReserved bool   `json:"use_reserved,omitempty"`
}

type PhysicalItem struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	ItemID         string `json:"item_id"`
	Slot           string `json:"slot,omitempty"`
	GeneralID      int    `json:"general_id,omitempty"`
	BoundGeneralID int    `json:"bound_general_id,omitempty"`
	Level          int    `json:"level,omitempty"`
	Rank           int    `json:"rank,omitempty"`
	Piece          Piece  `json:"piece,omitempty"`
}

type PhysicalStratagem struct {
	ID       int64
	ConfigID int
	Level    int
}

type AcademyProject struct {
	Target string            `json:"target"`
	Quoted map[string]string `json:"quoted"`
	Paid   map[string]string `json:"paid"`
}

type OperationState struct {
	Account         Account                   `json:"account"`
	Hero            *Hero                     `json:"hero,omitempty"`
	TargetHero      *Hero                     `json:"target_hero,omitempty"`
	Ranks           map[string]int            `json:"ranks"`
	Numbers         map[string]int64          `json:"numbers"`
	PendingAffixes  map[string][]Affix        `json:"pending_affixes"`
	AcademyProjects map[string]AcademyProject `json:"academy_projects"`
	Items           map[string]PhysicalItem   `json:"items"`
	Residence       *ResidenceProgress        `json:"residence,omitempty"`
	Now             time.Time                 `json:"-"`
	Balances        map[string]int64          `json:"-"`
	Roll            func(int) (int, error)    `json:"-"`
	NewInstanceID   string                    `json:"-"`
}

type OperationPlan struct {
	Costs        []inventory.Delta
	TargetRank   int
	Refundable   bool
	Inspect      bool
	Quote        string
	StaminaBonus *int64
	MetadataOnly bool
}

type OperationResult struct {
	RequestID    string             `json:"request_id"`
	Version      int64              `json:"version"`
	Changes      []inventory.Delta  `json:"changes,omitempty"`
	Detached     []string           `json:"detached_instances,omitempty"`
	NewInstances []string           `json:"new_instances,omitempty"`
	Quote        string             `json:"quote,omitempty"`
	Hero         *Hero              `json:"hero,omitempty"`
	TargetHero   *Hero              `json:"target_hero,omitempty"`
	Account      *Account           `json:"account,omitempty"`
	Residence    *ResidenceProgress `json:"residence,omitempty"`
}

type GrowthStatus struct {
	Version int64          `json:"version"`
	State   OperationState `json:"growth"`
}

type GrowthItemPage struct {
	Items       []PhysicalItem `json:"items"`
	NextAfterID int64          `json:"next_after_id,string,omitempty"`
}

type RebirthPreview struct {
	Version   int64             `json:"version"`
	GeneralID int               `json:"general_id"`
	Refunds   []inventory.Delta `json:"refunds"`
	Detached  []string          `json:"detached_instances"`
}

type roleState struct {
	Account  Account
	OpenedAt time.Time
}

type growthMeta struct {
	ID              int64                     `json:"-"`
	Version         int64                     `json:"-"`
	Ranks           map[string]int            `json:"ranks"`
	Numbers         map[string]int64          `json:"numbers"`
	PendingAffixes  map[string][]Affix        `json:"pending_affixes"`
	AcademyProjects map[string]AcademyProject `json:"academy_projects"`
	RefundCoverage  map[int]refundCoverage    `json:"refund_coverage,omitempty"`
	Residence       *ResidenceProgress        `json:"residence,omitempty"`
}

type growthReceipt struct {
	ID      int64
	Hash    [32]byte
	Result  OperationResult
	Upgrade *growthUpgradeFact
}

type growthUpgradeFact struct {
	ModuleID   int `json:"module_id"`
	TargetRank int `json:"target_rank"`
}
