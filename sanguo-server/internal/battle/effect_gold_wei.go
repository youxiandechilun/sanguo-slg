package battle

import (
	"math"
	"strings"
)

func init() {
	for key, fn := range map[string]func(effectUse){
		"stat_steal": stealStats, "p.6101:rage_restore": func(x effectUse) { x.e.loop.addRage(x.target, x.v("amount")) },
		"shield_and_siphon": caoShield, "shield_aura": func(x effectUse) { grantShieldAura(x) },
		"stack_final": stackFinal, "bypass_shield": goldIntrinsic, "drain_dot": drainSoul, "stack_crit_silence": goldIntrinsic,
		"death_freeze": deathFreeze, "ice_storm": iceStorm, "frost_vulnerability": func(x effectUse) { x.flag("gold_frost", x.target, x.ticks("duration"), x.v("bonus")) },
		"p.6104:reflect": func(x effectUse) { x.trueDamage(float64(x.damage) * x.v("fraction")) },
		"loss_tiers":     lossTiers, "smash_taunt": smashTaunt, "w.6104:counterattack": func(x effectUse) { x.strike(x.v("power")) },
		"ambush_charges": ambushCharges, "assassinate": assassinate, "assassin_guard": assassinGuard,
		"fear_knock_immune": func(x effectUse) { x.flag("immune_S03", x.owner, 0, 1); x.flag("knock_immune", x.owner, 0, 1) },
		"armor_shatter": func(x effectUse) {
			x.direct(x.ratio)
			x.buff("sunder", x.target, x.ticks("armor_time"), StatBlock{StatDEF: -x.v("def_loss")})
			x.status("S01", -1, x.ticks("stun"), 0)
		},
		"siegehammer": goldIntrinsic,
	} {
		registerUnique(key, fn)
	}
}

// Some rules change a particular hit before its damage, shields or critical roll.
// Their execution is in goldStrike/goldHit, not a second post-hit modification.
func goldIntrinsic(effectUse) {}
func (e *effectRuntime) goldRule(u *runtimeUnit, effect string) (equippedRule, bool) {
	for _, r := range e.state(u).rules {
		if r.Effect == effect {
			return r, true
		}
	}
	return equippedRule{}, false
}
func stealStats(x effectUse) {
	e, a, t := x.e, x.owner, x.target
	var scratch [targetScratchSize]*runtimeUnit
	friends := e.groupInto(scratch[:0], a, true, false)
	if len(friends) == 0 {
		return
	}
	for _, stat := range []StatIndex{StatATK, StatDEF} {
		removed := e.stats(t)[stat] * x.v("fraction")
		var down StatBlock
		down[stat] = -removed / math.Max(1, t.cfg.Stats[stat])
		tag := "gold_steal_" + t.cfg.UnitID + string(rune('A'+stat))
		x.buff(tag, t, x.ticks("duration"), down)
		for _, f := range friends {
			var up StatBlock
			up[stat] = removed / (float64(len(friends)) * math.Max(1, f.cfg.Stats[stat]))
			x.buff(tag, f, x.ticks("duration"), up)
		}
	}
}
func caoShield(x effectUse) {
	d := x.ticks("duration")
	x.shield(x.maxHP(x.owner)*x.v("shield"), d)
	x.buff("siphon", x.target, d, StatBlock{StatLifeSteal: x.v("lifesteal")})
	if r, ok := x.e.goldRule(x.owner, "shield_aura"); ok {
	y := x
		y.r = r
		grantShieldAura(y)
	}
}
func grantShieldAura(x effectUse) {
	x.buff("protected", x.target, 0, StatBlock{StatFinalDmgUp: x.v("bonus")})
	x.flag("gold_shield_cc", x.target, 0, x.v("charges"))
}
func stackFinal(x effectUse) {
	st := x.e.state(x.owner)
	n := min(st.counts["gold_final"]+1, x.ticks("cap"))
	st.counts["gold_final"] = n
	x.buff("layers", x.owner, 0, StatBlock{StatFinalDmgUp: float64(n) * x.v("dmg"), StatFinalDmgDown: float64(n) * x.v("res")})
}
func drainSoul(x effectUse) {
	x.direct(x.ratio)
	if x.target.hp <= 0 {
		return
	}
	x.e.loop.addRage(x.target, -x.v("rage_loss"))
	period := x.ticks("period")
	x.e.put(x.target, &effectInstance{key: "debuff:soul", source: x.owner, label: x.r.label, period: period, next: x.e.loop.tick + period, until: x.e.expiry(x.ticks("duration")), power: x.atk() * x.v("power")})
}
func deathFreeze(x effectUse) {
	x.status("S02", -1, x.ticks("duration"), 0)
	if !x.first {
		return
	}
	var best *runtimeUnit
	var scratch [targetScratchSize]*runtimeUnit
	for _, f := range x.e.groupInto(scratch[:0], x.owner, true, false) {
		if best == nil || x.e.stats(f)[StatATK] > x.e.stats(best)[StatATK] {
			best = f
		}
	}
	if best != nil {
		x.e.loop.addRage(best, x.v("fill"))
	}
}
func iceStorm(x effectUse) {
	x.direct(x.ratio)
	p := x.v("prob")
	w, weapon := x.e.goldRule(x.owner, "frost_vulnerability")
	if weapon && (x.e.loop.req.Terrain == "flood" || x.e.loop.req.Terrain == "water") {
		p *= w.val("water_prob_multiplier")
	}
	if x.status("S02", p, x.ticks("freeze"), 0) && weapon {
		x.flag("gold_frost", x.target, x.ticks("freeze"), w.val("bonus"))
	}
	x.flag("attack_speed", x.target, x.ticks("duration"), -x.v("slow"))
}
func lossTiers(x effectUse) {
	n := min(float64(x.ticks("cap")), math.Floor((1-x.e.hpFraction(x.owner)+1e-10)/x.v("step")))
	x.buff("injury", x.owner, 0, StatBlock{StatATK: n * x.v("atk"), StatDEF: n * x.v("def"), StatBlockRate: n * x.v("block"), StatFinalDmgUp: n * x.v("dmg")})
}
func smashTaunt(x effectUse) {
	if x.first {
		x.flag("gold_last_guard", x.owner, x.ticks("duration"), x.v("heal"))
	}
	x.direct(x.ratio)
	x.status("S11", -1, x.ticks("duration"), 0)
}
func ambushCharges(x effectUse) {
	s := x.e.state(x.owner)
	s.counts["ambush_strikes"] = x.ticks("charges")
	s.stored["ambush_pen"] = x.v("pen")
}
func assassinate(x effectUse) {
	hits := x.ticks("hits")
	if hits <= 0 {
		return
	}
	x.e.strikeSerial++
	strike := x.deferred(strikeAssassin, x.ratio/float64(hits))
	strike.refund, strike.serial = x.v("refund"), x.e.strikeSerial
	strike.assassin(x.e)
	x.scheduleFollowups(hits, x.ticks("gap"), strike)
}
func assassinGuard(x effectUse) {
	x.status("S12", -1, x.ticks("duration"), 0)
	x.e.state(x.owner).counts["gold_cast"]++
}

func (e *effectRuntime) goldBlockControl(u *runtimeUnit) bool {
	for _, v := range e.state(u).active {
		if v.key == "gold_shield_cc" && v.power > 0 && e.goldShielded(u, v.source) {
			v.power--
			return true
		}
	}
	return false
}
func (e *effectRuntime) goldShielded(u, caster *runtimeUnit) bool {
	for _, v := range e.state(u).active {
		if v.source == caster && v.key == "u.6101.shield" && v.shield > 0 {
			return true
		}
	}
	return false
}
func (e *effectRuntime) goldShieldBypass(a, t *runtimeUnit, damage int64) int64 {
	if a == nil {
		return 0
	}
	s := e.state(a)
	f := s.stored["gold_bypass"]
	delete(s.stored, "gold_bypass")
	return roundAmount(float64(damage) * clamp(f, 0, 1))
}
func (e *effectRuntime) goldPreventLethal(t *runtimeUnit, damage int64) (int64, bool) {
	if t.hp > damage {
		return 0, false
	}
	for _, v := range e.state(t).active {
		if v.key == "gold_last_guard" && v.power > 0 {
			e.state(t).stored["gold_last_heal"] = v.power
			v.power = 0
			return max(int64(0), t.hp-1), true
		}
	}
	if fraction := e.state(t).stored["gold_revive"]; fraction > 0 {
		delete(e.state(t).stored, "gold_revive")
		if e.flagValue(t, "no_revive") == 0 {
			e.state(t).stored["gold_after_revive"] = fraction
			return t.hp, true
		}
	}
	return 0, false
}

// Apply the recovery immediately after the hit event and before any later actor can move.
func (e *effectRuntime) goldAfterDamage(t *runtimeUnit) {
	st := e.state(t)
	if fraction := st.stored["gold_last_heal"]; fraction > 0 {
		delete(st.stored, "gold_last_heal")
		e.heal(t, t, roundAmount(e.stats(t)[StatHP]*fraction), "虎卫回生")
	}
	if fraction := st.stored["gold_after_revive"]; fraction > 0 {
		delete(st.stored, "gold_after_revive")
		t.hp = max(int64(1), roundAmount(e.stats(t)[StatHP]*fraction))
		e.emit(t, t, "revive", "七星续命")
	}
}

func (e *effectRuntime) goldStep() {
	for _, u := range e.loop.units {
		st := e.state(u)
		e.removeEffects(st, func(v *effectInstance) bool {
			if v.key == "gold_shield_cc" || v.key == "w.6101.protected" {
				return !e.goldShielded(u, v.source)
			}
			if v.key == "gold_frost" {
				return !e.status(u, "S02")
			}
			if donorID, ok := strings.CutPrefix(v.key, "p.6101.gold_steal_"); ok && len(donorID) > 1 {
				if v.source.hp <= 0 {
					return true
				}
				donorID = donorID[:len(donorID)-1]
				for _, donor := range e.loop.units {
					if donor.cfg.UnitID == donorID {
						return donor.hp <= 0
					}
				}
			}
			return false
		})
		if u.hp > 0 {
			for _, r := range st.rules {
				if r.Effect == "loss_tiers" || r.Effect == "low_hp_atk" {
					x := effectUse{e: e, r: r, owner: u, target: u}
					if r.Effect == "loss_tiers" {
						lossTiers(x)
					} else {
						lowHPAttack(x)
					}
				}
			}
		}
	}
}
