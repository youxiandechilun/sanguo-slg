package growth

import (
	"math"

	"sanguo-server/internal/battle"
)

// PanelAccumulator groups independent sources before applying the panel formula.
// Rates outside the four base attributes add in their native units.
type PanelAccumulator struct {
	localFlat  battle.StatBlock
	localPct   battle.StatBlock
	globalFlat battle.StatBlock
	globalPct  battle.StatBlock
	special    battle.StatBlock
	specialBP  battle.StatBlock
}

func (p *PanelAccumulator) AddFlat(stat battle.StatIndex, value float64) {
	p.localFlat[stat] += value
}

func (p *PanelAccumulator) AddLocalPct(stat battle.StatIndex, value float64) {
	p.localPct[stat] += value
}

func (p *PanelAccumulator) AddGlobalFlat(stat battle.StatIndex, value float64) {
	p.globalFlat[stat] += value
}

func (p *PanelAccumulator) AddGlobalPct(stat battle.StatIndex, value float64) {
	p.globalPct[stat] += value
}

// AddSpecial applies an after-panel fixed value and a ratio in basis points.
func (p *PanelAccumulator) AddSpecial(stat battle.StatIndex, flat, basisPoints float64) {
	p.special[stat] += flat
	p.specialBP[stat] += basisPoints
}

func (p *PanelAccumulator) merge(source PanelAccumulator) {
	for i := range p.localFlat {
		p.localFlat[i] += source.localFlat[i]
		p.localPct[i] += source.localPct[i]
		p.globalFlat[i] += source.globalFlat[i]
		p.globalPct[i] += source.globalPct[i]
		p.special[i] += source.special[i]
		p.specialBP[i] += source.specialBP[i]
	}
}

// Bake applies local and global modifiers, then the special bonuses computed
// from the common pre-bonus panel. A caller applies scene limits after baking.
func (p *PanelAccumulator) Bake(raw battle.StatBlock) (result battle.StatBlock) {
	for i := range result {
		var value float64
		if i < int(battle.StatCritRate) {
			value = (raw[i] + p.localFlat[i]) * (1 + p.localPct[i])
			value = (value + p.globalFlat[i]) * (1 + p.globalPct[i])
		} else {
			value = raw[i] + p.localFlat[i] + p.globalFlat[i] + p.localPct[i] + p.globalPct[i]
		}
		result[i] = value + (p.special[i] + math.Floor(value*p.specialBP[i]/10000))
	}
	return result
}

// Contribution contains the read-only source snapshot for a registered module.
type Contribution struct {
	Account   Account
	Formation Formation
	Hero      Hero
}

// Contributor returns independent additions from one module. The accumulator
// belongs to the contributor and crosses the registration boundary by value.
type Contributor func(Contribution) (PanelAccumulator, error)
