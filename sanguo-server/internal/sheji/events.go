package sheji

import (
	"context"
	"fmt"
	"math"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"time"
)

func (s *Service) recordCityAccrual(ctx context.Context, city City, week int, from time.Time, remainder int64) error {
	until := city.LastPaid
	rate := int64(s.rules.cities[city.ID-1].Score)
	for start := from; start.Before(until); {
		edge := clock.DayStart(start).AddDate(0, 0, 1)
		end := edge
		if end.After(until) {
			end = until
		}
		seconds := secondsBetween(start, end)
		if seconds <= 0 {
			break
		}
		product, err := amountProduct(rate, seconds)
		if err != nil || product > math.MaxInt64-remainder {
			return ErrInvalid
		}
		product += remainder
		at := end
		if end.Equal(edge) {
			at = end.Add(-time.Microsecond)
		}
		key := fmt.Sprintf("%d:%d:%d:%d:%d", city.ID, week, city.Version, start.Unix(), end.Unix())
		event := model.GameEvent{ID: model.EventKey("sheji.accrual", key), At: at, Progress: []model.ProgressFact{{Metric: "city_hold_seconds", Amount: seconds}}}
		if gained := product / hourSeconds; gained > 0 {
			event.Contests = []model.ContestFact{{Metric: "city_score", Score: gained}}
		}
		if err := s.events.RecordGameEvent(ctx, city.Owner, event); err != nil {
			return err
		}
		remainder = product % hourSeconds
		start = end
	}
	return nil
}
