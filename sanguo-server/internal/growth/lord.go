package growth

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
)

func advisorBattleEvent(event string) bool {
	switch event {
	case "afk_settle", "daily_dungeon_settle", "map_vision", "bandit_victory", "dam_charge_start",
		"fire_spread", "tactic_committed", "march_commit", "march_recall", "restore_army", "scout_confirm",
		"scout_report", "camp_build_begin", "engine_repair", "flood_edge_enter":
		return false
	}
	return true
}

func (b *Baker) lordPanel(a Account, f Formation) (panel, error) {
	var p panel
	if err := b.entitlements(a, &p); err != nil {
		return p, err
	}
	if !between(a.BannerStars, 0, len(b.lord.Banner.Stages)) || !between(a.SoulLevel, 0, len(b.lord.Soul.Curve.Levels)) {
		return p, fmt.Errorf("invalid banner or soul rank")
	}
	if a.BannerStars > 0 {
		p.bonuses(b.lord.Banner.Stages[a.BannerStars-1].Stats, .0001)
	}
	if a.SoulLevel > 0 {
		p.bonuses(b.lord.Soul.Curve.Levels[a.SoulLevel-1].Stats, .0001)
	}
	for _, family := range []string{"lord_artifact", "antique"} {
		list := a.Artifacts
		if family == "antique" {
			list = a.Antiques
		}
		for _, id := range sorted(list) {
			n := list[id]
			r, exists := b.collection[family][id]
			if !exists || !between(n, 1, 60) {
				return p, invalid(family, id)
			}
			for k, eff := range r.Effects {
				p.add(k, (eff.Base+float64(n-1)*eff.Step)/1e6)
			}
		}
	}
	activeEquipment := a.ServerDay > 0 && a.ServerDay >= b.unlockDay[28]
	knownPieces := 0
	for _, slot := range b.lord.Equipment.Slots {
		owned, stored := a.LordEquipment[slot.ID]
		eligible := a.Level >= slot.Min && a.ClearedStage >= slot.Stage
		if stored {
			knownPieces++
		} else if !activeEquipment || !eligible {
			continue
		}
		if !eligible || !between(owned.Enhance, 0, min(100, a.Level)) || !between(owned.Refine, 0, min(20, owned.Enhance/5)) || !between(owned.GemLevel, 0, min(10, owned.Enhance/5)) || !between(owned.InscriptionLevel, 0, min(10, owned.Refine/2)) {
			return p, invalid("lord equipment rank/gate", slot.ID)
		}
		s := b.lord.Equipment.Stats
		p.add(slot.Primary, float64(s.Base+s.Enhance*owned.Enhance)/10000)
		p.add(slot.Secondary, float64(s.Refine*owned.Refine)/10000)
		if err := applyLordChoice(&p, owned.GemID, owned.GemLevel, b.lord.Equipment.Gem.Choices); err != nil {
			return p, err
		}
		if err := applyLordChoice(&p, owned.InscriptionID, owned.InscriptionLevel, b.lord.Equipment.Inscription.Scripts); err != nil {
			return p, err
		}
	}
	if knownPieces != len(a.LordEquipment) {
		return p, fmt.Errorf("invalid lord equipment slot")
	}
	if !between(a.MountRank, 0, len(b.mount.Forms)) {
		return p, invalid("mount rank", a.MountRank)
	}
	if a.MountRank > 0 {
		p.bonuses(b.mount.Forms[a.MountRank-1].Stats, 1)
	}
	mountSet := map[int]bool{}
	mountIDs := slices.Clone(a.Mounts)
	slices.Sort(mountIDs)
	for _, id := range mountIDs {
		if mountSet[id] {
			return p, invalid("duplicate mount", id)
		}
		mountSet[id] = true
		found := false
		for _, m := range b.mount.Specials {
			if m.ID == id {
				p.bonuses(m.Stats, 1)
				found = true
				break
			}
		}
		if !found {
			return p, invalid("mount", id)
		}
	}
	if f.MountTrait != 0 && !mountSet[f.MountTrait] {
		return p, invalid("unowned active mount trait", f.MountTrait)
	}
	for _, id := range sorted(a.MountTack) {
		n := a.MountTack[id]
		i := slices.Index(b.mount.Legacy.Tack.Slots, id)
		if i < 0 || !between(n, 0, b.detail.Tack.Max) || a.MountRank < 1 {
			return p, invalid("mount tack", id)
		}
		p.add(b.detail.Tack.Stats[i], float64(n)*b.detail.Tack.Steps[i])
	}
	if err := persistentProgress(&p, b.treasure, a.TreasureRank, a.Treasures, f.TreasureID, f.TreasureLegacyStars, false); err != nil {
		return p, err
	}
	if err := persistentProgress(&p, b.nobility, a.NobilityRank, a.Honors, "", 0, true); err != nil {
		return p, err
	}
	if !between(a.AdvisorRank, 0, 10) || (a.AdvisorID == 0 && a.AdvisorRank != 0) {
		return p, invalid("advisor rank", a.AdvisorRank)
	}
	if a.AdvisorID != 0 {
		advisor, ok := b.advisors[a.AdvisorID]
		if !ok {
			return p, invalid("advisor", a.AdvisorID)
		}
		for _, k := range sorted(advisor.Max) {
			r, ok := b.advisorEffects[k]
			if !ok {
				return p, invalid("advisor effect", k)
			}
			if a.AdvisorRank < r.Start || !advisorBattleEvent(r.Event) {
				continue
			}
			n := advisor.Max[k] * float64(a.AdvisorRank) / 10
			switch r.Curve {
			case "step_at_rank_start":
				n = advisor.Max[k]
			case "lerp_base_0.65_to_cap":
				n = .65 + (advisor.Max[k]-.65)*float64(a.AdvisorRank)/10
			case "max_value_times_rank_over_10":
			default:
				return p, invalid("advisor curve", r.Curve)
			}
			if r.Unit == "ticks" || r.Unit == "rage" || r.Unit == "minutes" || r.Unit == "seconds" || r.Unit == "node_count" || r.Unit == "count" {
				n = math.Round(n)
			}
			p.add(k, n)
		}
	}
	sum := values{}
	for _, id := range sorted(a.Residence) {
		rank := a.Residence[id]
		if !between(rank, 0, 100) {
			return p, invalid("residence affinity", id)
		}
		found := false
		for _, r := range b.residence.Characters {
			if r.ID == id {
				found = true
				for k, n := range r.Max {
					sum[k] += n * float64(rank) / 100
				}
				break
			}
		}
		if !found {
			return p, invalid("residence", id)
		}
	}
	for k, n := range sum {
		cap, ok := b.residence.Passive.Bounds[k]
		if !ok {
			return p, invalid("residence stat", k)
		}
		p.add(k, min(n, float64(cap.Cap)/10000))
	}
	ownedCount := len(a.OwnedStars)
	if a.OwnedStars == nil {
		ownedCount = len(f.Heroes)
	}
	points := ownedCount * 10
	for _, h := range f.Heroes {
		if _, recorded := a.PeakAwakening[h.GeneralID]; !recorded {
			points += h.Awakening * 2
		}
	}
	for id, rank := range a.PeakAwakening {
		awakening, deployed := deployedAwakening(f, id)
		if (a.OwnedStars[id] == 0 && !deployed) || !between(rank, awakening, 15) {
			return p, invalid("historic awakening", id)
		}
		points += rank * 2
	}
	p.base(float64(min(100, points/100)) * .015)
	for _, bond := range b.detail.Bonds {
		if a.ServerDay > 0 && a.ServerDay < b.unlockDay[22] {
			break
		}
		active := true
		for _, group := range bond.Groups {
			hit := false
			for _, id := range group {
				if a.OwnedStars != nil {
					hit = hit || a.OwnedStars[id] != 0
				} else if !hit {
					_, hit = deployedAwakening(f, id)
				}
			}
			active = active && hit
		}
		if active {
			p.bonuses(bond.Effects, 1)
		}
	}
	for _, k := range sorted(a.Siege) {
		rank := a.Siege[k]
		if !slices.Contains([]string{"ram", "catapult", "siege_tower", "crossbow_cart"}, k) || !between(rank, 0, 10) {
			return p, invalid("siege rank", k)
		}
		p.base(float64(rank) * .003)
	}
	for k, n := range a.Barracks {
		if _, ok := b.hero.Troops[k]; !ok || !between(n, 0, a.Level) {
			return p, invalid("barracks", k)
		}
	}
	for k, n := range a.Formations {
		if _, ok := b.formations[k]; !ok || !between(n, 0, 60) {
			return p, invalid("formation study", k)
		}
	}
	for _, s := range b.detail.Seals {
		maxRank := 0
		for _, h := range f.Heroes {
			if h.SealID == s.ID {
				maxRank = max(maxRank, h.SealRank)
			}
		}
		p.add(s.Aura, float64(maxRank)*s.AuraStep)
	}
	if err := b.applyTech(a.Technology, &p); err != nil {
		return p, err
	}
	return p, nil
}

func deployedAwakening(f Formation, id int) (int, bool) {
	for _, h := range f.Heroes {
		if h.GeneralID == id {
			return h.Awakening, true
		}
	}
	return 0, false
}
func applyLordChoice(p *panel, id string, n int, opts []choice) error {
	if id == "" {
		if n > 0 {
			return invalid("unselected lord choice", n)
		}
		return nil
	}
	for _, o := range opts {
		if o.ID == id {
			p.add(o.Stat, float64(n*o.BP)/10000)
			return nil
		}
	}
	return invalid("lord choice", id)
}
func persistentProgress(p *panel, table progress, rank int, ids []string, selected string, legacy int, honor bool) error {
	if !between(rank, 0, len(table.Regular)) || !between(legacy, 0, 10) {
		return invalid("regular progress", rank)
	}
	if rank > 0 {
		r := table.Regular[rank-1]
		if honor {
			p.bonuses(r.Honor, .0001)
			p.add("nobility_pvp_band", float64(r.Band))
		} else {
			p.bonuses(r.Treasure, .0001)
		}
	}
	seen := map[string]bool{}
	orderedIDs := slices.Clone(ids)
	slices.Sort(orderedIDs)
	for _, id := range orderedIDs {
		if seen[id] {
			return invalid("duplicate collection ID", id)
		}
		seen[id] = true
		found := false
		for _, v := range table.Special {
			if v.ID == id {
				p.bonuses(v.Stats, .0001)
				if id == selected {
					if len(v.Extra) == 0 {
						return invalid("treasure has no legacy effect", id)
					}
					p.bonuses(v.Extra, max(float64(rank)/200, float64(legacy)/10))
				}
				found = true
				break
			}
		}
		if !found {
			return invalid("special collection", id)
		}
	}
	if selected != "" && !seen[selected] || selected == "" && legacy > 0 {
		return invalid("unowned/absent active treasure", selected)
	}
	return nil
}
func (b *Baker) applyTech(levels map[string]string, p *panel) error {
	parsed := map[string]*big.Int{}
	for id, level := range levels {
		_, ok := b.technology[id]
		n, valid := new(big.Int).SetString(level, 10)
		if !ok || !valid || n.Sign() < 0 || n.String() != level {
			return invalid("technology rank", id)
		}
		parsed[id] = n
	}
	for _, id := range sorted(parsed) {
		n := parsed[id]
		v := b.technology[id]
		if n.Sign() > 0 && v.Prerequisite != "" {
			old, ok := parsed[v.Prerequisite]
			if !ok || old.Cmp(big.NewInt(int64(v.Previous))) < 0 {
				return invalid("technology prerequisite", id)
			}
		}
		if v.Apply == "income" || v.Apply == "equipment_price" || v.Apply == "stamina" || v.Apply == "march_time" {
			continue
		}
		rate, ok := new(big.Rat).SetString(v.Rate.N + "/" + v.Rate.D)
		if !ok {
			return invalid("technology rate", id)
		}
		scale := new(big.Rat).SetInt(n)
		if v.Curve == "bounded_ratio" && n.Cmp(big.NewInt(20)) > 0 {
			d := new(big.Int).Sub(n, big.NewInt(20))
			k := big.NewInt(int64(v.K))
			part := new(big.Rat).SetFrac(new(big.Int).Mul(d, k), new(big.Int).Add(d, k))
			scale.Add(big.NewRat(20, 1), part)
		}
		amount, _ := rate.Mul(rate, scale).Float64()
		if math.IsInf(amount, 0) {
			return invalid("technology overflow", id)
		}
		p.add(v.Effect, amount)
	}
	return nil
}
func (b *Baker) teamBonuses(a Account, f Formation, h Hero, g general, p *panel) error {
	n := float64(a.Barracks[g.Troop])
	p.add("ATK", .004*n)
	p.add("HP", .004*n)
	if !p.extra.empty() {
		for _, troop := range []string{"spear", "shield", "cav", "archer"} {
			key := troop + "_base"
			if troop == g.Troop {
				p.base(p.extra.get(key))
			}
			p.extra.remove(key)
		}
	}
	if f.FormationID != 0 {
		r, ok := b.formations[f.FormationID]
		if !ok {
			return invalid("formation", f.FormationID)
		}
		if slices.Contains(r.Lanes, h.Slot/4) && slices.Contains(r.Cols, h.Slot%4) {
			for k, n := range r.Cap {
				v := n * float64(a.Formations[f.FormationID]) / 60
				if strings.HasSuffix(k, "_flat") {
					v = math.Round(v)
				}
				p.add(k, v)
			}
		}
	}
	if f.MountTrait != 0 {
		vanguard := f.VanguardGeneralID
		if vanguard == 0 {
			first := f.Heroes[0]
			for _, x := range f.Heroes {
				if x.Slot < first.Slot {
					first = x
				}
			}
			vanguard = first.GeneralID
		}
		found := false
		for _, r := range b.mount.Legacy.Rides {
			if r.ID != f.MountTrait {
				continue
			}
			found = true
			if r.Scope == "formation_designated_vanguard_only" && vanguard != g.ID {
				break
			}
			for _, e := range r.Effects {
				if a.MountRank >= e.Min {
					p.add(e.Stat, e.Max*min(1, float64(a.MountRank)/20))
				}
			}
			break
		}
		if !found {
			return invalid("mount has no usable trait", f.MountTrait)
		}
	}
	return nil
}
