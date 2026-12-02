package growth

import "strconv"

// Old battle snapshots already recorded equipped templates before materialized items had their own table.
func resolveLegacyAttachments(state *OperationState, hero *Hero) {
	keyPrefix := "legacy:" + hero.UnitID + ":"
	register := func(item PhysicalItem, field string) {
		if item.ID == "" {
			item.ID = keyPrefix + field
		}
		if _, found := state.Items[item.ID]; !found {
			item.GeneralID = hero.GeneralID
			state.Items[item.ID] = item
		}
	}
	for slot, piece := range hero.Equipment {
		register(PhysicalItem{ID: piece.InstanceID, Kind: "equipment", ItemID: piece.Quality + "_equip_" + slot, Piece: piece}, "equipment:"+slot)
	}
	for _, gem := range hero.GemSlots {
		register(PhysicalItem{ID: gem.InstanceID, Kind: "gem", ItemID: gem.ItemID}, "gem:"+strconv.Itoa(gem.Slot))
	}
	if len(hero.GemSlots) == 0 {
		for i, itemID := range hero.Gems {
			register(PhysicalItem{Kind: "gem", ItemID: itemID}, "gem:"+strconv.Itoa(i+1))
		}
	}
	if hero.WeaponForm != "" {
		item := PhysicalItem{ID: hero.WeaponInstanceID, Kind: "hero_artifact", ItemID: hero.WeaponForm}
		if hero.WeaponForm == "exclusive" {
			item.BoundGeneralID = hero.GeneralID
		}
		register(item, "artifact")
	}
	if hero.SealID != "" {
		register(PhysicalItem{ID: hero.SealInstanceID, Kind: "seal", ItemID: "seal_" + hero.SealID, Rank: hero.SealRank}, "seal")
	}
	if hero.StratagemID > 0 {
		register(PhysicalItem{ID: hero.StratagemInstanceID, Kind: "stratagem", ItemID: "stratagem_" + strconv.Itoa(hero.StratagemID), Level: max(1, hero.StratagemLevel)}, "stratagem")
	}
}

func detachHero(state *OperationState) []string {
	h := state.Hero
	ids := make(map[string]bool)
	resolveLegacyAttachments(state, h)
	for id, item := range state.Items {
		if item.GeneralID != h.GeneralID {
			continue
		}
		item.GeneralID, item.Slot = 0, ""
		if item.Kind == "hero_artifact" {
			item.Rank = 0
		}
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
		return ErrOperationLocked
	}
	if target.Level > 1 || target.Divine != 0 || target.Awakening != 0 || target.Potential != 0 || target.PassiveLevel > 1 || target.UltimateLevel > 1 || len(target.Talents) != 0 || len(target.Equipment) != 0 || len(target.GemSlots) != 0 || len(target.Gems) != 0 || target.StratagemID != 0 || target.WeaponForm != "" || target.SealID != "" {
		return ErrOperationConflict
	}
	if source.WeaponForm == "exclusive" {
		return ErrOperationLocked
	}
	keepPeak(&state.Account, source)
	original := *source
	for id, item := range state.Items {
		if item.GeneralID == source.GeneralID {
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
