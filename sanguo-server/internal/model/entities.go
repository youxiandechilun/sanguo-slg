package model

import "time"

// 所有业务核心表均强制携带 ServerID + 全局雪花 ID，确保后期平滑合服零重构

type Player struct {
	PlayerID    int64     `json:"player_id"`
	ServerID    int32     `json:"server_id"`
	AccountID   string    `json:"account_id"`
	Nickname    string    `json:"nickname"`
	Level       int32     `json:"level"`       // 主公账号等级（Lv.1~200），硬限制武将/装备/兵营等级上限
	AccountExp  int64     `json:"account_exp"` // 主公账号经验
	Power       int64     `json:"power"`       // 支持万亿级（int64 最大支持 922 万万亿）
	DragonJade  int64     `json:"dragon_jade"` // 龙璧（直充硬币，计入充值榜）
	Gold        int64     `json:"gold"`        // 元宝
	Copper      int64     `json:"copper"`      // 铜钱
	ShejiCoins  int64     `json:"sheji_coins"` // 社稷币
	LegionID    int64     `json:"legion_id"`
	MainStageID int32     `json:"main_stage_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PlayerGeneral 玩家持有的独立武将实例（品阶永久固定不可升品；不同品阶同源名将可自由同队上阵）
type PlayerGeneral struct {
	ID           int64  `json:"id"`
	ServerID     int32  `json:"server_id"`
	PlayerID     int64  `json:"player_id"`
	GeneralCfgID int32  `json:"general_cfg_id"`
	Level        int32  `json:"level"`        // 全6档统一封顶 Lv.200，硬受主公账号等级 Player.Level 限制
	BreakTier    int32  `json:"break_tier"`   // 突破品阶（统一封顶 18 阶）
	Cultivation  int32  `json:"cultivation"`  // 同品内部冲天重数（全6档统一封顶 15 重天，绝不跨品阶）
	PassiveLv    int32  `json:"passive_lv"`   // 天赋被动等级
	UltLv        int32  `json:"ult_lv"`       // 专属大招等级
	StratagemID  int32  `json:"stratagem_id"` // 1 槽自由锦囊
	GrowthJSON   string `json:"growth_json"`  // 24 条养成线灵活扩展载荷（MySQL JSON 列）
}

// ShejiCity 社稷百城归属状态（单人限占 1 城）
type ShejiCity struct {
	ServerID       int32     `json:"server_id"`
	CityID         int32     `json:"city_id"` // 1..100
	Tier           string    `json:"tier"`    // mythic | legend | epic | rare | normal
	OwnerPlayerID  int64     `json:"owner_player_id"`
	OccupiedAt     time.Time `json:"occupied_at"`
	ShieldUntil    time.Time `json:"shield_until"`     // 30 分钟免战保护罩
	FatigueStartAt time.Time `json:"fatigue_start_at"` // 神话/传说城占满 4 小时开始驻守疲惫
}
