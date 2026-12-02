package growth

import (
	"context"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type OwnedHeroLevel struct {
	GeneralID int
	Level     int
}

type HeroLevelReader interface {
	OwnedLevelsBelow(context.Context, model.Role, int) ([]OwnedHeroLevel, error)
}

type UpgradeBalances interface {
	Balances(context.Context, model.Role, []string) (map[string]int64, error)
}

func (r *OperationRules) HeroUpgradeAssets() []string {
	rows := r.modules[1].Costs
	assets := make([]string, 0, len(rows))
	for _, row := range rows {
		assets = append(assets, row.Asset)
	}
	return assets
}

// CountAffordableHeroUpgrades counts candidates independently. It observes
// the same balance for each so the badge answers which heroes can be upgraded next.
func (r *OperationRules) CountAffordableHeroUpgrades(ctx context.Context, role model.Role, accountLevel int, roster HeroLevelReader, wallet UpgradeBalances) (int, error) {
	module := r.modules[1]
	capacity := min(accountLevel, r.cap, module.Cap)
	if capacity <= module.Start {
		return 0, nil
	}
	owned, err := roster.OwnedLevelsBelow(ctx, role, capacity)
	if err != nil || len(owned) == 0 {
		return 0, err
	}
	var available map[string]int64
	if assets := r.HeroUpgradeAssets(); len(assets) > 0 {
		available, err = wallet.Balances(ctx, role, assets)
		if err != nil {
			return 0, err
		}
	}
	type priceStatus struct{ checked, payable bool }
	checks := make([]priceStatus, capacity-module.Start)
	total := 0
	for _, hero := range owned {
		level := max(hero.Level, module.Start)
		if r.generals[hero.GeneralID].ID == 0 || level >= capacity {
			continue
		}
		entry := &checks[level-module.Start]
		if !entry.checked {
			costs, err := tableCost(module, level, level+1)
			if err != nil {
				return 0, err
			}
			entry.checked, entry.payable = true, payableLevelCost(available, costs)
		}
		if entry.payable {
			total++
		}
	}
	return total, nil
}

func payableLevelCost(available map[string]int64, costs []inventory.Delta) bool {
	for i, payment := range costs {
		balance := available[payment.Asset]
		for _, previous := range costs[:i] {
			if previous.Asset == payment.Asset {
				balance += previous.Amount
			}
		}
		if balance < -payment.Amount {
			return false
		}
	}
	return true
}
