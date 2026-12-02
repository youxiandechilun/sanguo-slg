package battle

import (
	"math"
	"slices"
	"strconv"
)

func init() {
	handlers := map[string]func(effectUse){
		"p.6401:lockhp_burst": qunLockHP, "u.6401:glaive_wave": qunGlaive, "w.6401:fill_rage": qunFullRage,
		"p.6402:weakness": qunWeakness, "p.6402:steal_rage": func(x effectUse) { x.steal(x.v("amount")) }, "u.6402:mass_charm": qunCharm, "w.6402:friendly_fire": qunFriendlyFire,
		"p.6403:dodge_aura": qunDodge, "p.6403:spawn_decoy": qunDecoys, "u.6403:blind_swap": qunSwap, "w.6403:decoy_retaliate": qunRetaliate,
		"p.6404:chain_lightning": qunChain, "p.6404:paralysis_bonus": qunStormSnapshot, "u.6404:thunderbolts": qunThunder, "w.6404:stormbolts": qunStormWeapon,
		"p.6405:healing_basic": qunHealingBasic, "p.6405:first_lethal_guard": qunGuard, "u.6405:purify_regen": qunPurify, "w.6405:overflow_barrier": qunShield,
		"p.6406:consume": qunConsume, "u.6406:blood_mist": qunBlood, "w.6406:blood_lock": qunBloodLock}
	for key, fn := range handlers {
		registerUnique(key, fn)
	}
}
func realUnits(in []*runtimeUnit) []*runtimeUnit {
	return slices.DeleteFunc(in, func(u *runtimeUnit) bool { return u.decoyOwner != nil })
}
func qunLockHP(x effectUse) {
	a := x.owner
	maxHP := x.maxHP(a)
	threshold := maxHP * x.v("threshold")
	if float64(a.hp) <= threshold || float64(a.hp-x.damage) > threshold {
		return
	}
	st := x.e.state(a)
	x.e.removeEffects(st, func(e *effectInstance) bool {
		rule, ok := x.e.loop.rules.statuses[e.statusID]
		return ok && rule.Dispellable && (rule.Kind == "hard_cc" || rule.Kind == "soft_cc")
	})
	duration := x.ticks("duration")
	x.status("S13", -1, duration, 0)
	x.buff("burst", a, duration, StatBlock{StatCritDmg: x.v("critdmg")})
	x.flag("qun_lifesteal_floor", a, duration, x.v("lifesteal"))
	x.e.trigger(a, "own_lockhp_trigger", a, 0)
}
func qunGlaive(x effectUse) {
	s := x.e.state(x.owner)
	old := s.stored["qun_ignore"]
	s.stored["qun_ignore"] = x.v("ignore_def")
	defer func() { s.stored["qun_ignore"] = old }()
	power := x.ratio
	if x.target == x.primary {
		power += x.v("primary_extra")
	}
	x.e.loop.directEffectStrike(x.owner, x.target, power, true, x.r.label)
}
func qunFullRage(x effectUse) {
	x.e.loop.addRage(x.owner, x.v("amount"))
	if x.owner.rage >= x.e.loop.rules.Loop.Rage.Max {
		x.e.state(x.owner).counts["qun_rage_queued"] = 1
	}
}
func qunWeakness(x effectUse) { x.flag("qun_weakness", x.target, 0, x.v("bonus")) }
func (e *effectRuntime) qunStrike(a, t *runtimeUnit, in *DamageInput, skill, direct bool) {
	if ignore := e.state(a).stored["qun_ignore"]; ignore > 0 && skill {
		in.Defender[StatDEF] *= 1 - clamp(ignore, 0, 1)
	}
	if floor := e.flagValue(a, "qun_lifesteal_floor"); floor > 0 {
		in.Attacker[StatLifeSteal] = max(floor, in.Attacker[StatLifeSteal])
	}
	if e.flagValue(a, "no_lifesteal") > 0 {
		in.Attacker[StatLifeSteal] = 0
	}
	if e.state(a).counts["qun_forced_crit"] > 0 {
		in.Attacker[StatCritRate] = 2 + in.Defender[StatCritRes]
		in.CanDodge = false
	}
	if direct || e.state(a).counts["qun_forced_crit"] > 0 {
		in.SkillRatio *= 1 - clamp(e.flagValue(a, "qun_weakness"), 0, 1)
	}
}
func qunCharm(x effectUse) {
	if !x.first {
		return
	}
	var charmed *runtimeUnit
	var scratch [targetScratchSize]*runtimeUnit
	for _, t := range x.e.targetsInto(scratch[:0], x.owner, x.primary, x.r) {
		if t.hp == 0 {
			continue
		}
		x.e.loop.directEffectStrike(x.owner, t, x.ratio, true, x.r.label)
		if t.hp == 0 || !x.e.applyStatus(x.owner, t, "S04", -1, x.ticks("duration"), 0, x.r.label) {
			continue
		}
		if charmed == nil || x.e.stats(t)[StatATK] > x.e.stats(charmed)[StatATK] || x.e.stats(t)[StatATK] == x.e.stats(charmed)[StatATK] && earlierSlot(t, charmed) {
			charmed = t
		}
	}
	if charmed != nil {
		x.e.trigger(x.owner, "own_charm_success", charmed, 0)
	}
}
func qunFriendlyFire(x effectUse) {
	a := x.primary
	if a == nil || a.hp <= 0 {
		return
	}
	var scratch [targetScratchSize]*runtimeUnit
	friends := x.e.groupInto(scratch[:0], a, true, false)
	sortTargets(friends, func(left, right *runtimeUnit) bool {
		d1, d2 := distance(a, left), distance(a, right)
		if d1 == d2 {
			return earlierSlot(left, right)
		}
		return d1 < d2
	})
	for _, t := range friends {
		if t == a {
			continue
		}
		s := x.e.state(a)
		s.counts["qun_forced_crit"]++
		x.e.loop.effectStrike(a, t, x.v("power"), false, x.r.label)
		s.counts["qun_forced_crit"]--
		break
	}
}
func qunDodge(x effectUse) {
	if x.target.decoyOwner == nil {
		x.buff("living_aura", x.target, 0, StatBlock{StatDodgeRate: x.v("bonus")})
	}
}
func (e *effectRuntime) qunDeath(dead *runtimeUnit) {
	for _, s := range e.states {
		e.removeEffects(s, func(f *effectInstance) bool {
			return f.source == dead && (f.key == "qun_weakness" || f.key == "p.6403.living_aura")
		})
	}
}
func qunDecoys(x effectUse) {
	e, a := x.e, x.owner
	for _, u := range e.loop.units {
		if u.decoyOwner == a && u.hp > 0 {
			u.hp = 0
			e.emit(a, u, "despawn", "分身替换")
		}
	}
	count := e.state(a).counts["decoy_sequence"]
	for i := 0; i < x.ticks("count"); i++ {
		count++
		id := a.cfg.UnitID + "/decoy/" + strconv.Itoa(count)
		st := StatBlock{}
		st[StatHP] = max(1, math.Round(x.maxHP(a)*x.v("hp")))
		st[StatDEF] = e.stats(a)[StatDEF]
		st[StatSPD] = 100
		d := &runtimeUnit{cfg: SquadUnit{UnitID: id, Name: "幻身", Side: a.cfg.Side, Row: a.cfg.Row, Col: a.cfg.Col, Level: a.cfg.Level, Troop: a.cfg.Troop, Stats: st}, x: a.x, y: a.y, hp: roundAmount(st[StatHP]), decoyOwner: a}
		e.loop.units = append(e.loop.units, d)
		e.emit(a, d, "summon", "太清幻身")
		e.schedule(e.loop.tick+x.ticks("duration"), scheduledStrike{action: strikeDespawn, owner: a, target: d})
	}
	e.state(a).counts["decoy_sequence"] = count
}
func qunSwap(x effectUse) {
	if !x.first {
		return
	}
	var scratch [targetScratchSize]*runtimeUnit
	group := x.e.groupInto(scratch[:0], x.owner, false, true)
	for _, t := range group {
		x.e.loop.directEffectStrike(x.owner, t, x.ratio, true, x.r.label)
		if t.hp > 0 {
			x.e.applyStatus(x.owner, t, "S07", -1, x.ticks("duration"), x.v("hit_loss"), x.r.label)
		}
	}
	mobile := slices.DeleteFunc(group, func(t *runtimeUnit) bool {
		return t.decoyOwner != nil || t.hp <= 0 || !x.e.canMove(t) || x.e.flagValue(t, "knock_immune") > 0
	})
	sortTargets(mobile, func(left, right *runtimeUnit) bool {
		if left.cfg.Col != right.cfg.Col {
			return left.cfg.Col < right.cfg.Col
		}
		return earlierSlot(left, right)
	})
	if len(mobile) >= x.ticks("swap_count") && len(mobile) >= 2 {
		a, b := mobile[0], mobile[1]
		a.x, b.x = b.x, a.x
		a.y, b.y = b.y, a.y
		a.cfg.Row, b.cfg.Row = b.cfg.Row, a.cfg.Row
		a.cfg.Col, b.cfg.Col = b.cfg.Col, a.cfg.Col
		x.e.loop.moveEvent(a, b)
		x.e.loop.moveEvent(b, a)
	}
}
func qunRetaliate(x effectUse) {
	if x.target.hp > 0 {
		x.status("S01", -1, x.ticks("stun"), 0)
		x.target.rage = max(0, x.target.rage-x.v("amount"))
	}
}
func qunChain(x effectUse) {
	if !x.first {
		return
	}
	var scratch [targetScratchSize]*runtimeUnit
	g := x.e.groupInto(scratch[:0], x.owner, false, false)
	sortTargets(g, func(left, right *runtimeUnit) bool {
		d1, d2 := distance(x.primary, left), distance(x.primary, right)
		if d1 == d2 {
			return earlierSlot(left, right)
		}
		return d1 < d2
	})
	n := 1
	for _, t := range g {
		if t == x.primary {
			continue
		}
		if n >= x.ticks("count") {
			break
		}
		x.e.loop.effectStrike(x.owner, t, math.Pow(x.v("decay"), float64(n)), false, x.r.label)
		n++
	}
}
func qunStormSnapshot(x effectUse) {
	s := x.e.state(x.owner)
	n := 0
	var scratch [targetScratchSize]*runtimeUnit
	for _, t := range realUnits(x.e.groupInto(scratch[:0], x.owner, false, true)) {
		if x.e.status(t, "S06") {
			n++
		}
	}
	s.stored["qun_storm_amp"] = 1 + float64(min(n, x.ticks("cap")))*x.v("bonus")
}
func qunStormWeapon(x effectUse) {
	s := x.e.state(x.owner)
	s.counts["qun_bolts"] = x.ticks("hits")
	s.counts["qun_divisor"] = x.ticks("original_divisor")
	s.stored["qun_rain_bonus"] = x.v("rain_bonus")
}
func qunThunder(x effectUse) {
	if !x.first {
		return
	}
	e, a := x.e, x.owner
	s := e.state(a)
	hits, divisor := x.ticks("hits"), x.ticks("hits")
	if s.counts["qun_bolts"] != 0 {
		hits, divisor = s.counts["qun_bolts"], s.counts["qun_divisor"]
	}
	power := x.ratio * max(1, s.stored["qun_storm_amp"]) / float64(divisor)
	if e.loop.req.Weather == "rain" || e.loop.req.Weather == "rainstorm" || e.loop.req.Terrain == "flood" || e.loop.req.Terrain == "water" {
		power *= 1 + s.stored["qun_rain_bonus"]
	}
	if hits <= 0 {
		return
	}
	strike := x.deferred(strikeThunder, power)
	strike.target, strike.targetRule, strike.level, strike.limit = x.primary, x.r.abilityRule, x.r.level, x.r.limit
	strike.prob, strike.ticks, strike.power = x.v("prob"), x.ticks("duration"), x.v("crit_taken")
	strike.run(e)
	for i := 1; i < hits; i++ {
		strike.index = i
		e.schedule(e.loop.tick+i*x.ticks("gap"), strike)
	}
}
func qunHealingBasic(x effectUse) {
	amount := roundAmount(x.atk() * x.v("power"))
	if x.e.heal(x.owner, x.target, amount, x.r.label) > 0 {
		x.e.loop.addRage(x.owner, x.e.loop.rules.Loop.Rage.OnHit)
	}
}
func qunGuard(x effectUse) {
	t := x.target
	if t.decoyOwner != nil {
		return
	}
	s := x.e.state(t)
	if s.counts["qun_guard_used"] >= x.ticks("charges_per_ally") {
		return
	}
	s.counts["qun_guard_used"]++
	s.counts["qun_guard_pending"] = 1
	x.e.emit(x.owner, t, "guard", x.r.label)
}
func (e *effectRuntime) consumeQunGuard(t *runtimeUnit) bool {
	s := e.state(t)
	if s.counts["qun_guard_pending"] == 0 {
		return false
	}
	delete(s.counts, "qun_guard_pending")
	return true
}
func qunPurify(x effectUse) {
	if !x.first {
		return
	}
	e, a := x.e, x.owner
	s := e.state(a)
	s.counts["qun_collect_heal"]++
	s.stored["qun_overheal"] = 0
	var scratch [targetScratchSize]*runtimeUnit
	for _, t := range e.groupInto(scratch[:0], a, true, false) {
		e.heal(a, t, roundAmount(x.atk()*x.ratio), x.r.label)
		e.cleanse(t, 0, false)
		e.put(t, &effectInstance{key: "regen", source: a, label: x.r.label, next: e.loop.tick + x.ticks("period"), period: x.ticks("period"), until: e.expiry(x.ticks("duration")), power: x.maxHP(t) * x.v("regen")})
	}
	s.counts["qun_collect_heal"]--
	if extra := s.stored["qun_overheal"]; extra > 0 {
		e.trigger(a, "own_heal_overflow", a, roundAmount(extra))
	}
	delete(s.stored, "qun_overheal")
}
func qunShield(x effectUse) {
	s := x.e.state(x.owner)
	if s.counts["qun_collect_heal"] > 0 {
		if x.first {
			s.stored["qun_overheal"] += float64(x.damage)
		}
		return
	}
	var scratch [targetScratchSize]*runtimeUnit
	group := x.e.groupInto(scratch[:0], x.owner, true, false)
	if len(group) == 0 || x.target.decoyOwner != nil {
		return
	}
	d := x.ticks("duration")
	x.shield(float64(x.damage)*x.v("conversion")/float64(len(group)), d)
	x.buff("barrier_resist", x.target, d, StatBlock{StatCritRes: x.v("crit_res"), StatArmorPenRes: x.v("pen_res")})
}
func qunConsume(x effectUse) {
	victim := x.primary
	if victim == nil || victim == x.owner || victim.decoyOwner != nil {
		return
	}
	s := x.e.state(x.owner)
	key := "qun_devoured/" + victim.cfg.UnitID
	if s.counts[key] != 0 {
		return
	}
	s.counts[key] = 1
	v := x.e.stats(victim)
	hp := math.Round(v[StatHP] * x.v("fraction"))
	atk := math.Round(v[StatATK] * x.v("fraction"))
	s.stored["qun_devoured_hp"] += hp
	s.stored["qun_devoured_atk"] += atk
	x.owner.hp += min(math.MaxInt64-x.owner.hp, roundAmount(hp))
	x.e.emit(x.owner, x.owner, "consume", x.r.label)
}

// Deceased squads contribute absolute values computed at death, independently of the owner's active percent auras.
func (e *effectRuntime) qunPanel(u *runtimeUnit, stats *StatBlock) {
	if u.cfg.GeneralID != 6406 {
		return
	}
	s := e.state(u)
	stats[StatHP] = min(math.Nextafter(float64(math.MaxInt64), 0), stats[StatHP]+s.stored["qun_devoured_hp"])
	stats[StatATK] = min(math.Nextafter(float64(math.MaxInt64), 0), stats[StatATK]+s.stored["qun_devoured_atk"])
}
func qunBlood(x effectUse) {
	if !x.first {
		return
	}
	var total int64
	var scratch [targetScratchSize]*runtimeUnit
	for _, t := range x.e.groupInto(scratch[:0], x.owner, false, true) {
		x.e.loop.directEffectStrike(x.owner, t, x.ratio, true, x.r.label)
		take := math.Round(float64(t.hp) * x.v("current_hp") * x.e.qunPercentTaken(t))
		if take > 0 {
			loss := x.e.loop.applyDamage(x.owner, t, roundAmount(take), x.r.label)
			total += min(math.MaxInt64-total, loss)
		}
	}
	x.e.heal(x.owner, x.owner, total, x.r.label)
}
func qunBloodLock(x effectUse) { x.flag("no_lifesteal", x.target, x.ticks("duration"), 1) }
func (e *effectRuntime) qunPercentTaken(t *runtimeUnit) float64 {
	if t == nil || t.hp <= 0 || t.cfg.GeneralID != 6406 {
		return 1
	}
	for _, r := range e.state(t).rules {
		if r.profile == "w.6406" && r.Effect == "blood_lock" {
			return 1 - clamp(r.val("resist"), 0, 1)
		}
	}
	return 1
}
