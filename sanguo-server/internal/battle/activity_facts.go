package battle

import "sanguo-server/internal/model"

// AppendActivityFacts adds the outcomes from the perspective of a real participant.
// alreadyDefeated counts enemies carried in with zero HP by persistent army modes.
func (r BattleReplay) AppendActivityFacts(dst []model.ActivityFact, scene string, mySide int, pvp bool, alreadyDefeated int64) []model.ActivityFact {
	dst = append(dst, model.ActivityFact{Metric: "battle_finish", Amount: 1, Subject: scene})
	if r.WinnerSide == mySide {
		dst = append(dst, model.ActivityFact{Metric: "battle_win", Amount: 1, Subject: scene})
		if pvp {
			dst = append(dst, model.ActivityFact{Metric: "pvp_battle_win", Amount: 1, Subject: scene})
		}
	}
	if defeated := r.DefeatedEnemies(mySide) - alreadyDefeated; defeated > 0 {
		dst = append(dst, model.ActivityFact{Metric: "enemies_killed", Amount: defeated, Subject: scene})
	}
	return dst
}
