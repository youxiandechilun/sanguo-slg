package battle

import "strings"

// 地图事务由对应沙盘服务处理。这些事件没有战斗实例可改写，不在方阵回放中发放地图资源。
const worldOnlyRules = " map_march_begin:march_mod map_formation_active:extend_vision camp_flooded:camp_flood_guard map_flood_enter:flood_march map_bandit_win:token_drop supply_line_cut_by_army:rally fire_spread_tick:spread_immunity city_garrison_begin:delay_fatigue map_tactic_cast:tactic_power map_tactic_cast:tactic_bonus "
const ordinaryActiveEffects = " direct_damage pierce cleave shield bash rush area_damage weaken burn_attack execute multihit break_def stun heal freeze paralyze poison charm blind taunt haste reflect_guard duel spread_fire detonate_s08 lifedrain cleanse_heal double_arrow silence fear heal_rage rebound last_stand countercut "
const sharedEffects = " buff_def buff_atk buff_ranged buff_speed buff_offense buff_dodge buff_lifesteal buff_heal stack_atk stack_skill_up reduce_def rage_restore initial_rage opening_strike ordinary_burn kindle spread_s08 shield heal water_training steal_rage prevent_death reflect splash reflect_ranged freeze fear execute link buff_cc_res stagger weaken extra_shot self_shield control_immunity buff_pen poison sacrifice pen_boost extra_arrow riposte inspire crisis_heal strip heal_penalty pursuit cleanse focus "
const scrollEffects = " final_damage fire_resist water_specialist water_shield supply_damage bandit_hunt siege_bonus mitigate_supply initial_rage_crit counter_ambush opening_haste_rage penetration break_def desperation cleanse_heal mountain archery kill_recover hold_city "

func supportsRule(profile string, r abilityRule) bool {
	if r.Effect == "damage" && r.Event == "ultimate_cast" || r.Effect == "opening_haste" && r.Event == "battle_start" {
		return true
	}
	if uniqueEffects[profile+":"+r.Effect] != nil || uniqueEffects[r.Effect] != nil {
		return true
	}
	if strings.Contains(worldOnlyRules, " "+r.Event+":"+r.Effect+" ") {
		return true
	}
	if strings.HasPrefix(profile, "u.") && r.Event == "ultimate_cast" {
		return strings.Contains(ordinaryActiveEffects, " "+r.Effect+" ")
	}
	if strings.HasPrefix(profile, "s.") && strings.Contains(scrollEffects, " "+r.Effect+" ") {
		return true
	}
	return strings.Contains(sharedEffects, " "+r.Effect+" ")
}
