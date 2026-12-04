package sandtable

import (
	"context"
	"math"
	"time"

	"sanguo-server/internal/battle"
)

func (s *Service) command(ctx context.Context, state *ShardState, seat uint8, c Command, result *Result, at int64) error {
	if c.Team < 1 || c.Team > TeamCount {
		return ErrInvalid
	}
	p := &state.Seats[seat-1]
	a := &p.Teams[c.Team-1]
	if len(a.Units) == 0 || a.Position == 0 {
		return ErrLocked
	}
	s.refreshGrain(p, at)
	if c.Action != "route" {
		state.Sequence++
	}
	switch c.Action {
	case "route", "march":
		if c.Node == 0 || !armyAlive(a) || a.Arrival != 0 && !a.PendingCamp {
			return ErrLocked
		}
		if c.TargetSeat != 0 {
			target := &state.Seats[c.TargetSeat-1]
			if c.TargetSeat == int(seat) || !target.VirtualBase || target.Base != uint8(c.Node) || target.Eliminated {
				return ErrInvalid
			}
		}
		progress, err := s.accounts.Progress(ctx, p.Role)
		if err != nil {
			return err
		}
		if progress.VIP < 0 || progress.VIP >= len(s.rules.vipMarchSpeedBP) {
			return ErrInvalid
		}
		nextMarch := *a
		nextMarch.VIPMarchBP = s.rules.vipMarchSpeedBP[progress.VIP]
		route, err := s.route(state, &nextMarch, uint8(c.Node), at)
		if err != nil {
			return err
		}
		result.Route = append([]uint8(nil), route.Nodes[:route.Len]...)
		result.TravelSeconds, result.GrainCost = route.Seconds, route.Grain
		if c.Action == "route" {
			return nil
		}
		s.cancelCamp(state, p, a)
		a.VIPMarchBP = nextMarch.VIPMarchBP
		return s.startMarch(state, p, a, route, uint8(c.TargetSeat), at)
	case "recall":
		if a.PendingCamp {
			s.cancelCamp(state, p, a)
			return nil
		}
		if a.Arrival == 0 {
			return ErrLocked
		}
		s.recall(state, p, a, true)
		return nil
	case "scout":
		return s.scout(state, p, a, uint8(c.Node), at)
	case "build_camp":
		return s.buildCamp(state, seat, a, uint8(c.Node), at)
	case "abandon_camp":
		if c.Node == 0 || state.Nodes[c.Node-1].Owner != seat {
			return ErrLocked
		}
		if a.PendingCamp && a.Position == uint8(c.Node) {
			s.cancelCamp(state, p, a)
			return nil
		}
		node := &state.Nodes[c.Node-1]
		if !node.Camp {
			return ErrLocked
		}
		node.Camp, node.CampGuardSpent = false, false
		return nil
	case "resupply":
		return s.resupply(state, seat, a, at)
	case "tactic":
		return s.tactic(ctx, state, seat, a, c, at)
	default:
		return ErrInvalid
	}
}

func (s *Service) route(state *ShardState, a *Army, target uint8, now int64) (Route, error) {
	var entryCost [NodeCount]int
	var blocked [NodeCount]bool
	for i, node := range s.rules.Nodes {
		entryCost[i] = s.edgeSeconds(a, &state.Nodes[i], now)
		blocked[i] = node.Kind == Throne && now < state.Start+int64(s.rules.stages[3].Hour)*3600
	}
	grain := s.rules.config.Movement.PerEdge
	if level := scrollLevel(a, 303); level > 0 {
		grain = int64(math.Round(float64(grain) * (1 - s.rules.scroll(303, "march_mod", "cost_reduction", level))))
	}
	return s.rules.Graph.Travel(a.Position, target, &entryCost, &blocked, grain)
}

func (s *Service) edgeSeconds(a *Army, node *NodeState, at int64) int {
	rules := s.rules.config.Movement
	base := rules.Base
	speed := float64(a.VIPMarchBP) / 10000
	if level := scrollLevel(a, 303); level > 0 {
		speed += s.rules.scroll(303, "march_mod", "speed", level)
	}
	if speed > 0 {
		base = max(rules.Min, int(math.Round(float64(base)/(1+speed))))
	}
	if node.FloodUntil > at && scrollLevel(a, 103) == 0 {
		base = int(math.Ceil(float64(base) * rules.Flood))
	}
	return base
}

func (s *Service) startMarch(state *ShardState, p *Seat, a *Army, route Route, target uint8, at int64) error {
	if route.Len <= 0 || route.Grain > p.Grain {
		return ErrLocked
	}
	p.Grain -= route.Grain
	a.Path = append(a.Path[:0], route.Nodes[:route.Len]...)
	a.PathIndex, a.EdgeGrain, a.Occupying, a.TargetSeat = 0, route.Grain/int64(route.Len), false, target
	a.Sequence = state.Sequence
	a.Arrival = at + int64(s.edgeSeconds(a, &state.Nodes[a.Path[0]-1], at))
	return nil
}

func armyAlive(a *Army) bool {
	for _, unit := range a.Units {
		if unit.HP > 0 {
			return true
		}
	}
	return false
}
func scrollLevel(a *Army, id int) int {
	level := 0
	for _, unit := range a.Units {
		if unit.HP > 0 && unit.Unit.StratagemID == id {
			level = max(level, max(1, unit.Unit.StratagemLevel))
		}
	}
	return level
}

func (s *Service) refreshGrain(p *Seat, at int64) {
	if at <= p.LastGrain {
		return
	}
	minutes := (at - p.LastGrain) / 60
	if minutes <= 0 {
		return
	}
	p.LastGrain += minutes * 60
	p.Grain = min(s.rules.config.Movement.Cap, p.Grain+minutes*s.rules.config.Movement.Regen)
}

func (s *Service) recall(state *ShardState, p *Seat, a *Army, refund bool) {
	if refund {
		returning := int64(max(0, len(a.Path)-a.PathIndex)) * a.EdgeGrain * s.rules.config.Movement.Refund / 10000
		p.Grain = min(s.rules.config.Movement.Cap, p.Grain+returning)
	}
	if a.Occupying && a.LastSafe != 0 {
		a.Position = a.LastSafe
	}
	resetMarch(a)
	s.refreshSupply(state, 0, 0, state.Now)
}

func resetMarch(a *Army) {
	a.Path = nil
	a.PathIndex = 0
	a.Arrival = 0
	a.EdgeGrain = 0
	a.Occupying = false
	a.TargetSeat = 0
}

func (s *Service) scout(state *ShardState, p *Seat, a *Army, node uint8, at int64) error {
	if node == 0 || p.ScoutAfter > at || !armyAlive(a) {
		return ErrLocked
	}
	cfg := s.rules.config.Orders.Scout
	if p.Grain < cfg.Cost {
		return ErrLocked
	}
	radius := cfg.Max
	if s.rules.weatherAt(time.Unix(at, 0)) == "fog" {
		radius = s.rules.ambushVision()
	}
	if level := scrollLevel(a, 108); level > 0 {
		radius += int(s.rules.scroll(108, "extend_vision", "nodes", level))
	}
	if s.rules.Graph.distance(a.Position, node, radius) < 0 {
		return ErrLocked
	}
	p.Grain -= cfg.Cost
	p.Scouted, p.ScoutedUntil, p.ScoutAfter = node, at+cfg.Reveal, at+cfg.Cool
	return nil
}

func (s *Service) buildCamp(state *ShardState, seat uint8, a *Army, node uint8, at int64) error {
	if node == 0 || a.Position != node || a.Arrival != 0 || !a.Connected || !armyAlive(a) {
		return ErrLocked
	}
	tile := &state.Nodes[node-1]
	if tile.Owner != seat || tile.Camp || tile.BurnUntil > at || tile.FloodUntil > at {
		return ErrLocked
	}
	option := s.rules.config.Orders.Camp
	if !hasString(option.Kinds, kindNames[s.rules.Nodes[node-1].Kind]) {
		return ErrInvalid
	}
	p := &state.Seats[seat-1]
	count := 0
	for _, n := range state.Nodes {
		if n.Camp && n.Owner == seat {
			count++
		}
	}
	for _, army := range p.Teams {
		if army.PendingCamp {
			if army.Position == node {
				return ErrConflict
			}
			count++
		}
	}
	if count >= option.Max || p.Grain < option.Cost {
		return ErrLocked
	}
	p.Grain -= option.Cost
	a.PendingCamp = true
	a.Arrival = at + option.Channel
	a.Sequence = state.Sequence
	return nil
}

func (s *Service) cancelCamp(_ *ShardState, p *Seat, a *Army) {
	if a.PendingCamp {
		p.Grain = min(s.rules.config.Movement.Cap, p.Grain+s.rules.config.Orders.Camp.Cost)
		a.PendingCamp = false
		a.Arrival = 0
	}
}

func (s *Service) resupply(state *ShardState, seat uint8, a *Army, at int64) error {
	if a.Position == 0 || a.Arrival != 0 || !a.Connected || a.RestoreAfter > at {
		return ErrLocked
	}
	p := &state.Seats[seat-1]
	tile := &state.Nodes[a.Position-1]
	if tile.BurnUntil > at || a.CutUntil > at {
		return ErrLocked
	}
	if a.Position != p.Base && (tile.Owner != seat || !tile.Camp && s.rules.Nodes[a.Position-1].Kind != Supply) {
		return ErrLocked
	}
	cfg := s.rules.config.Movement
	if p.Grain < cfg.RestoreGrain {
		return ErrLocked
	}
	p.Grain -= cfg.RestoreGrain
	for i := range a.Units {
		unit := &a.Units[i]
		maximum := fighterMax(unit.Unit.Stats[battle.StatHP])
		unit.HP += min(maximum-unit.HP, portion(maximum, cfg.RestorePct*100))
		if unit.Rage < 0 {
			unit.Rage = 0
		}
	}
	a.RestoreAfter = at + cfg.RestoreCooldown
	return nil
}

func portion(amount, bp int64) int64 { return amount/10000*bp + (amount%10000)*bp/10000 }
func hasString(set []string, key string) bool {
	for _, v := range set {
		if v == key {
			return true
		}
	}
	return false
}

func ownView(in Seat) *Seat {
	in.Assists = nil
	in.Defeats = nil
	in.FirstCaptures = [3]uint64{}
	for i := range in.Teams {
		if in.Teams[i].Path != nil {
			in.Teams[i].Path = append([]uint8(nil), in.Teams[i].Path...)
		}
	}
	return &in
}

func (s *Service) views(out *Result, state *ShardState, seat uint8, withMap bool, at int64) {
	p := state.Seats[seat-1]
	s.refreshGrain(&p, at)
	out.Player = ownView(p)
	out.Standings = standings(state, s.rules.config.Score.Minimum)
	if !withMap {
		return
	}
	out.Forecast = s.rules.forecast(time.Unix(at, 0))
	out.Nodes = make([]ViewNode, 0, NodeCount)
	for i, meta := range s.rules.Nodes {
		n := state.Nodes[i]
		row := ViewNode{Node: meta, Owner: n.Owner, Abandoned: s.rules.abandoned(meta.ID, state.Start, at), Bandit: n.Bandit, Camp: n.Camp}
		if n.BurnUntil > at {
			row.FireUntil = n.BurnUntil
		}
		if n.FloodUntil > at {
			row.FloodUntil = n.FloodUntil
		}
		for j, p := range state.Seats {
			if p.VirtualBase && p.Base == meta.ID && !p.Eliminated {
				row.Camps = append(row.Camps, uint8(j+1))
			}
		}
		if meta.ID == p.Scouted && p.ScoutedUntil > at && n.Owner != 0 {
			for _, army := range state.Seats[n.Owner-1].Teams {
				if army.Position != meta.ID || army.Arrival != 0 {
					continue
				}
				for _, f := range army.Units {
					if f.HP > 0 {
						row.Garrison = append(row.Garrison, f.Unit.Troop)
					}
				}
			}
		}
		out.Nodes = append(out.Nodes, row)
	}
}
