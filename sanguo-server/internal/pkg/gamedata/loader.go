package gamedata

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

type GeneralCfg struct {
	ID                int     `json:"id"`
	Name              string  `json:"name"`
	Faction           string  `json:"faction"`             // wei | shu | wu | qun
	Quality           string  `json:"quality"`             // white | green | blue | purple | red | gold（6档永久固定不可升品）
	QualityLabel      string  `json:"quality_label"`       // 偏将 | 校尉 | 良将 | 名将 | 无双 | 至尊
	Aptitude          int     `json:"aptitude"`            // 6 | 10 | 12 | 15 | 18 | 22
	Prefix            string  `json:"prefix"`              // 偏将· | 校尉· | 骁锐· | 破军· | 无双· | 特殊尊号 | 至尊尊号
	IsSpecialName     bool    `json:"is_special_name"`     // 是否为特殊尊号武将
	CanUpgradeQuality bool    `json:"can_upgrade_quality"` // 永久为 false，禁止跨品阶升级
	ObtainChannel     string  `json:"obtain_channel"`      // normal_recruit | advanced_recruit | recharge_rank
	Troop             string  `json:"troop"`               // spear | cav | archer | shield
	MaxLevel          int     `json:"max_level"`           // 全6档统一封顶 200（同时受主公账号等级硬限制）
	MaxCultivation    int     `json:"max_cultivation"`     // 全6档统一封顶 15 重天（冲天）
	BaseQualityMul    float64 `json:"base_quality_mul"`
	MaxCultivationMul float64 `json:"max_cultivation_mul"`
	BaseHP            float64 `json:"base_hp"`
	BaseATK           float64 `json:"base_atk"`
	BaseDEF           float64 `json:"base_def"`
	BaseSPD           float64 `json:"base_spd"`
	PassiveName       string  `json:"passive_name"`
	UltName           string  `json:"ult_name"`
	UltRatioLv1       float64 `json:"ult_ratio_lv1"`
	UltRatioMax       float64 `json:"ult_ratio_max"`
	WeaponName        string  `json:"weapon_name"`
}

// EffectiveMaxHeroLevel 计算某武将在当前主公账号等级下的实际可升等级上限
func (g GeneralCfg) EffectiveMaxHeroLevel(accountLevel int) int {
	if accountLevel < 1 {
		accountLevel = 1
	}
	if accountLevel < g.MaxLevel {
		return accountLevel
	}
	return g.MaxLevel
}

type StratagemCfg struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"` // terrain | combat | utility
	Quality  string  `json:"quality"`  // rare | epic | legend
	Lv1Val   float64 `json:"lv1_val"`
	Lv10Val  float64 `json:"lv10_val"`
	Effect   string  `json:"effect"`
}

type CityTierCfg struct {
	Tier              string  `json:"tier"` // mythic | legend | epic | rare | normal
	Count             int     `json:"count"`
	IDStart           int     `json:"id_start"`
	IDEnd             int     `json:"id_end"`
	NPCPowerRatio     float64 `json:"npc_power_ratio"`
	ResourceRate      int     `json:"resource_per_hour"`
	ScoreRate         int     `json:"score_per_hour"`
	ShieldMinutes     int     `json:"shield_minutes"`
	FatigueEnabled    bool    `json:"fatigue_enabled"`
	FatigueStartHours int     `json:"fatigue_start_hours"`
	FatigueDefDrop    float64 `json:"fatigue_def_drop_per_hour"`
	FatigueDefCap     float64 `json:"fatigue_def_drop_cap"`
}

// Store 内存只读共享配置表，支持 GM 后台热重载
type Store struct {
	reloadMu sync.Mutex
	dir      string
	current  atomic.Pointer[dataSnapshot]
}

type dataSnapshot struct {
	battle     BattleTables
	generals   map[int]GeneralCfg
	stratagems map[int]StratagemCfg
	cityTiers  []CityTierCfg
}

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Reload() error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	version, err := configDigest(s.dir)
	if err != nil {
		return err
	}
	var generals []GeneralCfg
	if err := readJSON(filepath.Join(s.dir, "generals.json"), &generals); err != nil {
		return fmt.Errorf("load generals.json: %w", err)
	}
	var stratagems []StratagemCfg
	if err := readJSON(filepath.Join(s.dir, "stratagems.json"), &stratagems); err != nil {
		return fmt.Errorf("load stratagems.json: %w", err)
	}
	var cityTiers []CityTierCfg
	if err := readJSON(filepath.Join(s.dir, "cities_sheji.json"), &cityTiers); err != nil {
		return fmt.Errorf("load cities_sheji.json: %w", err)
	}

	gMap := make(map[int]GeneralCfg, len(generals))
	for _, g := range generals {
		gMap[g.ID] = g
	}
	stMap := make(map[int]StratagemCfg, len(stratagems))
	for _, st := range stratagems {
		stMap[st.ID] = st
	}

	combat, err := loadBattleTables(s.dir, version)
	if err != nil {
		return err
	}
	after, err := configDigest(s.dir)
	if err != nil {
		return err
	}
	if after != version {
		return fmt.Errorf("configuration changed during reload; previous snapshot retained")
	}
	s.current.Store(&dataSnapshot{battle: combat, generals: gMap, stratagems: stMap, cityTiers: cityTiers})
	return nil
}

func (s *Store) Summary() map[string]int {
	current := s.current.Load()
	return map[string]int{
		"generals":   len(current.generals),
		"stratagems": len(current.stratagems),
		"city_tiers": len(current.cityTiers),
	}
}

func readJSON(path string, target any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, target)
}
