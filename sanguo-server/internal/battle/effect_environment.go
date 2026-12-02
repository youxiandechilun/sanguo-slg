package battle

import "math"

func (e *effectRuntime) sideModifier(side int, key string) float64 {
	value := 0.0
	for _, u := range e.loop.units {
		if u.hp > 0 && u.cfg.Side == side && u.decoyOwner == nil {
			value = math.Max(value, u.cfg.Modifiers[key])
		}
	}
	return value
}
func (e *effectRuntime) defensePulse() {
	if e.loop.tick != 80 {
		return
	}
	for _, u := range e.loop.units {
		if u.hp <= 0 || u.cfg.Side != 1 || u.decoyOwner != nil {
			continue
		}
		if f := u.cfg.Modifiers["defender_heal"]; f > 0 {
			var scratch [targetScratchSize]*runtimeUnit
			targets := e.targetsInto(scratch[:0], u, nil, equippedRule{abilityRule: abilityRule{Target: "ally_lowest_hp"}})
			if len(targets) > 0 {
				e.heal(u, targets[0], roundAmount(f*e.stats(targets[0])[StatHP]), "军师守城救援")
			}
		}
		return
	}
}

func (e *effectRuntime) unitOpeningExtras(u *runtimeUnit) {
	m := u.cfg.Modifiers
	x := effectUse{e: e, owner: u, target: u, r: equippedRule{profile: "formation_extras", label: "编队助战"}}
	req := e.loop.req
	fromCarry := req.SceneType == "sandtable" && u.cfg.Carry != nil
	apply := func(tag string, duration int, stat StatIndex, value float64) {
		if value != 0 {
			var s StatBlock
			s[stat] = value
			x.buff(tag, u, duration, s)
		}
	}
	if req.Weather == "fog" {
		apply("fog", 0, StatDodgeRate, m["fog_DodgeRate"])
	}
	if req.Terrain == "water" || req.Terrain == "flood" {
		apply("flood_skill", 0, StatSkillDmgDown, m["flood_SkillDmgDown"])
	}
	if u.cfg.Col >= 2 {
		apply("front", 60, StatFinalDmgDown, m["front_guard"])
	} else if !fromCarry {
		e.loop.addRage(u, m["rear_rage"])
	}
	if u.cfg.Troop == TroopArcher {
		apply("aim", 0, StatHitRate, m["archer_hit"])
	}
	if u.cfg.Side == 1 && u.cfg.Troop == TroopShield {
		apply("block", 60, StatBlockRate, m["shield_block"])
	}
	if canonicalScene(req.SceneType) == "sheji" && u.cfg.Side == 1 {
		apply("city", 100, StatSkillDmgDown, m["city_guard"])
	}
	if canonicalScene(req.SceneType) == "arena" {
		apply("arena", 0, StatEffectRes, m["arena_res"])
	}
	if req.SceneType == "pve_tower" && m["tower_shield"] > 0 {
		x.shield(e.stats(u)[StatHP]*m["tower_shield"], 80)
	}
	if e.loop.banditEncounter() {
		if m["bandit_damage"] > 0 {
			x.flag("outgoing", u, 0, m["bandit_damage"])
		}
		apply("bandit_res", 0, StatFinalDmgDown, m["anti_bandit"])
	}
	if e.loop.supplyNode() && m["depot_damage"] > 0 {
		x.flag("outgoing", u, 0, m["depot_damage"])
	}
	if req.AmbushSide != nil && *req.AmbushSide != u.cfg.Side && m["when_ambushed_shield_hp"] > 0 {
		x.shield(e.stats(u)[StatHP]*m["when_ambushed_shield_hp"], 60)
	}
}

// 编队级事件只取一位出阵者的同一军师效果，避免烘焙到六名方阵后的六次回怒/偷怒。
func (e *effectRuntime) teamOpeningExtras() {
	for side := 0; side < 2; side++ {
		var self, enemy []*runtimeUnit
		for _, u := range e.loop.units {
			if u.hp <= 0 || u.decoyOwner != nil {
				continue
			}
			if u.cfg.Side == side {
				self = append(self, u)
			} else {
				enemy = append(enemy, u)
			}
		}
		if len(self) == 0 || len(enemy) == 0 {
			continue
		}
		leader := e.loop.commander(side)
		source := self[0]
		if leader != nil && leader.hp > 0 {
			source = leader
		}
		m := source.cfg.Modifiers
		if lead := e.loop.req.AmbushSide; lead != nil && *lead == side {
			if d := int(m["ambush_silence_ticks"]); d > 0 {
				for _, t := range enemy {
					e.applyStatus(source, t, "S05", -1, d, 0, "军师伏击")
				}
			}
			if v := m["ambush_rage_steal"]; v > 0 && leader != nil && leader.hp > 0 {
				strong := enemy[0]
				for _, t := range enemy[1:] {
					if e.stats(t)[StatATK] > e.stats(strong)[StatATK] {
						strong = t
					}
				}
				n := math.Min(strong.rage, v)
				strong.rage -= n
				e.loop.addRage(leader, n)
			}
		}
		if leader != nil && leader.hp > 0 && (leader.cfg.Carry == nil || e.loop.req.SceneType != "sandtable") {
			if e.loop.banditEncounter() {
				e.loop.addRage(leader, m["bandit_rage"])
			}
			if e.loop.supplyCut(1 - side) {
				e.loop.addRage(leader, m["break_rage"])
			}
		}
	}
	for _, u := range e.loop.units {
		if u.hp > 0 && e.loop.req.AmbushSide != nil && *e.loop.req.AmbushSide != u.cfg.Side {
			if n := int(u.cfg.Modifiers["self_cleanse"]); n > 0 {
				e.cleanse(u, n, false)
			}
		}
	}
}
