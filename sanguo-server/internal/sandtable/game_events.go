package sandtable

import (
	"context"
	"fmt"
	"sanguo-server/internal/model"
	"time"
)

func (s *Service) recordAction(ctx context.Context, state *ShardState, seat uint8, c Command, before int64, at time.Time) error {
	p := &state.Seats[seat-1]
	event := model.GameEvent{ID: model.EventKey("sandtable.action", c.RequestID), At: at}
	switch c.Action {
	case "march", "scout", "build_camp", "resupply", "tactic":
		event.Progress = []model.ProgressFact{{Metric: "sandtable_action", Amount: 1}}
	}
	if p.Score > before {
		event.Contests = []model.ContestFact{{Metric: "sandtable_score", Score: p.Score, Absolute: true}}
	}
	if len(event.Progress)+len(event.Contests) == 0 {
		return nil
	}
	return s.events.RecordGameEvent(ctx, p.Role, event)
}

func (s *Service) recordScheduledScores(ctx context.Context, state *ShardState, scores *[SeatCount]int64, at int64) error {
	for i, p := range state.Seats {
		if p.AI != 0 || p.Role.RoleID <= 0 || p.Score <= scores[i] {
			continue
		}
		key := fmt.Sprintf("%d:%d:%d", state.ID, at, p.Score)
		event := model.GameEvent{ID: model.EventKey("sandtable.score", key), At: time.Unix(at, 0), Contests: []model.ContestFact{{Metric: "sandtable_score", Score: p.Score, Absolute: true}}}
		if err := s.events.RecordGameEvent(ctx, p.Role, event); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) markFinalActive(ctx context.Context, state *ShardState, at int64) error {
	fence := state.Start + int64(s.rules.stages[3].Hour)*3600
	if state.FinalAnnounced || at < fence {
		return nil
	}
	for i, p := range state.Seats {
		if p.AI != 0 || p.Role.RoleID <= 0 {
			continue
		}
		key := fmt.Sprintf("%d:%d:%d", state.ID, fence, i+1)
		event := model.GameEvent{ID: model.EventKey("sandtable.final.active", key), At: time.Unix(fence, 0), Contests: []model.ContestFact{{Metric: "sandtable_final_active", Score: 1}}}
		if err := s.events.RecordGameEvent(ctx, p.Role, event); err != nil {
			return err
		}
		break
	}
	state.FinalAnnounced = true
	return nil
}

func (s *Service) terrainEvent(ctx context.Context, state *ShardState, role model.Role, key string, node uint8, at time.Time, text string) error {
	return s.events.RecordGameEvent(ctx, role, model.GameEvent{ID: key, At: at, Notice: &model.GameNotice{
		Kind: "terrain_highlight", Subject: fmt.Sprintf("%d:%d", state.ID, node), Text: text, Entry: "sandtable",
	}})
}

func (s *Service) defeatHighlight(ctx context.Context, state *ShardState, winner, victim, node uint8, at int64) error {
	if s.events == nil {
		return nil
	}
	a, d := state.Seats[winner-1], state.Seats[victim-1]
	if a.Role.RoleID <= 0 || a.AI != 0 || d.Role.RoleID <= 0 || d.AI != 0 || d.Score < s.rules.config.Score.Minimum {
		return nil
	}
	board := standings(state, s.rules.config.Score.Minimum)
	if len(board) == 0 || board[0].RoleID != d.Role.RoleID {
		return nil
	}
	key := fmt.Sprintf("%d:%d:%d", state.ID, state.Sequence, d.Role.RoleID)
	return s.terrainEvent(ctx, state, a.Role, model.EventKey("sandtable.leader.defeat", key), node, time.Unix(at, 0), "九州沙盘榜首的部队被击败")
}
