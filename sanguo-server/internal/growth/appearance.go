package growth

const (
	InnateMaxStage        = 36
	InnateLevelsPerStage  = 10
	InnateMaxLevel        = InnateMaxStage * InnateLevelsPerStage // 360
)

// InnateStageAndSubLevel 将 0..360 总等级换算为「1..36 阶」与「阶内 0..10 级」。
// 0 => (1, 0)；1..10 => (1, 1..10)；11..20 => (2, 1..10)；...；351..360 => (36, 1..10)。
func InnateStageAndSubLevel(level int) (stage, subLevel int) {
	if level <= 0 {
		return 1, 0
	}
	if level > InnateMaxLevel {
		level = InnateMaxLevel
	}
	stage = (level-1)/InnateLevelsPerStage + 1
	subLevel = (level-1)%InnateLevelsPerStage + 1
	return stage, subLevel
}

// HeroAppearance 描述武将天生自带四件套、灵玉、神器、将印随 36 阶×10 级演进的权威外观阶位。
type HeroAppearance struct {
	Equipment map[string]AppearanceTier `json:"equipment"`
	Gems      map[int]AppearanceTier    `json:"gems"`
	Weapon    AppearanceTier            `json:"weapon"`
	Seal      AppearanceTier            `json:"seal"`
}

func resolveStageTier(tiers []AppearanceTier, level int) AppearanceTier {
	stage, _ := InnateStageAndSubLevel(level)
	var chosen AppearanceTier
	for _, tier := range tiers {
		if tier.Tier == stage {
			return tier
		}
		if tier.Tier <= stage {
			chosen = tier
		}
	}
	if chosen.Tier == 0 && len(tiers) > 0 {
		return tiers[0]
	}
	return chosen
}

func (r *OperationRules) EquipmentAppearance(level int) AppearanceTier {
	return resolveStageTier(r.detail.Equipment.AppearanceTiers, level)
}

func (r *OperationRules) GemAppearance(level int) AppearanceTier {
	return resolveStageTier(r.gems.AppearanceTiers, max(1, level))
}

func (r *OperationRules) WeaponAppearance(rank int) AppearanceTier {
	return resolveStageTier(r.hero.Artifacts.AppearanceTiers, rank)
}

func (r *OperationRules) SealAppearance(rank int) AppearanceTier {
	return resolveStageTier(r.detail.SealRules.AppearanceTiers, rank)
}

// ResolveHeroAppearance 计算武将当前自带四件套、已解锁灵玉、本命神器与本命将印的全部 36 阶外观阶位。
func (r *OperationRules) ResolveHeroAppearance(accountLevel int, h Hero) HeroAppearance {
	out := HeroAppearance{
		Equipment: make(map[string]AppearanceTier, len(r.detail.Equipment.Slots)),
		Gems:      make(map[int]AppearanceTier),
		Weapon:    r.WeaponAppearance(h.WeaponRank),
		Seal:      r.SealAppearance(h.SealRank),
	}
	for slot := range r.detail.Equipment.Slots {
		out.Equipment[slot] = r.EquipmentAppearance(h.Equipment[slot].Enhance)
	}
	capacity := r.gemSlotCapacity(accountLevel, h.LegacyGemFloor)
	slotLevels := make(map[int]int, len(h.GemSlots))
	for _, row := range h.GemSlots {
		if info, ok := r.gemIDs[row.ItemID]; ok {
			slotLevels[row.Slot] = info.Level
		}
	}
	for slot := 1; slot <= capacity; slot++ {
		lvl := slotLevels[slot]
		if lvl < 1 {
			lvl = 1
		}
		out.Gems[slot] = r.GemAppearance(lvl)
	}
	return out
}
