package pve

import (
	"maps"
	"math"

	"sanguo-server/internal/battle"
)

func (m *BaguaMode) attackers(team Team, s mazeProgress, explicit bool) ([]battle.SquadUnit, error) {
	units := make([]battle.SquadUnit, 0, len(team.Units))
	seen := make(map[int]bool, len(team.Units))
	for _, u := range team.Units {
		if u.GeneralID <= 0 || seen[u.GeneralID] {
			return nil, ErrConflict
		}
		seen[u.GeneralID] = true
		u.Carry = nil
		if h, ok := s.Health[u.GeneralID]; ok {
			if h.HP == 0 {
				if explicit {
					return nil, ErrLocked
				}
				continue
			}
			u.Carry = &battle.CarryState{HP: h.HP}
		}
		u.Modifiers = maps.Clone(u.Modifiers)
		if len(team.Conditional[u.UnitID]) > 0 {
			if u.Modifiers == nil {
				u.Modifiers = make(map[string]float64)
			}
			maps.Copy(u.Modifiers, team.Conditional[u.UnitID])
		}
		for _, id := range s.Relics {
			relic, ok := m.relics[id]
			if !ok {
				return nil, ErrConflict
			}
			applyRelic(&u, relic)
		}
		units = append(units, u)
	}
	if len(units) == 0 {
		return nil, ErrLocked
	}
	return units, nil
}

func applyRelic(u *battle.SquadUnit, r baguaRelic) {
	stats := &u.Stats
	a, b := float64(r.values[0]), float64(r.values[1])
	set := func(k string, value float64) {
		if u.Modifiers == nil {
			u.Modifiers = make(map[string]float64)
		}
		u.Modifiers[k] = value
	}
	switch r.ID {
	case "maze_fire":
		stats[battle.StatATK] *= 1 + a/100
		set("pve_maze_burn", 1)
	case "maze_shield":
		set("pve_maze_shield", a/100)
	case "maze_rage":
		stats[battle.StatRageInit] += a
	case "maze_pen":
		stats[battle.StatArmorPen] += a / 100
		stats[battle.StatFinalDmgUp] += b / 100
	case "maze_thunder":
		stats[battle.StatSkillDmgUp] += a / 100
	case "maze_crit":
		stats[battle.StatCritRate] += a / 100
		stats[battle.StatCritDmg] += b / 100
	case "maze_guard":
		stats[battle.StatBlockRate] += a / 100
		stats[battle.StatCritRes] += b / 100
	case "maze_vamp":
		stats[battle.StatLifeSteal] += a / 100
	case "maze_speed":
		stats[battle.StatSPD] += a
		stats[battle.StatDodgeRate] += b / 100
	case "maze_counter":
		set("pve_maze_counter_advantage", 1+a/100)
	case "maze_anti_cc":
		stats[battle.StatEffectRes] += a / 100
		set("pve_maze_cc_immune_sec", b)
	}
}

func mazeMaxHP(stat float64) int64 {
	if stat >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	if stat <= 0 || math.IsNaN(stat) {
		return 1
	}
	return max(1, int64(math.Round(stat)))
}

func (m *BaguaMode) carry(s *mazeProgress, o *Outcome) error {
	if len(o.Attackers) == 0 {
		return ErrConflict
	}
	if s.Health == nil {
		s.Health = make(map[int]mazeHealth)
	}
	final := make(map[string]int64, len(o.Attackers))
	for _, u := range o.Replay.FinalUnits {
		if u.Side == 0 {
			final[u.UnitID] = u.HP
		}
	}
	var heal int64
	if o.Won {
		for _, id := range s.Relics {
			if id == "maze_heal" {
				heal = int64(m.relics[id].values[0]) * 100
				break
			}
		}
	}
	for _, u := range o.Attackers {
		hp, ok := final[u.UnitID]
		if !ok || u.GeneralID <= 0 {
			return ErrConflict
		}
		maxHP := mazeMaxHP(u.Stats[battle.StatHP])
		hp = max(int64(0), min(hp, maxHP))
		if hp > 0 && heal > 0 {
			hp += multiplySpecial(maxHP-hp, heal, false)
		}
		s.Health[u.GeneralID] = mazeHealth{HP: hp, Max: maxHP}
	}
	return nil
}
