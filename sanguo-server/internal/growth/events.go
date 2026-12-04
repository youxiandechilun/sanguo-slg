package growth

import (
	"context"
	"sanguo-server/internal/model"
	"strconv"
)

type growthFactsBefore struct {
	level, skill, weapon, scroll, enhance, barrack, mount, nobility int
	double                                                          bool
}

func measureBeforeGrowth(state *OperationState, req OperationRequest) growthFactsBefore {
	out := growthFactsBefore{barrack: state.Account.Barracks[req.Key], mount: state.Account.MountRank, nobility: state.Account.NobilityRank}
	if h := state.Hero; h != nil {
		p := h.Equipment[req.Slot]
		out.level, out.skill, out.weapon, out.scroll, out.enhance, out.double = h.Level, max(h.PassiveLevel, h.UltimateLevel), h.WeaponRank, h.StratagemID, p.Enhance, twoRedAffixes(p)
	}
	return out
}

func twoRedAffixes(p Piece) bool {
	found := 0
	for _, af := range p.Affixes {
		if af.Tier == 5 {
			found++
		}
	}
	return found >= 2
}

func (s *Service) recordGrowthFacts(ctx context.Context, role model.Role, state *OperationState, req OperationRequest, before growthFactsBefore) error {
	if s.events == nil {
		return nil
	}
	event := model.GameEvent{ID: model.EventKey("growth", req.RequestID), At: s.now(), MeasureFormation: true}
	add := func(metric string, amount int, subject string) {
		if amount > 0 {
			event.Progress = append(event.Progress, model.ProgressFact{Metric: metric, Amount: int64(amount), Subject: subject})
		}
	}
	if h := state.Hero; h != nil {
		subject := strconv.Itoa(h.GeneralID)
		add("general_level_up", h.Level-before.level, subject)
		if h.Level > before.level {
			add("highest_general_level", h.Level, "")
		}
		if max(h.PassiveLevel, h.UltimateLevel) > before.skill {
			add("highest_skill_level", max(h.PassiveLevel, h.UltimateLevel), "")
		}
		if h.StratagemID != 0 && h.StratagemID != before.scroll {
			add("first_equip_stratagem_per_general", 1, subject)
			add("observe_owned_stratagem", 1, strconv.Itoa(h.StratagemID))
		}
		if req.ModuleID == 7 && req.Action == "equip" && h.Equipment[req.Slot].InstanceID != "" {
			add("first_equip_slot", 1, subject+":"+req.Slot)
		}
		if req.ModuleID == 7 && req.Action == "upgrade" {
			add("equipment_upgrade", h.Equipment[req.Slot].Enhance-before.enhance, subject)
		}
		if req.ModuleID == 9 && req.Action == "accept" && !before.double && twoRedAffixes(h.Equipment[req.Slot]) {
			event.Notice = &model.GameNotice{Kind: "gear_highlight", Subject: subject + ":" + req.Slot, Text: "武将装备洗出双红词条", Entry: "hero_growth"}
		}
		if req.ModuleID == 11 && h.WeaponForm == "exclusive" && h.WeaponRank == 360 && before.weapon < 360 {
			event.Notice = &model.GameNotice{Kind: "gear_highlight", Subject: subject + ":weapon", Text: "武将专属神器达到 36 阶 10 级", Entry: "hero_growth"}
		}
	}
	if req.ModuleID == 10 && (req.Action == "upgrade" || req.Action == "synthesize") {
		add("gem_upgrade", 1, "")
	}
	add("barrack_upgrade", state.Account.Barracks[req.Key]-before.barrack, req.Key)
	add("mount_upgrade", state.Account.MountRank-before.mount, "")
	add("official_rank_up", state.Account.NobilityRank-before.nobility, "")
	return s.events.RecordGameEvent(ctx, role, event)
}
