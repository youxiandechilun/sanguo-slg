package battle

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func loadTestAbilities(t testing.TB) *RuleSet {
	t.Helper()
	r, err := LoadRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRejectUnknownConfiguredRuntimeEffect(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"combat_rules", "formation_rules", "nobility_catalog", "generals", "general_skills", "hero_growth", "stratagems", "sandtable_rules"} {
		base := name + ".json"
		data, err := os.ReadFile(filepath.Join("../../configs", base))
		if err != nil {
			t.Fatal(err)
		}
		if name == "general_skills" {
			old := []byte(`"effect":"buff_def"`)
			if !bytes.Contains(data, old) {
				t.Fatal("fixture does not contain expected passive")
			}
			data = bytes.Replace(data, old, []byte(`"effect":"bad_unregistered_action"`), 1)
		}
		if err = os.WriteFile(filepath.Join(dir, base), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadRules(dir); err == nil || !strings.Contains(err.Error(), "bad_unregistered_action") {
		t.Fatalf("expected helpful rules startup error, got %v", err)
	}
}
func testProfileUnit(id int, name string, side int) SquadUnit {
	return SquadUnit{UnitID: name, GeneralID: id, Side: side, Row: 1, Col: 3, Level: 20, Troop: TroopSpear, Stats: StatBlock{StatHP: 100000, StatATK: 700, StatDEF: 200, StatSPD: 150}}
}
func profileLoop(r *RuleSet, req BattleRequest, us ...SquadUnit) *battleLoop {
	l := &battleLoop{rules: r, req: req, rng: rand.New(rand.NewSource(42))}
	for _, v := range us {
		l.units = append(l.units, &runtimeUnit{cfg: v, hp: int64(v.Stats[StatHP]), rage: v.Stats[StatRageInit]})
	}
	l.fx = newEffectRuntime(l)
	return l
}

func TestConfiguredExclusiveWeaponLevelsAndTraitTriggers(t *testing.T) {
	r := loadTestAbilities(t)
	tests := []struct {
		name   string
		id     int
		weapon int
		trait  bool
		valid  bool
	}{
		{"low quality without an exclusive weapon", 3401, 0, false, true},
		{"low quality cannot carry an exclusive weapon", 3401, 1, false, false},
		{"red below its trait threshold", 5101, 14, false, true},
		{"red trait unlock", 5101, 15, true, true},
		{"red at the configured cap", 5101, 360, true, true},
		{"red over the configured cap", 5101, 361, false, false},
		{"gold below its trait threshold", 6401, 29, false, true},
		{"gold at the old cap and trait unlock", 6401, 30, true, true},
		{"gold above the old cap", 6401, 31, true, true},
		{"gold at the configured cap", 6401, 360, true, true},
		{"gold over the configured cap", 6401, 361, false, false},
		{"negative weapon rank", 6401, -1, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unit := testProfileUnit(tc.id, tc.name, 0)
			unit.WeaponRank = tc.weapon
			unit.PassiveLevel, unit.UltLevel, unit.StratagemID, unit.StratagemLevel = 15, 15, 201, 10
			if err := r.ValidateSquad(unit); (err == nil) != tc.valid {
				t.Fatalf("weapon %d on general %d: error=%v", tc.weapon, tc.id, err)
			}
			if !tc.valid {
				return
			}
			traitProfile := r.binds[tc.id].Weapon
			hasTrait := slices.ContainsFunc(r.equipped(unit), func(rule equippedRule) bool {
				return traitProfile != "" && rule.profile == traitProfile
			})
			if hasTrait != tc.trait {
				t.Fatalf("weapon %d on general %d: trait=%t, want %t", tc.weapon, tc.id, hasTrait, tc.trait)
			}
		})
	}
	unit := testProfileUnit(6401, "trial", 0)
	unit.WeaponRank, unit.UltLevel = 360, 16
	if err := r.ValidateSquad(unit); err == nil {
		t.Fatal("level 16 ultimate accepted")
	}
	unit.UltLevel, unit.StratagemID, unit.StratagemLevel = 15, 201, 11
	if err := r.ValidateSquad(unit); err == nil {
		t.Fatal("level 11 stratagem accepted")
	}
}

func TestConfiguredBattleSkillsAndScroll201(t *testing.T) {
	r := loadTestAbilities(t)
	for id, h := range r.heroes {
		u := testProfileUnit(id, h.Name, 0)
		u.WeaponRank = r.weaponRank[h.Quality]
		if err := r.ValidateSquad(u); err != nil {
			t.Errorf("general %d: %v", id, err)
		}
	}
	for id := range r.scrolls {
		u := testProfileUnit(1101, "s", 0)
		u.StratagemID = id
		if err := r.ValidateSquad(u); err != nil {
			t.Errorf("scroll %d: %v", id, err)
		}
	}
	a, b := testProfileUnit(1101, "a", 0), testProfileUnit(1101, "b", 1)
	a.Stats[StatRageInit] = 500
	a.UltLevel = 15
	req := BattleRequest{Seed: 42, SceneType: "pve", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}
	first := func(req BattleRequest) (int, int64, string) {
		for _, e := range SimulateWithRules(req, r).Events {
			if e.Type == "skill" && e.ActorID == "a" && e.Damage > 0 {
				return e.Tick, e.Damage, e.SkillLabel
			}
		}
		return 0, 0, ""
	}
	oldTick, _, _ := first(req)
	req.Attackers[0].StratagemID = 201
	req.Attackers[0].StratagemLevel = 10
	early, damage, label := first(req)
	if early != 1 || oldTick <= early || damage <= 0 || label != r.heroes[a.GeneralID].UltName {
		t.Fatalf("scroll 201 %d vs %d, damage=%d label=%q", oldTick, early, damage, label)
	}
	req.Attackers[0].UltLevel = 1
	_, lower, _ := first(req)
	if lower >= damage {
		t.Fatalf("ultimate ranks failed to change direct damage: %d/%d", lower, damage)
	}
}
func TestRuntimeStatusChanceResistAndExpiry(t *testing.T) {
	r := loadTestAbilities(t)
	a, b := testProfileUnit(1101, "a", 0), testProfileUnit(1101, "b", 1)
	l := profileLoop(r, BattleRequest{}, a, b)
	from, to := l.units[0], l.units[1]
	hits := func(att, res float64) int {
		from.cfg.Stats[StatEffectHit], to.cfg.Stats[StatEffectRes] = att, res
		l.rng = rand.New(rand.NewSource(24))
		n := 0
		for i := 0; i < 1000; i++ {
			if l.fx.applyStatus(from, to, "S01", .50, 2, 0, "test") {
				n++
			}
		}
		return n
	}
	if low, high := hits(0, .85), hits(.85, 0); low >= 145 || high <= 915 || low < 50 || high > 990 {
		t.Fatalf("resistance/accuracy clamps %d %d", low, high)
	}
	if l.fx.canAct(to) {
		t.Fatal("stunned unit can act")
	}
	l.tick = 2
	l.fx.step()
	if !l.fx.canAct(to) {
		t.Fatal("stun did not expire")
	}
	for _, id := range []string{"S01", "S02", "S03", "S04", "S05", "S06", "S07", "S08", "S09", "S10", "S11", "S12", "S13", "S14"} {
		l.fx.state(to).active = nil
		if !l.fx.applyStatus(from, to, id, -1, 5, .6, id) || !l.fx.status(to, id) {
			t.Fatalf("status %s missing", id)
		}
	}
	l.fx.state(to).active = nil
	l.fx.applyStatus(from, to, "S12", -1, 20, 0, "霸体")
	if l.fx.applyStatus(from, to, "S01", -1, 2, 0, "晕") {
		t.Fatal("霸体没有阻止硬控")
	}
	l.fx.applyStatus(from, to, "S09", -1, 0, 2, "永续业火")
	l.fx.applyStatus(from, to, "S08", -1, 20, 2, "普通灼烧")
	l.fx.cleanse(to, 0, false)
	if l.fx.status(to, "S08") || !l.fx.status(to, "S09") || !l.fx.status(to, "S12") {
		t.Fatal("净化过滤规则错误")
	}
}
func TestTerrainPowerAndIndividualFireResistance(t *testing.T) {
	r := loadTestAbilities(t)
	run := func(power float64, scroll int, terrain string) (float64, int64) {
		a, b := testProfileUnit(1101, "a", 0), testProfileUnit(1101, "b", 1)
		a.Stats[StatTacticPower] = power
		b.StratagemID = scroll
		b.StratagemLevel = 10
		l := profileLoop(r, BattleRequest{Terrain: terrain}, a, b)
		l.fx.open()
		target := l.units[1]
		def := l.fx.stats(target)[StatDEF]
		old := target.hp
		for i := 1; i <= 10; i++ {
			l.tick = i
			l.fx.step()
		}
		return def, old - target.hp
	}
	base, hp := run(0, 0, "fire")
	strong, extra := run(.5, 0, "fire")
	res, resHp := run(0, 102, "fire")
	if !(strong < base && res > base && extra > hp && resHp < hp && hp == 1500 && resHp == 600) {
		t.Fatalf("fire DEF %.1f %.1f %.1f, HP %d %d %d", base, strong, res, hp, extra, resHp)
	}
	wet, _ := run(0, 103, "flood")
	dry, _ := run(0, 0, "")
	if math.Abs(wet-dry) > .001 {
		t.Fatal("踏浪行军未免水淹防御惩罚")
	}
}
func TestWuGeneralsUseDistinctConfiguredSkills(t *testing.T) {
	r := loadTestAbilities(t)
	for id := 6301; id <= 6306; id++ {
		a, b := testProfileUnit(id, "wu", 0), testProfileUnit(1101, "enemy", 1)
		a.Stats[StatRageInit] = 1000
		a.WeaponRank = 30
		replay := SimulateWithRules(BattleRequest{Seed: 14, Terrain: "fire", SceneType: "arena", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}, r)
		if !slices.ContainsFunc(replay.Events, func(e ReplayEvent) bool {
			return e.ActorID == "wu" && e.Type == "cast" && e.SkillLabel == r.heroes[id].UltName
		}) {
			t.Errorf("%d missing cast", id)
		}
		for _, e := range replay.Events {
			if strings.Contains(e.SkillLabel, "无双绝技") {
				t.Errorf("%d fallback cast", id)
				break
			}
		}
	}
}

func TestSandtableFireKeepsBanditAndSupplyNodeEffects(t *testing.T) {
	rules := loadTestAbilities(t)
	a, d := testProfileUnit(1101, "hunter", 0), testProfileUnit(1101, "depot", 1)
	a.StratagemID, a.StratagemLevel = 301, 10
	d.StratagemID, d.StratagemLevel = 105, 10
	l := profileLoop(rules, BattleRequest{SceneType: "sandtable", Terrain: "fire"}, a, d)
	l.scenario = Scenario{BanditEncounter: true, SupplyNode: true}
	l.fx.open()
	if got := l.fx.flagValue(l.units[0], "outgoing"); got <= 0 {
		t.Fatalf("bandit hunt did not apply in fire: %v", got)
	}
	if got := l.fx.flagValue(l.units[1], "outgoing"); got <= 0 {
		t.Fatalf("supply-node effect did not apply in fire: %v", got)
	}
	health := l.units[1].hp
	for i := 1; i <= 10; i++ {
		l.tick = i
		l.fx.step()
	}
	if l.units[1].hp >= health {
		t.Fatal("fire did not apply alongside the two encounter effects")
	}
}

func TestAllRosterCanReleaseDeclaredUltimate(t *testing.T) {
	r := loadTestAbilities(t)
	r.Loop.Field.TimeoutTicks = 12
	for id, h := range r.heroes {
		a, b := testProfileUnit(id, "caster", 0), testProfileUnit(1101, "guard", 1)
		a.Stats[StatRageInit] = 1000
		a.WeaponRank = r.weaponRank[h.Quality]
		result := SimulateWithRules(BattleRequest{Seed: 7, SceneType: "arena", Attackers: []SquadUnit{a}, Defenders: []SquadUnit{b}}, r)
		if !slices.ContainsFunc(result.Events, func(ev ReplayEvent) bool {
			return ev.ActorID == "caster" && ev.Type == "cast" && ev.SkillLabel == h.UltName
		}) {
			t.Fatalf("general %d did not release %s", id, h.UltName)
		}
	}
}

func TestSixVersusSixConfiguredAbilitiesReplayDeterministically(t *testing.T) {
	r := loadTestAbilities(t)
	req := BattleRequest{SceneType: "sandtable", Terrain: "fire", Weather: "fog", Seed: 4051}
	for i, id := range []int{6101, 6206, 6301, 6303, 6403, 6405, 6103, 6202, 6302, 6401, 6404, 6406} {
		name := r.heroes[id].Name
		u := testProfileUnit(id, name, i/6)
		u.Row = i % 3
		u.Col = i%2 + 2
		u.WeaponRank = 30
		u.UltLevel = 15
		u.PassiveLevel = 15
		u.StratagemID = []int{101, 102, 201, 202, 203, 204}[i%6]
		u.StratagemLevel = 10
		u.Stats[StatRageInit] = 1000
		if i < 6 {
			req.Attackers = append(req.Attackers, u)
		} else {
			req.Defenders = append(req.Defenders, u)
		}
	}
	a, b := SimulateWithRules(req, r), SimulateWithRules(req, r)
	if !reflect.DeepEqual(a, b) || len(a.FinalUnits) != 12 {
		t.Fatalf("configured replay diverged: %d/%d events, %d units", len(a.Events), len(b.Events), len(a.FinalUnits))
	}
	if !slices.ContainsFunc(a.Events, func(ev ReplayEvent) bool { return ev.Type == "status" }) || !slices.ContainsFunc(a.Events, func(ev ReplayEvent) bool { return ev.Type == "skill" && ev.Damage > 0 }) {
		t.Fatal("combined match produced no status or direct skill damage")
	}
}

func TestWuHealingAndEternalFlameAreDifferentActions(t *testing.T) {
	r := loadTestAbilities(t)
	z, s, b := testProfileUnit(6301, "fire", 0), testProfileUnit(6302, "king", 0), testProfileUnit(1101, "enemy", 1)
	z.WeaponRank = 30
	s.WeaponRank = 30
	b.StratagemID = 102
	b.StratagemLevel = 10
	l := profileLoop(r, BattleRequest{}, z, s, b)
	l.fx.open()
	fire, king, enemy := l.units[0], l.units[1], l.units[2]
	l.fx.cast(fire, enemy)
	if n := l.fx.burns(enemy); n != 2 {
		t.Fatalf("firestorm should apply two, not also a passive stack: %d", n)
	}
	l.fx.cleanse(enemy, 0, false)
	if !l.fx.status(enemy, "S09") {
		t.Fatal("cleansed immortal fire")
	}
	now := enemy.hp
	l.tick = 10
	l.fx.step()
	expected := roundAmount(z.Stats[StatATK]*.35*(1-.60*.50)) * 2
	if got := now - enemy.hp; got != expected {
		t.Fatalf("fire armor should only resist 30%%, want %d got %d", expected, got)
	}
	fire.hp = 10000
	l.fx.cast(king, enemy)
	if fire.hp != 30000 || !l.fx.status(fire, "S12") {
		t.Fatalf("royal edict: HP %d ward %v", fire.hp, l.fx.status(fire, "S12"))
	}
}

func TestSandtableCarryDoesNotRepeatOpeningScroll(t *testing.T) {
	r := loadTestAbilities(t)
	a, b := testProfileUnit(1101, "army", 0), testProfileUnit(1101, "enemy", 1)
	a.StratagemID = 201
	a.StratagemLevel = 10
	a.Carry = &CarryState{HP: 1250, Rage: 0}
	l := profileLoop(r, BattleRequest{SceneType: "sandtable"}, a, b)
	l.fx.open()
	if l.units[0].rage != 0 || l.fx.haste(l.units[0]) != .20 {
		t.Fatalf("carry rage %v haste %v", l.units[0].rage, l.fx.haste(l.units[0]))
	}
}
