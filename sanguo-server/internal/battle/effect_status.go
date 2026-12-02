package battle

import (
	"math"
	"slices"
	"strings"
)

func (e *effectRuntime) status(u *runtimeUnit, id string) bool {
	if u == nil {
		return false
	}
	for _, v := range e.state(u).active {
		if v.statusID == id && (id != "S11" || v.source.hp > 0) {
			return true
		}
	}
	return false
}
func (e *effectRuntime) burns(u *runtimeUnit) int {
	n := 0
	for _, v := range e.state(u).active {
		if v.statusID == "S08" || v.statusID == "S09" {
			n++
		}
	}
	return n
}
func (e *effectRuntime) applyStatus(a, t *runtimeUnit, id string, prob float64, ticks int, power float64, label string) bool {
	if t == nil || e.loop.rules == nil {
		return false
	}
	def, ok := e.loop.rules.statuses[id]
	if !ok {
		return false
	}
	hard := def.Kind == "hard_cc"
	if hard && e.loop.scenario.CarryHP && float64(e.loop.tick) < t.cfg.Modifiers["pve_maze_cc_immune_sec"]*float64(e.loop.rules.Loop.Field.TickRateHz) {
		return false
	}
	if def.BlockedByArmor && e.status(t, "S12") || e.flagValue(t, "immune_"+id) > 0 || ((hard || def.Kind == "soft_cc") && e.flagValue(t, "immune_control") > 0) {
		return false
	}
	if prob >= 0 && e.loop.rng.Float64() >= clamp(prob+e.stats(a)[StatEffectHit]-e.stats(t)[StatEffectRes], e.loop.rules.bounds[0], e.loop.rules.bounds[1]) {
		return false
	}
	if hard && e.goldBlockControl(t) {
		return false
	}
	if hard && ticks > 0 {
		ticks = max(1, int(math.Round(float64(ticks)*(1+clamp(t.cfg.Modifiers["debuff_duration"], -1, 0)))))
	}
	if hard {
		for _, v := range e.state(t).active {
			if v.key == "cc_charge" && v.power >= 1 {
				v.power--
				return false
			}
		}
	}
	st := e.state(t)
	if id == "S12" {
		e.removeEffects(st, func(v *effectInstance) bool {
			if e.loop.rules.statuses[v.statusID].Kind != "hard_cc" {
				return false
			}
			e.emit(a, t, "status_end", v.statusID)
			return true
		})
	}
	newEffect := effectInstance{key: id, statusID: id, source: a, label: label, until: e.expiry(ticks), power: power}
	if id == "S07" {
		newEffect.attrs[StatHitRate] = -power
	}
	if id == "S06" {
		newEffect.attrs[StatCritRes] = -power
	}
	if id == "S08" || id == "S09" {
		newEffect.next = e.loop.tick + 10
		newEffect.period = 10
		have := 0
		first := -1
		for i, v := range st.active {
			if v.statusID == id {
				have++
				if first < 0 {
					first = i
				}
				if id == "S08" {
					v.until = newEffect.until
				}
			}
		}
		if have >= def.Limit {
			e.removeEffectAt(st, first)
		}
	} else {
		for i, v := range st.active {
			if v.statusID != id {
				continue
			}
			if def.Refresh == "max_duration" && v.until > newEffect.until {
				newEffect.until = v.until
			}
			e.removeEffectAt(st, i)
			break
		}
	}
	st.active = append(st.active, e.allocateEffect(newEffect))
	e.loop.events = append(e.loop.events, ReplayEvent{Tick: e.loop.tick, Type: "status", ActorID: a.cfg.UnitID, TargetID: t.cfg.UnitID, RemainHP: t.hp, SkillLabel: e.loop.rules.statusLabel(label, id)})
	if id == "S08" || id == "S09" {
		if e.state(a).counts["spreading"] == 0 {
			e.state(a).counts["spreading"]++
			var scratch [targetScratchSize]*runtimeUnit
			for _, u := range e.groupInto(scratch[:0], a, true, false) {
				e.trigger(u, "enemy_death_or_burn_refresh", t, 0)
			}
			e.state(a).counts["spreading"]--
		}
	}
	return true
}
func (e *effectRuntime) cleanse(u *runtimeUnit, n int, positive bool) {
	st := e.state(u)
	// A dispel selects an effect type. A single burn selection clears every S08 stack.
	selected := map[string]bool{}
	e.removeEffects(st, func(v *effectInstance) bool {
		def, ok := e.loop.rules.statuses[v.statusID]
		var removable bool
		key := v.statusID
		if ok {
			removable = def.Dispellable && ((def.Kind == "buff") == positive)
		} else {
			temporary := v.until != math.MaxInt32 || v.shield > 0
			hostile := v.source != nil && v.source.cfg.Side != u.cfg.Side || strings.HasPrefix(v.key, "debuff:") || v.key == "poison"
			removable = temporary && hostile != positive
			key = v.key
		}
		if !removable {
			return false
		}
		if selected[key] {
			return true
		}
		if n > 0 && len(selected) >= n {
			return false
		}
		selected[key] = true
		e.emit(u, u, "dispel", key)
		return true
	})
}
func (e *effectRuntime) open() {
	for _, u := range e.loop.units {
		e.state(u)
	}
	for _, u := range e.loop.units {
		if u.hp <= 0 {
			continue
		}
		e.trigger(u, "battle_start", nil, 0)
		e.unitOpeningExtras(u)
		e.trigger(u, "fire_penalty_or_burn", nil, 0)
		if e.loop.req.Terrain == "fire" {
			e.trigger(u, "fire_battle_start", nil, 0)
		}
		if e.loop.req.Terrain == "flood" || e.loop.req.Terrain == "water" {
			e.trigger(u, "water_battle_start", nil, 0)
		}
		if e.loop.supplyCut(u.cfg.Side) {
			e.trigger(u, "supply_battle_start", nil, 0)
		}
		if e.loop.req.Weather == "night" || e.loop.req.Weather == "fog" || e.loop.req.AmbushSide != nil && *e.loop.req.AmbushSide == u.cfg.Side {
			e.trigger(u, "night_fog_or_ambush", nil, 0)
		}
		if e.loop.req.AmbushSide != nil && *e.loop.req.AmbushSide != u.cfg.Side {
			e.trigger(u, "ambushed_by_forest", nil, 0)
		}
		if canonicalScene(e.loop.req.SceneType) == "sheji" && u.cfg.Side == 1 {
			e.trigger(u, "city_defense_begin", nil, 0)
		}
		if e.loop.banditEncounter() {
			e.trigger(u, "map_bandit_battle", nil, 0)
		}
		if e.loop.supplyNode() {
			e.trigger(u, "map_attack_supply_node", nil, 0)
		}
		if e.loop.req.Weather == "night" || e.loop.scenario.SupplyCutBoth || e.loop.req.SupplyCutSide != nil {
			e.trigger(u, "night_or_supply_battle", nil, 0)
		}
		e.trigger(u, "alive_count_changed", nil, 0)
	}
	e.applyTerrain()
	e.teamOpeningExtras()
}
func (e *effectRuntime) step() {
	e.recycleEffects()
	if e.loop.rules == nil {
		return
	}
	now := e.loop.tick
	waiting := e.queued[:0]
	for i := range e.queued {
		q := &e.queued[i]
		switch {
		case q.at == now:
			e.dueStrikes = append(e.dueStrikes, *q)
		case q.at > now:
			waiting = append(waiting, *q)
		}
	}
	clear(e.queued[len(waiting):])
	e.queued = waiting
	for i := range e.dueStrikes {
		q := &e.dueStrikes[i]
		q.run(e)
	}
	clear(e.dueStrikes)
	e.dueStrikes = e.dueStrikes[:0]
	for _, u := range e.loop.units {
		if u.activeAt > now {
			continue
		}
		s := e.state(u)
		if s.counts["revive_at"] > 0 && s.counts["revive_at"] == now {
			u.hp = int64(math.Max(1, e.stats(u)[StatHP]*s.stored["revive_hp"]))
			u.deathRecorded = false
			s.counts["revive_at"] = 0
			e.cleanse(u, 0, false)
			e.emit(u, u, "revive", "浴火重生")
		}
		for _, v := range s.active {
			if v.next == now {
				e.dueStatuses = append(e.dueStatuses, v)
			}
		}
		for _, v := range e.dueStatuses {
			if u.hp <= 0 || v.next != now || !slices.Contains(s.active, v) {
				continue
			}
			v.next += v.period
			dmg := v.power
			if v.statusID == "S08" || v.statusID == "S09" {
				e.state(v.source).stored["burn_penetration"] = 0
				e.trigger(v.source, "own_burn_damage", u, 0)
				pen := e.state(v.source).stored["burn_penetration"]
				dmg *= (1 + e.flagValue(v.source, "burn_bonus") + v.source.cfg.Modifiers["fire_dot_ratio"] + v.source.cfg.Modifiers["fire_damage"]) * math.Max(0, 1+u.cfg.Modifiers["fire_damage_received"]+u.cfg.Modifiers["burn_resist"])
				dmg *= 1 - clamp(e.flagValue(u, "fire_resist")*(1-pen), 0, 1)
				if e.loop.req.Terrain == "flood" || e.loop.req.Terrain == "water" {
					dmg *= 1 + float64(e.loop.rules.terrain["flood"].FireModBP)/10000
				}
			}
			if v.key == "terrain_fire" {
				dmg *= e.qunPercentTaken(u)
			}
			if v.key == "regen" {
				e.heal(v.source, u, roundAmount(dmg), v.label)
			} else {
				loss := e.loop.applyDamage(v.source, u, roundAmount(dmg), v.label)
				if v.statusID == "S08" || v.statusID == "S09" {
					e.trigger(v.source, "own_burn_tick", u, loss)
				}
				e.trigger(v.source, "own_dot_tick", u, loss)
			}
		}
		clear(e.dueStatuses)
		e.dueStatuses = e.dueStatuses[:0]
		e.removeEffects(s, func(v *effectInstance) bool {
			if v.until <= now {
				if v.statusID != "" {
					e.emit(v.source, u, "status_end", v.statusID)
				}
				return true
			}
			return false
		})
		if u.hp <= 0 {
			continue
		}
		for _, ev := range []string{"battle_tick", "periodic", "periodic_after_delay"} {
			e.trigger(u, ev, nil, 0)
		}
	}
	e.goldStep()
	e.defensePulse()
}
func (e *effectRuntime) emit(a, t *runtimeUnit, kind, label string) {
	if t == nil {
		e.loop.events = append(e.loop.events, ReplayEvent{Tick: e.loop.tick, Type: kind, ActorID: a.cfg.UnitID, SkillLabel: label})
		return
	}
	e.loop.events = append(e.loop.events, ReplayEvent{Tick: e.loop.tick, Type: kind, ActorID: a.cfg.UnitID, TargetID: t.cfg.UnitID, RemainHP: t.hp, SkillLabel: label})
}
func (e *effectRuntime) sidePower(side int) float64 {
	out := 0.
	for _, u := range e.loop.units {
		if u.cfg.Side == side && u.hp > 0 {
			p := e.stats(u)[StatTacticPower]
			for _, r := range e.state(u).rules {
				if r.Effect == "tactic_bonus" || r.Effect == "tactic_power" && e.loop.req.Terrain == "fire" {
					p += r.val("bonus")
				}
			}
			out = math.Max(out, p)
		}
	}
	return 1 + out
}
func (e *effectRuntime) applyTerrain() {
	if e.loop.rules == nil || len(e.loop.rules.terrain) == 0 {
		return
	}
	for _, u := range e.loop.units {
		side := 1 - u.cfg.Side
		strength := e.sidePower(side) * (1 - clamp(u.cfg.Modifiers["TacticRes"], 0, 1))
		field := e.loop.req.Terrain
		if field == "water" {
			field = "flood"
		}
		if field == "fire" || field == "flood" {
			t := e.loop.rules.terrain[field]
			x := effectUse{e: e, owner: u, target: u, r: equippedRule{label: field, profile: field}}
			resist := 0.0
			if field == "fire" {
				resist = e.flagValue(u, "fire_resist")
			}
			if field == "flood" && e.flagValue(u, "flood_immunity") > 0 {
				resist = 1
			}
			mul := strength * (1 + e.sideModifier(side, field+"_power")) * (1 - clamp(resist, 0, 1)) / 10000
			x.buff("terrain", u, 0, StatBlock{StatDEF: float64(t.DefBP) * mul, StatATK: float64(t.AtkBP) * mul})
			x.flag("attack_speed", u, 0, float64(t.SpeedBP)*mul*(1-clamp(u.cfg.Modifiers["flood_attack_speed_penalty_reduction"], 0, 1)))
			if field == "flood" && e.flagValue(u, "flood_march_immunity") == 0 && e.flagValue(u, "water_ignore_slow") == 0 {
				x.flag("move_speed", u, 0, float64(t.MarchBP)*mul)
			}
			if field == "fire" {
				e.put(u, &effectInstance{key: "terrain_fire", source: u, period: 10, next: 10, power: e.stats(u)[StatHP] * float64(t.FireBPS) * mul, until: e.expiry(0), label: "火攻"})
			}
		}
		if e.loop.supplyCut(u.cfg.Side) {
			t := e.loop.rules.terrain["cut_supply"]
			m := strength * (1 + e.sideModifier(side, "supply_power")) * (1 - clamp(e.flagValue(u, "supply_resist"), 0, 1)) * (1 + clamp(u.cfg.Modifiers["supply_penalty_ratio"], -1, 0)) / 10000
			x := effectUse{e: e, owner: u, r: equippedRule{profile: "supply"}}
			x.buff("terrain", u, 0, StatBlock{StatDEF: float64(t.DefBP) * m, StatATK: float64(t.AtkBP) * m, StatArmorPenRes: u.cfg.Stats[StatArmorPenRes] * float64(t.PenResBP) * m, StatFinalDmgDown: float64(t.FinalBP) * m})
			x.flag("attack_speed", u, 0, float64(t.SpeedBP)*m)
		}
		if p := e.loop.req.AmbushSide; p != nil {
			t := e.loop.rules.terrain["ambush"]
			x := effectUse{e: e, owner: u, r: equippedRule{profile: "ambush"}}
			if u.cfg.Side == *p {
				if e.loop.scenario.FreshAmbush || u.cfg.Carry == nil || e.loop.req.SceneType != "sandtable" {
					e.loop.addRage(u, float64(t.AmbushRage))
				}
				x.flag("ambush_crit", u, 0, 1)
			} else {
				x.buff("panic", u, t.PanicSec*10, StatBlock{StatDEF: float64(t.PanicDefBP) * strength * (1 + e.sideModifier(side, "ambush_power")) / 10000})
			}
		}
	}
}
