package growth

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"sanguo-server/internal/battle"
)

var keys = [battle.StatCount]string{"HP", "ATK", "DEF", "SPD", "CritRate", "CritDmg", "ArmorPen", "HitRate", "LifeSteal", "EffectHit", "CritRes", "CritDmgRes", "ArmorPenRes", "DodgeRate", "BlockRate", "EffectRes", "FinalDmgUp", "FinalDmgDown", "SkillDmgUp", "SkillDmgDown", "RageInit", "HealBonus", "TroopBonus", "TacticPower"}
var index = func() map[string]int {
	m := map[string]int{}
	for i, k := range keys {
		m[k] = i
	}
	return m
}()

type eliteValues map[string]float64

func (v *eliteValues) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*v = eliteValues{}
	for k, d := range fields {
		if string(d) == "true" {
			(*v)[k] = 1
			continue
		}
		if string(d) == "false" {
			(*v)[k] = 0
			continue
		}
		var n float64
		if err := json.Unmarshal(d, &n); err != nil {
			return fmt.Errorf("elite %s: %w", k, err)
		}
		(*v)[k] = n
	}
	return nil
}
func sorted[K ~int | ~string, V any](m map[K]V) []K {
	return sortedInto(make([]K, 0, len(m)), m)
}
func sortedInto[K ~int | ~string, V any](out []K, m map[K]V) []K {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
func between(n, min, max int) bool          { return n >= min && n <= max }
func invalid(field string, value any) error { return fmt.Errorf("invalid growth %s: %v", field, value) }

type panel struct {
	flat, ratio battle.StatBlock
	extra       panelModifiers
}

func (p *panel) add(k string, v float64) {
	if v == 0 {
		return
	}
	k = strings.TrimPrefix(k, "team_")
	if strings.HasSuffix(k, "_bp") {
		v /= 10000
		k = strings.TrimSuffix(k, "_bp")
	}
	flat := strings.HasSuffix(k, "_flat")
	k = strings.TrimSuffix(k, "_flat")
	k = strings.TrimSuffix(k, "_ratio")
	k = strings.TrimSuffix(k, "_add")
	i, ok := index[k]
	if !ok {
		if strings.HasPrefix(k, "afk_") || k == "city_score" || strings.HasPrefix(k, "sweep_") || k == "march_speed" {
			return
		}
		p.extra.add(k, v)
		return
	}
	if flat || i >= 4 {
		p.flat[i] += v
	} else {
		p.ratio[i] += v
	}
}
func (p *panel) bonuses(vals values, scale float64) {
	var keyBuffer [8]string
	for _, k := range sortedInto(keyBuffer[:0], vals) {
		p.add(k, vals[k]*scale)
	}
}
func (p *panel) base(v float64) {
	for _, k := range keys[:3] {
		p.add(k, v)
	}
}
func (b *Baker) validateTables() error {
	if len(b.heroes) == 0 || len(b.hero.Level.Curve) != 200 || b.hero.Level.Scale <= 0 || len(b.hero.Divine.Rows) != 18 || len(b.hero.Stars.Rows) != 5 || b.hero.Artifacts.GenericCap < 1 || len(b.lord.Equipment.Slots) != 12 || len(b.lord.Banner.Stages) != 5 || len(b.lord.Soul.Curve.Levels) != 100 || len(b.gems) != 4320 {
		return fmt.Errorf("growth tables: incomplete required rank or item table")
	}
	for _, g := range b.heroes {
		q, ok := b.hero.Qualities[g.Quality]
		if !ok || len(q.Awaken) != 16 || q.Native != g.Aptitude || g.Aptitude <= 0 || g.HP <= 0 || len(b.hero.Troops[g.Troop]) != 4 {
			return invalid("general config", g.ID)
		}
	}
	if len(b.detail.Equipment.Factors) != len(b.detail.Equipment.Qualities) || len(b.detail.Equipment.HP) != len(b.detail.Equipment.Factors) || len(b.detail.Equipment.ATK) != len(b.detail.Equipment.Factors) || len(b.detail.Affix.Factors) != 5 || b.detail.Affix.Step <= 0 {
		return fmt.Errorf("invalid equipment grade arrays")
	}
	for _, tiers := range b.detail.Affix.Ranges {
		if len(tiers) != 2 || tiers[0] < 0 || tiers[0] > tiers[1] {
			return fmt.Errorf("invalid affix range")
		}
	}
	for _, row := range b.detail.Equipment.Resonance {
		if len(row) != 2 {
			return fmt.Errorf("invalid refine milestone")
		}
	}
	return nil
}

type Result struct {
	Units       []battle.SquadUnit            `json:"units"`
	Conditional map[string]map[string]float64 `json:"conditional,omitempty"`
}

func (b *Baker) BakeTeam(a Account, f Formation) ([]battle.SquadUnit, error) {
	r, e := b.BakeDetailed(a, f)
	return r.Units, e
}
func (b *Baker) BakeDetailed(a Account, f Formation) (Result, error) {
	return b.bake(a, f, nil, true)
}

// BakeInto lets callers reuse the battle output capacity when composing squads.
// Optional mechanics remain attached to each squad.
func (b *Baker) BakeInto(a Account, f Formation, dst *[6]battle.SquadUnit) (int, error) {
	result, err := b.bake(a, f, dst[:0], false)
	return len(result.Units), err
}

func (b *Baker) bake(a Account, f Formation, dst []battle.SquadUnit, includeConditional bool) (Result, error) {
	if !between(a.Level, 1, 200) || a.ServerDay < 0 || !between(a.ClearedStage, 0, 400) || !between(f.Side, 0, 1) || !between(len(f.Heroes), 1, 6) {
		return Result{}, fmt.Errorf("invalid account level, side or team size")
	}
	if err := b.validateInstances(a, f); err != nil {
		return Result{}, err
	}
	if err := b.available(a, f); err != nil {
		return Result{}, err
	}
	ids := map[int]bool{}
	slots := map[int]bool{}
	instances := map[string]bool{}
	for _, h := range f.Heroes {
		if h.UnitID == "" || instances[h.UnitID] || ids[h.GeneralID] || slots[h.Slot] || !between(h.Slot, 0, 11) {
			return Result{}, invalid("duplicate/invalid team member or slot", h.GeneralID)
		}
		instances[h.UnitID] = true
		ids[h.GeneralID] = true
		slots[h.Slot] = true
	}
	if f.VanguardGeneralID != 0 && !ids[f.VanguardGeneralID] {
		return Result{}, invalid("vanguard is not deployed", f.VanguardGeneralID)
	}
	commander := f.CommanderGeneralID
	if commander != 0 && !ids[commander] {
		return Result{}, invalid("commander is not deployed", commander)
	}
	if commander == 0 {
		first := f.Heroes[0]
		for _, h := range f.Heroes[1:] {
			if h.Slot < first.Slot {
				first = h
			}
		}
		commander = first.GeneralID
	}
	if err := b.validateRoster(a, f); err != nil {
		return Result{}, err
	}
	global, err := b.lordPanel(a, f)
	if err != nil {
		return Result{}, err
	}
	if cap(dst) < len(f.Heroes) {
		dst = make([]battle.SquadUnit, 0, len(f.Heroes))
	}
	result := Result{Units: dst}
	for _, h := range f.Heroes {
		g, ok := b.heroes[h.GeneralID]
		if !ok {
			return Result{}, invalid("general", h.GeneralID)
		}
		raw, individual, err := b.personal(a, h, g)
		if err != nil {
			return Result{}, fmt.Errorf("general %d: %w", h.GeneralID, err)
		}
		b.applyHeroBonds(a, f, h, &individual)
		if defense := individual.extra.get("front_DEF"); defense != 0 {
			if h.Slot%4 >= 2 {
				individual.add("DEF", defense)
			}
			individual.extra.remove("front_DEF")
		}
		squad := panel{flat: global.flat, ratio: global.ratio}
		var modifierKeys [8]string
		for _, key := range global.extra.keys(modifierKeys[:0]) {
			squad.add(key, global.extra.get(key))
		}
		if g.ID != commander {
			for _, key := range squad.extra.keys(modifierKeys[:0]) {
				if b.advisorEffects[key].Target == "own_commander" {
					squad.extra.remove(key)
				}
			}
		}
		if err = b.teamBonuses(a, f, h, g, &squad); err != nil {
			return Result{}, err
		}
		accumulator := PanelAccumulator{
			localFlat: individual.flat, localPct: individual.ratio,
			globalFlat: squad.flat, globalPct: squad.ratio,
		}
		if err = b.gemBonuses(a, h, &accumulator); err != nil {
			return Result{}, err
		}
		for _, contribute := range b.contributors {
			additional, err := contribute(Contribution{Account: a, Formation: f, Hero: h})
			if err != nil {
				return Result{}, err
			}
			accumulator.merge(additional)
		}
		stats := accumulator.Bake(raw)
		for i := 0; i < 4; i++ {
			stats[i] = math.Round(stats[i])
			if math.IsNaN(stats[i]) || math.IsInf(stats[i], 0) || stats[i] <= 0 || stats[i] >= float64(math.MaxInt64) {
				return Result{}, invalid("core stat overflow", keys[i])
			}
		}
		stats[battle.StatSPD] = max(100, min(2500, stats[battle.StatSPD]))
		stats[battle.StatRageInit] = math.Round(max(0, min(1000, stats[battle.StatRageInit])))
		soldier := 20 + int(math.Floor(.9*float64(a.Barracks[g.Troop])))
		unit := battle.SquadUnit{UnitID: h.UnitID, GeneralID: g.ID, Name: g.Name, Level: h.Level, Side: f.Side, Row: h.Slot / 4, Col: h.Slot % 4, Troop: battle.TroopType(g.Troop), Stats: stats, SoldierCount: soldier, StratagemID: h.StratagemID}
		unit.IsCommander = h.GeneralID == commander
		stampSkills(&unit, h)
		for _, key := range individual.extra.keys(modifierKeys[:0]) {
			squad.add(key, individual.extra.get(key))
		}
		unit.Modifiers = squad.extra.toMap()
		if includeConditional && len(unit.Modifiers) != 0 {
			if result.Conditional == nil {
				result.Conditional = make(map[string]map[string]float64, len(f.Heroes))
			}
			result.Conditional[h.UnitID] = maps.Clone(unit.Modifiers)
		}
		result.Units = append(result.Units, unit)
	}
	return result, nil
}
func stampSkills(u *battle.SquadUnit, h Hero) {
	u.PassiveLevel = max(1, h.PassiveLevel)
	u.UltLevel = max(1, h.UltimateLevel)
	u.StratagemLevel = h.StratagemLevel
	if h.WeaponForm == "exclusive" {
		u.WeaponRank = h.WeaponRank
	}
}
