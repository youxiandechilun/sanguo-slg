package growth

import (
	"fmt"

	"sanguo-server/internal/battle"
)

type bondEffect struct {
	stat  int
	steps []float64
}

type bondRelation struct {
	variants [2][]int
	effects  []bondEffect
}

type bondRef struct {
	relation int
	side     int
}

func (b *Baker) compileBonds() error {
	profiles := make(map[string][]bondEffect, len(b.hero.Bonds.Profiles))
	for profile, configured := range b.hero.Bonds.Profiles {
		for _, name := range sorted(configured) {
			stat, found := index[name]
			if !found || len(configured[name]) != 5 {
				return fmt.Errorf("invalid growth bond stat or rank %s/%s", profile, name)
			}
			profiles[profile] = append(profiles[profile], bondEffect{stat, configured[name]})
		}
	}
	for name, cap := range b.hero.Bonds.Caps {
		stat, ok := index[name]
		if !ok || cap < 0 {
			return invalid("bond stat cap", name)
		}
		b.bondCaps[stat] = cap
	}
	b.bondRefs = make(map[int][]bondRef, len(b.heroes))
	b.bonds = make([]bondRelation, 0, len(b.hero.Bonds.Relations))
	for idx, cfg := range b.hero.Bonds.Relations {
		profile := profiles[cfg.Profile]
		if len(cfg.Subjects) != 2 || len(profile) == 0 {
			return invalid("bond profile or subjects", idx)
		}
		relation := bondRelation{effects: profile}
		for side, name := range cfg.Subjects {
			relation.variants[side] = b.hero.Bonds.Variants[name]
			if len(relation.variants[side]) == 0 {
				return invalid("bond subject variants", name)
			}
			for _, id := range relation.variants[side] {
				if _, ok := b.heroes[id]; !ok {
					return invalid("bond variant general", id)
				}
				b.bondRefs[id] = append(b.bondRefs[id], bondRef{relation: idx, side: side})
			}
		}
		b.bonds = append(b.bonds, relation)
	}
	return nil
}

func (b *Baker) validateRoster(a Account, f Formation) error {
	for id, stars := range a.OwnedStars {
		if _, ok := b.heroes[id]; !ok || !between(stars, 1, 5) {
			return invalid("roster", id)
		}
	}
	for _, h := range f.Heroes {
		if !between(h.Stars, 1, 5) {
			return invalid("stars", h.Stars)
		}
		if a.OwnedStars == nil {
			continue
		}
		if stars := a.OwnedStars[h.GeneralID]; stars == 0 {
			return invalid("deployed general absent from stored roster", h.GeneralID)
		} else if stars != h.Stars {
			return invalid("roster star mismatch", h.GeneralID)
		}
	}
	return nil
}

func (b *Baker) selectBondVariant(a Account, f Formation, variants []int) (selected, stars int) {
	selectedDeployed := false
	for _, id := range variants {
		rank, deployed := a.OwnedStars[id], false
		for _, h := range f.Heroes {
			if h.GeneralID == id {
				rank, deployed = h.Stars, true
				break
			}
		}
		if rank == 0 {
			continue
		}
		better := selected == 0
		if selected != 0 {
			switch {
			case deployed != selectedDeployed:
				better = deployed
			case rank != stars:
				better = rank > stars
			case b.heroes[id].Aptitude != b.heroes[selected].Aptitude:
				better = b.heroes[id].Aptitude > b.heroes[selected].Aptitude
			default:
				better = id < selected
			}
		}
		if better {
			selected, stars, selectedDeployed = id, rank, deployed
		}
	}
	return selected, stars
}

func (b *Baker) applyHeroBonds(a Account, f Formation, h Hero, p *panel) {
	if a.ServerDay > 0 && a.ServerDay < b.unlockDay[27] {
		return
	}
	var sums battle.StatBlock
	for _, ref := range b.bondRefs[h.GeneralID] {
		relation := b.bonds[ref.relation]
		chosen, ours := b.selectBondVariant(a, f, relation.variants[ref.side])
		if chosen != h.GeneralID {
			continue
		}
		other, their := b.selectBondVariant(a, f, relation.variants[1-ref.side])
		if other == 0 {
			continue
		}
		for _, effect := range relation.effects {
			sums[effect.stat] += effect.steps[min(ours, their)-1]
		}
	}
	for stat, value := range sums {
		if value != 0 {
			p.add(keys[stat], min(value, b.bondCaps[stat])/10000)
		}
	}
}
