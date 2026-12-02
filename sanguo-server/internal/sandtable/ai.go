package sandtable

import "time"

func (g *Graph) distances(from uint8) (out [NodeCount]uint8) {
	if from == 0 || from > NodeCount {
		return out
	}
	var queue [NodeCount]uint8
	queue[0], out[from-1] = from, 1
	for start, end := 0, 1; start < end; start++ {
		node := queue[start]
		for _, next := range g.neighbors(node) {
			if out[next-1] != 0 {
				continue
			}
			out[next-1] = out[node-1] + 1
			queue[end] = next
			end++
		}
	}
	return out
}

func (s *Service) actAI(state *ShardState, at int64) {
	for index := range state.Seats {
		p := &state.Seats[index]
		if p.Eliminated || p.AI == 0 {
			continue
		}
		seat := uint8(index + 1)
		a := &p.Teams[0]
		if a.Arrival != 0 || a.Position == 0 {
			continue
		}
		s.refreshGrain(p, at)
		if !armyAlive(a) {
			if err := s.resupply(state, seat, a, at); err != nil {
				continue
			}
		}
		if s.aiRestore(state, seat, a, at) {
			continue
		}
		dist := s.rules.Graph.distances(a.Position)
		var target uint8
		for _, goal := range s.rules.config.AI.Profiles[p.AI-1].Priority {
			if goal == "fire_camp" {
				if node := s.aiFireTarget(state, seat, p, &dist, at); node != 0 {
					rule := s.rules.tactics["fire"]
					if p.Tokens >= rule.Tokens {
						s.fire(state, seat, a, node, at, s.rules.weatherAt(time.Unix(at, 0)), rule)
						p.Tokens -= rule.Tokens
					}
				}
				continue
			}
			target = s.aiTarget(state, seat, p, a, &dist, goal, at)
			if target != 0 {
				break
			}
		}
		if target == 0 {
			continue
		}
		path, err := s.route(state, a, target, at)
		if err != nil || path.Len == 0 {
			continue
		}
		if path.Grain > p.Grain {
			path, err = s.route(state, a, path.Nodes[0], at)
			if err != nil || path.Grain > p.Grain {
				continue
			}
		}
		state.Sequence++
		if err := s.startMarch(state, p, a, path, 0, at); err != nil {
			continue
		}
	}
}

func (s *Service) aiRestore(state *ShardState, seat uint8, a *Army, at int64) bool {
	var injured bool
	for _, u := range a.Units {
		if u.HP < fighterMax(u.Unit.Stats[0])/2 {
			injured = true
			break
		}
	}
	return injured && s.resupply(state, seat, a, at) == nil
}

func (s *Service) aiTarget(state *ShardState, seat uint8, p *Seat, a *Army, dist *[NodeCount]uint8, goal string, at int64) uint8 {
	if goal == "retreat" {
		if p.Base != a.Position && !a.Connected {
			return p.Base
		}
		return 0
	}
	var bestDistance uint8 = 255
	var target uint8
	for i, node := range s.rules.Nodes {
		if dist[i] <= 1 || dist[i] >= bestDistance || s.rules.abandoned(node.ID, state.Start, at) {
			continue
		}
		if node.Kind == Throne && at < state.Start+int64(s.rules.stages[3].Hour)*3600 {
			continue
		}
		tile := state.Nodes[i]
		if tile.Owner == seat && tile.Bandit == 0 {
			continue
		}
		if tile.Owner != 0 && state.Seats[tile.Owner-1].Base == node.ID && state.Seats[tile.Owner-1].ShieldUntil > at {
			continue
		}
		matched := false
		switch goal {
		case "safe_bandit", "weak_bandit":
			if tile.Bandit != 0 {
				matched = scaledPower(state.MedianPower, s.rules.config.Bandits.Profiles[tile.Bandit-1].Power) <= p.Power
			}
		case "empty_outpost":
			matched = tile.Owner == 0 && tile.Bandit == 0 && (node.Kind == Town || node.Kind == Pass || node.Kind == Forest)
		case "supply":
			matched = node.Kind == Supply
		case "town":
			matched = node.Kind == Town
		case "adjacent_capital":
			matched = node.Kind == Capital && dist[i] == 2
		case "enemy_supply":
			matched = node.Kind == Supply && tile.Owner != 0
		case "safe_town":
			matched = node.Kind == Town && tile.Owner == 0 && tile.Bandit == 0
		case "throne":
			matched = node.Kind == Throne
		case "capital":
			matched = node.Kind == Capital
		case "weak_enemy":
			matched = tile.Owner != 0 && state.Seats[tile.Owner-1].Power < p.Power
		}
		if matched {
			target, bestDistance = node.ID, dist[i]
		}
	}
	return target
}

func (s *Service) aiFireTarget(state *ShardState, seat uint8, p *Seat, dist *[NodeCount]uint8, at int64) uint8 {
	if p.Tokens < s.rules.tactics["fire"].Tokens {
		return 0
	}
	var selected uint8
	var best uint8 = 255
	for i, tile := range state.Nodes {
		if tile.Owner != 0 && tile.Owner != seat && tile.Camp && tile.FloodUntil <= at && tile.BurnUntil <= at && dist[i] > 0 && dist[i] < best {
			selected, best = uint8(i+1), dist[i]
		}
	}
	return selected
}

func (s *Service) refreshBandits(state *ShardState, at int64) {
	var counts [3]int
	var spawn [NodeCount]uint8
	available := 0
	for i, node := range state.Nodes {
		if node.Bandit != 0 {
			counts[node.Bandit-1]++
			continue
		}
		meta := s.rules.Nodes[i]
		if node.Owner != 0 || meta.Kind == Throne || node.BurnUntil > at || node.FloodUntil > at || s.rules.abandoned(meta.ID, state.Start, at) {
			continue
		}
		if len(s.stationedSeats(state, meta.ID, 0)) != 0 {
			continue
		}
		spawn[available] = meta.ID
		available++
	}
	rng := seasonalRand(state.Server, state.Week, state.Number, at)
	rng.Shuffle(available, func(i, j int) { spawn[i], spawn[j] = spawn[j], spawn[i] })
	used := 0
	for tier, rule := range s.rules.config.Bandits.Profiles {
		for counts[tier] < rule.Max && used < available {
			state.Nodes[spawn[used]-1].Bandit = uint8(tier + 1)
			counts[tier]++
			used++
		}
	}
}
