package liveops

import (
	"context"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

func (s *Commercial) WithPassInvalidator(changed func(context.Context, model.Role)) {
	s.passChanged = changed
}

func isPassSKU(sku string) bool {
	return sku == "season_pass_base" || sku == "season_pass_plus" || sku == "season_pass_upgrade"
}

func passAccess(values map[string]int64) (premium, plus bool) {
	plus = values["sku:season_pass_plus"] > 0 || values["sku:season_pass_upgrade"] > 0
	return plus || values["sku:season_pass_base"] > 0, plus
}

func passClaimKey(track string, tier int) string {
	return "pass:" + track + ":" + strconv.Itoa(tier)
}

func (s *Commercial) PassRedPoint(ctx context.Context, state account.State, at time.Time) (int, error) {
	pass := s.rules.spec.Pass
	period, err := purchasePeriod("season", state.OpenedAt, at, pass.Days)
	if err != nil {
		return 0, err
	}
	values, err := s.repo.Buckets(ctx, state.Role, period)
	if err != nil {
		return 0, err
	}
	premium, plus := passAccess(values)
	level := int(min(values["experience"]/pass.ExpLevel, int64(pass.Max)))
	count := 0
	for tier := 1; tier <= level; tier++ {
		row := pass.Levels[tier-1]
		if len(row.Free) != 0 && values[passClaimKey("free", tier)] == 0 {
			count++
		}
		if premium && len(row.Premium) != 0 && values[passClaimKey("premium", tier)] == 0 {
			count++
		}
		if plus && len(row.Plus) != 0 && values[passClaimKey("plus", tier)] == 0 {
			count++
		}
	}
	return count, nil
}
