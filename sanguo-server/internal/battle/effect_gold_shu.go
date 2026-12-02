package battle

import (
	"slices"
)

func init() {
	for key, fn := range map[string]func(effectUse){
		"p.6201:resurrect": prepareRevive, "tactic_bonus": goldIntrinsic, "purge_damage": func(x effectUse) { x.direct(x.ratio); x.e.cleanse(x.target, x.ticks("remove"), true) },
		"skill_buff_rage": func(x effectUse) {
			x.buff("strategy", x.target, x.ticks("duration"), StatBlock{StatSkillDmgUp: x.v("bonus")})
			x.e.loop.addRage(x.target, x.v("amount"))
		},
		"weather_bonus": weatherMark, "stun_frost_immunity": func(x effectUse) {
			for _, id := range []string{"S01", "S02"} {
				x.flag("immune_"+id, x.owner, 0, 1)
			}
		},
		"dodge_counter": func(x effectUse) { x.strike(x.v("power")); x.e.loop.addRage(x.owner, x.v("amount")) },
		"seven_lances":  sevenLances, "stack_pen_crit": spearStacks, "blade_wave": func(x effectUse) { x.strike(x.v("power")) },
		"water_ignore_slow": func(x effectUse) {
			x.flag("water_ignore_slow", x.owner, 0, 1)
			x.buff("water", x.owner, 0, StatBlock{StatCritDmg: x.v("crit_dmg")})
		},
		"execute_no_revive": executeSlash, "repeat_slash": func(x effectUse) { x.strike(x.ratio * x.v("fraction")) },
		"warcry": func(x effectUse) {
			x.buff("debuff:warcry", x.target, x.ticks("duration"), StatBlock{StatDEF: -x.v("def_loss")})
		}, "low_hp_atk": lowHPAttack,
		"fear_sweep": fearSweep, "shield_blast": func(x effectUse) { x.trueDamage(float64(x.damage) * x.v("ratio")) },
		"p.6205:charge": chargeKnock, "extra_basic": func(x effectUse) {
			if x.e.loop.rng.Float64() < x.v("prob") {
				x.strike(x.v("power"))
			}
		},
		"lightning_charge": lightningCharge, "disable_block": func(x effectUse) {
			if x.target.cfg.Troop == TroopShield {
				x.flag("no_block", x.target, x.ticks("duration"), 1)
			}
		},
		"iron_chain": func(x effectUse) { x.flag("gold_chain", x.target, 0, x.v("fraction")) }, "phoenix_blast": func(x effectUse) { x.direct(x.ratio) }, "rebirth_egg": phoenixEgg, "chain_fire": goldIntrinsic,
	} {
		registerUnique(key, fn)
	}
}
func prepareRevive(x effectUse) {
	if x.target == nil || x.e.flagValue(x.target, "no_revive") > 0 {
		return
	}
	x.e.state(x.target).stored["gold_revive"] = x.v("hp")
}
func weatherMark(x effectUse) {
	switch x.e.loop.req.Weather {
	case "southeast_wind", "wind":
		x.status("S09", -1, 0, x.atk()*x.v("burn"))
	case "rain":
		x.status("S06", -1, x.ticks("paralysis"), 0)
	}
}
func sevenLances(x effectUse) {
	if x.first {
		x.e.state(x.owner).counts["gold_cast"]++
		x.buff("dodge", x.owner, x.ticks("duration"), StatBlock{StatDodgeRate: x.v("dodge")})
	}
	hits := x.ticks("hits")
	if hits > 0 {
		power := x.ratio / float64(hits)
		x.direct(power)
		x.scheduleFollowups(hits, x.ticks("gap"), x.deferred(strikeDirect, power))
	}
}
func spearStacks(x effectUse) {
	if x.primary == nil {
		return
	}
	st := x.e.state(x.owner)
	cast := st.counts["gold_cast"]
	key := "spear_mark:" + x.primary.cfg.UnitID
	if st.counts[key] == cast {
		return
	}
	st.counts[key] = cast
	n := min(st.counts["spear_stacks"]+1, x.ticks("cap"))
	st.counts["spear_stacks"] = n
	x.buff("lance_stacks", x.owner, 0, StatBlock{StatArmorPen: float64(n) * x.v("pen"), StatCritRate: float64(n) * x.v("crit")})
}
func executeSlash(x effectUse) {
	x.status("S10", -1, x.ticks("duration"), x.v("heal_block"))
	x.flag("no_revive", x.target, x.ticks("duration"), 1)
	x.direct(x.ratio)
}
func lowHPAttack(x effectUse) {
	var boost float64
	if x.e.hpFraction(x.owner) < x.v("threshold") {
		boost = x.v("bonus")
	}
	x.buff("courage", x.owner, 0, StatBlock{StatATK: boost})
}
func fearSweep(x effectUse) {
	if x.first {
		self := x
		self.target = x.owner
		self.shield(x.maxHP(x.owner)*x.v("shield"), x.ticks("duration"))
	}
	x.direct(x.ratio)
	x.status("S03", x.v("prob"), x.ticks("fear"), 0)
}
func chargeKnock(x effectUse) { x.knock(x.target, x.v("knock")) }
func lightningCharge(x effectUse) {
	if x.first {
		x.flag("override_attack_cd", x.owner, x.ticks("duration"), x.v("attack_cd"))
		x.flag("gold_hp_strike", x.owner, x.ticks("duration"), x.v("current_hp"))
	}
	x.direct(x.ratio)
}
func phoenixEgg(x effectUse) {
	if x.e.flagValue(x.owner, "no_revive") > 0 {
		return
	}
	st := x.e.state(x.owner)
	st.counts["revive_at"] = x.e.loop.tick + x.ticks("delay")
	st.stored["revive_hp"] = x.v("hp")
	x.e.cleanse(x.owner, 0, false)
	x.e.emit(x.owner, x.owner, "revive_pending", x.r.label)
}
func (e *effectRuntime) goldStrike(a, t *runtimeUnit, input *DamageInput, skill, direct bool) {
	s := e.state(a)
	delete(s.stored, "gold_bypass")
	if e.flagValue(t, "no_block") > 0 {
		input.Defender[StatBlockRate] = 0
	}
	if e.flagValue(t, "gold_frost") > 0 && e.status(t, "S02") {
		input.SkillRatio *= 1 + e.flagValue(t, "gold_frost")
	}
	if !direct {
		return
	}
	if s.counts["ambush_strikes"] > 0 {
		s.counts["ambush_strikes"]--
		input.Attacker[StatArmorPen] += s.stored["ambush_pen"]
		input.Attacker[StatCritRate] = 1 + input.Defender[StatCritRes]
	}
	if !skill {
		if e.state(a).counts["basics"] == 0 {
			if r, ok := e.goldRule(a, "charge"); ok {
				input.SkillRatio = r.val("power")
			}
			if _, ok := e.goldRule(a, "disable_block"); ok && t.cfg.Troop == TroopShield {
				input.Defender[StatBlockRate] = 0
			}
		}
		return
	}
	if r, ok := e.goldRule(a, "bypass_shield"); ok {
		s.stored["gold_bypass"] = r.val("fraction")
	}
	if r, ok := e.goldRule(a, "stack_crit_silence"); ok && s.counts["gold_final"] >= int(r.val("threshold")) {
		input.Attacker[StatCritRate] = 1 + input.Defender[StatCritRes]
	}
	if _, ok := e.goldRule(a, "execute_no_revive"); ok {
		input.CanDodge = false
		input.Attacker[StatCritRate] = 1 + input.Defender[StatCritRes]
	}
	if r, ok := e.goldRule(a, "siegehammer"); ok && (t.cfg.Troop == TroopShield || t.cfg.Modifiers["structure_gate"] != 0) {
		input.SkillRatio *= r.val("multiplier")
	}
	if _, ok := e.goldRule(a, "siegehammer"); ok {
		s.stored["hammer_shield_before"] = 0
		for _, v := range e.state(t).active {
			s.stored["hammer_shield_before"] += float64(v.shield)
		}
	}
}

func (e *effectRuntime) goldHit(a, t *runtimeUnit, loss int64, skill, blocked, dodged, direct bool) {
	if !direct || dodged {
		return
	}
	st := e.state(a)
	if skill {
		if r, ok := e.goldRule(a, "stack_crit_silence"); ok && st.counts["gold_final"] >= int(r.val("threshold")) {
			e.applyStatus(a, t, "S05", -1, int(r.val("duration")), 0, r.label)
		}
		if r, ok := e.goldRule(a, "assassin_guard"); ok && t.hp > 0 && e.hpFraction(t) < r.val("threshold") {
			key := "assassin_mark:" + t.cfg.UnitID
			c := st.counts["gold_cast"]
			if st.counts[key] != c {
				st.counts[key] = c
				e.loop.applyDamage(a, t, roundAmount(r.val("missing_hp")*(e.stats(t)[StatHP]-float64(t.hp))), r.label)
			}
		}
		if r, ok := e.goldRule(a, "siegehammer"); ok && st.stored["hammer_shield_before"] > 0 {
			shielded := slices.ContainsFunc(e.state(t).active, func(v *effectInstance) bool { return v.shield > 0 })
			if !shielded {
				e.loop.applyDamage(a, t, roundAmount(e.stats(a)[StatATK]*r.val("shock")), r.label)
			}
		}
	} else if f := e.flagValue(a, "gold_hp_strike"); f > 0 && t.hp > 0 {
		e.loop.applyDamage(a, t, roundAmount(f*float64(t.hp)), "雷骑追击")
	}
	if loss <= 0 {
		return
	}
	// Damage and its triggers can replace marks while chain damage is resolving.
	var scratch [8]*effectInstance
	marks := scratch[:0]
	for _, effect := range e.state(t).active {
		if effect.key == "gold_chain" {
			marks = append(marks, effect)
		}
	}
	for _, mark := range marks {
		if mark.source.hp <= 0 {
			continue
		}
		caster := mark.source
		fraction := mark.power
		fire, hasFire := e.goldRule(caster, "chain_fire")
		if hasFire {
			fraction += fire.val("fraction")
		}
		for _, other := range e.loop.units {
			if other == t || other.hp <= 0 {
				continue
			}
			linked := false
			for _, v := range e.state(other).active {
				if v.key == "gold_chain" && v.source == caster {
					linked = true
					break
				}
			}
			if !linked {
				continue
			}
			e.loop.applyDamage(caster, other, roundAmount(float64(loss)*fraction), "连环传导")
			if hasFire && e.loop.req.Terrain == "fire" && other.hp > 0 {
				key := "chain_explode:" + other.cfg.UnitID
				cs := e.state(caster)
				burns := min(e.burns(other), int(fire.val("cap")))
				if burns > 0 && cs.cooldowns[key] <= e.loop.tick {
					cs.cooldowns[key] = e.loop.tick + int(fire.val("cd"))
					e.removeEffects(e.state(other), func(v *effectInstance) bool { return v.statusID == "S08" })
					e.loop.applyDamage(caster, other, roundAmount(e.stats(caster)[StatATK]*fire.val("per_stack")*float64(burns)), fire.label)
				}
			}
		}
	}
}
