package battle

// StatIndex 对应 GDD v1.3 板块二 2.6 节：24 项标准战斗属性下标
// 战前由 24 条养成线、图鉴、羁绊、科技在 1ms 内“拍平”烘焙为固定长度 [StatCount]float64，战斗期 O(1) 访问
type StatIndex int

const (
	// 第一类：核心四维基础属性（4 项）
	StatHP  StatIndex = iota // 01 生命/兵力上限
	StatATK                  // 02 攻击
	StatDEF                  // 03 防御
	StatSPD                  // 04 攻速/先手

	// 第二类：进攻型核心特殊属性（6 项）
	StatCritRate  // 05 暴击率
	StatCritDmg   // 06 暴击伤害（基础默认 1.50）
	StatArmorPen  // 07 破甲（穿透）
	StatHitRate   // 08 命中率
	StatLifeSteal // 09 吸血率
	StatEffectHit // 10 精准（效果命中）

	// 第三类：防御型成对抵抗属性（6 项）
	StatCritRes     // 11 暴击抵抗（抗暴）
	StatCritDmgRes  // 12 暴伤减免
	StatArmorPenRes // 13 破甲抵抗（韧甲）
	StatDodgeRate   // 14 闪避率（抵消后硬上限 0.60）
	StatBlockRate   // 15 格挡率（硬上限 0.75）
	StatEffectRes   // 16 控制抵抗（韧性）

	// 第四类：终极乘区与特色机制属性（8 项）
	StatFinalDmgUp   // 17 最终伤害加成
	StatFinalDmgDown // 18 最终伤害减免
	StatSkillDmgUp   // 19 技能伤害加成
	StatSkillDmgDown // 20 技能伤害减免
	StatRageInit     // 21 初始怒气（满 1000 放专属大招）
	StatHealBonus    // 22 治疗/受疗加成
	StatTroopBonus   // 23 兵种统率增幅
	StatTacticPower  // 24 计策威力（攻防侧也可按需拆出独立抗性字段）

	StatCount // = 24
)

// StatBlock 战前拍平后的 24 项战斗属性数组
type StatBlock [StatCount]float64

// TroopType 四大循环克制兵种：枪 > 骑 > 弓 > 盾 > 枪
type TroopType string

const (
	TroopSpear  TroopType = "spear"  // 枪兵
	TroopCav    TroopType = "cav"    // 骑兵
	TroopArcher TroopType = "archer" // 弓兵
	TroopShield TroopType = "shield" // 盾兵
)

// TroopCounterMultiplier 返回默认模板的兵种修正，正式演算读取该场规则快照。
func TroopCounterMultiplier(attacker, defender TroopType) float64 {
	return defaultDamageRules.counterMultiplier(attacker, defender)
}

func (r *DamageRules) counterMultiplier(attacker, defender TroopType) float64 {
	counter := func(t TroopType) TroopType {
		switch t {
		case TroopSpear:
			return r.Counter.Spear
		case TroopCav:
			return r.Counter.Cav
		case TroopArcher:
			return r.Counter.Archer
		case TroopShield:
			return r.Counter.Shield
		}
		return ""
	}
	if target := counter(attacker); target != "" && target == defender {
		return r.Counter.Advantage
	}
	if target := counter(defender); target != "" && target == attacker {
		return r.Counter.Disadvantage
	}
	return r.Counter.Neutral
}
