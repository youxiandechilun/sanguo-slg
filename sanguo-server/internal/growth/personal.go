package growth

import (
	"fmt"
	"math"
	"sanguo-server/internal/battle"
	"slices"
)

func (b *Baker) personal(a Account, h Hero, g general) (battle.StatBlock, panel, error) {
	var raw battle.StatBlock
	var p panel
	if !between(h.Level, 1, a.Level) || !between(h.Stars, 1, 5) || !between(h.Potential, 0, 20) || !between(h.Divine, 0, 18) || !between(h.Awakening, 0, 15) || !between(h.PassiveLevel, 0, min(15, a.Level)) || !between(h.UltimateLevel, 0, min(15, a.Level)) {
		return raw, p, invalid("hero ranks", h.GeneralID)
	}
	if (h.StratagemID == 0 && h.StratagemLevel != 0) || (h.StratagemID != 0 && (!b.stratagems[h.StratagemID] || !between(h.StratagemLevel, 1, 10))) {
		return raw, p, invalid("stratagem", h.StratagemID)
	}
	q := b.hero.Qualities[g.Quality]
	factor := b.hero.Troops[g.Troop]
	eff := (float64(10*q.Native + h.Potential)) / float64(10*q.Native)
	mult := 1.
	for _, v := range b.hero.Divine.Rows[:h.Divine] {
		if h.Level < v.Min {
			return raw, p, invalid("divine level gate", h.Divine)
		}
		mult += float64(v.Bonus) / 10000
		p.bonuses(v.Milestone, 1)
	}
	base := [4]float64{g.HP, g.ATK, g.DEF, g.SPD}
	for i, k := range keys[:4] {
		curve := b.hero.Level.Curve[h.Level-1] / b.hero.Level.Scale
		awaken := q.Awaken[h.Awakening]
		if i == 3 {
			curve = float64(h.Level - 1)
			awaken = 1
		}
		raw[i] = (base[i] + q.Step[k]*factor[k]*curve*eff) * awaken * mult
	}
	raw[battle.StatCritDmg] = 1.5
	star := b.hero.Stars.Rows[h.Stars-1]
	p.base(float64(star.Base) / 10000)
	p.add("SkillDmgUp", float64(star.Skill)/10000)
	if !between(h.WeaponRank, 0, max(b.hero.Artifacts.GenericCap, b.hero.Artifacts.Caps[g.Quality])) {
		return raw, p, invalid("weapon rank", h.WeaponRank)
	}
	if h.WeaponForm != "" {
		cap := b.hero.Artifacts.GenericCap
		var unique values
		if h.WeaponForm == "exclusive" {
			cap = b.hero.Artifacts.Caps[g.Quality]
			if cap == 0 {
				return raw, p, invalid("exclusive owner", g.ID)
			}
		} else {
			found := false
			for _, s := range b.hero.Artifacts.Shapes {
				if s.ID == h.WeaponForm {
					found = true
					unique = s.Unique
					break
				}
			}
			if !found {
				return raw, p, invalid("weapon shape", h.WeaponForm)
			}
		}
		effective := min(h.WeaponRank, cap)
		p.base(.02 * float64(effective))
		p.add("SkillDmgUp", .015*float64(effective/5))
		for k, v := range unique {
			n := v * float64(effective) / float64(b.hero.Artifacts.GenericCap)
			if k == "RageInit" {
				n = math.Round(n)
			}
			p.add(k, n)
		}
	}
	if err := b.pieces(a, h, &p); err != nil {
		return raw, p, err
	}
	for _, branch := range sorted(h.Talents) {
		ranks := h.Talents[branch]
		nodes, ok := b.detail.Talents[branch]
		if !ok || len(ranks) > len(nodes) {
			return raw, p, invalid("talent branch", branch)
		}
		for i, n := range ranks {
			if !between(n, 0, 5) || (n > 0 && i > 0 && ranks[i-1] < 3) {
				return raw, p, invalid("talent prerequisites", branch)
			}
			p.bonuses(nodes[i], float64(n)/5)
		}
	}
	if h.SealID != "" || h.SealRank != 0 {
		valid := false
		for _, s := range b.detail.Seals {
			if s.ID == h.SealID && between(h.SealRank, 1, len(s.Per)) {
				p.add(s.Stat, s.Per[h.SealRank-1])
				valid = true
				break
			}
		}
		if !valid {
			return raw, p, invalid("seal", h.SealID)
		}
	}
	if h.EliteTroop != "" || h.EliteRank != 0 {
		rank := h.EliteRank
		if a.EliteRanks != nil {
			rank = a.EliteRanks[h.EliteTroop]
		}
		valid := false
		for _, e := range b.detail.Elites {
			if e.Name == h.EliteTroop && e.Base == g.Troop && between(rank, 1, 10) {
				valid = true
				p.add("TroopBonus", float64(rank)*.1)
				for k, v := range e.Max {
					if k == "knockback_immune" {
						if rank >= 5 {
							p.add(k, 1)
						}
					} else {
						p.add(k, v*float64(rank)/10)
					}
				}
				break
			}
		}
		if !valid {
			return raw, p, invalid("elite troop", h.EliteTroop)
		}
	}
	return raw, p, nil
}
func (b *Baker) pieces(a Account, h Hero, p *panel) error {
	eq := b.detail.Equipment
	grades := make([]int, 0, 4)
	minRefine := 40
	for _, slot := range sorted(h.Equipment) {
		w := h.Equipment[slot]
		grade := slices.Index(eq.Qualities, w.Quality)
		base, ok := eq.Slots[slot]
		if !ok || grade < 0 || !between(w.Enhance, 0, min(300, a.Level*3/2)) || !between(w.Refine, 0, 40) || len(w.Affixes) > 4 {
			return invalid("equipment", slot)
		}
		grades = append(grades, grade)
		minRefine = min(minRefine, w.Refine)
		for k, v := range base {
			p.flat[index[k]] += v * eq.Factors[grade] * (1 + .10*float64(w.Enhance)) * (1 + .02*float64(w.Refine))
		}
		for _, af := range w.Affixes {
			rng, ok := b.detail.Affix.Ranges[af.Stat]
			if !ok || !between(af.Tier, 1, len(b.detail.Affix.Factors)) || af.Roll < 0 {
				return invalid("equipment affix", af)
			}
			factor := b.detail.Affix.Factors[af.Tier-1]
			step := b.detail.Affix.Step
			lo := int(math.Ceil(rng[0]*factor/step - 1e-9))
			hi := int(math.Floor(rng[1]*factor/step + 1e-9))
			if af.Roll > hi-lo {
				return invalid("affix roll", af.Roll)
			}
			p.add(af.Stat, float64(lo+af.Roll)*step)
		}
	}
	slices.Sort(grades)
	if len(grades) >= 2 {
		p.add("HP", eq.HP[grades[len(grades)-2]])
	}
	if len(grades) == 4 {
		p.add("ATK", eq.ATK[grades[0]])
		if eq.Qualities[grades[0]] == "mythic" {
			p.bonuses(eq.Mythic, 1)
		}
		resonance := 0.
		for _, m := range eq.Resonance {
			if minRefine >= int(m[0]) {
				resonance = max(resonance, m[1])
			}
		}
		for i := 0; i < 4; i++ {
			p.flat[i] *= 1 + resonance
		}
	}
	return nil
}
func (b *Baker) gemBonuses(a Account, h Hero, panel *PanelAccumulator) error {
	if !between(h.LegacyGemFloor, 0, 16) || len(h.Gems) > max(h.LegacyGemFloor, min(18, 8+2*(a.Level/20))) {
		return invalid("hero gem sockets", len(h.Gems))
	}
	gemIDs := h.Gems
	var slots [18]string
	if len(h.GemSlots) != 0 {
		for _, gem := range h.GemSlots {
			slots[gem.Slot-1] = gem.ItemID
		}
		gemIDs = slots[:]
	}
	counts := map[string]int{}
	for _, id := range gemIDs {
		if id == "" && len(h.GemSlots) != 0 {
			continue
		}
		gem, ok := b.gems[id]
		if !ok {
			return invalid("hero gem", id)
		}
		counts[gem.Type]++
		if counts[gem.Type] > 2 {
			return invalid("gem type maximum", gem.Type)
		}
		for i, col := range gem.Columns {
			idx, ok := index[col.Stat]
			if !ok {
				return fmt.Errorf("unknown gem stat %s", col.Stat)
			}
			switch col.Unit {
			case "flat":
				panel.AddSpecial(battle.StatIndex(idx), gem.Values[i], 0)
			case "bp":
				panel.AddSpecial(battle.StatIndex(idx), gem.Values[i]/10000, 0)
			case "base_bp":
				panel.AddSpecial(battle.StatIndex(idx), 0, gem.Values[i])
			default:
				return invalid("gem unit", col.Unit)
			}
		}
	}
	return nil
}
