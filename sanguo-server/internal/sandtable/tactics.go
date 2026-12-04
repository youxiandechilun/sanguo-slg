package sandtable

import (
	"context"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
)

func (r *Rules) ambushVision() int { return r.tactics["ambush"].Vision }

func (s *Service) tactic(ctx context.Context, state *ShardState, seat uint8, a *Army, c Command, at int64) error {
	if c.Node <= 0 || !armyAlive(a) || a.Arrival != 0 {
		return ErrLocked
	}
	key := c.Tactic
	if key == "cut_supply" {
		return ErrLocked
	}
	rule := s.rules.tactics[key]
	if rule.ID == "" {
		return ErrInvalid
	}
	p := &state.Seats[seat-1]
	if p.Tokens < rule.Tokens {
		return ErrLocked
	}
	node := uint8(c.Node)
	tile := &state.Nodes[node-1]
	weather := s.rules.weatherAt(time.Unix(at, 0))
	highlight := ""
	affected := 0
	switch key {
	case "fire":
		if tile.FloodUntil > at || !s.flammable(state, node) {
			return ErrLocked
		}
		var tiles int
		tiles, affected = s.fire(state, seat, a, node, at, weather, rule)
		if tiles > 1 {
			highlight = "东南风助火势蔓延"
		}
	case "flood":
		if s.rules.Nodes[node-1].Kind != Dam || tile.Owner != seat || at-tile.CapturedAt < rule.Charge {
			return ErrLocked
		}
		affected = s.flood(state, seat, node, at, rule)
		highlight = "九州上游堤坝决堤"
	case "ambush":
		if s.rules.Nodes[node-1].Kind != Forest || !hasString(rule.Weather, weather) || a.Position != node || tile.AmbushUntil > at {
			return ErrLocked
		}
		tile.AmbushBy, tile.AmbushTeam, tile.AmbushUntil = seat, uint8(c.Team), at+rule.Expires
	default:
		return ErrInvalid
	}
	p.Tokens -= rule.Tokens
	if s.worldAnalytics != nil && p.AI == 0 {
		id := model.EventKey("sandtable.tactic.world", fmt.Sprintf("%d:%d:%s", p.Role.OriginServerID, p.Role.RoleID, c.RequestID))
		fact := model.SandtableTactic{Season: state.Week, Shard: state.Number, Tactic: key, SourceNode: c.Node, CasterNode: int(a.Position), AffectedUnits: affected}
		if err := s.worldAnalytics.RecordWorldFact(ctx, model.WorldFact{ID: id, Role: p.Role, At: time.Unix(at, 0), Payload: fact}); err != nil {
			return err
		}
	}
	if highlight != "" && p.AI == 0 && s.events != nil {
		return s.terrainEvent(ctx, state, p.Role, model.EventKey("sandtable.tactic", c.RequestID), node, time.Unix(at, 0), highlight)
	}
	return nil
}

func (s *Service) flammable(state *ShardState, node uint8) bool {
	return state.Nodes[node-1].Camp || s.rules.Nodes[node-1].Kind == Forest
}

func (s *Service) fire(state *ShardState, seat uint8, a *Army, node uint8, at int64, weather string, rule terrainRule) (int, int) {
	var seen [NodeCount]bool
	power := int64(math.Round(10000 * s.rules.scroll(101, "tactic_power", "bonus", scrollLevel(a, 101))))
	changed, affected := 0, 0
	for depth := 0; node != 0; depth++ {
		seen[node-1] = true
		tile := &state.Nodes[node-1]
		if at+rule.Duration > tile.BurnUntil {
			changed++
			if state.Seats[seat-1].AI == 0 {
				affected += affectedFighters(state, node, 102)
			}
			if tile.BurnUntil <= at {
				tile.BurnSince = at
			}
			tile.BurnUntil, tile.BurnBy, tile.BurnPower = at+rule.Duration, seat, power
			for _, enemy := range s.stationedSeats(state, node, seat) {
				s.assist(state, seat, enemy, 1, at)
			}
		}
		if weather != "southeast_wind" || depth >= rule.Wind {
			break
		}
		node = s.downwind(state, node, &seen, at)
	}
	return changed, affected
}

func (s *Service) downwind(state *ShardState, node uint8, seen *[NodeCount]bool, at int64) uint8 {
	from := s.rules.Nodes[node-1]
	var chosen uint8
	best := 0.0
	for _, id := range s.rules.Graph.neighbors(node) {
		if seen[id-1] || !s.flammable(state, id) || state.Nodes[id-1].FloodUntil > at {
			continue
		}
		target := s.rules.Nodes[id-1]
		dx, dy := float64(target.X-from.X), float64(target.Y-from.Y)
		if dx == 0 && dy == 0 {
			continue
		}
		projection := (-dx + dy) / math.Hypot(dx, dy)
		if projection > best {
			chosen, best = id, projection
		}
	}
	return chosen
}

func (s *Service) flood(state *ShardState, seat, node uint8, at int64, rule terrainRule) int {
	state.Nodes[node-1].CapturedAt = at
	affected := 0
	for _, id := range s.rules.Flood[node-1] {
		tile := &state.Nodes[id-1]
		tile.BurnUntil, tile.BurnSince, tile.BurnBy, tile.BurnPower = 0, 0, 0, 0
		tile.FloodUntil, tile.FloodBy = max(tile.FloodUntil, at+rule.Duration), seat
		affected += affectedFighters(state, id, 0)
		if tile.Camp && tile.Owner != 0 {
			p := &state.Seats[tile.Owner-1]
			guard := false
			if !tile.CampGuardSpent {
				for j := range p.Teams {
					a := &p.Teams[j]
					if a.Position == id && a.Arrival == 0 && scrollLevel(a, rule.Guard.Stratagem) > 0 {
						guard = true
						break
					}
				}
			}
			if guard {
				tile.CampGuardSpent = true
			} else {
				tile.Camp, tile.CampGuardSpent = false, false
			}
		}
		for _, enemy := range s.stationedSeats(state, id, seat) {
			s.assist(state, seat, enemy, 2, at)
		}
	}
	return affected
}

func (s *Service) stationedSeats(state *ShardState, node, except uint8) []uint8 {
	var result []uint8
	for i := range state.Seats {
		seat := uint8(i + 1)
		p := &state.Seats[i]
		if seat == except || p.Eliminated {
			continue
		}
		for j := range p.Teams {
			a := &p.Teams[j]
			if a.Position == node && armyAlive(a) {
				result = append(result, seat)
				break
			}
		}
	}
	return result
}

func (s *Service) assist(state *ShardState, source, target, kind uint8, at int64) {
	if source == 0 || target == 0 || source == target {
		return
	}
	p := &state.Seats[source-1]
	cfg := s.rules.config.Score.Assist
	window := s.rules.tactics["cut_supply"].Duration
	var score int64
	var reason string
	switch kind {
	case 1:
		score, reason = cfg.Fire, "fire_assist"
	case 2:
		score, reason = cfg.Flood, "flood_assist"
	case 3:
		score, reason = cfg.Ambush, "ambush_assist"
	case 4:
		score, reason = cfg.Cut, "supply_cut_assist"
	}
	if cfg.Dedup {
		kept := p.Assists[:0]
		duplicate := false
		for _, row := range p.Assists {
			if at-row.At >= window {
				continue
			}
			if row.Target == target && row.Tactic == kind {
				duplicate = true
			}
			kept = append(kept, row)
		}
		p.Assists = kept
		if duplicate {
			return
		}
		p.Assists = append(p.Assists, TacticAssist{Target: target, Tactic: kind, At: at})
	}
	s.rules.addScore(state, source, score, min(at, state.End-1), reason)
}

func (s *Service) hazard(state *ShardState, at int64) {
	for i := range state.Seats {
		p := &state.Seats[i]
		if p.Eliminated {
			continue
		}
		for j := range p.Teams {
			a := &p.Teams[j]
			if a.Position == 0 || !armyAlive(a) {
				continue
			}
			tile := state.Nodes[a.Position-1]
			fire := tile.BurnUntil >= at && max(tile.BurnSince, a.EnteredAt) <= at-60
			shrink := s.rules.abandoned(a.Position, state.Start, at-60) && a.EnteredAt <= at-60 && !(a.Position == p.Base && p.ShieldUntil > at)
			if !fire && !shrink {
				continue
			}
			burnt := false
			for k := range a.Units {
				u := &a.Units[k]
				if u.HP == 0 {
					continue
				}
				cap := fighterMax(u.Unit.Stats[battle.StatHP])
				if fire && u.Unit.StratagemID != 102 {
					loss := s.rules.tactics["fire"].MapLoss * (10000 + tile.BurnPower) / 10000
					u.HP = max(0, u.HP-portion(cap, loss))
					burnt = true
				}
				if shrink {
					u.HP = max(0, u.HP-portion(cap, s.rules.config.Exile.Loss))
				}
			}
			if burnt {
				s.assist(state, tile.BurnBy, uint8(i+1), 1, at)
			}
			if !armyAlive(a) {
				s.cancelCamp(state, p, a)
				s.defeatedArmy(p, a, at)
			}
		}
	}
}
