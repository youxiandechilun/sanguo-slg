package growth

import (
	"context"
	"slices"
	"testing"

	"sanguo-server/internal/model"
)

type heroUpgradeRosterFunc func(context.Context, model.Role, int) ([]OwnedHeroLevel, error)

func (f heroUpgradeRosterFunc) OwnedLevelsBelow(ctx context.Context, role model.Role, cap int) ([]OwnedHeroLevel, error) {
	return f(ctx, role, cap)
}

type heroUpgradeWalletFunc func(context.Context, model.Role, []string) (map[string]int64, error)

func (f heroUpgradeWalletFunc) Balances(ctx context.Context, role model.Role, assets []string) (map[string]int64, error) {
	return f(ctx, role, assets)
}

func TestHeroUpgradeRedPointUsesCurrentOwnedLevelsAndBalances(t *testing.T) {
	rules := productionOperationRules(t)
	role := model.Role{RoleID: 25, ServerID: 2002, OriginServerID: 1001}
	for _, tt := range []struct {
		name         string
		accountLevel int
		cap          int
		heroes       []OwnedHeroLevel
		balances     map[string]int64
		want         int
		walletReads  int
	}{
		{"both prices met for same-level heroes", 2, 2, []OwnedHeroLevel{{1101, 1}, {1102, 1}, {3401, 2}, {-1, 1}}, map[string]int64{"expbook": 150, "copper": 800}, 2, 1},
		{"experience shortage", 2, 2, []OwnedHeroLevel{{1101, 1}}, map[string]int64{"expbook": 149, "copper": 800}, 0, 1},
		{"copper shortage", 2, 2, []OwnedHeroLevel{{1101, 1}}, map[string]int64{"expbook": 150, "copper": 799}, 0, 1},
		{"at maximum", 200, 200, []OwnedHeroLevel{{1101, 200}, {1102, 1}}, map[string]int64{"expbook": 150, "copper": 800}, 1, 1},
		{"no eligible heroes", 200, 200, nil, nil, 0, 0},
		{"account level one", 1, 0, nil, nil, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rosterReads, walletReads := 0, 0
			roster := heroUpgradeRosterFunc(func(_ context.Context, got model.Role, cap int) ([]OwnedHeroLevel, error) {
				rosterReads++
				if got != role || cap != tt.cap {
					t.Fatalf("roster scope %v cap %d, want %v cap %d", got, cap, role, tt.cap)
				}
				return tt.heroes, nil
			})
			wallet := heroUpgradeWalletFunc(func(_ context.Context, got model.Role, assets []string) (map[string]int64, error) {
				walletReads++
				if got != role || len(assets) != 2 || !slices.Contains(assets, "expbook") || !slices.Contains(assets, "copper") {
					t.Fatalf("balance scope %v assets %v", got, assets)
				}
				return tt.balances, nil
			})
			got, err := rules.CountAffordableHeroUpgrades(context.Background(), role, tt.accountLevel, roster, wallet)
			if err != nil || got != tt.want {
				t.Fatalf("affordable heroes = %d, %v, want %d", got, err, tt.want)
			}
			if walletReads != tt.walletReads || (rosterReads == 1) != (tt.cap > 0) || rosterReads > 1 {
				t.Fatalf("roster reads %d, wallet reads %d", rosterReads, walletReads)
			}
		})
	}
}
