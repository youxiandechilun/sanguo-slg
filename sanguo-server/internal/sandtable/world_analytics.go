package sandtable

import (
	"context"
	"fmt"
	"time"

	"sanguo-server/internal/model"
)

func (s *Service) loadWorldMap(ctx context.Context, key MapKey) (*ShardState, error) {
	state, err := s.repo.Map(ctx, key)
	if err == nil {
		state.captureWorld = s.worldAnalytics != nil
	}
	return state, err
}

func (s *Service) saveWorldMap(ctx context.Context, state *ShardState) error {
	if len(state.worldScores) == 0 {
		return s.repo.SaveMap(ctx, state)
	}
	facts := make([]model.WorldFact, 0, len(state.worldScores))
	for _, scored := range state.worldScores {
		role := state.Seats[scored.Seat-1].Role
		role.ServerID = state.Server
		source := model.EventKey("sandtable.score.source", fmt.Sprintf("%d:%d", state.ID, scored.Sequence))
		fact := model.SandtableScore{SourceEventID: source, Season: state.Week, Shard: state.Number, Reason: scored.Reason, Delta: scored.Points}
		facts = append(facts, model.WorldFact{ID: model.EventKey("sandtable.score", source), Role: role, At: time.Unix(scored.At, 0), Payload: fact})
	}
	if err := s.worldAnalytics.RecordWorldFacts(ctx, facts); err != nil {
		return err
	}
	state.worldScores = nil
	return s.repo.SaveMap(ctx, state)
}

func affectedFighters(state *ShardState, node uint8, ward int) int {
	if !state.captureWorld {
		return 0
	}
	count := 0
	for i := range state.Seats {
		p := &state.Seats[i]
		if p.Eliminated {
			continue
		}
		for j := range p.Teams {
			a := &p.Teams[j]
			if a.Position != node || a.Arrival != 0 {
				continue
			}
			for _, unit := range a.Units {
				if unit.HP > 0 && (ward == 0 || unit.Unit.StratagemID != ward) {
					count++
				}
			}
		}
	}
	return count
}
