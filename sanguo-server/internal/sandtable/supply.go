package sandtable

import (
	"math"

	"sanguo-server/internal/battle"
)

func (s *Service) refreshSupply(state *ShardState, source, victim uint8, at int64) bool {
	var owners [NodeCount]uint8
	for i, tile := range state.Nodes {
		owners[i] = tile.Owner
	}
	cut := false
	for i := range state.Seats {
		p := &state.Seats[i]
		if p.Eliminated || p.Base == 0 {
			continue
		}
		seat := uint8(i + 1)
		connected := s.rules.Graph.SupplyReachable(p.Base, seat, &owners)
		for j := range p.Teams {
			a := &p.Teams[j]
			if a.Position == 0 || len(a.Units) == 0 {
				continue
			}
			ok := connected[a.Position-1] != 0
			if ok {
				a.CutUntil = 0
			}
			if source != 0 && victim == seat && a.Connected && !ok && armyAlive(a) {
				a.CutUntil = at + s.rules.tactics["cut_supply"].Duration
				cut = true
			}
			a.Connected = ok
		}
	}
	if cut {
		s.assist(state, source, victim, 4, at)
	}
	return cut
}

func (s *Service) rally(a *Army) {
	lvl := scrollLevel(a, 105)
	if lvl == 0 {
		return
	}
	bp := int64(math.Round(s.rules.scroll(105, "rally", "hp", lvl) * 10000))
	for i := range a.Units {
		u := &a.Units[i]
		if u.HP <= 0 {
			continue
		}
		maxHP := fighterMax(u.Unit.Stats[battle.StatHP])
		u.HP += min(maxHP-u.HP, portion(maxHP, bp))
	}
}

func (s *Service) loseBase(state *ShardState, seat uint8, at int64) {
	p := &state.Seats[seat-1]
	old := p.Base
	for i := range state.Nodes {
		n := &state.Nodes[i]
		if n.Owner != seat {
			continue
		}
		n.Owner, n.HoldAt, n.CapturedAt, n.Camp, n.CampGuardSpent = 0, 0, 0, false, false
	}
	for i := range p.Teams {
		a := &p.Teams[i]
		s.cancelCamp(state, p, a)
		resetMarch(a)
	}
	if at >= state.Start+s.rules.config.Exile.Before*3600 || p.Exiles >= s.rules.config.Exile.Max {
		p.Base, p.VirtualBase, p.Eliminated = 0, false, true
		return
	}
	base, virtual := s.exileBase(state, old, seat, at)
	if base == 0 {
		p.Base, p.VirtualBase, p.Eliminated = 0, false, true
		return
	}
	p.Base, p.VirtualBase, p.Exiles = base, virtual, p.Exiles+1
	p.ShieldUntil = at + s.rules.config.Exile.Protect*60
	if !virtual {
		state.Nodes[base-1] = NodeState{Owner: seat, CapturedAt: at, HoldAt: at + s.rules.config.Score.HoldSeconds}
	}
	for i := range p.Teams {
		a := &p.Teams[i]
		if len(a.Units) == 0 {
			continue
		}
		a.Position, a.LastSafe, a.EnteredAt = base, base, at
		a.Connected, a.CutUntil, a.RestoreAfter = true, 0, 0
		for j := range a.Units {
			u := &a.Units[j]
			u.HP = portion(fighterMax(u.Unit.Stats[battle.StatHP]), s.rules.config.Exile.Restore*100)
			u.Rage = u.Unit.Stats[battle.StatRageInit]
		}
	}
}

func (s *Service) exileBase(state *ShardState, old, seat uint8, at int64) (uint8, bool) {
	var outer [NodeCount]uint8
	var count int
	distance := int64(-1)
	for i, node := range s.rules.Nodes {
		if node.ID == old || node.Kind == Throne || s.rules.abandoned(node.ID, state.Start, at) {
			continue
		}
		tile := state.Nodes[i]
		if tile.Owner != 0 || tile.Bandit != 0 || tile.BurnUntil > at || tile.FloodUntil > at {
			continue
		}
		far := int64(node.X)*int64(node.X) + int64(node.Y)*int64(node.Y)
		if far < distance {
			continue
		}
		if far > distance {
			distance, count = far, 0
		}
		outer[count] = node.ID
		count++
	}
	if count > 0 {
		rng := seasonalRand(state.Server, state.Week, state.Number, state.Sequence+int64(seat))
		return outer[rng.IntN(count)], false
	}
	var near uint8
	best := int64(math.MaxInt64)
	source := s.rules.Nodes[old-1]
	for i, node := range s.rules.Nodes {
		tile := state.Nodes[i]
		if node.ID == old || node.Kind == Throne || s.rules.abandoned(node.ID, state.Start, at) || tile.BurnUntil > at || tile.FloodUntil > at {
			continue
		}
		dx, dy := int64(node.X-source.X), int64(node.Y-source.Y)
		if distance := dx*dx + dy*dy; distance < best {
			near, best = node.ID, distance
		}
	}
	return near, true
}
