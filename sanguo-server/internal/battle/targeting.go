package battle

import "math"

func distance(a, b *runtimeUnit) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

// nearest 以实际二维距离、初始格和实体ID稳定地处理并列。
func (l *battleLoop) nearest(actor *runtimeUnit, eligible func(*runtimeUnit) bool) *runtimeUnit {
	var best *runtimeUnit
	var shortest float64
	for _, u := range l.units {
		if u.hp <= 0 || u.activeAt > l.tick || u.cfg.Side == actor.cfg.Side || l.fx.status(u, "S14") || !eligible(u) {
			continue
		}
		d := distance(actor, u)
		// 分身初生与主人重叠；只有二者同距时才优先挡下普通索敌。
		if best == nil || d < shortest || d == shortest && (u.decoyOwner == best || best.decoyOwner != u && earlierSlot(u, best)) {
			best = u
			shortest = d
		}
	}
	return best
}

func (l *battleLoop) skillTarget(actor *runtimeUnit) *runtimeUnit {
	return l.nearest(actor, func(u *runtimeUnit) bool { return u.decoyOwner == nil })
}

func (l *battleLoop) basicTarget(a *runtimeUnit) *runtimeUnit {
	ai := l.rules.Loop.TroopAI[a.cfg.Troop]
	if ai.InterceptCav {
		var threat *runtimeUnit
		var best float64
		for _, u := range l.units {
			if u.hp <= 0 || u.activeAt > l.tick || l.fx.status(u, "S14") {
				continue
			}
			// 骑兵威胁己方弓阵时，优先离受保护弓阵最近的一支。
			victim := l.flankVictim(a, u)
			if victim == nil {
				continue
			}
			d := distance(u, victim)
			if threat == nil || d < best || d == best && earlierSlot(u, threat) {
				threat = u
				best = d
			}
		}
		if threat != nil {
			return threat
		}
	}
	// 已接近的盾兵牵制近战，骑兵在走绕后路线时不受远处盾兵吸引。
	if a.cfg.Troop == TroopSpear || a.cfg.Troop == TroopShield {
		nearShield := l.nearest(a, func(u *runtimeUnit) bool {
			return u.cfg.Troop == TroopShield && distance(a, u) <= l.rules.Loop.TroopAI[TroopShield].InterceptRadius
		})
		if nearShield != nil {
			return nearShield
		}
	}
	if ai.FlankArcher {
		if blocker := l.nearest(a, func(u *runtimeUnit) bool {
			return u.cfg.Troop == TroopSpear && (u.cfg.Row == a.cfg.Row || math.Abs(float64(u.cfg.Row-a.cfg.Row)) == 1 && distance(a, u) <= l.rules.Loop.TroopAI[TroopSpear].Range)
		}); blocker != nil {
			return blocker
		}
		if bow := l.nearest(a, func(u *runtimeUnit) bool { return u.cfg.Troop == TroopArcher }); bow != nil {
			return bow
		}
	}
	if ai.CloseCavOverrideDistance > 0 {
		if cav := l.nearest(a, func(u *runtimeUnit) bool {
			return u.cfg.Troop == TroopCav && distance(a, u) < ai.CloseCavOverrideDistance
		}); cav != nil {
			return cav
		}
	}
	if lane := l.nearest(a, func(u *runtimeUnit) bool { return u.cfg.Row == a.cfg.Row }); lane != nil {
		return lane
	}
	return l.nearest(a, func(*runtimeUnit) bool { return true })
}

func (l *battleLoop) flankVictim(guard, cavalry *runtimeUnit) *runtimeUnit {
	if guard.cfg.Side == cavalry.cfg.Side || cavalry.cfg.Troop != TroopCav || math.Abs(float64(guard.cfg.Row-cavalry.cfg.Row)) > 1 {
		return nil
	}
	return l.nearest(cavalry, func(u *runtimeUnit) bool { return u.cfg.Troop == TroopArcher })
}

func (l *battleLoop) stepToward(u *runtimeUnit, tx, ty, travel float64) bool {
	dx, dy := tx-u.x, ty-u.y
	d := math.Hypot(dx, dy)
	if d == 0 || travel <= 0 {
		return false
	}
	factor := math.Min(1, travel/d)
	u.x += dx * factor
	u.y += dy * factor
	return true
}

func (l *battleLoop) moveAndAttack(a *runtimeUnit) {
	t := l.rules.Loop.TroopAI[a.cfg.Troop]
	t.Range += a.cfg.Modifiers["range_flat"]
	step := t.MoveSpeed / l.floatTickRate() * math.Max(0, l.fx.moveMultiplier(a)+a.cfg.Modifiers["move_speed"])
	if a.interceptSlowUntil > l.tick {
		step *= 1 - l.rules.Loop.TroopAI[TroopSpear].InterceptSlow.Ratio
	}
	if l.fx.status(a, "S03") {
		if !l.fx.canMove(a) {
			return
		}
		x, y := l.rules.Loop.origin(a.cfg.Side, a.cfg.Row, a.cfg.Col)
		if l.stepToward(a, x, y, step) {
			l.moveEvent(a, nil)
		}
		return
	}
	if !l.fx.canAct(a) {
		return
	}
	target := l.fx.redirect(a, l.basicTarget(a))
	if target == nil || target.hp <= 0 {
		return
	}
	d := distance(a, target)
	if d > t.Range {
		if !l.fx.canMove(a) {
			return
		}
		l.stepToward(a, target.x, target.y, math.Min(step, d-t.Range))
		l.moveEvent(a, target)
		if distance(a, target) > t.Range+1e-7 {
			return
		}
	}
	if l.tick < a.cooldownUntil {
		return
	}
	if t.InterceptCav && target.cfg.Troop == TroopCav && !target.intercepted && t.InterceptSlow.DurationTicks > 0 {
		target.intercepted = true
		target.interceptSlowUntil = l.tick + t.InterceptSlow.DurationTicks
	}
	a.interceptHitPending = t.InterceptCav && !a.usedInterceptHit && target.cfg.Troop == TroopCav && l.flankVictim(a, target) != nil
	if !l.fx.basic(a, target) {
		l.strike(a, target, 1, false, "", true)
	}
	spd := clamp(l.fx.stats(a)[StatSPD], 100, 2500)
	hz := math.Max(.01, 1+l.fx.haste(a)+a.cfg.Modifiers["attack_speed"])
	cd := int(math.Round(float64(t.BaseCDTicks) / (1 + (spd-120)/1400) / hz))
	cd = max(4, cd)
	if fixed := l.fx.flagValue(a, "override_attack_cd"); fixed > 0 {
		cd = max(1, int(math.Round(fixed)))
	}
	a.cooldownUntil = l.tick + cd
}

func (l *battleLoop) floatTickRate() float64 { return float64(l.rules.Loop.Field.TickRateHz) }
func (l *battleLoop) moveEvent(a, target *runtimeUnit) {
	e := ReplayEvent{Tick: l.tick, Type: "move", ActorID: a.cfg.UnitID, X: a.x, Y: a.y, RemainHP: a.hp}
	if target != nil {
		e.TargetID = target.cfg.UnitID
	}
	l.events = append(l.events, e)
}
