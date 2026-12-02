package main

import (
	"context"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/growth"
	"sanguo-server/internal/liveops"
)

func heroUpgradeReader(rules *growth.OperationRules, roster growth.HeroLevelReader, wallet growth.UpgradeBalances) liveops.RedPointReader {
	return func(ctx context.Context, state account.State, _ time.Time) (int, error) {
		return rules.CountAffordableHeroUpgrades(ctx, state.Role, state.Level, roster, wallet)
	}
}
