package battle

import (
	"math"
	"slices"
	"strings"
)

type effectInstance struct {
	key, statusID, label, origin string
	source                       *runtimeUnit
	until, period, next          int
	power                        float64
	attrs                        StatBlock
	shield                       int64
	freeNext                     *effectInstance
}
type unitEffects struct {
	rules     []equippedRule
	active    []*effectInstance
	counts    map[string]int
	cooldowns map[string]int
	stored    map[string]float64
	linked    *runtimeUnit
}
type effectRuntime struct {
	loop         *battleLoop
	states       map[*runtimeUnit]*unitEffects
	queued       []scheduledStrike
	dueStrikes   []scheduledStrike
	strikeSerial uint64
	dueStatuses  []*effectInstance
	freeEffect   *effectInstance
	retired      *effectInstance
	depth        int
}
type effectUse struct {
	e                      *effectRuntime
	r                      equippedRule
	owner, target, primary *runtimeUnit
	damage                 int64
	ratio                  float64
	first                  bool
}

// Profile-qualified handlers override shared effects with the same name.
var uniqueEffects = map[string]func(effectUse){}

func registerUnique(key string, fn func(effectUse)) {
	if _, ok := uniqueEffects[key]; ok {
		panic("duplicate battle effect " + key)
	}
	uniqueEffects[key] = fn
}
func newEffectRuntime(l *battleLoop) *effectRuntime {
	return &effectRuntime{loop: l, states: make(map[*runtimeUnit]*unitEffects),
		queued: make([]scheduledStrike, 0, 8), dueStrikes: make([]scheduledStrike, 0, 8), dueStatuses: make([]*effectInstance, 0, 16)}
}
func (e *effectRuntime) state(u *runtimeUnit) *unitEffects {
	s := e.states[u]
	if s == nil {
		s = &unitEffects{counts: map[string]int{}, cooldowns: map[string]int{}, stored: map[string]float64{}}
		if e.loop.rules != nil {
			s.rules = e.loop.rules.equipped(u.cfg)
		}
		e.states[u] = s
	}
	return s
}
func (x *effectUse) v(k string) float64 { return x.r.val(k) }
func (x *effectUse) ticks(k string) int { return int(x.v(k)) }
func (x *effectUse) strike(v float64) int64 {
	if x.target == nil || x.target.hp <= 0 || v <= 0 {
		return 0
	}
	return x.e.loop.effectStrike(x.owner, x.target, v, true, x.r.label)
}
func (x *effectUse) direct(v float64) int64 {
	return x.e.directStrike(x.owner, x.target, v, x.r.label)
}
func (e *effectRuntime) directStrike(owner, target *runtimeUnit, v float64, label string) int64 {
	if target == nil || target.hp <= 0 || v <= 0 {
		return 0
	}
	damage := e.loop.directEffectStrike(owner, target, v, true, label)
	if target.hp == 0 {
		e.trigger(owner, "own_ultimate_kill", target, damage)
	}
	return damage
}
func (x *effectUse) trueDamage(v float64) int64 {
	if x.target == nil || v <= 0 {
		return 0
	}
	return x.e.loop.applyDamage(x.owner, x.target, roundAmount(v), x.r.label)
}
func (x *effectUse) heal(v float64) { x.e.heal(x.owner, x.target, roundAmount(v), x.r.label) }
func (x *effectUse) shield(v float64, ticks int) {
	if v <= 0 {
		return
	}
	x.e.put(x.target, &effectInstance{key: x.r.profile + ".shield", source: x.owner, until: x.e.expiry(ticks), shield: roundAmount(v), power: v, label: x.r.label})
}
func (x *effectUse) buff(tag string, u *runtimeUnit, ticks int, attrs StatBlock) {
	x.e.put(u, &effectInstance{key: x.r.profile + "." + tag, source: x.owner, until: x.e.expiry(ticks), attrs: attrs, label: x.r.label})
}
func (x *effectUse) flag(tag string, u *runtimeUnit, ticks int, power float64) {
	x.e.put(u, &effectInstance{key: tag, origin: x.r.profile, source: x.owner, until: x.e.expiry(ticks), power: power, label: x.r.label})
}
func (x *effectUse) status(id string, prob float64, ticks int, power float64) bool {
	return x.e.applyStatus(x.owner, x.target, id, prob, ticks, power, x.r.label)
}
func (e *effectRuntime) expiry(ticks int) int {
	if ticks <= 0 {
		return math.MaxInt32
	}
	return e.loop.tick + ticks
}
func (e *effectRuntime) flagValue(u *runtimeUnit, key string) float64 {
	var sum float64
	for _, v := range e.state(u).active {
		if v.key == key {
			sum += v.power
		}
	}
	return sum
}
func (e *effectRuntime) stats(u *runtimeUnit) StatBlock {
	var add StatBlock
	for _, v := range e.state(u).active {
		for i, val := range v.attrs {
			add[i] += val
		}
	}
	s := u.cfg.Stats
	for i, val := range add {
		if i <= int(StatSPD) {
			s[i] *= math.Max(0, 1+val)
		} else {
			s[i] += val
		}
	}
	e.qunPanel(u, &s)
	e.loop.adjustScenario(u, &s)
	return s
}
func (e *effectRuntime) haste(u *runtimeUnit) float64 {
	haste := e.flagValue(u, "attack_speed")
	if e.loop.scenario.Mechanic == "flood" && u.cfg.Side == 1 && e.loop.tick < 10*e.loop.rules.Loop.Field.TickRateHz {
		haste -= .25
	}
	return haste
}
func (e *effectRuntime) moveMultiplier(u *runtimeUnit) float64 {
	return math.Max(0, 1+e.flagValue(u, "move_speed"))
}
func (e *effectRuntime) canAct(u *runtimeUnit) bool {
	return !e.status(u, "S01") && !e.status(u, "S02") && !e.status(u, "S03")
}
func (e *effectRuntime) canMove(u *runtimeUnit) bool {
	return !e.status(u, "S01") && !e.status(u, "S02")
}
func (e *effectRuntime) canCast(u *runtimeUnit) bool {
	return e.canAct(u) && !e.status(u, "S05") && !e.status(u, "S04")
}
func (e *effectRuntime) redirect(u, fallback *runtimeUnit) *runtimeUnit {
	if e.status(u, "S04") {
		var scratch [targetScratchSize]*runtimeUnit
		a := e.groupInto(scratch[:0], u, true, false)
		for i, v := range a {
			if v == u {
				a = append(a[:i], a[i+1:]...)
				break
			}
		}
		if len(a) == 0 {
			return nil
		}
		return a[e.loop.rng.Intn(len(a))]
	}
	for _, v := range e.state(u).active {
		if v.statusID == "S11" && v.source.hp > 0 {
			return v.source
		}
	}
	return fallback
}
func (e *effectRuntime) heal(a, t *runtimeUnit, amount int64, label string) int64 {
	if t == nil || t.hp <= 0 || amount <= 0 {
		return 0
	}
	if e.loop.scenario.Mechanic == "supply" && t.cfg.Side == 1 && e.loop.supply != nil && e.loop.supply.hp <= 0 {
		return 0
	}
	if label != "吸血" {
		amount = roundAmount(float64(amount) * (1 + clamp(e.stats(a)[StatHealBonus], 0, 2)))
	}
	amount = roundAmount(float64(amount) * (1 + e.flagValue(t, "receive_heal")) * (1 - clamp(e.flagValue(t, "S10"), 0, 1)))
	missing := max(int64(0), roundAmount(e.stats(t)[StatHP])-t.hp)
	actual := min(missing, amount)
	t.hp += actual
	if actual > 0 {
		e.loop.events = append(e.loop.events, ReplayEvent{Tick: e.loop.tick, Type: "heal", ActorID: a.cfg.UnitID, TargetID: t.cfg.UnitID, Heal: actual, RemainHP: t.hp, SkillLabel: label})
		e.trigger(t, "own_hp_changed", a, 0)
	}
	if left := amount - actual; left > 0 {
		e.trigger(a, "own_heal_overflow", t, left)
		e.trigger(t, "own_overheal", t, left)
	}
	return actual
}
func (e *effectRuntime) absorb(a, t *runtimeUnit, damage int64) int64 {
	if damage <= 0 {
		return 0
	}
	bypass := min(damage, max(int64(0), e.goldShieldBypass(a, t, damage)))
	if a != nil && e.state(a).counts["ignore_shields"] > 0 {
		bypass = damage
	}
	damage -= bypass
	st := e.state(t)
	var scratch [16]*effectInstance
	barriers := scratch[:0]
	for _, v := range st.active {
		if v.shield > 0 {
			barriers = append(barriers, v)
		}
	}
	slices.SortStableFunc(barriers, func(a, b *effectInstance) int { return a.until - b.until })
	for _, v := range barriers {
		n := min(damage, v.shield)
		damage -= n
		v.shield -= n
		if n > 0 {
			e.loop.events = append(e.loop.events, ReplayEvent{Tick: e.loop.tick, Type: "shield", ActorID: v.source.cfg.UnitID, TargetID: t.cfg.UnitID, Damage: n, RemainHP: t.hp, SkillLabel: v.label})
		}
		if v.shield == 0 {
			e.trigger(v.source, "own_ultimate_shield_broken", a, int64(v.power))
		}
		if damage == 0 {
			break
		}
	}
	damage += bypass
	if e.loop.scenario.InfiniteDefender && t.cfg.Side == 1 {
		return damage
	}
	damage = e.growthLethalShield(t, damage)
	if damage == 0 {
		return 0
	}
	if t.hp-damage <= int64(e.stats(t)[StatHP]*.15) {
		e.trigger(t, "before_own_hp_crossing", a, damage)
	}
	if t.hp <= damage {
		remain := max(int64(0), t.hp-1)
		if e.status(t, "S13") {
			return remain
		}
		e.trigger(t, "before_own_death", a, damage)
		if e.status(t, "S13") {
			return remain
		}
		if value, ok := e.goldPreventLethal(t, damage); ok {
			return value
		}
		for _, b := range st.active {
			if b.key == "last_stand" && b.power > 0 {
				b.power = 0
				return remain
			}
		}
		for _, u := range e.loop.units {
			if u.hp <= 0 || u.decoyOwner != nil || u.cfg.Side != t.cfg.Side {
				continue
			}
			e.trigger(u, "before_ally_death", t, damage)
			if e.consumeQunGuard(t) || e.status(t, "S13") {
				return remain
			}
			if value, ok := e.goldPreventLethal(t, damage); ok {
				return value
			}
		}
	}
	return min(damage, t.hp)
}
func (e *effectRuntime) damageScale(a, t *runtimeUnit) float64 {
	return math.Max(0, 1+e.flagValue(a, "outgoing")) * math.Max(0, 1+e.flagValue(t, "incoming"))
}
func (e *effectRuntime) pendingRevive(u *runtimeUnit) bool {
	return e.state(u).counts["revive_at"] > e.loop.tick
}
func (e *effectRuntime) onDeath(a, t *runtimeUnit) {
	e.trigger(t, "own_death", a, 0)
	for _, u := range e.loop.units {
		if u.hp > 0 {
			e.trigger(u, "any_real_squad_death", t, 0)
			if u.cfg.Side != t.cfg.Side {
				e.trigger(u, "enemy_death_or_burn_refresh", t, 0)
			}
		}
	}
	if a != nil && a != t && a.hp > 0 {
		e.trigger(a, "own_kill", t, 0)
	}
	for _, u := range e.loop.units {
		if u.hp > 0 {
			e.trigger(u, "alive_count_changed", t, 0)
		}
	}
	e.qunDeath(t)
}
func (e *effectRuntime) schedule(tick int, strike scheduledStrike) {
	strike.at = tick
	e.queued = append(e.queued, strike)
}
func (e *effectRuntime) trigger(u *runtimeUnit, event string, primary *runtimeUnit, damage int64) {
	if u == nil || e.depth >= 12 {
		return
	}
	e.depth++
	defer func() { e.depth-- }()
	for _, r := range e.state(u).rules {
		if r.Event == event {
			e.fire(u, primary, r, damage)
		}
	}
}
func (e *effectRuntime) fire(u, primary *runtimeUnit, r equippedRule, damage int64) {
	if r.Effect == "resurrect" && primary != nil && e.flagValue(primary, "no_revive") > 0 || r.Effect == "rebirth_egg" && e.flagValue(u, "no_revive") > 0 {
		return
	}
	s := e.state(u)
	q := r.triggerKey
	if s.cooldowns[q] > e.loop.tick {
		return
	}
	if r.Event == "periodic" {
		period := int(r.val("period"))
		if period == 0 || e.loop.tick == 0 || e.loop.tick%period != 0 {
			return
		}
	}
	if r.Event == "battle_tick" && e.loop.tick != int(r.val("at")) {
		return
	}
	if r.Event == "periodic_after_delay" {
		d, p := int(r.val("delay")), int(r.val("period"))
		if p <= 0 || e.loop.tick <= d || (e.loop.tick-d)%p != 0 {
			return
		}
	}
	if r.Event == "below_hp" {
		th := max(r.val("threshold"), r.val("hp_threshold"))
		if th == 0 || float64(u.hp) >= e.stats(u)[StatHP]*th {
			return
		}
	}
	if n := int(r.val("uses")); n > 0 && s.counts[q] >= n {
		return
	}
	if n := int(r.val("hits")); n > 1 && r.Event == "own_basic_hit" {
		s.counts[r.hitCountKey]++
		if s.counts[r.hitCountKey]%n != 0 {
			return
		}
	}
	var scratch [targetScratchSize]*runtimeUnit
	targets := e.targetsInto(scratch[:0], u, primary, r)
	if len(targets) == 0 {
		return
	}
	s.counts[q]++
	if cd := int(r.val("cd")); cd > 0 && r.Effect != "hp_haste" {
		s.cooldowns[q] = e.loop.tick + cd
	}
	h := e.loop.rules.heroes[u.cfg.GeneralID]
	ratio := h.UltLow + (h.UltMax-h.UltLow)*float64(max(1, u.cfg.UltLevel)-1)/14
	for i, t := range targets {
		x := effectUse{e: e, r: r, owner: u, target: t, primary: primary, damage: damage, ratio: ratio, first: i == 0}
		if r.apply != nil {
			r.apply(x)
		} else if strings.HasPrefix(r.profile, "u.") && r.Event == "ultimate_cast" {
			x.ultimate()
		} else {
			x.common()
		}
	}
}
