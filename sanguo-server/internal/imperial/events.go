package imperial

import (
	"context"
	"fmt"
	"sanguo-server/internal/model"
	"slices"
	"time"
)

func (s *Service) recordFinalParticipation(ctx context.Context, week int, room warRoom) error {
	ids := make([]int64, 0, len(room.Teams))
	for id := range room.Teams {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		team := room.Teams[id]
		if team.Role.RoleID <= 0 {
			continue
		}
		facts := []model.ProgressFact{{Metric: "imperial_participations", Amount: 1}}
		if room.Contributions[id].Points > 0 {
			facts = append(facts, model.ProgressFact{Metric: "imperial_contribution", Amount: 1})
		}
		key := fmt.Sprintf("%d:%d", week, team.Role.RoleID)
		event := model.GameEvent{ID: model.EventKey("imperial.final.result", key), At: time.Unix(room.End, 0).Add(-time.Microsecond), Progress: facts}
		if err := s.events.RecordGameEvent(ctx, team.Role, event); err != nil {
			return err
		}
	}
	return nil
}
