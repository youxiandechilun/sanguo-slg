package battle

import (
	"math"
	"strings"
)

func (e *effectRuntime) hit(a, t *runtimeUnit, dmg int64, skill, crit, blocked, dodged bool) {
	if dodged {
		e.trigger(t, "own_dodge", a, 0)
		return
	}
	if !skill && a.hp > 0 {
		e.state(a).counts["basics"]++
		if e.state(a).counts["basics"] == 1 {
			e.trigger(a, "first_basic_hit", t, dmg)
		}
		e.trigger(a, "own_basic_hit", t, dmg)
	}
	if skill {
		e.trigger(a, "own_ultimate_hit", t, dmg)
		if dmg > 0 && a.cfg.Modifiers["first_disarm"] > 0 && e.state(a).counts["advisor_disarm"] == 0 && e.loop.commander(a.cfg.Side) == a {
			var scratch [targetScratchSize]*runtimeUnit
			targets := e.targetsInto(scratch[:0], a, t, equippedRule{abilityRule: abilityRule{Target: "enemy_highest_rage"}})
			if len(targets) > 0 {
				targets[0].rage = math.Max(0, targets[0].rage-a.cfg.Modifiers["first_disarm"])
				e.loop.recordRage(targets[0])
				e.state(a).counts["advisor_disarm"]++
			}
		}
	}
	e.trigger(a, "own_attack_hit", t, dmg)
	if crit {
		e.trigger(a, "own_crit", t, dmg)
	}
	if blocked {
		e.trigger(t, "own_block", a, dmg)
		if e.status(a, "S11") {
			e.trigger(t, "own_block_while_own_taunt", a, dmg)
		}
	}
	if t.hp > 0 {
		e.trigger(t, "own_damaged", a, dmg)
		if a.cfg.Troop == TroopArcher {
			e.trigger(t, "own_damaged_by_archer", a, dmg)
		}
		e.trigger(t, "own_hp_changed", a, dmg)
		e.trigger(t, "below_hp", a, dmg)
		if e.hpFraction(t) < .5 && float64(t.hp+dmg) >= e.stats(t)[StatHP]*.5 {
			var scratch [targetScratchSize]*runtimeUnit
			for _, u := range e.groupInto(scratch[:0], t, true, false) {
				e.trigger(u, "ally_below_50pct", t, dmg)
			}
		}
		if l := e.state(t).linked; l != nil && l.hp > 0 && dmg > 0 {
			f := e.flagValue(t, "link_fraction")
			if f > 0 {
				e.loop.applyDamage(a, l, int64(float64(dmg)*f), "铁索传导")
			}
		}
		if fraction := e.flagValue(t, "reflect"); fraction > 0 && dmg > 0 {
			e.loop.applyDamage(t, a, int64(float64(dmg)*fraction), "反震")
		}
	}
}
func (e *effectRuntime) basic(a, t *runtimeUnit) bool {
	for _, r := range e.state(a).rules {
		if r.Event == "instead_of_basic" {
			e.fire(a, t, r, 0)
			return true
		}
	}
	return false
}
func (e *effectRuntime) cast(a, t *runtimeUnit) bool {
	if e.loop.rules == nil || e.loop.rules.binds[a.cfg.GeneralID].Ultimate == "" {
		return false
	}
	e.emit(a, t, "cast", e.loop.rules.heroes[a.cfg.GeneralID].UltName)
	e.trigger(a, "own_ultimate_begin", t, 0)
	e.trigger(a, "ultimate_cast", t, 0)
	e.trigger(a, "own_ultimate_end", t, 0)
	var scratch [targetScratchSize]*runtimeUnit
	for _, u := range e.groupInto(scratch[:0], a, false, true) {
		e.trigger(u, "enemy_ultimate_end", a, 0)
	}
	e.state(a).stored["arrows"] = 0
	return true
}
func (x *effectUse) atk() float64                 { return x.e.stats(x.owner)[StatATK] }
func (x *effectUse) maxHP(t *runtimeUnit) float64 { return x.e.stats(t)[StatHP] }
func (x *effectUse) knock(t *runtimeUnit, distance float64) {
	if !x.e.status(t, "S12") && x.e.flagValue(t, "knock_immune") == 0 && x.e.flagValue(t, "knockback_immune") == 0 && t.cfg.Modifiers["knockback_immune"] == 0 &&
		x.e.flagValue(t, "immune_knockback") == 0 {
		t.x = clamp(t.x+float64(1-2*x.owner.cfg.Side)*distance, 0, float64(x.e.loop.rules.Loop.Field.Width))
	}
}
func (x *effectUse) sequence(n, gap int, total float64) {
	if n < 1 {
		return
	}
	strike := x.deferred(strikeDirect, total/float64(n))
	strike.run(x.e)
	x.scheduleFollowups(n, max(1, gap), strike)
}
func (x *effectUse) ultimate() {
	e, r, a, t := x.e, x.r, x.owner, x.target
	d := x.ticks("duration")
	ratio := x.ratio
	// These actions use the same general coefficient as heals or shields, not damage.
	switch r.Effect {
	case "shield":
		x.shield(x.atk()*ratio, d)
		if def := x.v("def"); def > 0 {
			x.buff("guard", t, d, StatBlock{StatDEF: def})
		}
		return
	case "heal":
		x.heal(x.atk() * ratio)
		return
	case "cleanse_heal":
		e.cleanse(t, x.ticks("dispel"), false)
		x.heal(x.atk() * ratio)
		return
	case "haste", "heal_rage":
		if x.first {
			y := *x
			var scratch [targetScratchSize]*runtimeUnit
			g := e.targetsInto(scratch[:0], a, nil, equippedRule{abilityRule: abilityRule{Target: "ally_lowest_hp"}})
			if len(g) > 0 {
				y.target = g[0]
				y.heal(x.atk() * ratio)
			}
		}
		if r.Effect == "haste" {
			x.flag("attack_speed", t, d, x.v("bonus"))
		} else {
			e.loop.addRage(t, x.v("amount"))
		}
		return
	case "reflect_guard":
		x.shield(x.atk()*ratio, d)
		x.flag("reflect", t, d, x.v("reflect"))
		return
	case "last_stand":
		x.shield(x.atk()*ratio, d)
		x.flag("last_stand", t, d, 1)
		return
	case "multihit", "double_arrow":
		x.sequence(x.ticks("hits"), x.ticks("gap"), ratio)
		return
	case "rush":
		a.x = clamp(t.x-float64(1-2*a.cfg.Side)*x.v("offset"), 0, 1200)
		a.y = t.y
	case "pierce":
		if !x.first {
			ratio *= x.v("secondary")
		}
	case "execute":
		if e.hpFraction(t) < x.v("threshold") {
			ratio *= 1 + x.v("bonus")
		}
	case "duel":
		x.buff("cast_pen", a, 1, StatBlock{StatArmorPen: x.v("pen")})
	}
	damage := x.direct(ratio)
	switch r.Effect {
	case "bash":
		x.knock(t, x.v("distance"))
	case "burn_attack", "spread_fire":
		x.status("S08", -1, d, x.atk()*x.v("power"))
	case "weaken":
		x.buff("atkdown", t, d, StatBlock{StatATK: -x.v("atk_down")})
	case "break_def":
		x.buff("defdown", t, d, StatBlock{StatDEF: -x.v("def_down")})
	case "stun":
		x.status("S01", x.v("prob"), d, 0)
	case "freeze":
		x.status("S02", x.v("prob"), d, 0)
	case "fear":
		x.status("S03", x.v("prob"), d, 0)
	case "charm":
		x.status("S04", x.v("prob"), d, 0)
	case "silence":
		x.status("S05", x.v("prob"), d, 0)
	case "paralyze":
		x.status("S06", x.v("prob"), d, x.v("crit_taken"))
	case "blind":
		x.status("S07", x.v("prob"), d, x.v("hit_loss"))
	case "taunt":
		x.status("S11", x.v("prob"), d, 0)
	case "poison":
		x.dot("poison", x.atk()*x.v("power"), d, x.ticks("period"))
	case "detonate_s08":
		layers := 0
		s := e.state(t)
		for i := len(s.active) - 1; i >= 0; i-- {
			if s.active[i].statusID == "S08" {
				layers++
				e.removeEffectAt(s, i)
			}
		}
		x.trueDamage(math.Min(float64(layers)*x.v("per_stack")*x.maxHP(t), x.atk()*x.v("cap_atk")))
	case "lifedrain":
		e.heal(a, a, int64(float64(damage)*x.v("heal")), r.label)
	case "rebound":
		stored := e.state(a).stored["arrows"]
		add := math.Min(x.atk()*x.v("cap_atk"), stored) / float64(max(1, x.ticks("count")))
		x.trueDamage(add)
	case "countercut":
		if e.hpFraction(a) < x.v("threshold") {
			x.strike(ratio * x.v("follow_ratio"))
		}
	}
}
func (x *effectUse) dot(key string, power float64, duration, period int) {
	x.e.put(x.target, &effectInstance{key: key, source: x.owner, power: power, period: period, next: x.e.loop.tick + period, until: x.e.expiry(duration), label: x.r.label})
}
func (x *effectUse) steal(v float64) {
	actual := math.Min(x.target.rage, v)
	x.target.rage -= actual
	x.e.loop.addRage(x.owner, actual)
}
func (x *effectUse) common() {
	e, r, a, t := x.e, x.r, x.owner, x.target
	d := x.ticks("duration")
	b := x.v("bonus")
	ev := r.Effect
	stack := func(k string, idx StatIndex) {
		s := e.state(a)
		s.counts[k] = min(s.counts[k]+1, x.ticks("cap"))
		var vals StatBlock
		vals[idx] = float64(s.counts[k]) * x.v("per_stack")
		x.buff(k, t, 0, vals)
	}
	switch ev {
	case "buff_def":
		x.buff(ev, t, d, StatBlock{StatDEF: b})
	case "buff_atk":
		x.buff(ev, t, d, StatBlock{StatATK: b})
	case "buff_dodge":
		x.buff(ev, t, d, StatBlock{StatDodgeRate: b})
	case "buff_lifesteal", "lifesteal":
		x.buff(ev, t, d, StatBlock{StatLifeSteal: b})
	case "buff_heal":
		x.flag("receive_heal", t, d, b)
	case "buff_speed", "opening_haste":
		at, mv := x.v("attack_speed"), x.v("move_speed")
		if b != 0 {
			at = b
			mv = b
		}
		x.flag("attack_speed", t, d, at)
		x.flag("move_speed", t, d, mv)
	case "buff_ranged":
		x.buff(ev, t, d, StatBlock{StatHitRate: x.v("hit"), StatCritRate: x.v("crit")})
	case "buff_offense":
		x.buff(ev, t, d, StatBlock{StatATK: x.v("atk"), StatLifeSteal: x.v("lifesteal")})
	case "stack_atk":
		stack(ev, StatATK)
	case "stack_skill_up":
		stack(ev, StatSkillDmgUp)
	case "reduce_def":
		x.buff(ev, t, d, StatBlock{StatDEF: -b})
	case "rage_restore", "initial_rage":
		if r.Event != "battle_start" || t.cfg.Carry == nil || e.loop.req.SceneType != "sandtable" {
			e.loop.addRage(t, x.v("amount"))
		}
	case "opening_strike":
		x.strike(x.v("power"))
		t.rage = math.Max(0, t.rage-x.v("rage_loss"))
	case "ordinary_burn", "kindle", "spread_s08":
		prob := -1.
		if _, ok := r.Parameters["prob"]; ok {
			prob = x.v("prob")
		}
		x.status("S08", prob, d, x.atk()*x.v("power"))
	case "shield":
		x.shield(max(x.v("shield"), x.v("hp"))*x.maxHP(a), d)
	case "heal":
		x.heal(x.v("power")*x.atk() + x.v("hp")*x.maxHP(t))
	case "water_training":
		x.buff(ev, t, 0, StatBlock{StatEffectRes: x.v("resist")})
		if e.loop.req.Terrain == "water" || e.loop.req.Terrain == "flood" {
			x.buff("water", t, 0, StatBlock{StatATK: x.v("water_atk")})
		}
	case "steal_rage":
		x.steal(x.v("amount"))
	case "prevent_death":
		x.status("S13", -1, 1, 0)
		e.schedule(e.loop.tick+1, x.deferred(strikeRecover, x.v("heal")))
	case "reflect", "splash", "reflect_ranged":
		f := max(x.v("damage"), x.v("fraction"), x.v("reflect"))
		base := float64(x.damage)
		if ev == "reflect_ranged" {
			base /= math.Max(.001, 1-x.v("mitigate"))
			e.state(a).cooldowns["arrows_ready"] = e.loop.tick + x.ticks("cd")
		}
		v := x.trueDamage(base * f)
		if ev == "reflect_ranged" {
			e.state(a).stored["arrows"] += float64(v)
		}
	case "freeze", "fear":
		id := "S02"
		if ev == "fear" {
			id = "S03"
		}
		x.status(id, x.v("prob"), d, 0)
	case "execute":
		if e.hpFraction(t) < x.v("threshold") {
			x.trueDamage(math.Min((x.maxHP(t)-float64(t.hp))*x.v("missing_hp"), x.atk()*x.v("cap_atk")) * e.qunPercentTaken(t))
		}
	case "link":
		if x.primary != nil && x.primary != t {
			e.state(x.primary).linked = t
			x.flag("link_fraction", x.primary, d, x.v("damage"))
		}
	case "buff_cc_res":
		x.buff(ev, t, 0, StatBlock{StatEffectRes: x.v("res")})
		x.flag("cc_charge", t, 0, x.v("charges"))
	case "stagger":
		x.knock(t, x.v("distance"))
		x.flag("move_speed", t, d, -x.v("slow"))
	case "weaken":
		x.buff(ev, t, d, StatBlock{StatATK: -b})
	case "extra_shot":
		if e.loop.rng.Float64() < x.v("chance") {
			x.strike(x.v("power"))
		}
	case "self_shield":
		x.shield(x.maxHP(t)*x.v("shield"), d)
		x.buff(ev, t, d, StatBlock{StatDEF: x.v("def")})
	case "control_immunity":
		x.status("S12", -1, d, 0)
		x.buff(ev, t, 0, StatBlock{StatHitRate: x.v("hit")})
	case "buff_pen":
		x.buff(ev, t, 0, StatBlock{StatArmorPen: x.v("pen")})
	case "poison":
		x.dot("poison", x.atk()*x.v("power"), d, x.ticks("period"))
	case "sacrifice":
		a.hp = max(1, a.hp-int64(float64(a.hp)*x.v("hp_cost")))
		x.flag("outgoing", a, 1, b)
	case "pen_boost":
		x.buff(ev, t, 1, StatBlock{StatArmorPen: x.v("pen")})
	case "extra_arrow", "riposte":
		x.strike(x.v("power"))
	case "inspire":
		e.loop.addRage(t, x.v("rage"))
	case "crisis_heal":
		x.heal(x.maxHP(t) * x.v("heal"))
		x.buff(ev, t, d, StatBlock{StatLifeSteal: x.v("lifesteal")})
	case "strip":
		e.cleanse(t, x.ticks("count"), true)
	case "heal_penalty":
		x.status("S10", -1, d, x.v("reduction"))
	case "pursuit":
		e.loop.addRage(t, x.v("rage"))
		x.flag("move_speed", t, d, x.v("move_speed"))
	case "cleanse":
		e.cleanse(t, x.ticks("count"), false)
		x.heal(x.v("power") * x.atk())
	case "focus":
		x.buff(ev, t, 1, StatBlock{StatEffectHit: x.v("effect_hit")})
	default:
		if strings.HasPrefix(r.profile, "s.") {
			x.scroll()
		}
	}
}
func (x *effectUse) scroll() {
	e, t := x.e, x.target
	d := x.ticks("duration")
	b := x.v("bonus")
	switch x.r.Effect {
	case "final_damage":
		x.buff("fire", t, 0, StatBlock{StatFinalDmgUp: b})
	case "water_specialist":
		x.flag("flood_immunity", t, 0, 1)
		x.buff("flood", t, 0, StatBlock{StatATK: x.v("atk"), StatCritRate: x.v("crit")})
	case "water_shield":
		x.buff("flood", t, 0, StatBlock{StatBlockRate: x.v("block"), StatFinalDmgDown: x.v("final_res")})
	case "supply_damage", "bandit_hunt", "siege_bonus":
		x.flag("outgoing", t, 0, b)
	case "mitigate_supply":
		x.flag("supply_resist", t, 0, x.v("reduction"))
	case "initial_rage_crit":
		if t.cfg.Carry == nil || e.loop.req.SceneType != "sandtable" {
			e.loop.addRage(t, x.v("amount"))
		}
		x.buff("ambush", t, d, StatBlock{StatCritRate: 100})
	case "counter_ambush":
		x.flag("counter_ambush", t, 0, x.v("reduction"))
	case "opening_haste_rage":
		if t.cfg.Carry == nil || e.loop.req.SceneType != "sandtable" {
			e.loop.addRage(t, x.v("amount"))
		}
		x.flag("attack_speed", t, 0, x.v("haste"))
	case "penetration":
		x.buff("pen", t, 0, StatBlock{StatArmorPen: b})
	case "break_def":
		x.buff("break_def", t, d, StatBlock{StatDEF: -x.v("def_loss")})
	case "desperation":
		x.shield(x.maxHP(t)*x.v("hp"), d)
		x.buff("siphon", t, d, StatBlock{StatLifeSteal: x.v("lifesteal")})
	case "cleanse_heal":
		e.cleanse(t, 0, false)
		x.heal(x.maxHP(t) * x.v("hp"))
	case "mountain":
		x.flag("immune_control", t, d, 1)
		x.flag("knock_immune", t, d, 1)
		x.buff("mountain", t, 0, StatBlock{StatCritRes: x.v("crit_res"), StatArmorPenRes: x.v("pen_res")})
	case "archery":
		x.buff("archery", t, 0, StatBlock{StatHitRate: x.v("hit"), StatCritDmg: x.v("critdmg")})
	case "kill_recover":
		x.heal(x.maxHP(t) * x.v("hp"))
		e.loop.addRage(t, x.v("amount"))
	case "hold_city":
		x.buff("resist", t, 0, StatBlock{StatFinalDmgDown: b})
	case "fire_resist":
		x.flag("fire_resist", t, 0, x.v("reduction"))
	}
}
