package battle

import "math"

// effectStrike 给技能程序提供相同防御、暴击、护盾与死亡路径。派生效果不会在这里再触发同类命中事件。
func (l *battleLoop) effectStrike(actor, target *runtimeUnit, ratio float64, skill bool, label string) int64 {
	return l.strike(actor, target, ratio, skill, label, false)
}

func (l *battleLoop) directEffectStrike(actor, target *runtimeUnit, ratio float64, skill bool, label string) int64 {
	return l.strike(actor, target, ratio, skill, label, true)
}

func (l *battleLoop) strike(actor, target *runtimeUnit, ratio float64, skill bool, label string, direct bool) int64 {
	if actor == nil || target == nil || target.hp <= 0 || ratio <= 0 {
		return 0
	}
	a, d := l.fx.stats(actor), l.fx.stats(target)
	r := &l.rules.Loop.Resolve
	tactic := l.req.TacticBuffSide0
	if actor.cfg.Side == 1 {
		tactic = l.req.TacticBuffSide1
	}
	if tactic <= 0 {
		tactic = 1
	}
	if tactic != 1 {
		tactic = math.Max(.000001, 1+(tactic-1)*(1+math.Max(0, a[StatTacticPower])))
	}
	input := DamageInput{Attacker: a, Defender: d, AttackerTroop: actor.cfg.Troop, DefenderTroop: target.cfg.Troop, AttackerLevel: actor.cfg.Level,
		SkillRatio: ratio, IsSkill: skill, CanDodge: !skill || l.rules.Loop.Rage.UltCanDodge, TacticModifier: tactic, RollDodge: 1, RollCrit: 1, RollBlock: 1}
	if l.scenario.CarryHP && r.counterMultiplier(actor.cfg.Troop, target.cfg.Troop) == r.Counter.Advantage {
		input.CounterOverride = actor.cfg.Modifiers["pve_maze_counter_advantage"]
	}
	l.growthStrike(actor, target, &input, skill, direct)
	l.fx.sharedStrike(actor, target, &input, skill, direct)
	l.fx.goldStrike(actor, target, &input, skill, direct)
	l.fx.qunStrike(actor, target, &input, skill, direct)
	a, d = input.Attacker, input.Defender
	dodge := bound(d[StatDodgeRate]-a[StatHitRate], r.Clamps.Dodge)
	if input.CanDodge && dodge > 0 {
		input.RollDodge = l.rng.Float64()
	}
	if !input.CanDodge || input.RollDodge >= dodge {
		crit := bound(a[StatCritRate]-d[StatCritRes], r.Clamps.Crit)
		if crit >= 1 {
			input.RollCrit = 0
		} else if crit > 0 {
			input.RollCrit = l.rng.Float64()
		}
		if direct && actor.firstAmbushHit {
			actor.firstAmbushHit = false
			input.RollCrit = -1
		}
		block := bound(d[StatBlockRate], r.Clamps.Block)
		if block >= 1 {
			input.RollBlock = 0
		} else if block > 0 {
			input.RollBlock = l.rng.Float64()
		}
	}
	res := resolveDamage(input, r)
	evType := "hit"
	if skill {
		evType = "skill"
	}
	e := ReplayEvent{Tick: l.tick, Type: evType, ActorID: actor.cfg.UnitID, TargetID: target.cfg.UnitID, Crit: res.Crit, Blocked: res.Blocked, Dodged: res.Dodged, SkillLabel: label}
	amount := roundAmount(float64(res.Damage) * l.fx.damageScale(actor, target) * (1 + l.nobilityBonus(actor, target)))
	before := target.hp
	var loss int64
	if res.Dodged {
		e.RemainHP = target.hp
		l.events = append(l.events, e)
	} else {
		loss = l.takeDamage(actor, target, amount, e)
		if direct && !skill {
			l.addRage(actor, l.rules.Loop.Rage.OnHit)
			if res.Crit {
				l.addRage(actor, l.rules.Loop.Rage.OnCritBonus)
			}
		}
		if loss > 0 && actor.hp > 0 && l.fx.flagValue(actor, "no_lifesteal") == 0 {
			// 过量击杀伤害和护盾吸收不产生吸血。
			heal := roundAmount(float64(loss) * bound(a[StatLifeSteal], r.Clamps.Lifesteal) * (1 + clamp(a[StatHealBonus], 0, 2)))
			if heal > 0 {
				l.fx.heal(actor, actor, heal, "吸血")
			}
		}
	}
	if direct {
		l.fx.hit(actor, target, loss, skill, res.Crit, res.Blocked, res.Dodged)
		if l.scenario.CarryHP && !skill && loss > 0 && target.hp > 0 && actor.cfg.Modifiers["pve_maze_burn"] > 0 && l.burnRatio > 0 {
			l.fx.applyStatus(actor, target, "S08", -1, l.burnTicks, l.fx.stats(actor)[StatATK]*l.burnRatio, "火攻奇门")
		}
	}
	l.fx.goldHit(actor, target, loss, skill, res.Blocked, res.Dodged, direct)
	if !res.Dodged {
		l.growthAfterHit(actor, target, loss, skill, direct)
	}
	if before > 0 && target.hp == 0 {
		l.confirmDeath(actor, target)
	}
	return loss
}

func (l *battleLoop) applyDamage(actor, target *runtimeUnit, amount int64, label string) int64 {
	if actor == nil || target == nil || target.hp <= 0 || amount <= 0 {
		return 0
	}
	loss := l.takeDamage(actor, target, amount, ReplayEvent{Tick: l.tick, Type: "tactic", ActorID: actor.cfg.UnitID, TargetID: target.cfg.UnitID, SkillLabel: label})
	if target.hp == 0 {
		l.confirmDeath(actor, target)
	}
	return loss
}

func (l *battleLoop) takeDamage(actor, target *runtimeUnit, amount int64, e ReplayEvent) int64 {
	if target.hp > 0 {
		// 复活后可以再次阵亡，同一已死亡实体的派生回调仍由 confirmDeath 去重。
		target.deathRecorded = false
	}
	afterShields := l.fx.absorb(actor, target, max(int64(0), amount))
	actual := max(int64(0), afterShields)
	if !(l.scenario.InfiniteDefender && target.cfg.Side == 1) {
		actual = min(target.hp, actual)
		target.hp -= actual
	}
	e.Damage = actual
	e.RemainHP = target.hp
	l.events = append(l.events, e)
	l.fx.goldAfterDamage(target)
	l.growthFirstLowHeal(target, actual)
	if actual > 0 && target.hp > 0 && l.tick >= target.damageRageReady {
		l.addRage(target, l.rules.Loop.Rage.OnDamaged)
		target.damageRageReady = l.tick + l.rules.Loop.Rage.DamagedCDTicks
	}
	return actual
}

func (l *battleLoop) confirmDeath(actor, target *runtimeUnit) {
	if target.deathRecorded {
		return
	}
	target.deathRecorded = true
	l.events = append(l.events, ReplayEvent{Tick: l.tick, Type: "death", ActorID: actor.cfg.UnitID, TargetID: target.cfg.UnitID})
	if target.decoyOwner != nil {
		l.fx.trigger(target.decoyOwner, "decoy_killed", actor, 0)
		return
	}
	if actor.cfg.Side != target.cfg.Side {
		l.addRage(actor, l.rules.Loop.Rage.OnKill)
	}
	l.fx.onDeath(actor, target)
}
