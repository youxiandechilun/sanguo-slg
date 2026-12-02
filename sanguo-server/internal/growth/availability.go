package growth

import (
	"fmt"
	"strings"
)

func (b *Baker) loadAvailability(dir string) error {
	var progression struct {
		Modules []struct {
			ID  int
			Day int `json:"unlock_day"`
		}
	}
	var vip struct {
		Levels []vipRank `json:"vip_levels"`
	}
	var catalog struct {
		Items []struct {
			ID    string `json:"item_id"`
			Kind  string
			Bonus int `json:"army_atk_hp_basis_points"`
		}
	}
	for _, v := range []struct {
		name string
		out  any
	}{{"growth_system", &progression}, {"vip_commercial", &vip}, {"items", &catalog}} {
		if err := loadJSON(dir, v.name, v.out); err != nil {
			return err
		}
	}
	b.unlockDay = map[int]int{}
	for _, v := range progression.Modules {
		if v.Day < 1 || b.unlockDay[v.ID] != 0 {
			return invalid("module unlock day", v.ID)
		}
		b.unlockDay[v.ID] = v.Day
	}
	b.vip = vip.Levels
	if len(b.vip) != 19 {
		return fmt.Errorf("invalid vip level count")
	}
	for i, v := range b.vip {
		if i != v.VIP {
			return invalid("vip sequence", v.VIP)
		}
	}
	b.titleBP = map[string]int{}
	for _, r := range catalog.Items {
		if r.Kind == "title" {
			b.titleBP[r.ID] = r.Bonus
		}
	}
	return nil
}
func (b *Baker) entitlements(a Account, p *panel) error {
	if !between(a.VIP, 0, len(b.vip)-1) {
		return invalid("vip rank", a.VIP)
	}
	base, final := 0, 0
	for _, tier := range b.vip[:a.VIP+1] {
		base = max(base, tier.Unlocks.Base)
		final = max(final, tier.Unlocks.Final)
	}
	p.base(float64(base) / 10000)
	p.add("FinalDmgUp", float64(final)/10000)
	p.add("FinalDmgDown", float64(final)/10000)
	best := 0
	seen := map[string]bool{}
	for _, id := range a.Titles {
		n, ok := b.titleBP[id]
		if !ok || seen[id] {
			return invalid("owned title", id)
		}
		seen[id] = true
		best = max(best, n)
	}
	p.add("ATK", float64(best)/10000)
	p.add("HP", float64(best)/10000)
	return nil
}

// A zero day denotes historical snapshots without an age field. Persisted identity/ranks remain authoritative.
// New snapshots resolve server day and cleared stages when they are assembled from one stored revision.
func (b *Baker) available(a Account, f Formation) error {
	if a.BannerStars > 0 && a.Level < 25 || a.SoulLevel > 0 && a.Level < 30 {
		return fmt.Errorf("banner/soul account level below unlock")
	}
	if a.ServerDay == 0 {
		return nil
	}
	active := [33]bool{
		15: len(a.Siege) > 0, 16: f.FormationID != 0, 17: a.MountRank > 0 || f.MountTrait != 0,
		18: a.TreasureRank > 0 || f.TreasureID != "", 19: a.AdvisorID > 0, 20: len(a.Residence) > 0,
		23: a.NobilityRank > 0, 24: len(a.Technology) > 0, 28: len(a.LordEquipment) > 0,
		29: a.BannerStars > 0, 30: a.SoulLevel > 0, 31: len(a.Artifacts) > 0, 32: len(a.Antiques) > 0,
	}
	for _, h := range f.Heroes {
		active[5] = active[5] || len(h.Talents) > 0
		active[6] = active[6] || h.StratagemID != 0
		active[7] = active[7] || len(h.Equipment) > 0
		active[10] = active[10] || len(h.Gems) > 0 || len(h.GemSlots) > 0
		active[11] = active[11] || h.WeaponRank > 0
		active[12] = active[12] || h.SealRank > 0
		active[14] = active[14] || h.EliteRank > 0 || h.EliteTroop != "" || len(a.EliteRanks) > 0
		for _, slot := range h.Equipment {
			active[8] = active[8] || slot.Refine > 0
			active[9] = active[9] || len(slot.Affixes) > 0
		}
	}
	for id, used := range active {
		if used && a.ServerDay < b.unlockDay[id] {
			return fmt.Errorf("growth module %d opens on day %d", id, b.unlockDay[id])
		}
	}
	return nil
}

// Older persisted rows only have resolved templates. New rows additionally identify each physical item.
func validateInstances(a Account, f Formation) error {
	type identity struct{ kind, id string }
	seen := map[identity]bool{}
	check := func(kind, id string) error {
		if id == "" {
			return nil
		}
		if strings.TrimSpace(id) == "" {
			return invalid("empty physical identity", kind)
		}
		key := identity{kind, id}
		if seen[key] {
			return invalid("equipped item instance reused", id)
		}
		seen[key] = true
		return nil
	}
	for _, h := range f.Heroes {
		for _, e := range h.Equipment {
			if err := check("gear", e.InstanceID); err != nil {
				return err
			}
		}
		if h.StratagemInstanceID != "" && h.StratagemID == 0 || h.WeaponInstanceID != "" && h.WeaponForm == "" || h.SealInstanceID != "" && h.SealID == "" {
			return invalid("item instance without template", h.GeneralID)
		}
		for _, v := range []struct{ kind, id string }{{"stratagem", h.StratagemInstanceID}, {"weapon", h.WeaponInstanceID}, {"seal", h.SealInstanceID}} {
			if err := check(v.kind, v.id); err != nil {
				return err
			}
		}
		if len(h.GemSlots) == 0 {
			continue
		}
		if len(h.Gems) > 0 {
			return fmt.Errorf("both legacy gem templates and physical gem slots on %d", h.GeneralID)
		}
		var occupied uint32
		limit := min(18, max(h.LegacyGemFloor, 8+2*(a.Level/20)))
		for _, g := range h.GemSlots {
			if !between(g.Slot, 1, limit) || occupied&(1<<g.Slot) != 0 || g.InstanceID == "" || g.ItemID == "" {
				return invalid("occupied/locked physical gem slot", g.Slot)
			}
			occupied |= 1 << g.Slot
			if err := check("gem", g.InstanceID); err != nil {
				return err
			}
		}
	}
	return nil
}
