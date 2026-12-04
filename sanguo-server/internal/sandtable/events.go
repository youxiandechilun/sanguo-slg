package sandtable

import (
	"context"
	"math"
)

const maxAdvanceEvents = 512

func (s *Service) advance(ctx context.Context, state *ShardState, until int64) (bool, error) {
	if state.Settled || until < state.Start {
		return true, nil
	}
	deadline := min(until, state.End)
	for processed := 0; processed < maxAdvanceEvents; processed++ {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		next := s.nextTime(state, deadline)
		if next > deadline {
			s.moveClock(state, deadline)
			if deadline == state.End {
				if err := s.settle(ctx, state); err != nil {
					return false, err
				}
			}
			return true, nil
		}
		s.moveClock(state, next)
		var scores [SeatCount]int64
		if s.events != nil {
			for i := range state.Seats {
				scores[i] = state.Seats[i].Score
			}
			if err := s.markFinalActive(ctx, state, next); err != nil {
				return false, err
			}
		}
		if err := s.finishArrivals(ctx, state, next); err != nil {
			return false, err
		}
		s.holdScore(state, next)
		if state.NextHazard <= next {
			s.hazard(state, next)
			state.NextHazard = next + 60
		}
		if state.NextBandits <= next {
			s.refreshBandits(state, next)
			state.NextBandits = next + s.rules.config.Bandits.Refresh*60
		}
		if state.NextAI <= next {
			if next < state.End {
				s.actAI(state, next)
			}
			state.NextAI = next + s.rules.config.AI.Interval
		}
		if s.events != nil {
			if err := s.recordScheduledScores(ctx, state, &scores, next); err != nil {
				return false, err
			}
		}
		if next == state.End {
			if err := s.settle(ctx, state); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) moveClock(state *ShardState, to int64) {
	if to <= state.Now {
		return
	}
	for i, meta := range s.rules.Nodes {
		if meta.Kind == Throne && state.Nodes[i].Owner != 0 {
			p := &state.Seats[state.Nodes[i].Owner-1]
			if !p.Eliminated {
				p.ThroneSeconds += to - state.Now
			}
			break
		}
	}
	state.Now = to
}

func (s *Service) nextTime(state *ShardState, until int64) int64 {
	next := until + 1
	if s.events != nil && !state.FinalAnnounced {
		next = min(next, state.Start+int64(s.rules.stages[3].Hour)*3600)
	}
	for _, v := range [...]int64{state.NextAI, state.NextBandits, state.NextHazard} {
		if v > 0 && v < next {
			next = v
		}
	}
	for i := range state.Nodes {
		node := &state.Nodes[i]
		if node.Owner != 0 && node.HoldAt > 0 && node.HoldAt < next {
			next = node.HoldAt
		}
	}
	for i := range state.Seats {
		p := &state.Seats[i]
		if p.Eliminated {
			continue
		}
		for j := range p.Teams {
			at := p.Teams[j].Arrival
			if at > 0 && at < next {
				next = at
			}
		}
	}
	return max(next, state.Now)
}

func (s *Service) finishArrivals(ctx context.Context, state *ShardState, at int64) error {
	for {
		best := int64(math.MaxInt64)
		var seat uint8
		var army *Army
		for i := range state.Seats {
			p := &state.Seats[i]
			if p.Eliminated {
				continue
			}
			for j := range p.Teams {
				a := &p.Teams[j]
				if a.Arrival > 0 && a.Arrival <= at && a.Sequence < best {
					best, seat, army = a.Sequence, uint8(i+1), a
				}
			}
		}
		if army == nil {
			return nil
		}
		if err := s.arrive(ctx, state, seat, army, at); err != nil {
			return err
		}
	}
}

func (s *Service) arrive(ctx context.Context, state *ShardState, seat uint8, a *Army, at int64) error {
	p := &state.Seats[seat-1]
	if a.PendingCamp {
		tile := &state.Nodes[a.Position-1]
		if tile.Owner != seat || !armyAlive(a) || tile.BurnUntil > at || tile.FloodUntil > at {
			s.cancelCamp(state, p, a)
		} else {
			a.PendingCamp, a.Arrival = false, 0
			tile.Camp, tile.CampGuardSpent = true, false
		}
		return nil
	}
	if !armyAlive(a) {
		s.defeatedArmy(p, a, at)
		return nil
	}
	var dest uint8
	if a.Occupying {
		dest = a.Position
	} else {
		if a.PathIndex >= len(a.Path) {
			resetMarch(a)
			return nil
		}
		dest = a.Path[a.PathIndex]
		a.PathIndex++
	}
	node := &state.Nodes[dest-1]
	target := node.Owner
	virtual := a.TargetSeat != 0 && a.PathIndex == len(a.Path)
	if virtual {
		target = a.TargetSeat
		foe := &state.Seats[target-1]
		if foe.Eliminated || !foe.VirtualBase || foe.Base != dest {
			s.recall(state, p, a, true)
			return nil
		}
	}
	if target != 0 && target != seat {
		other := &state.Seats[target-1]
		if other.Base == dest && other.ShieldUntil > at {
			s.recall(state, p, a, true)
			return nil
		}
	}
	if target != seat {
		p.ShieldUntil = 0
	}
	contested := false
	if !virtual && node.AmbushBy != 0 && node.AmbushBy != seat && node.AmbushBy != target && node.AmbushUntil > at {
		assaultWon, fought, err := s.contest(ctx, state, seat, a, node.AmbushBy, dest, at)
		if err != nil {
			return err
		}
		if !assaultWon {
			s.recall(state, p, a, false)
			return nil
		}
		contested = fought
	}
	if target != 0 && target != seat {
		assaultWon, fought, err := s.contest(ctx, state, seat, a, target, dest, at)
		if err != nil {
			return err
		}
		if !assaultWon {
			s.recall(state, p, a, false)
			return nil
		}
		contested = contested || fought
	}
	if !virtual && node.Bandit != 0 {
		won, err := s.banditBattle(ctx, state, seat, a, dest, at)
		if err != nil {
			return err
		}
		if !won {
			s.recall(state, p, a, false)
			return nil
		}
		contested = true
	}
	if target != seat && !contested && !a.Occupying {
		a.Position, a.EnteredAt, a.Occupying = dest, at, true
		a.Arrival = at + s.rules.config.Orders.Occupy.Channel
		s.refreshSupply(state, 0, 0, at)
		return nil
	}
	cut := false
	if target != seat {
		if virtual {
			s.loseBase(state, target, at)
		} else {
			cut = s.capture(state, seat, dest, at)
		}
	}
	if a.Position != dest {
		a.EnteredAt = at
	}
	a.Position, a.LastSafe, a.Occupying = dest, dest, false
	if a.PathIndex >= len(a.Path) {
		resetMarch(a)
	} else {
		a.Arrival = at + int64(s.edgeSeconds(a, &state.Nodes[a.Path[a.PathIndex]-1], at))
	}
	s.refreshSupply(state, 0, 0, at)
	if cut && a.Connected && a.CutUntil <= at && state.Nodes[dest-1].BurnUntil <= at {
		s.rally(a)
	}
	return nil
}

func (s *Service) holdScore(state *ShardState, at int64) {
	for i := range state.Nodes {
		n := &state.Nodes[i]
		if n.Owner == 0 || n.HoldAt <= 0 || n.HoldAt > at {
			continue
		}
		meta := s.rules.Nodes[i]
		if s.rules.abandoned(meta.ID, state.Start, at) || s.rules.hold[meta.Kind] == 0 {
			n.HoldAt = 0
			continue
		}
		s.rules.addScore(state, n.Owner, s.rules.hold[meta.Kind], min(at, state.End-1), "hold")
		n.HoldAt = at + s.rules.config.Score.HoldSeconds
	}
}

func (s *Service) capture(state *ShardState, seat, node uint8, at int64) bool {
	tile := &state.Nodes[node-1]
	old := tile.Owner
	if old == seat {
		return false
	}
	if old != 0 {
		p := &state.Seats[old-1]
		for i := range p.Teams {
			if p.Teams[i].Position == node && p.Teams[i].PendingCamp {
				s.cancelCamp(state, p, &p.Teams[i])
			}
		}
		if p.Base == node && !p.VirtualBase {
			s.loseBase(state, old, at)
		}
	}
	tile.Owner, tile.CapturedAt, tile.HoldAt = seat, at, at+s.rules.config.Score.HoldSeconds
	tile.Camp, tile.CampGuardSpent = false, false
	p := &state.Seats[seat-1]
	bit := uint(node - 1)
	mask := uint64(1) << (bit % 64)
	if p.FirstCaptures[bit/64]&mask == 0 {
		p.FirstCaptures[bit/64] |= mask
		s.rules.addScore(state, seat, s.rules.capture[s.rules.Nodes[node-1].Kind], min(at, state.End-1), "first_capture")
	}
	if s.rules.Nodes[node-1].Kind == Supply {
		return s.refreshSupply(state, seat, old, at)
	}
	s.refreshSupply(state, 0, 0, at)
	return false
}

func (s *Service) defeatedArmy(owner *Seat, a *Army, at int64) {
	resetMarch(a)
	a.PendingCamp = false
	a.Position, a.LastSafe, a.EnteredAt = owner.Base, owner.Base, at
	a.RestoreAfter = at + s.rules.config.Movement.RestoreCooldown
}
