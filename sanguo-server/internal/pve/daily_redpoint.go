package pve

import (
	"context"
	"slices"
	"time"

	"sanguo-server/internal/account"
)

// DailyAttempts counts the available attempts shared by all tiers of each unlocked daily dungeon.
func (s *Service) DailyAttempts(ctx context.Context, state account.State, now time.Time) (int, error) {
	daily, ok := s.modes[dailyMode].(*dailyModeRules)
	if !ok || !slices.ContainsFunc(daily.tiers, func(tier dailyTier) bool {
		return state.Level >= tier.Level
	}) {
		return 0, nil
	}
	player := Player{State: state, Now: now}
	first := slices.IndexFunc(daily.definitions, func(definition dailyDefinition) bool {
		return dailyUnlocked(player, definition)
	})
	if first < 0 {
		return 0, nil
	}
	progress, err := daily.load(ctx, player)
	if err != nil {
		return 0, err
	}
	count := daily.remaining(progress.Dungeons[daily.definitions[first].ID])
	for _, definition := range daily.definitions[first+1:] {
		if dailyUnlocked(player, definition) {
			count += daily.remaining(progress.Dungeons[definition.ID])
		}
	}
	return count, nil
}
