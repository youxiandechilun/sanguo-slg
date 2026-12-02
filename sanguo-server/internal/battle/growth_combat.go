package battle

import "math"

// 这些条件量已由服务端养成快照烘焙；阵营、兵种和血线在本次打击时才确定。
func (l *battleLoop) growthStrike(a, t *runtimeUnit, in *DamageInput, skill, direct bool) {
	m := a.cfg.Modifiers
	boost := 1.
	if t.cfg.Troop == TroopCav {
		boost += m["vs_cav_damage"]
		if total := m["versus_cav_bonus_total"]; a.cfg.Troop == TroopSpear && total > 0 {
			base := l.rules.Loop.Resolve.counterMultiplier(a.cfg.Troop, t.cfg.Troop)
			boost *= math.Max(base, 1+total) / base
		}
	}
	if t.cfg.Troop == TroopShield {
		in.Attacker[StatArmorPen] += m["vs_shield_ArmorPen"]
	}
	if direct && !a.landedDirectHit {
		boost += m["first_hit"]
	}
	if direct && !skill && !a.landedBasicHit {
		boost += m["first_charge"]
		if a.cfg.Troop == TroopCav {
			boost += m["cav_charge"]
		}
	}
	if direct && !skill && a.interceptHitPending && t.cfg.Troop == TroopCav {
		boost += m["spear_intercept"]
	}
	if direct && skill && a.castCount == 1 && m["first_ult_pen"] > 0 && l.commander(a.cfg.Side) == a {
		in.Attacker[StatArmorPen] += m["first_ult_pen"]
	}
	if float64(t.hp) < .30*in.Defender[StatHP] {
		boost += m["damage_vs_below_30pct_hp"]
	}
	if l.fx.status(t, "S03") {
		boost += m["damage_vs_retreating"]
	}
	if a.cfg.Troop == TroopArcher && l.forest() {
		boost += m["forest_ranged_damage"]
	}
	if !skill {
		boost *= 1 - clamp(t.cfg.Modifiers["physical_damage_down"], 0, 1)
	}
	in.BlockReductionOverride = t.cfg.Modifiers["block_reduction_override"]
	in.SkillRatio *= boost
}

func (l *battleLoop) nobilityBonus(a, t *runtimeUnit) float64 {
	mode := canonicalScene(l.req.SceneType)
	if mode != "sandtable" && mode != "imperial" && mode != "arena" && mode != "sheji" {
		return 0
	}
	bands := math.Max(0, a.cfg.Modifiers["nobility_pvp_band"]-t.cfg.Modifiers["nobility_pvp_band"])
	n := l.rules.Loop.Nobility
	return math.Min(n.MaxBP, bands*n.PerBandBP) / 10000
}

func (l *battleLoop) growthAfterHit(a, t *runtimeUnit, loss int64, skill, direct bool) {
	if !direct {
		return
	}
	a.landedDirectHit = true
	if !skill {
		a.landedBasicHit = true
		if a.interceptHitPending && t.cfg.Troop == TroopCav {
			a.interceptHitPending = false
			a.usedInterceptHit = true
		}
	}
	if r := t.cfg.Modifiers["reflect_damage"]; r > 0 && loss > 0 && a.hp > 0 {
		l.applyDamage(t, a, roundAmount(float64(loss)*r), "陷阵营·反伤")
	}
	if !skill && a.hp > 0 && t.hp > 0 {
		// 名驹连击与连弩是不同来源，额外命中不递归制造额外普攻或普攻怒气。
		for _, source := range []struct{ key, label string }{{"double_shot_chance", "元戎连弩·连射"}, {"follow_up_chance", "名驹·连击"}} {
			p := clamp(a.cfg.Modifiers[source.key], 0, 1)
			if p > 0 && t.hp > 0 && (p == 1 || l.rng.Float64() < p) {
				l.effectStrike(a, t, 1, false, source.label)
			}
		}
	}
}

func (e *effectRuntime) growthLethalShield(t *runtimeUnit, damage int64) int64 {
	if t.hp <= 0 || damage < t.hp {
		return damage
	}
	state := e.state(t)
	for _, key := range []string{"once_lethal_shield_hp", "lethal_shield_hp"} {
		ratio := t.cfg.Modifiers[key]
		if ratio <= 0 || state.counts[key] != 0 {
			continue
		}
		state.counts[key] = 1
		shield := roundAmount(e.stats(t)[StatHP] * ratio)
		if shield > damage {
			e.put(t, &effectInstance{key: key, source: t, until: e.loop.rules.Loop.Field.TimeoutTicks + 1, shield: shield - damage, label: "致命护盾"})
		}
		damage = max(int64(0), damage-shield)
		if damage < t.hp {
			break
		}
	}
	return damage
}

func (l *battleLoop) growthFirstLowHeal(target *runtimeUnit, loss int64) {
	side := target.cfg.Side
	if loss <= 0 || target.decoyOwner != nil || l.lowHealUsed[side] {
		return
	}
	maxHP := l.fx.stats(target)[StatHP]
	if maxHP <= 0 || float64(target.hp) >= .35*maxHP || float64(target.hp)+float64(loss) < .35*maxHP {
		return
	}
	var weakest *runtimeUnit
	var carrier *runtimeUnit
	var rate, minimum float64
	for _, u := range l.units {
		if u.cfg.Side != side || u.decoyOwner != nil {
			continue
		}
		if u.cfg.Modifiers["heal_low"] > rate {
			rate = u.cfg.Modifiers["heal_low"]
			carrier = u
		}
		if u.hp <= 0 {
			continue
		}
		ratio := float64(u.hp) / math.Max(1, l.fx.stats(u)[StatHP])
		if weakest == nil || ratio < minimum || (ratio == minimum && earlierSlot(u, weakest)) {
			weakest = u
			minimum = ratio
		}
	}
	if carrier != nil && weakest != nil {
		l.lowHealUsed[side] = true
		l.fx.heal(carrier, weakest, roundAmount(l.fx.stats(weakest)[StatHP]*rate), "军师·危阵施援")
	}
}
