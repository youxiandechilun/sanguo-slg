package battle

import "math"

// DamageInput 单次伤害结算输入（纯值传递，零堆分配）
type DamageInput struct {
	Attacker               StatBlock
	Defender               StatBlock
	AttackerTroop          TroopType
	DefenderTroop          TroopType
	AttackerLevel          int
	SkillRatio             float64 // 普攻 1.0，专属大招如 2.4~5.4
	IsSkill                bool    // 是否为大招/锦囊（决定是否吃 SkillDmgUp/Down）
	CanDodge               bool    // 大招可设为不可闪避
	TacticModifier         float64 // 天时地利四绝计修正（默认 1.0；火攻/断粮破防窗口可放大）
	DefenseK               float64 // 可选自定义防御曲线系数 K；默认按亿级尺度不变规则 Max(200, 0.85*ATK) 推算
	BlockReductionOverride float64
	CounterOverride        float64
	RollDodge              float64 // [0,1) 确定性随机数：闪避检定
	RollCrit               float64 // [0,1) 确定性随机数：暴击检定
	RollBlock              float64 // [0,1) 确定性随机数：格挡检定
}

// DamageResult 单次伤害结算结果
type DamageResult struct {
	Damage   int64 `json:"damage"`
	Dodged   bool  `json:"dodged,omitempty"`
	Crit     bool  `json:"crit,omitempty"`
	Blocked  bool  `json:"blocked,omitempty"`
	LifeHeal int64 `json:"life_heal,omitempty"`
}

// ResolveDamage 实现 Design Spec v2.0 亿级防崩坏尺度不变伤害公式
func ResolveDamage(in DamageInput) DamageResult {
	return resolveDamage(in, &defaultDamageRules)
}

func resolveDamage(in DamageInput, rules *DamageRules) DamageResult {
	// 1. 命中与闪避判定（抵消后硬上限 60%）
	if in.CanDodge {
		actualDodge := bound(in.Defender[StatDodgeRate]-in.Attacker[StatHitRate], rules.Clamps.Dodge)
		if in.RollDodge < actualDodge {
			return DamageResult{Dodged: true}
		}
	}

	// 2. 破甲与亿级尺度不变防御曲线（抵消后破甲硬上限 80%，减伤硬上限 85%）
	actualPen := bound(in.Attacker[StatArmorPen]-in.Defender[StatArmorPenRes], rules.Clamps.Penetration)
	effectiveDef := math.Max(0, in.Defender[StatDEF]*(1.0-actualPen))
	defK := in.DefenseK
	if defK <= 0 {
		defK = math.Max(rules.DefenseK.Floor, rules.DefenseK.AttackCoefficient*in.Attacker[StatATK])
	}
	defReduction := math.Min(rules.DefenseK.MaxReduction, effectiveDef/(effectiveDef+defK))

	// 3. 暴击与格挡判定
	actualCrit := bound(in.Attacker[StatCritRate]-in.Defender[StatCritRes], rules.Clamps.Crit)
	isCrit := in.RollCrit < actualCrit
	critMul := 1.0
	if isCrit {
		baseCritDmg := in.Attacker[StatCritDmg]
		if baseCritDmg <= 0 {
			baseCritDmg = rules.BaseCritMultiplier
		}
		critMul = math.Max(rules.Clamps.CritMultiplierFloor, baseCritDmg-in.Defender[StatCritDmgRes])
	}

	actualBlock := bound(in.Defender[StatBlockRate], rules.Clamps.Block)
	isBlocked := in.RollBlock < actualBlock
	blockMul := 1.0
	if isBlocked {
		blockMul = 1 - clamp(math.Max(rules.BlockReduction, in.BlockReductionOverride), 0, 1)
	}

	// 4. 兵种统率增幅与终极乘区汇总
	skillRatio := in.SkillRatio
	if skillRatio <= 0 {
		skillRatio = 1.0
	}
	tacticMod := in.TacticModifier
	if tacticMod <= 0 {
		tacticMod = 1.0
	}

	troopZone := 1.0 + bound(in.Attacker[StatTroopBonus], rules.Clamps.TroopBonus)*rules.TroopBonusCoefficient
	baseDmg := in.Attacker[StatATK] * skillRatio * (1.0 - defReduction) * troopZone
	finalZone := bound(1.0+in.Attacker[StatFinalDmgUp]-in.Defender[StatFinalDmgDown], rules.Clamps.FinalZone)

	skillZone := 1.0
	if in.IsSkill {
		skillZone = bound(1.0+in.Attacker[StatSkillDmgUp]-in.Defender[StatSkillDmgDown], rules.Clamps.SkillZone)
	}

	counter := rules.counterMultiplier(in.AttackerTroop, in.DefenderTroop)
	if in.CounterOverride > 0 {
		counter = in.CounterOverride
	}
	counterZone := counter * tacticMod
	rawDmg := baseDmg * critMul * blockMul * finalZone * skillZone * counterZone
	dmg := roundAmount(rawDmg)
	if rawDmg >= 0 && dmg == 0 {
		dmg = 1
	}

	// 5. 吸血与受疗加成结算（吸血硬上限 60%）
	lifeSteal := bound(in.Attacker[StatLifeSteal], rules.Clamps.Lifesteal)
	healBonus := 1.0 + clamp(in.Attacker[StatHealBonus], 0.0, 2.00)
	heal := roundAmount(float64(dmg) * lifeSteal * healBonus)

	return DamageResult{
		Damage:   dmg,
		Crit:     isCrit,
		Blocked:  isBlocked,
		LifeHeal: heal,
	}
}

// CalcUnitPower 计算单名武将方阵的亿级综合战力（与文档 01 5.3 节严格一致）
func CalcUnitPower(s StatBlock, passiveLv, ultLv int) int64 {
	basePower := s[StatHP]*0.22 + s[StatATK]*1.85 + s[StatDEF]*1.45 + s[StatSPD]*250.0
	critDmgExtra := math.Max(0.0, s[StatCritDmg]-1.50)

	specialMul := 1.0 +
		0.85*(s[StatCritRate]+s[StatCritRes]) +
		0.45*(critDmgExtra+s[StatCritDmgRes]) +
		0.90*(s[StatArmorPen]+s[StatArmorPenRes]) +
		0.70*(s[StatHitRate]+s[StatDodgeRate]+s[StatBlockRate]+s[StatLifeSteal]) +
		0.50*(s[StatEffectHit]+s[StatEffectRes]) +
		1.60*(s[StatFinalDmgUp]+s[StatFinalDmgDown]) +
		0.90*(s[StatSkillDmgUp]+s[StatSkillDmgDown]) +
		0.65*(s[StatTroopBonus]+s[StatHealBonus]+s[StatTacticPower])

	skillMul := 1.0 + 0.04*float64(passiveLv+ultLv)
	return roundAmount(basePower * specialMul * skillMul)
}

// roundAmount 对大数值做统一的整数化，避免浮点转出 int64 范围时变为负兵力。
func roundAmount(value float64) int64 {
	if math.IsNaN(value) || value <= 0 {
		return 0
	}
	if value >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(math.Round(value))
}

func clamp(v, minVal, maxVal float64) float64 {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
