package growth

import "strconv"

// v3.6: 仅自由锦囊（模块 6）为可拆回背包的物理穿戴实体；
// 四件套装备、灵玉、本命神器与将印均由武将天生自带，重生时复位并按真实消耗返还全部养成材料。
func resolveLegacyAttachments(state *OperationState, hero *Hero) {
	if hero.StratagemID <= 0 {
		return
	}
	id := hero.StratagemInstanceID
	if id == "" {
		id = "legacy:" + hero.UnitID + ":stratagem"
	}
	if _, found := state.Items[id]; !found {
		opMap(&state.Items)[id] = PhysicalItem{
			ID:        id,
			Kind:      "stratagem",
			ItemID:    "stratagem_" + strconv.Itoa(hero.StratagemID),
			GeneralID: hero.GeneralID,
			Level:     max(1, hero.StratagemLevel),
		}
	}
}

func detachHero(state *OperationState) []string {
	h := state.Hero
	ids := make(map[string]bool)
	resolveLegacyAttachments(state, h)
	for id, item := range state.Items {
		if item.GeneralID != h.GeneralID || item.Kind != "stratagem" {
			continue
		}
		item.GeneralID, item.Slot = 0, ""
		state.Items[id] = item
		ids[id] = true
	}
	keepPeak(&state.Account, h)
	*h = freshHero(*h)
	return sorted(ids)
}

func inheritHero(state *OperationState) error {
	source, target := state.Hero, state.TargetHero
	if source == nil || target == nil || source.GeneralID == target.GeneralID || source.Level > min(200, state.Account.Level) {
		return &inheritanceBlock{ErrOperationLocked, "继承需两名不同武将，且来源等级不得超过当前上限"}
	}
	if target.Level > 1 || target.Divine != 0 || target.Awakening != 0 || target.Potential != 0 || target.PassiveLevel > 1 || target.UltimateLevel > 1 || len(target.Talents) != 0 || len(target.Equipment) != 0 || len(target.GemSlots) != 0 || len(target.Gems) != 0 || target.StratagemID != 0 || target.WeaponRank != 0 || target.SealRank != 0 {
		return &inheritanceBlock{ErrOperationConflict, "目标武将已有养成，需先恢复至可继承状态"}
	}
	if source.WeaponForm == "exclusive" && source.WeaponRank > 0 {
		return &inheritanceBlock{ErrOperationLocked, "来源武将的专属神器暂不能继承"}
	}
	keepPeak(&state.Account, source)
	original := *source
	for id, item := range state.Items {
		if item.GeneralID == source.GeneralID && item.Kind == "stratagem" {
			item.GeneralID = target.GeneralID
			state.Items[id] = item
		}
	}
	*source = freshHero(*source)
	original.UnitID, original.GeneralID, original.Stars = target.UnitID, target.GeneralID, target.Stars
	original.EliteTroop, original.EliteRank = target.EliteTroop, target.EliteRank
	original.LegacyGemFloor = target.LegacyGemFloor
	*target = original
	keepPeak(&state.Account, target)
	return nil
}

func freshHero(old Hero) Hero {
	return Hero{UnitID: old.UnitID, GeneralID: old.GeneralID, Stars: old.Stars, Level: 1, PassiveLevel: 1, UltimateLevel: 1,
		EliteTroop: old.EliteTroop, EliteRank: old.EliteRank, LegacyGemFloor: old.LegacyGemFloor}
}

func keepPeak(account *Account, h *Hero) {
	if h.Awakening > 0 {
		account.PeakAwakening = growMap(account.PeakAwakening)
		account.PeakAwakening[h.GeneralID] = max(account.PeakAwakening[h.GeneralID], h.Awakening)
	}
}
