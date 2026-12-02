package battle

import (
	"math"
	"slices"
)

// A full side has six squads and each can contribute up to two decoys.
// Larger encounters can still grow the caller's slice.
const targetScratchSize = 18

func distanceUnits(a, b *runtimeUnit) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }
func squadSlot(u *runtimeUnit) int            { return u.cfg.Row*4 + u.cfg.Col }
func (e *effectRuntime) hpFraction(u *runtimeUnit) float64 {
	return float64(u.hp) / math.Max(1, e.stats(u)[StatHP])
}

func (e *effectRuntime) groupInto(dst []*runtimeUnit, owner *runtimeUnit, allies, hidden bool) []*runtimeUnit {
	group := dst[:0]
	for _, u := range e.loop.units {
		if allies && u.decoyOwner != nil {
			continue
		}
		if u.hp > 0 && u.activeAt <= e.loop.tick && (u.cfg.Side == owner.cfg.Side) == allies && (allies || hidden || !e.status(u, "S14")) {
			group = append(group, u)
		}
	}
	return group
}

func sortTargets(group []*runtimeUnit, less func(*runtimeUnit, *runtimeUnit) bool) {
	if len(group) > targetScratchSize {
		slices.SortStableFunc(group, func(a, b *runtimeUnit) int {
			if less(a, b) {
				return -1
			}
			if less(b, a) {
				return 1
			}
			return 0
		})
		return
	}
	for i := 1; i < len(group); i++ {
		u := group[i]
		j := i
		for j > 0 && less(u, group[j-1]) {
			group[j] = group[j-1]
			j--
		}
		group[j] = u
	}
}

func (e *effectRuntime) targetsInto(dst []*runtimeUnit, a, primary *runtimeUnit, r equippedRule) []*runtimeUnit {
	dst = dst[:0]
	sel := r.Target
	n := int(r.val("count"))
	clampN := func(g []*runtimeUnit) []*runtimeUnit {
		if n <= 0 || n > len(g) {
			return g
		}
		return g[:n]
	}
	if primary == nil {
		if sel == "enemy_and_adjacent" || sel == "front_and_next_in_lane" {
			return nil
		}
		primary = a
	}
	single := func(u *runtimeUnit) []*runtimeUnit {
		if u == nil {
			return nil
		}
		return append(dst, u)
	}
	switch sel {
	case "self", "own_army", "own_camp":
		return single(a)
	case "hit_target", "damage_source", "dying_ally", "casting_enemy", "decoy_killer", "frozen_target", "dot_target", "hit_structure", "shield_target":
		return single(primary)
	case "current_enemy":
		if primary != a && primary.hp > 0 && !e.status(primary, "S14") {
			return single(primary)
		}
		return nil
	}
	allies := sel == "all_allies" || sel == "ally_highest_atk" || sel == "ally_lowest_hp" || sel == "ally_lowest_hp_two" || sel == "self_and_nearest_ally" || sel == "self_and_weakest_other" || sel == "shielded_allies"
	hidden := sel == "all_enemies" || sel == "enemy_lane" || sel == "enemy_front_middle" || sel == "enemy_middle_rear" || sel == "nearby_enemies"
	group := e.groupInto(dst, a, allies, hidden)
	center := a
	switch sel {
	case "adjacent_enemies", "adjacent_enemy", "enemy_and_adjacent", "front_and_next_in_lane":
		center = primary
	}
	sortTargets(group, func(l, r *runtimeUnit) bool {
		switch sel {
		case "enemy_front", "enemy_front_two", "enemy_front_middle", "enemy_front_middle_three":
			if l.cfg.Col != r.cfg.Col {
				return l.cfg.Col > r.cfg.Col
			}
		case "enemy_rear", "enemy_rear_two", "enemy_middle_rear":
			if l.cfg.Col != r.cfg.Col {
				return l.cfg.Col < r.cfg.Col
			}
		case "ally_highest_atk", "enemy_highest_atk", "charmed_highest_atk":
			if left, right := e.stats(l)[StatATK], e.stats(r)[StatATK]; left != right {
				return left > right
			}
		case "enemy_highest_max_hp_three":
			if left, right := e.stats(l)[StatHP], e.stats(r)[StatHP]; left != right {
				return left > right
			}
		case "ally_lowest_hp", "ally_lowest_hp_two", "enemy_lowest_hp", "enemy_lowest_hp_two", "self_and_weakest_other":
			if left, right := e.hpFraction(l), e.hpFraction(r); left != right {
				return left < right
			}
		case "enemy_highest_rage":
			if l.rage != r.rage {
				return l.rage > r.rage
			}
		case "burning_or_current":
			if left, right := e.burns(l), e.burns(r); left != right {
				return left > right
			}
		case "adjacent_enemies", "adjacent_enemy", "enemy_and_adjacent":
			dl, dr := math.Abs(float64(l.cfg.Row-center.cfg.Row)), math.Abs(float64(r.cfg.Row-center.cfg.Row))
			if dl != dr {
				return dl < dr
			}
		}
		if sel != "enemy_cycle" {
			dl, dr := distanceUnits(l, center), distanceUnits(r, center)
			if dl != dr {
				return dl < dr
			}
		}
		if squadSlot(l) != squadSlot(r) {
			return squadSlot(l) < squadSlot(r)
		}
		return l.cfg.UnitID < r.cfg.UnitID
	})
	selectWhere := func(accept func(*runtimeUnit) bool) []*runtimeUnit {
		out := group[:0]
		for _, u := range group {
			if accept(u) {
				out = append(out, u)
			}
		}
		return out
	}
	switch sel {
	case "all_allies", "all_enemies", "nearest_enemies", "enemy_cycle":
		return clampN(group)
	case "ally_highest_atk", "enemy_highest_atk", "enemy_front", "enemy_rear", "enemy_highest_rage", "ally_lowest_hp", "enemy_lowest_hp", "charmed_highest_atk":
		n = 1
	case "enemy_front_two", "enemy_rear_two", "enemy_two_nearest", "ally_lowest_hp_two", "enemy_lowest_hp_two":
		n = 2
	case "enemy_highest_max_hp_three":
		n = 3
	case "enemy_front_middle_three":
		group = selectWhere(func(u *runtimeUnit) bool { return u.cfg.Col >= 1 })
		n = 3
	case "enemy_front_middle":
		group = selectWhere(func(u *runtimeUnit) bool { return u.cfg.Col >= 1 })
	case "enemy_middle_rear":
		group = selectWhere(func(u *runtimeUnit) bool { return u.cfg.Col <= 2 })
	case "adjacent_enemy", "adjacent_enemies":
		group = selectWhere(func(u *runtimeUnit) bool { return u != primary })
		if sel == "adjacent_enemy" {
			n = 1
		}
	case "enemy_lane":
		group = selectWhere(func(u *runtimeUnit) bool { return u.cfg.Row == primary.cfg.Row })
	case "self_and_nearest_ally", "self_and_weakest_other":
		for _, u := range group {
			if u != a {
				return append(group[:0], a, u)
			}
		}
		return append(group[:0], a)
	case "enemy_and_adjacent":
		for _, u := range group {
			if u != primary {
				return append(group[:0], primary, u)
			}
		}
		return append(group[:0], primary)
	case "front_and_next_in_lane":
		for _, u := range group {
			if u != primary && u.cfg.Row == primary.cfg.Row && (u.x-primary.x)*float64(1-2*a.cfg.Side) > 0 {
				return append(group[:0], primary, u)
			}
		}
		return append(group[:0], primary)
	case "nearby_enemies":
		group = selectWhere(func(u *runtimeUnit) bool { return distanceUnits(a, u) <= r.val("radius") })
	case "burning_or_current":
		if len(group) == 0 {
			return nil
		}
		anchor := group[0]
		if e.burns(anchor) == 0 {
			anchor = primary
		}
		if r.Effect == "detonate_s08" {
			return selectWhere(func(u *runtimeUnit) bool { return u.cfg.Row == anchor.cfg.Row })
		}
		sortTargets(group, func(l, r *runtimeUnit) bool { return distanceUnits(l, anchor) < distanceUnits(r, anchor) })
		if n == 0 {
			n = 1
		}
	case "densest_enemy_three":
		if len(group) == 0 {
			return nil
		}
		best, cnt := group[0], -1
		for _, u := range group {
			num := 0
			for _, v := range group {
				if distanceUnits(u, v) <= r.val("radius") {
					num++
				}
			}
			if num > cnt {
				best, cnt = u, num
			}
		}
		group = selectWhere(func(u *runtimeUnit) bool { return distanceUnits(best, u) <= r.val("radius") })
		sortTargets(group, func(l, r *runtimeUnit) bool { return distanceUnits(best, l) < distanceUnits(best, r) })
		n = 3
	case "linked_enemies":
		group = selectWhere(func(u *runtimeUnit) bool { return e.state(u).linked != nil })
	case "shielded_allies":
		group = selectWhere(func(u *runtimeUnit) bool {
			for _, v := range e.state(u).active {
				if v.source == a && v.shield > 0 {
					return true
				}
			}
			return false
		})
	default:
		return nil
	}
	return clampN(group)
}
