package battle

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

type FieldRules struct {
	Width        float64 `json:"width"`
	TickRateHz   int     `json:"tick_rate_hz"`
	TimeoutTicks int     `json:"timeout_ticks"`
}
type RageRules struct {
	Max            float64 `json:"max"`
	OnHit          float64 `json:"on_hit"`
	OnCritBonus    float64 `json:"on_crit_bonus"`
	OnDamaged      float64 `json:"on_damaged"`
	DamagedCDTicks int     `json:"damaged_cd_ticks"`
	OnKill         float64 `json:"on_kill"`
	UltCanDodge    bool    `json:"ult_can_dodge"`
}
type TroopRules struct {
	MoveSpeed                float64 `json:"move_speed"`
	Range                    float64 `json:"range"`
	BaseCDTicks              int     `json:"base_cd_ticks"`
	InterceptRadius          float64 `json:"intercept_radius"`
	CloseCavOverrideDistance float64 `json:"close_cav_override_distance"`
	InterceptCav             bool    `json:"intercept_cav"`
	FlankArcher              bool    `json:"flank_archer"`
	InterceptSlow            struct {
		Ratio         float64 `json:"ratio"`
		DurationTicks int     `json:"duration_ticks"`
	} `json:"intercept_slow"`
}
type GridRules struct {
	LaneY     []float64 `json:"lane_y"`
	AttackerX []float64 `json:"attacker_x"`
	DefenderX []float64 `json:"defender_x"`
}
type DamageRules struct {
	DefenseK struct {
		Floor             float64 `json:"floor"`
		AttackCoefficient float64 `json:"attack_coefficient"`
		MaxReduction      float64 `json:"max_reduction"`
	} `json:"defense_k"`
	Clamps struct {
		Dodge               [2]float64 `json:"dodge"`
		Penetration         [2]float64 `json:"penetration"`
		Crit                [2]float64 `json:"crit"`
		CritMultiplierFloor float64    `json:"crit_multiplier_floor"`
		Block               [2]float64 `json:"block"`
		Lifesteal           [2]float64 `json:"lifesteal"`
		FinalZone           [2]float64 `json:"final_zone"`
		SkillZone           [2]float64 `json:"skill_zone"`
		TroopBonus          [2]float64 `json:"troop_bonus"`
	} `json:"clamps"`
	BaseCritMultiplier    float64 `json:"base_crit_multiplier"`
	TroopBonusCoefficient float64 `json:"troop_bonus_coefficient"`
	BlockReduction        float64 `json:"block_reduction"`
	Counter               struct {
		Spear        TroopType `json:"spear"`
		Cav          TroopType `json:"cav"`
		Archer       TroopType `json:"archer"`
		Shield       TroopType `json:"shield"`
		Advantage    float64   `json:"advantage"`
		Disadvantage float64   `json:"disadvantage"`
		Neutral      float64   `json:"neutral"`
	} `json:"counter"`
}

type LoopRules struct {
	Nobility      NobilityRules            `json:"-"`
	Field         FieldRules               `json:"field"`
	Rage          RageRules                `json:"rage"`
	TimeoutWinner map[string]string        `json:"timeout_winner"`
	TroopAI       map[TroopType]TroopRules `json:"troop_ai"`
	Resolve       DamageRules              `json:"resolve"`
	Grid          GridRules                `json:"-"`
}
type NobilityRules struct {
	PerBandBP float64 `json:"band_difference_bonus_bp"`
	MaxBP     float64 `json:"maximum_bonus_bp"`
}

func LoadLoopRules(dir string) (LoopRules, error) {
	var rules LoopRules
	var board struct {
		Grid GridRules `json:"grid"`
	}
	var honors struct {
		PVP NobilityRules `json:"pvp"`
	}
	for _, item := range []struct {
		name  string
		value any
	}{{"combat_rules.json", &rules}, {"formation_rules.json", &board}, {"nobility_catalog.json", &honors}} {
		b, err := os.ReadFile(filepath.Join(dir, item.name))
		if err != nil {
			return rules, err
		}
		if err := json.Unmarshal(b, item.value); err != nil {
			return rules, fmt.Errorf("%s: %w", item.name, err)
		}
	}
	rules.Grid = board.Grid
	rules.Nobility = honors.PVP
	return rules, rules.validate()
}

func (r LoopRules) validate() error {
	if r.Field.Width <= 0 || r.Field.TickRateHz <= 0 || r.Field.TimeoutTicks <= 0 || r.Rage.Max <= 0 || r.Rage.OnHit < 0 || r.Rage.OnDamaged < 0 || r.Rage.OnKill < 0 || r.Rage.OnCritBonus < 0 || r.Rage.DamagedCDTicks < 0 {
		return fmt.Errorf("invalid battle clock or rage configuration")
	}
	if len(r.Grid.LaneY) != 3 || len(r.Grid.AttackerX) != 4 || len(r.Grid.DefenderX) != 4 {
		return fmt.Errorf("invalid battle grid dimensions")
	}
	for _, mode := range []string{"pve", "sheji", "imperial", "arena", "sandtable"} {
		method := r.TimeoutWinner[mode]
		if method != "defender" && method != "draw_keep_hp" {
			return fmt.Errorf("invalid timeout method for %s", mode)
		}
	}
	for _, kind := range []TroopType{TroopShield, TroopSpear, TroopCav, TroopArcher} {
		t := r.TroopAI[kind]
		if t.MoveSpeed <= 0 || t.Range <= 0 || t.BaseCDTicks <= 0 {
			return fmt.Errorf("invalid troop rules for %s", kind)
		}
	}
	d := r.Resolve
	for _, span := range [][2]float64{d.Clamps.Dodge, d.Clamps.Penetration, d.Clamps.Crit, d.Clamps.Block, d.Clamps.Lifesteal, d.Clamps.FinalZone, d.Clamps.SkillZone, d.Clamps.TroopBonus} {
		if span[0] < 0 || span[1] <= 0 || span[0] > span[1] {
			return fmt.Errorf("invalid combat stat interval")
		}
	}
	if d.DefenseK.Floor <= 0 || d.DefenseK.AttackCoefficient <= 0 || d.DefenseK.MaxReduction <= 0 || d.DefenseK.MaxReduction >= 1 || d.Counter.Neutral <= 0 || d.BaseCritMultiplier <= 0 || d.BlockReduction < 0 || d.BlockReduction >= 1 {
		return fmt.Errorf("invalid combat formula parameters")
	}
	return nil
}

// DefaultLoopRules 只供无配置的旧调用使用。正式入口由 LoadLoopRules 载入同一版发布表。
func DefaultLoopRules() LoopRules {
	spear := TroopRules{MoveSpeed: 110, Range: 105, BaseCDTicks: 10, InterceptCav: true}
	spear.InterceptSlow.Ratio = .30
	spear.InterceptSlow.DurationTicks = 20
	return LoopRules{
		Nobility:      NobilityRules{PerBandBP: 150, MaxBP: 1200},
		Field:         FieldRules{Width: 1200, TickRateHz: 10, TimeoutTicks: 600},
		Rage:          RageRules{Max: 1000, OnHit: 180, OnCritBonus: 40, OnDamaged: 110, DamagedCDTicks: 5, OnKill: 250},
		TimeoutWinner: map[string]string{"pve": "defender", "arena": "defender", "sheji": "defender", "imperial": "defender", "sandtable": "draw_keep_hp"},
		TroopAI:       map[TroopType]TroopRules{TroopShield: {MoveSpeed: 90, Range: 85, BaseCDTicks: 12, InterceptRadius: 100}, TroopSpear: spear, TroopCav: {MoveSpeed: 185, Range: 90, BaseCDTicks: 9, FlankArcher: true}, TroopArcher: {MoveSpeed: 80, Range: 520, BaseCDTicks: 11, CloseCavOverrideDistance: 110}},
		Grid:          GridRules{LaneY: []float64{150, 450, 750}, AttackerX: []float64{120, 220, 320, 420}, DefenderX: []float64{1080, 980, 880, 780}},
		Resolve:       defaultDamageRules,
	}
}

var defaultDamageRules = func() DamageRules {
	var r DamageRules
	r.DefenseK.Floor = 200
	r.DefenseK.AttackCoefficient = .85
	r.DefenseK.MaxReduction = .85
	r.Clamps.Dodge = [2]float64{0, .6}
	r.Clamps.Penetration = [2]float64{0, .8}
	r.Clamps.Crit = [2]float64{0, 1}
	r.Clamps.CritMultiplierFloor = 1.2
	r.Clamps.Block = [2]float64{0, .75}
	r.Clamps.Lifesteal = [2]float64{0, .6}
	r.Clamps.FinalZone = [2]float64{.25, 3.5}
	r.Clamps.SkillZone = [2]float64{.3, 3}
	r.Clamps.TroopBonus = [2]float64{0, 1.5}
	r.TroopBonusCoefficient = .35
	r.BaseCritMultiplier = 1.5
	r.BlockReduction = .35
	r.Counter.Spear = TroopCav
	r.Counter.Cav = TroopArcher
	r.Counter.Archer = TroopShield
	r.Counter.Shield = TroopSpear
	r.Counter.Advantage = 1.25
	r.Counter.Disadvantage = .85
	r.Counter.Neutral = 1
	return r
}()

func (r LoopRules) origin(side, row, col int) (float64, float64) {
	xs := r.Grid.AttackerX
	if side == 1 {
		xs = r.Grid.DefenderX
	}
	return xs[max(0, min(col, len(xs)-1))], r.Grid.LaneY[max(0, min(row, len(r.Grid.LaneY)-1))]
}

func bound(v float64, interval [2]float64) float64 {
	return math.Max(interval[0], math.Min(interval[1], v))
}
