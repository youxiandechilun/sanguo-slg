package account

import (
	"errors"
	"time"

	"sanguo-server/internal/model"
)

var (
	ErrInvalid         = errors.New("无效的账号请求")
	ErrUnauthorized    = errors.New("凭证无效或已过期")
	ErrQualification   = errors.New("渠道尚未授权进入游戏")
	ErrNotFound        = errors.New("区服或角色不存在")
	ErrMaintenance     = errors.New("区服维护中")
	ErrRoleConflict    = errors.New("该区服已有角色或昵称已被使用")
	ErrRequestConflict = errors.New("请求号已用于其他操作")
	ErrUnavailable     = errors.New("当前不可领取或操作")
	ErrStaminaQuote    = errors.New("体力购买价格已变化，请重新确认")
	ErrTutorial        = errors.New("尚未达到引导条件")
)

const (
	ServerOpen = 1 + iota
	ServerMaintenance
	ServerMerged
	ServerRecommended
)

type Server struct {
	ID       int64     `json:"server_id"`
	Name     string    `json:"name"`
	Status   int       `json:"status"`
	TargetID int64     `json:"target_server_id,omitempty"`
	OpenedAt time.Time `json:"opened_at"`
}

type RoleCard struct {
	model.Role
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Level    int    `json:"level"`
	Archived bool   `json:"archived,omitempty"`
}

type LoginResult struct {
	Servers []Server   `json:"servers"`
	Roles   []RoleCard `json:"roles"`
}

type Session struct {
	ID         int64
	ActivityID int64
	Day        int
	Role       model.Role
	AccountID  string
	Digest     [32]byte
	ExpiresAt  time.Time
}

type SelectedRole struct {
	Role      RoleCard  `json:"role"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type MutationResult struct {
	Level       int   `json:"level"`
	Experience  int64 `json:"account_exp"`
	MainClears  int   `json:"main_clears"`
	Stamina     int64 `json:"stamina"`
	StaminaBuys int   `json:"stamina_buys"`
}

type State struct {
	RoleCard
	Experience    int64
	MainClears    int
	VIP           int
	LegionID      int64
	StaminaAnchor int64
	StaminaBonus  int64
	StaminaDay    int
	MealBits      uint8
	StaminaBuys   int
	TutorialFlags uint8
	OfferShown    bool
	// OpenedAt records the origin opening calendar even after routing to another server.
	OpenedAt time.Time
}

type Status struct {
	RoleCard
	Experience    int64      `json:"account_exp"`
	NextLevelAt   int64      `json:"next_level_at,omitempty"`
	MainClears    int        `json:"main_clears"`
	VIP           int        `json:"vip_level"`
	Stamina       int64      `json:"stamina"`
	StaminaCap    int64      `json:"stamina_cap"`
	NextStamina   *time.Time `json:"next_stamina_at,omitempty"`
	StaminaBuys   int        `json:"stamina_buys"`
	PurchaseLimit int        `json:"stamina_buy_limit"`
	NextBuyCost   int64      `json:"next_stamina_buy_gold,omitempty"`
	Meals         []Meal     `json:"meals"`
	Tutorial      Tutorial   `json:"tutorial"`
	Home          []Building `json:"home"`
	OpeningOffer  bool       `json:"opening_offer"`
}

type Meal struct {
	Index     int       `json:"meal"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Quantity  int64     `json:"quantity"`
	Claimed   bool      `json:"claimed"`
	Available bool      `json:"available"`
}

type Building struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Unlocked     bool          `json:"unlocked"`
	Destinations []Destination `json:"destinations"`
}

type Destination struct {
	ID       string `json:"id"`
	Unlocked bool   `json:"unlocked"`
}

type Tutorial struct {
	Step      string `json:"step,omitempty"`
	Available bool   `json:"available"`
}

const (
	trialDone = 1 << iota
	firstDrawDone
	guidedTenDone
	terrainDone
	cityDone
)

type ProgressMode string

const (
	MainFirst  ProgressMode = "main_first"
	MainRepeat ProgressMode = "main_repeat"
	Elite      ProgressMode = "elite"
	Passive    ProgressMode = "passive"
)

// PVESettlement is populated by the authoritative encounter/reward service.
type PVESettlement struct {
	Mode         ProgressMode `json:"mode"`
	StaminaSpent int64        `json:"stamina_spent"`
	Experience   int64        `json:"experience"`
	MainStage    int          `json:"main_stage"`
}
