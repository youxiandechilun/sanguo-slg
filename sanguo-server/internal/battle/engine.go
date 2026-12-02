package battle

import (
	"math"
	"math/rand"
	"slices"
)

// CarryState 保存同一支九州部队上次交锋结束时的兵力和怒气。零兵是合法的阵亡状态。
type CarryState struct {
	HP   int64   `json:"hp"`
	Rage float64 `json:"rage"`
}

type SquadUnit struct {
	UnitID         string             `json:"unit_id"`
	GeneralID      int                `json:"general_id"`
	Name           string             `json:"name"`
	Side           int                `json:"side"`
	Row            int                `json:"row"`
	Col            int                `json:"col"`
	Level          int                `json:"level"`
	Troop          TroopType          `json:"troop"`
	SoldierCount   int                `json:"soldier_count"`
	StratagemID    int                `json:"stratagem_id"`
	PassiveLevel   int                `json:"passive_level,omitempty"`
	UltLevel       int                `json:"ult_level,omitempty"`
	StratagemLevel int                `json:"stratagem_level,omitempty"`
	WeaponRank     int                `json:"weapon_rank,omitempty"`
	IsCommander    bool               `json:"is_commander,omitempty"`
	Modifiers      map[string]float64 `json:"-"`
	Stats          StatBlock          `json:"stats"`
	Carry          *CarryState        `json:"carry,omitempty"`
}

type ReplayEvent struct {
	Tick       int     `json:"tick"`
	Type       string  `json:"type"`
	ActorID    string  `json:"actor_id"`
	TargetID   string  `json:"target_id,omitempty"`
	Damage     int64   `json:"damage,omitempty"`
	Heal       int64   `json:"heal,omitempty"`
	X          float64 `json:"x,omitempty"`
	Y          float64 `json:"y,omitempty"`
	Rage       float64 `json:"rage,omitempty"`
	Crit       bool    `json:"crit,omitempty"`
	Dodged     bool    `json:"dodged,omitempty"`
	Blocked    bool    `json:"blocked,omitempty"`
	RemainHP   int64   `json:"remain_hp"`
	SkillLabel string  `json:"skill_label,omitempty"`
}

type BattleRequest struct {
	Seed            int64       `json:"seed"`
	SceneType       string      `json:"scene_type"`
	TacticBuffSide0 float64     `json:"tactic_buff_side0"`
	TacticBuffSide1 float64     `json:"tactic_buff_side1"`
	Terrain         string      `json:"terrain,omitempty"`
	Weather         string      `json:"weather,omitempty"`
	AmbushSide      *int        `json:"ambush_side,omitempty"`
	SupplyCutSide   *int        `json:"supply_cut_side,omitempty"`
	Attackers       []SquadUnit `json:"attackers"`
	Defenders       []SquadUnit `json:"defenders"`
}

type UnitResult struct {
	UnitID string `json:"unit_id"`
	Side   int    `json:"side"`
	CarryState
}

type BattleReplay struct {
	Seed         int64         `json:"seed"`
	TickRateHz   int           `json:"tick_rate_hz"`
	WinnerSide   int           `json:"winner_side"` // -1 为九州平局
	TotalTicks   int           `json:"total_ticks"`
	ResultReason string        `json:"result_reason"`
	Events       []ReplayEvent `json:"events"`
	FinalUnits   []UnitResult  `json:"final_units"`
}

func (r BattleReplay) DefeatedEnemies(mySide int) int64 {
	var defeated int64
	for _, unit := range r.FinalUnits {
		if unit.Side != mySide && unit.HP <= 0 {
			defeated++
		}
	}
	return defeated
}

type runtimeUnit struct {
	cfg                                                SquadUnit
	hp                                                 int64
	rage, x, y                                         float64
	cooldownUntil, damageRageReady, interceptSlowUntil int
	intercepted                                        bool
	deathRecorded                                      bool
	decoyOwner                                         *runtimeUnit
	landedDirectHit, landedBasicHit                    bool
	interceptHitPending, usedInterceptHit              bool
	castCount                                          int
	firstAmbushHit                                     bool
	activeAt                                           int
}

type battleLoop struct {
	req         BattleRequest
	rules       *RuleSet
	units       []*runtimeUnit
	events      []ReplayEvent
	tick        int
	rng         *rand.Rand
	fx          *effectRuntime
	lowHealUsed [2]bool
	scenario    Scenario
	turns       []battleTurn
	deadline    int
	flank       bool
	frontColumn int
	supply      *runtimeUnit
	burnRatio   float64
	burnTicks   int
}

type battleTurn struct {
	unit   *runtimeUnit
	speed  float64
	ready  bool
	casted bool
}

func Simulate(req BattleRequest) BattleReplay {
	return SimulateWithRules(req, nil)
}

// SimulateWithRules 由调用方传入一次取得的完整配置快照。旧 Simulate 调用使用基础战斗模板。
func SimulateWithRules(req BattleRequest, rules *RuleSet) BattleReplay {
	return SimulateWithScenario(req, rules, Scenario{})
}

func SimulateWithScenario(req BattleRequest, rules *RuleSet, scenario Scenario) BattleReplay {
	if rules == nil {
		rules = &RuleSet{Loop: DefaultLoopRules()}
	}
	deadline := rules.Loop.Field.TimeoutTicks
	if scenario.DurationSeconds > 0 {
		deadline = scenario.DurationSeconds * rules.Loop.Field.TickRateHz
	}
	count := len(req.Attackers) + len(req.Defenders)
	l := &battleLoop{req: req, rules: rules, scenario: scenario, deadline: deadline,
		rng: rand.New(rand.NewSource(req.Seed)), events: make([]ReplayEvent, 0, max(128, 32*count)),
		units: make([]*runtimeUnit, 0, count+8), turns: make([]battleTurn, 0, count+8)}
	for side, team := range [][]SquadUnit{req.Attackers, req.Defenders} {
		for _, cfg := range team {
			cfg.Side = side
			u := &runtimeUnit{cfg: cfg, hp: roundAmount(cfg.Stats[StatHP]), rage: clamp(cfg.Stats[StatRageInit], 0, rules.Loop.Rage.Max)}
			if cfg.Carry != nil && (req.SceneType == "sandtable" || scenario.CarryHP) {
				u.hp = max(int64(0), min(u.hp, cfg.Carry.HP))
				if req.SceneType == "sandtable" {
					u.rage = clamp(cfg.Carry.Rage, 0, rules.Loop.Rage.Max)
				}
			}
			u.x, u.y = rules.Loop.origin(side, cfg.Row, cfg.Col)
			l.units = append(l.units, u)
		}
	}
	slices.SortStableFunc(l.units, func(a, b *runtimeUnit) int {
		if a.cfg.Side < b.cfg.Side || a.cfg.Side == b.cfg.Side && earlierSlot(a, b) {
			return -1
		}
		if a.cfg.Side > b.cfg.Side || a.cfg.Side == b.cfg.Side && earlierSlot(b, a) {
			return 1
		}
		return 0
	})
	l.fx = newEffectRuntime(l)
	for _, u := range l.units {
		if u.hp > 0 {
			l.events = append(l.events, ReplayEvent{Type: "charge", ActorID: u.cfg.UnitID, RemainHP: u.hp, Rage: u.rage})
		}
	}
	l.fx.open()
	l.openScenario()
	if winner, reason, done := l.outcome(false); done {
		return l.result(winner, reason)
	}
	for l.tick = 1; l.tick <= l.deadline; l.tick++ {
		l.stepScenario()
		l.fx.step()
		l.actions()
		if winner, reason, done := l.outcome(l.tick == l.deadline); done {
			return l.result(winner, reason)
		}
	}
	panic("battle rules must provide positive timeout")
}

func (l *battleLoop) actions() {
	// 固化本帧满怒队列；本帧被击回满怒的方阵在下一帧进入队列。
	ordered := l.turns[:0]
	for _, u := range l.units {
		if u.decoyOwner != nil || l.tick < u.activeAt {
			continue
		}
		ordered = append(ordered, battleTurn{unit: u, speed: l.fx.stats(u)[StatSPD],
			ready: u.hp > 0 && u.rage >= l.rules.Loop.Rage.Max && l.fx.canCast(u)})
	}
	l.turns = ordered
	slices.SortStableFunc(ordered, func(a, b battleTurn) int {
		if a.speed > b.speed {
			return -1
		}
		if a.speed < b.speed {
			return 1
		}
		return 0
	})
	for i := range ordered {
		u := ordered[i].unit
		if !ordered[i].ready || u.hp <= 0 || u.rage < l.rules.Loop.Rage.Max || !l.fx.canCast(u) {
			continue
		}
		target := l.skillTarget(u)
		if target == nil && !l.hasActiveEnemy(u.cfg.Side) {
			continue
		}
		ordered[i].casted = l.castUltimate(u, target)
	}
	for _, turn := range ordered {
		u := turn.unit
		if u.hp <= 0 || turn.casted {
			continue
		}
		l.moveAndAttack(u)
	}
	for _, turn := range ordered {
		u := turn.unit
		counts := l.fx.state(u).counts
		if counts["qun_rage_queued"] == 0 {
			continue
		}
		delete(counts, "qun_rage_queued")
		if u.hp > 0 && u.rage >= l.rules.Loop.Rage.Max && l.fx.canCast(u) && l.hasActiveEnemy(u.cfg.Side) {
			l.castUltimate(u, l.skillTarget(u))
		}
	}
}

func (l *battleLoop) castUltimate(u, target *runtimeUnit) bool {
	if target == nil {
		// 全体敌军隐匿时，群体或友方技能仍可施展；必须指定敌人的技能等到有目标再扣怒。
		canCast := false
		var scratch [targetScratchSize]*runtimeUnit
		for _, rule := range l.fx.state(u).rules {
			if rule.Event == "ultimate_cast" && len(l.fx.targetsInto(scratch[:0], u, nil, rule)) > 0 {
				canCast = true
				break
			}
		}
		if !canCast {
			return false
		}
	}
	u.rage = 0
	u.castCount++
	l.recordRage(u)
	if !l.fx.cast(u, target) && target != nil {
		l.strike(u, target, 2.2, true, u.cfg.Name+"·无双绝技", true)
	}
	return true
}

func (l *battleLoop) hasActiveEnemy(side int) bool {
	for _, u := range l.units {
		if u.decoyOwner == nil && u.cfg.Side != side && u.hp > 0 {
			return true
		}
	}
	return false
}

func (l *battleLoop) outcome(deadline bool) (int, string, bool) {
	if l.scenario.InfiniteDefender {
		if deadline {
			return 1, "damage_trial_end", true
		}
		return 0, "", false
	}
	var active [2]bool
	for _, u := range l.units {
		if u.decoyOwner == nil && (u.hp > 0 || l.fx.pendingRevive(u)) {
			active[u.cfg.Side] = true
		}
	}
	if active[0] != active[1] {
		if active[0] {
			return 0, "elimination", true
		}
		return 1, "elimination", true
	}
	if !deadline && active[0] {
		return 0, "", false
	}
	method := l.rules.Loop.TimeoutWinner[canonicalScene(l.req.SceneType)]
	if method == "draw_keep_hp" {
		return -1, "draw_keep_hp", true
	}
	return 1, "timeout_defender", true
}

func (l *battleLoop) result(winner int, reason string) BattleReplay {
	state := make([]UnitResult, 0, len(l.units))
	for _, u := range l.units {
		if u.decoyOwner != nil {
			continue
		}
		state = append(state, UnitResult{UnitID: u.cfg.UnitID, Side: u.cfg.Side, CarryState: CarryState{HP: u.hp, Rage: u.rage}})
	}
	return BattleReplay{Seed: l.req.Seed, TickRateHz: l.rules.Loop.Field.TickRateHz, TotalTicks: l.tick, WinnerSide: winner, ResultReason: reason, Events: l.events, FinalUnits: state}
}

func canonicalScene(scene string) string {
	switch scene {
	case "pve_main", "pve_elite", "pve_daily", "pve_tower", "":
		return "pve"
	case "sheji_city":
		return "sheji"
	}
	return scene
}

func earlierSlot(a, b *runtimeUnit) bool {
	if a.cfg.Row != b.cfg.Row {
		return a.cfg.Row < b.cfg.Row
	}
	if a.cfg.Col != b.cfg.Col {
		return a.cfg.Col < b.cfg.Col
	}
	return a.cfg.UnitID < b.cfg.UnitID
}

// commander follows the deployed officer across the encounter; death does not pass command.
// Legacy formations do not mark an officer and use their lowest occupied slot.
func (l *battleLoop) commander(side int) *runtimeUnit {
	var first *runtimeUnit
	for _, u := range l.units {
		if u.cfg.Side != side || u.decoyOwner != nil {
			continue
		}
		if u.cfg.IsCommander {
			return u
		}
		if first == nil || earlierSlot(u, first) {
			first = u
		}
	}
	return first
}

func (l *battleLoop) addRage(u *runtimeUnit, amount float64) {
	if u.decoyOwner == nil && u.hp > 0 && !l.fx.status(u, "S06") {
		next := math.Max(0, math.Min(l.rules.Loop.Rage.Max, u.rage+amount))
		if next != u.rage {
			u.rage = next
			l.recordRage(u)
		}
	}
}

func (l *battleLoop) recordRage(u *runtimeUnit) {
	l.events = append(l.events, ReplayEvent{Tick: l.tick, Type: "rage", ActorID: u.cfg.UnitID, Rage: u.rage, RemainHP: u.hp})
}
