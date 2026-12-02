package battle

import (
	"math"
)

func init() {
	registerUnique("eternal_fire", func(x effectUse) {
		if x.e.state(x.owner).counts["fireburst_cast"] == 0 {
			x.wuFire(1)
		}
	})
	registerUnique("burn_bonus", func(x effectUse) { x.flag("burn_bonus", x.target, 0, x.v("bonus")) })
	registerUnique("fireburst", func(x effectUse) {
		s := x.e.state(x.owner)
		s.counts["fireburst_cast"]++
		x.direct(x.ratio)
		s.counts["fireburst_cast"]--
		if x.target.hp > 0 {
			x.wuFire(x.ticks("stacks"))
		}
	})
	registerUnique("pierce_fire_defense", func(x effectUse) {
		if x.target.cfg.StratagemID == x.ticks("stratagem") {
			x.e.state(x.owner).stored["burn_penetration"] = x.v("fraction")
		}
	})
	registerUnique("living_defense", func(x effectUse) {
		count := 0
		var scratch [targetScratchSize]*runtimeUnit
		for _, u := range x.e.groupInto(scratch[:0], x.owner, true, false) {
			if u.decoyOwner == nil {
				count++
			}
		}
		x.buff("retinue", x.target, 0, StatBlock{StatFinalDmgDown: float64(min(count, x.ticks("cap"))) * x.v("per_alive")})
	})
	registerUnique("purify_all", func(x effectUse) { x.e.cleanse(x.target, 0, false) })
	registerUnique("royal_edict", func(x effectUse) {
		x.heal(x.maxHP(x.target) * x.v("heal"))
		d := x.ticks("duration")
		x.buff("edict", x.target, d, StatBlock{StatFinalDmgUp: x.v("dmg")})
		x.status("S12", -1, d, 0)
		x.flag("immune_control", x.target, d, 1)
	})
	registerUnique("stack_army_stats", func(x effectUse) {
		s := x.e.state(x.owner)
		if x.first {
			s.counts["king_terms"]++
		}
		p := float64(s.counts["king_terms"]) * x.v("per_stack")
		x.buff("royal_stats", x.target, 0, StatBlock{StatATK: p, StatDEF: p})
	})
	registerUnique("chain_blast", func(x effectUse) {
		s := x.e.state(x.owner)
		key := "chain_blast:" + x.target.cfg.UnitID
		if s.counts[key] == x.e.loop.tick+1 {
			return
		}
		s.counts[key] = x.e.loop.tick + 1
		x.strike(x.v("burst"))
		if x.target.hp > 0 {
			x.status("S08", -1, x.ticks("duration"), x.atk()*x.v("burn"))
		}
	})
	registerUnique("burn_detonate", func(x effectUse) {
		n := min(x.e.burns(x.target), x.ticks("max_stacks"))
		x.direct(x.ratio * (1 + float64(n)*x.v("per_stack")))
		if x.e.flagValue(x.owner, "preserve_burn") == 0 {
			x.e.removeEffects(x.e.state(x.target), func(v *effectInstance) bool { return v.statusID == "S08" })
		}
	})
	registerUnique("keep_burn", func(x effectUse) { x.flag("preserve_burn", x.owner, 1, 1) })
	registerUnique("hide", func(x effectUse) { x.status("S14", -1, x.ticks("duration"), 0) })
	// 条件直接伤害只修正当击输入，sharedStrike 在计算防御和吸血前读取。
	registerUnique("low_hp_bonus", func(x effectUse) { x.e.state(x.owner).stored["hit_low_hp_bonus"] = x.v("bonus") })
	registerUnique("p.6304:supply_damage", func(x effectUse) { x.flag("outgoing", x.owner, 0, x.v("mul")-1) })
	registerUnique("shadow_slash", func(x effectUse) {
		a, t := x.owner, x.target
		a.x = clamp(t.x-float64(1-2*a.cfg.Side)*50, 0, 1200)
		a.y = t.y
		s := x.e.state(a)
		s.counts["ignore_shields"]++
		x.direct(x.ratio)
		s.counts["ignore_shields"]--
		if t.hp == 0 {
			x.e.applyStatus(a, a, "S14", -1, x.ticks("hide"), 0, x.r.label)
		}
	})
	registerUnique("raise_threshold", func(x effectUse) { x.flag("execute_threshold", x.owner, 0, x.v("threshold")) })
	registerUnique("lifesteal", func(x effectUse) { x.buff("lifesteal", x.target, 0, StatBlock{StatLifeSteal: x.v("bonus")}) })
	registerUnique("hp_haste", func(x effectUse) {
		frac := x.e.hpFraction(x.owner)
		step := math.Floor((1 - frac + 1e-10) / x.v("step"))
		x.flag("attack_speed", x.owner, 0, step*x.v("haste"))
		s := x.e.state(x.owner)
		if x.damage > 0 && s.cooldowns["wu_bati"] <= x.e.loop.tick && x.e.loop.rng.Float64() < x.v("prob") {
			x.status("S12", -1, x.ticks("duration"), 0)
			s.cooldowns["wu_bati"] = x.e.loop.tick + x.ticks("cd")
		}
	})
	registerUnique("rush_recover", func(x effectUse) {
		v := float64(x.direct(x.ratio)) * x.v("conversion") * .5
		if x.target.hp > 0 && !x.e.status(x.target, "S12") {
			x.status("S01", -1, x.ticks("air"), 0)
		}
		x.e.heal(x.owner, x.owner, int64(v), x.r.label)
	y := x
		y.target = y.owner
		y.shield(v, y.ticks("shield_duration"))
	})
	registerUnique("overheal_shield", func(x effectUse) {
		s := x.e.state(x.owner)
		size := float64(x.damage) * x.v("ratio")
		for _, v := range s.active {
			if v.key == x.r.profile+".shield" && v.source == x.owner {
				size += float64(v.shield)
				break
			}
		}
		x.shield(size, 0)
	})
	registerUnique("raid_back", func(x effectUse) {
		var scratch [targetScratchSize]*runtimeUnit
		g := x.e.targetsInto(scratch[:0], x.owner, nil, equippedRule{abilityRule: abilityRule{Target: "enemy_rear"}})
		if len(g) > 0 {
			x.owner.x = clamp(g[0].x-float64(1-2*x.owner.cfg.Side)*x.v("offset"), 0, 1200)
			x.owner.y = g[0].y
		}
		x.buff("raid_crit", x.owner, x.ticks("duration"), StatBlock{StatCritRate: x.v("crit")})
		if x.e.loop.req.Terrain == "flood" || x.e.loop.req.Terrain == "water" {
			x.flag("flood_march_immunity", x.owner, 0, 1)
		}
	})
	registerUnique("raid_steal", func(x effectUse) {
		req := x.e.loop.req
		if req.Terrain == "flood" || req.Terrain == "water" || req.Weather == "night" || req.AmbushSide != nil && *req.AmbushSide == x.owner.cfg.Side {
			x.steal(x.v("rage"))
		}
	})
	registerUnique("rapid_slash", func(x effectUse) {
		hits := x.ticks("hits")
		if hits <= 0 {
			return
		}
		strike := x.deferred(strikeRapidSlash, x.ratio/float64(hits))
		strike.ticks, strike.origin = x.ticks("duration"), x.r.profile
		strike.run(x.e)
		x.scheduleFollowups(hits, x.ticks("gap"), strike)
	})
	registerUnique("bleed_hp", func(x effectUse) {
		x.trueDamage(float64(x.target.hp) * x.v("current_hp") * x.e.qunPercentTaken(x.target))
	})
}
func (x *effectUse) wuFire(stacks int) {
	e := x.e
	a, t := x.owner, x.target
	var power, blast float64
	cap := 5
	for _, r := range e.state(a).rules {
		switch r.Effect {
		case "eternal_fire":
			power = r.val("power")
			cap = int(r.val("cap"))
		case "fireburst":
			blast = r.val("power")
		}
	}
	before := 0
	for _, v := range e.state(t).active {
		if v.statusID == "S09" {
			before++
		}
	}
	for i := 0; i < stacks; i++ {
		e.applyStatus(a, t, "S09", -1, 0, x.atk()*power, x.r.label)
	}
	if before < cap && before+stacks >= cap {
		s := e.state(a)
		if s.counts["wu_nova:"+t.cfg.UnitID] == 0 {
			s.counts["wu_nova:"+t.cfg.UnitID] = 1
			x.strike(blast)
		}
	}
}
func (e *effectRuntime) sharedStrike(a, t *runtimeUnit, in *DamageInput, skill, direct bool) {
	if !direct {
		return
	}
	s := e.state(a)
	req := e.loop.req
	if req.Terrain == "fire" || req.Terrain == "flood" || req.Terrain == "water" || e.loop.supplyCut(t.cfg.Side) {
		in.Attacker[StatArmorPen] += a.cfg.Modifiers["window_armor_pen"]
	}
	if e.status(t, "S06") && (req.Terrain == "flood" || req.Terrain == "water" || req.Weather == "rain") && skill {
		in.SkillRatio *= 1 + a.cfg.Modifiers["rain_lightning"]
	}
	if req.AmbushSide != nil && *req.AmbushSide == a.cfg.Side && e.state(t).counts["first_ambushed_received"] == 0 {
		in.SkillRatio *= 1 - clamp(t.cfg.Modifiers["ambush_first_hit_reduction"], 0, 1)
		e.state(t).counts["first_ambushed_received"]++
	}
	if e.flagValue(t, "no_dodge") > 0 {
		in.CanDodge = false
	}
	if s.counts["force_crit"] > 0 {
		in.Attacker[StatCritRate] = in.Defender[StatCritRes] + 1
	}
	if f := e.flagValue(a, "ambush_crit"); f > 0 && s.counts["ambush_consumed"] == 0 {
		if e.flagValue(t, "counter_ambush") > 0 {
			in.SkillRatio *= 1 - e.flagValue(t, "counter_ambush")
		} else {
			in.Attacker[StatCritRate] = in.Defender[StatCritRes] + 1
		}
		s.counts["ambush_consumed"]++
	}
	for _, r := range s.rules {
		if r.Effect == "low_hp_bonus" && e.hpFraction(t) < math.Max(r.val("threshold"), e.flagValue(a, "execute_threshold")) {
			in.SkillRatio *= 1 + r.val("bonus")
		}
		if r.Effect == "buff_pen" && !skill && t.cfg.Troop == TroopShield && s.counts["first_shield_rage"] == 0 {
			s.counts["first_shield_rage"] = 1
			e.loop.addRage(a, r.val("rage"))
		}
	}
	if a.cfg.Troop == TroopArcher {
		for _, r := range e.state(t).rules {
			if r.Effect == "reflect_ranged" && e.state(t).cooldowns["arrows_ready"] <= e.loop.tick {
				in.SkillRatio *= 1 - r.val("mitigate")
			}
		}
	}
}
