package inventory

import (
	"errors"
	"time"

	"sanguo-server/internal/model"
)

type Role = model.Role

const (
	DragonJade     = "dragon_jade"
	Gold           = "gold"
	Copper         = "copper"
	ShejiCoins     = "sheji_coins"
	SandtableMerit = "sandtable_merit"
	ImperialSeal   = "imperial_seal"
	Stamina        = "stamina"
)

var walletAssets = [...]string{DragonJade, Gold, Copper, ShejiCoins, SandtableMerit, ImperialSeal, Stamina}

const (
	maxRequestID  = 128
	maxMovements  = 256
	overflowPage  = 50
	scopeWallet   = "wallet"
	scopeOverflow = "overflow"
	scopeRoster   = "roster"
)

var (
	ErrInvalid      = errors.New("inventory request is invalid")
	ErrNotFound     = errors.New("inventory resource was not found")
	ErrInsufficient = errors.New("inventory balance is insufficient")
	ErrOverflow     = errors.New("inventory capacity or integer limit exceeded")
	ErrConflict     = errors.New("inventory request id was already used for a different operation")
	ErrUnavailable  = errors.New("inventory operation is unavailable")
)

type Delta struct {
	Asset  string `json:"item_id"`
	Amount int64  `json:"quantity"`
}

type Balance struct {
	Asset  string `json:"item_id"`
	Amount int64  `json:"quantity"`
}

type Parcel struct {
	ID int64 `json:"parcel_id,string"`
	Balance
	ExpiresAt time.Time `json:"expires_at"`
}

type Bag struct {
	Balances     []Balance `json:"balances"`
	Overflow     []Parcel  `json:"overflow_mail"`
	NextOverflow string    `json:"next_overflow,omitempty"`
}

type OpenRequest struct {
	Asset    string `json:"item_id"`
	Quantity int64  `json:"quantity"`
	Choice   string `json:"choice,omitempty"`
}

type ExchangeRequest struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Units int64  `json:"quantity"`
}

type Wallet [len(walletAssets)]int64

type LedgerLine struct {
	Asset           string
	Amount, Balance int64
	Scope           string
}

type Receipt struct {
	RequestID   string
	Fingerprint [32]byte
	Reason      string
	At          time.Time
}

type Mutation struct {
	Wallet   *Wallet
	Stacks   []Balance
	Overflow []Parcel
	Claim    *Parcel
	Lines    []LedgerLine
}
