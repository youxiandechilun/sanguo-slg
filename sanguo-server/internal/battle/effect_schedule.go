package battle

type strikeAction uint8

const (
	strikeDirect strikeAction = iota
	strikeAssassin
	strikeRapidSlash
	strikeThunder
	strikeRecover
	strikeDespawn
)

type scheduledStrike struct {
	at            int
	action        strikeAction
	owner, target *runtimeUnit
	label, origin string
	value, refund float64
	serial        uint64
	index, ticks  int
	prob, power   float64
	targetRule    abilityRule
	level, limit  int
}

func (x *effectUse) deferred(action strikeAction, value float64) scheduledStrike {
	return scheduledStrike{action: action, owner: x.owner, target: x.target, label: x.r.label, value: value}
}

func (x *effectUse) scheduleFollowups(hits, gap int, strike scheduledStrike) {
	for i := 1; i < hits; i++ {
		x.e.schedule(x.e.loop.tick+i*gap, strike)
	}
}

func (s *scheduledStrike) run(e *effectRuntime) {
	switch s.action {
	case strikeRecover:
		amount := roundAmount(e.stats(s.target)[StatHP] * s.value)
		e.heal(s.owner, s.target, amount, s.label)
		return
	case strikeDespawn:
		if s.target.hp > 0 {
			s.target.hp = 0
			e.emit(s.owner, s.target, "despawn", "幻身消散")
		}
		return
	case strikeThunder:
		s.thunder(e)
		return
	}
	if s.owner.hp <= 0 || s.target.hp <= 0 {
		return
	}
	switch s.action {
	case strikeDirect:
		e.directStrike(s.owner, s.target, s.value, s.label)
	case strikeAssassin:
		s.assassin(e)
	case strikeRapidSlash:
		state := e.state(s.owner)
		state.counts["force_crit"]++
		e.directStrike(s.owner, s.target, s.value, s.label)
		state.counts["force_crit"]--
		if s.target.hp > 0 {
			e.applyStatus(s.owner, s.target, "S10", -1, s.ticks, 1, s.label)
			e.put(s.target, &effectInstance{key: "no_dodge", origin: s.origin, source: s.owner, until: e.expiry(s.ticks), power: 1, label: s.label})
		}
	}
}

func (s *scheduledStrike) assassin(e *effectRuntime) {
	before := s.target.hp
	e.directStrike(s.owner, s.target, s.value, s.label)
	if before <= 0 || s.target.hp != 0 || s.refund == 0 {
		return
	}
	refund := s.refund
	s.refund = 0
	for _, pending := range [][]scheduledStrike{e.queued, e.dueStrikes} {
		for i := range pending {
			if pending[i].serial == s.serial {
				pending[i].refund = 0
			}
		}
	}
	e.loop.addRage(s.owner, refund)
}

func (s *scheduledStrike) thunder(e *effectRuntime) {
	if s.owner.hp <= 0 {
		return
	}
	var scratch [targetScratchSize]*runtimeUnit
	living := e.targetsInto(scratch[:0], s.owner, s.target, equippedRule{abilityRule: s.targetRule, level: s.level, limit: s.limit})
	if len(living) == 0 {
		return
	}
	target := living[s.index%len(living)]
	e.loop.directEffectStrike(s.owner, target, s.value, true, s.label)
	if target.hp > 0 {
		e.applyStatus(s.owner, target, "S06", s.prob, s.ticks, s.power, s.label)
	}
}
