package liveops

import (
	"errors"
	"time"
)

var (
	ErrMergeInvalid    = errors.New("合服批次参数无效")
	ErrMergeIneligible = errors.New("区服不满足合服条件")
	ErrMergeWindow     = errors.New("当前不在已授权的合服维护窗口")
	ErrMergeConflict   = errors.New("合服批次与既有计划或区服状态冲突")
	ErrMergeUnsettled  = errors.New("仍有未结算活动或资金，暂不能切服")
	ErrMergeReconcile  = errors.New("合服资产或玩家数据对账失败")
)

type MergeRequest struct {
	BatchID             string  `json:"batch_id"`
	Sources             []int64 `json:"source_ids"`
	Target              int64   `json:"target_id"`
	WindowMonday        string  `json:"window_monday,omitempty"`
	ConfirmNeighborhood bool    `json:"confirm_neighborhood"`
}

type MergeServer struct {
	ID          int64     `json:"server_id"`
	Name        string    `json:"name"`
	Status      int       `json:"status"`
	OpenedAt    time.Time `json:"opened_at"`
	ActiveDays  int       `json:"days_with_recorded_activity"`
	ActivitySum int64     `json:"seven_day_active_total"`
	MeanDAU     float64   `json:"seven_day_mean_dau"`
}

type MergeSnapshot struct {
	Hot              int64     `json:"hot_roles"`
	Cold             int64     `json:"cold_roles"`
	Generals         int64     `json:"generals"`
	Formations       int64     `json:"formations"`
	Stacks           int64     `json:"stacks"`
	Overflow         int64     `json:"overflow"`
	LegacyItems      int64     `json:"legacy_items"`
	StackUnits       string    `json:"stack_units"`
	OverflowUnits    string    `json:"overflow_units"`
	LegacyUnits      string    `json:"legacy_units"`
	LedgerRows       int64     `json:"ledger_rows"`
	LedgerDelta      string    `json:"ledger_delta"`
	LedgerWatermark  int64     `json:"ledger_watermark"`
	GrantedHistories int64     `json:"claimed_replies"`
	GeneralAudits    int64     `json:"recruit_receipts"`
	PaidOrders       int64     `json:"paid_orders"`
	FrozenGold       string    `json:"frozen_gold"`
	Mail             int64     `json:"mail"`
	UnclaimedMail    int64     `json:"unclaimed_mail"`
	Legions          int64     `json:"legions"`
	Members          int64     `json:"legion_members"`
	Wallet           [7]string `json:"wallet_dragon_jade_gold_copper_sheji_sandtable_imperial_stamina"`
}

type MergePlan struct {
	ID             int64          `json:"id,string,omitempty"`
	Request        MergeRequest   `json:"request"`
	Servers        []MergeServer  `json:"servers"`
	WindowFrom     time.Time      `json:"window_start"`
	WindowUntil    time.Time      `json:"window_end"`
	Stage          string         `json:"stage"`
	Blockers       []string       `json:"blockers,omitempty"`
	Before         *MergeSnapshot `json:"before,omitempty"`
	After          *MergeSnapshot `json:"after,omitempty"`
	RenamedRoles   int64          `json:"renamed_roles,omitempty"`
	RenamedLegions int64          `json:"renamed_legions,omitempty"`
	Archived       int64          `json:"archived,omitempty"`
	AppliedAt      *time.Time     `json:"applied_at,omitempty"`
	ConfigVersion  string         `json:"config_version,omitempty"`
}

type FoldedMergeSource struct {
	ServerID int64
	Cutover  time.Time
}

type mergeStatus uint8

const (
	mergePlanned mergeStatus = iota + 1
	mergeFrozen
	mergeCommitted
	mergeAborted
)

type mergeRecord struct {
	Plan   MergePlan
	Hash   [32]byte
	Status mergeStatus
}
