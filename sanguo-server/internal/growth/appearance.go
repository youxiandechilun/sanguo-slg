package growth

// HeroAppearance 描述武将天生自带四件套、灵玉、神器、将印随升级/进阶演进的权威外观阶位。
type HeroAppearance struct {
	Equipment map[string]AppearanceTier `json:"equipment"`
	Gems      map[int]AppearanceTier    `json:"gems"`
	Weapon    AppearanceTier            `json:"weapon"`
	Seal      AppearanceTier            `json:"seal"`
}

func (r *OperationRules) EquipmentAppearance(quality string) AppearanceTier {
	if quality == "" && len(r.detail.Equipment.Qualities) > 0 {
		quality = r.detail.Equipment.Qualities[0]
	}
	for _, tier := range r.detail.Equipment.AppearanceTiers {
		if tier.Quality == quality {
			return tier
		}
	}
	if len(r.detail.Equipment.AppearanceTiers) > 0 {
		return r.detail.Equipment.AppearanceTiers[0]
	}
	return AppearanceTier{Tier: 1, Quality: quality}
}

func (r *OperationRules) GemAppearance(level int) AppearanceTier {
	if level < 1 {
		level = 1
	}
	for _, tier := range r.gems.AppearanceTiers {
		if level >= tier.MinLevel && (tier.MaxLevel == 0 || level <= tier.MaxLevel) {
			return tier
		}
	}
	if len(r.gems.AppearanceTiers) > 0 {
		return r.gems.AppearanceTiers[len(r.gems.AppearanceTiers)-1]
	}
	return AppearanceTier{Tier: 1}
}

func (r *OperationRules) WeaponAppearance(rank int) AppearanceTier {
	var chosen AppearanceTier
	for _, tier := range r.hero.Artifacts.AppearanceTiers {
		if rank >= tier.MinRank {
			chosen = tier
		}
	}
	if chosen.Tier == 0 && len(r.hero.Artifacts.AppearanceTiers) > 0 {
		return r.hero.Artifacts.AppearanceTiers[0]
	}
	return chosen
}

func (r *OperationRules) SealAppearance(rank int) AppearanceTier {
	if rank < 1 {
		rank = 1
	}
	var chosen AppearanceTier
	for _, tier := range r.detail.SealRules.AppearanceTiers {
		if rank >= tier.MinRank {
			chosen = tier
		}
	}
	if chosen.Tier == 0 && len(r.detail.SealRules.AppearanceTiers) > 0 {
		return r.detail.SealRules.AppearanceTiers[0]
	}
	return chosen
}

// ResolveHeroAppearance 计算武将当前自带四件套、已解锁灵玉、本命神器与本命将印的全部外观阶位。
func (r *OperationRules) ResolveHeroAppearance(accountLevel int, h Hero) HeroAppearance {
	out := HeroAppearance{
		Equipment: make(map[string]AppearanceTier, len(r.detail.Equipment.Slots)),
		Gems:      make(map[int]AppearanceTier),
		Weapon:    r.WeaponAppearance(h.WeaponRank),
		Seal:      r.SealAppearance(max(1, h.SealRank)),
	}
	for slot := range r.detail.Equipment.Slots {
		q := h.Equipment[slot].Quality
		out.Equipment[slot] = r.EquipmentAppearance(q)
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
