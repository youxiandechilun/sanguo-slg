package inventory

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/model"
)

func (s *Service) recordInventoryFacts(ctx context.Context, role Role, key, reason string, now time.Time, lines []LedgerLine) error {
	if s.events == nil {
		return nil
	}
	event := model.GameEvent{ID: model.EventKey("inventory", key), At: now}
	var activity [8]model.ActivityFact
	event.Activities = activity[:0]
	var shards int64
	for _, line := range lines {
		if metric, amount := activityMovement(reason, line); amount > 0 {
			event.Activities = appendAssetFact(event.Activities, metric, line.Asset, amount)
		}
		if line.Amount <= 0 || line.Scope != scopeWallet {
			continue
		}
		if line.Asset == ShejiCoins {
			event.Progress = append(event.Progress, model.ProgressFact{Metric: "earn_sheji_coins", Amount: line.Amount})
		}
		if strings.HasPrefix(line.Asset, "general_shard_") {
			shards += min(line.Amount, math.MaxInt64-shards)
		}
		if template, found := strings.CutPrefix(line.Asset, "stratagem_"); found {
			if at := strings.IndexByte(template, '@'); at >= 0 {
				template = template[:at]
			}
			if _, err := strconv.Atoi(template); err == nil {
				event.Progress = append(event.Progress, model.ProgressFact{Metric: "observe_owned_stratagem", Amount: 1, Subject: template})
			}
		}
	}
	if shards > 0 {
		event.Progress = append(event.Progress, model.ProgressFact{Metric: "earned_general_shards", Amount: shards})
	}
	if len(event.Progress)+len(event.Activities) == 0 {
		return nil
	}
	return s.events.RecordGameEvent(ctx, role, event)
}

func activityMovement(reason string, line LedgerLine) (string, int64) {
	switch reason {
	case "inventory.claim_overflow", "growth.equip", "growth.materialize", "growth.rebirth":
		// These moves reclaim assets already owned or change their representation.
		return "", 0
	}
	switch line.Scope {
	case scopeWallet:
		if line.Amount < 0 {
			return "asset_spent", -line.Amount
		}
		return "asset_gained", line.Amount
	case scopeOverflow:
		// Count a new grant once, including a portion sent to overflow storage.
		return "asset_gained", line.Amount
	case scopeRoster:
		if reason == "inventory.general_grant" {
			return "asset_gained", line.Amount
		}
	}
	return "", 0
}

func appendAssetFact(facts []model.ActivityFact, metric, asset string, amount int64) []model.ActivityFact {
	for i := range facts {
		fact := &facts[i]
		if fact.Metric == metric && fact.Subject == asset {
			fact.Amount += min(amount, math.MaxInt64-fact.Amount)
			return facts
		}
	}
	return append(facts, model.ActivityFact{Metric: metric, Amount: amount, Subject: asset})
}
