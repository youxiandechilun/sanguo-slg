package battle

import (
	"math"
	"testing"
)

func TestResolveDamageClampsAndCounter(t *testing.T) {
	var atk, def StatBlock
	atk[StatATK] = 5000
	atk[StatCritRate] = 1.2
	atk[StatCritDmg] = 2.0
	atk[StatArmorPen] = 0.95 // 应被 Clamp 至 0.80

	def[StatDEF] = 2000
	def[StatDodgeRate] = 0.90 // 应被 Clamp 至 0.60
	def[StatCritRes] = 0.10
	def[StatCritDmgRes] = 0.20

	res := ResolveDamage(DamageInput{
		Attacker:      atk,
		Defender:      def,
		AttackerTroop: TroopSpear,
		DefenderTroop: TroopCav, // 枪克骑 +25%
		AttackerLevel: 50,
		SkillRatio:    1.0,
		CanDodge:      true,
		RollDodge:     0.65,
		RollCrit:      0.10,
		RollBlock:     0.99,
	})
	if res.Dodged {
		t.Fatalf("expected dodge clamp at 60%%, but dodged with roll 0.65")
	}
	if !res.Crit {
		t.Fatalf("expected critical hit")
	}
	if res.Damage <= 0 {
		t.Fatalf("expected positive damage, got %d", res.Damage)
	}
}

func TestTrillionScaleInvarianceAndTacticBreakWindow(t *testing.T) {
	// 验证万亿级数值尺度不变性：1万/5千 与 240亿/120亿 减伤比例完全一致且绝不溢出
	var smallAtk, smallDef, bigAtk, bigDef StatBlock
	smallAtk[StatATK] = 10_000
	smallDef[StatDEF] = 5_000
	bigAtk[StatATK] = 24_000_000_000   // 240 亿攻击（D180 万亿级单将）
	bigDef[StatDEF] = 12_000_000_000   // 120 亿防御

	rSmall := ResolveDamage(DamageInput{
		Attacker: smallAtk, Defender: smallDef,
		AttackerTroop: TroopSpear, DefenderTroop: TroopSpear,
		RollDodge: 0.99, RollCrit: 0.99, RollBlock: 0.99,
	})
	rBig := ResolveDamage(DamageInput{
		Attacker: bigAtk, Defender: bigDef,
		AttackerTroop: TroopSpear, DefenderTroop: TroopSpear,
		RollDodge: 0.99, RollCrit: 0.99, RollBlock: 0.99,
	})

	ratioSmall := float64(rSmall.Damage) / smallAtk[StatATK]
	ratioBig := float64(rBig.Damage) / bigAtk[StatATK]
	if math.Abs(ratioSmall-ratioBig) > 0.002 {
		t.Fatalf("expected trillion scale invariance, got small=%.4f big=%.4f", ratioSmall, ratioBig)
	}

	// 验证 D180 2.1万亿大R 常态碾压 vs 断粮+火攻破防窗口后伤害暴涨
	var whale, f2p StatBlock
	whale[StatHP], whale[StatATK], whale[StatDEF], whale[StatSPD] = 110_000_000_000, 24_000_000_000, 12_000_000_000, 2100
	whale[StatArmorPenRes], whale[StatFinalDmgDown] = 0.35, 0.45

	f2p[StatHP], f2p[StatATK], f2p[StatDEF], f2p[StatSPD] = 6_500_000_000, 1_400_000_000, 700_000_000, 1050
	f2p[StatArmorPen], f2p[StatFinalDmgUp] = 0.45, 0.20

	normalHit := ResolveDamage(DamageInput{
		Attacker: f2p, Defender: whale,
		AttackerTroop: TroopSpear, DefenderTroop: TroopSpear,
		SkillRatio: 1.0, RollDodge: 0.99, RollCrit: 0.99, RollBlock: 0.99,
	})

	brokenWhale := whale
	brokenWhale[StatDEF] *= 0.55
	brokenWhale[StatArmorPenRes] = 0
	brokenWhale[StatFinalDmgDown] -= 0.25
	buffedF2p := f2p
	buffedF2p[StatArmorPen] = 0.68

	breakHit := ResolveDamage(DamageInput{
		Attacker: buffedF2p, Defender: brokenWhale,
		AttackerTroop: TroopSpear, DefenderTroop: TroopCav,
		SkillRatio: 1.0, TacticModifier: 1.45,
		RollDodge: 0.99, RollCrit: 0.99, RollBlock: 0.99,
	})

	if float64(breakHit.Damage) < float64(normalHit.Damage)*4.0 {
		t.Fatalf("expected break window damage >= 4x normal, got normal=%d break=%d", normalHit.Damage, breakHit.Damage)
	}

	whaleUnitPower := CalcUnitPower(whale, 15, 15)
	if whaleUnitPower*6 < 1_000_000_000_000 {
		t.Fatalf("expected 6-unit whale team power >= 1 trillion, got %d", whaleUnitPower*6)
	}
}

func TestSimulateDeterministicReplayFourQualityLuBu(t *testing.T) {
	// 验证四档永久品阶吕布（蓝·骁锐 / 紫·破军 / 红·辕门射戟 / 彩金·戟破苍穹）自由同队上阵
	var lbBlue, lbPurple, lbRed, lbGold, enemy StatBlock
	lbBlue[StatHP], lbBlue[StatATK], lbBlue[StatDEF], lbBlue[StatSPD] = 500_000, 95_000, 42_000, 138
	lbPurple[StatHP], lbPurple[StatATK], lbPurple[StatDEF], lbPurple[StatSPD] = 4_500_000, 920_000, 380_000, 152
	lbRed[StatHP], lbRed[StatATK], lbRed[StatDEF], lbRed[StatSPD] = 45_000_000, 9_500_000, 4_200_000, 150
	lbGold[StatHP], lbGold[StatATK], lbGold[StatDEF], lbGold[StatSPD] = 420_000_000, 92_000_000, 40_000_000, 180
	lbGold[StatCritRate], lbGold[StatCritDmg] = 0.65, 2.55

	enemy[StatHP], enemy[StatATK], enemy[StatDEF], enemy[StatSPD] = 180_000_000, 32_000_000, 16_000_000, 130

	req := BattleRequest{
		Seed:      2026,
		SceneType: "sheji_city",
		Attackers: []SquadUnit{
			{UnitID: "a1", GeneralID: 3401, Name: "骁锐·吕布", Level: 200, Troop: TroopCav, SoldierCount: 80, Stats: lbBlue},
			{UnitID: "a2", GeneralID: 4401, Name: "破军·吕布", Level: 200, Troop: TroopCav, SoldierCount: 110, Stats: lbPurple},
			{UnitID: "a3", GeneralID: 5404, Name: "辕门射戟·吕布", Level: 200, Troop: TroopArcher, SoldierCount: 150, Stats: lbRed},
			{UnitID: "a4", GeneralID: 6401, Name: "戟破苍穹·吕布", Level: 200, Troop: TroopCav, SoldierCount: 200, Stats: lbGold},
		},
		Defenders: []SquadUnit{
			{UnitID: "d1", GeneralID: 5104, Name: "短歌行·曹操", Level: 200, Troop: TroopShield, SoldierCount: 150, Stats: enemy},
		},
	}

	r1 := Simulate(req)
	r2 := Simulate(req)
	if r1.WinnerSide != 0 {
		t.Fatalf("expected four-LuBu team to win, got winner=%d", r1.WinnerSide)
	}
	if r1.TotalTicks != r2.TotalTicks || len(r1.Events) != len(r2.Events) {
		t.Fatalf("expected deterministic replay with same seed")
	}
}
