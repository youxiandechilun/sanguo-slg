package recruit

import "errors"

type HallID string
type Payment string

const (
	NormalHall   HallID = "normal_recruit"
	AdvancedHall HallID = "advanced_recruit"

	PayFree   Payment = "free"
	PayToken  Payment = "token"
	PayCopper Payment = "copper"
	PayGold   Payment = "gold"

	FirstSingle = "free_first_single"
	GuidedTen   = "first_guided_ten"
)

var (
	ErrInvalid         = errors.New("invalid recruit request")
	ErrConflict        = errors.New("recruit request conflicts with an existing receipt")
	ErrDailyLimit      = errors.New("daily copper recruit limit reached")
	ErrTutorial        = errors.New("recruit tutorial not available")
	ErrAlreadyOwned    = errors.New("general already owned")
	ErrAlreadyAtTarget = errors.New("general already at target stars")
	ErrRoleUnavailable = errors.New("recruit role unavailable")
)

type DrawRequest struct {
	RequestID       string  `json:"request_id"`
	HallID          HallID  `json:"hall_id"`
	DrawCount       int     `json:"draw_count"`
	PaymentMethod   Payment `json:"payment_method"`
	TutorialTrigger string  `json:"tutorial_trigger,omitempty"`
}

type SynthesizeRequest struct {
	RequestID string `json:"request_id"`
	GeneralID int    `json:"general_id"`
}

type Pity struct {
	Blue   int `json:"blue"`
	Purple int `json:"purple"`
	Red    int `json:"red"`
}

type Cost struct {
	Asset  string `json:"asset"`
	Amount int64  `json:"amount"`
}

type DrawResult struct {
	GeneralID int    `json:"general_id"`
	Quality   string `json:"quality"`
	New       bool   `json:"new"`
	Star      int    `json:"star,omitempty"`
	Shards    int64  `json:"shards"`
}

type DrawReceipt struct {
	RequestID       string       `json:"request_id"`
	HallID          HallID       `json:"hall_id"`
	TutorialTrigger string       `json:"tutorial_trigger,omitempty"`
	Cost            Cost         `json:"cost"`
	Pity            Pity         `json:"pity"`
	Results         []DrawResult `json:"results"`
}

type GeneralReceipt struct {
	RequestID string `json:"request_id"`
	GeneralID int    `json:"general_id"`
	Star      int    `json:"star"`
	Shards    int64  `json:"shards"`
}

type quality uint8

const (
	white quality = iota
	green
	blue
	purple
	red
	gold
	qualityCount
)

var qualities = [qualityCount]string{"white", "green", "blue", "purple", "red", "gold"}

type general struct {
	id      int
	quality quality
	shard   string
}

type hall struct {
	HallID           HallID         `json:"hall_id"`
	CostItem         string         `json:"cost_item"`
	CopperSingleCost int64          `json:"copper_single_cost"`
	CopperDailyLimit int            `json:"copper_daily_limit"`
	GoldSingleCost   int64          `json:"gold_single_cost"`
	GoldTenCost      int64          `json:"gold_ten_cost"`
	PityBlue         int            `json:"pity_blue"`
	PityPurple       int            `json:"pity_purple"`
	PityRed          int            `json:"pity_red_hard"`
	Allowed          []string       `json:"allowed_qualities"`
	Weights          map[string]int `json:"weights_bps"`

	cumulative [qualityCount]int
}

type tutorialRule struct {
	HallID       HallID `json:"hall_id"`
	Trigger      string `json:"trigger"`
	Slot         int    `json:"slot"`
	GeneralID    int    `json:"general_id"`
	Charged      bool   `json:"charged"`
	CostItem     string `json:"cost_item"`
	CostQuantity int64  `json:"cost_quantity"`
}

type HallState struct {
	ID         int64
	Pity       Pity
	CopperDate int
	CopperUsed int
}

type OwnedGeneral struct {
	InstanceID int64
	GeneralID  int
	Star       int
}

type requestScope string

const (
	publicScope requestScope = "public"
	grantScope  requestScope = "grant"
)

type requestPayload struct {
	Operation string  `json:"operation"`
	HallID    HallID  `json:"hall_id,omitempty"`
	DrawCount int     `json:"draw_count,omitempty"`
	Payment   Payment `json:"payment,omitempty"`
	Tutorial  string  `json:"tutorial,omitempty"`
	GeneralID int     `json:"general_id,omitempty"`
	Quantity  int64   `json:"quantity,omitempty"`
	Target    int     `json:"target,omitempty"`
}

type Receipt struct {
	ID        int64
	Scope     requestScope
	RequestID string
	Hash      [32]byte
	HallID    HallID
	Tutorial  string
	Result    receiptResult
}

type receiptResult struct {
	Draw     *DrawReceipt    `json:"draw,omitempty"`
	General  *GeneralReceipt `json:"general,omitempty"`
	PityHits []bool          `json:"pity_hits,omitempty"`
}
