package liveops

import (
	"context"
	"math"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
)

type offerView struct {
	commercialOffer
	CostLimitLeft int64 `json:"remaining"`
	Available     bool  `json:"available"`
	MinimumVIP    int   `json:"min_vip"`
}

type storeView struct {
	ID     string      `json:"shop_id"`
	Name   string      `json:"name"`
	MinVIP int         `json:"min_vip"`
	Offers []offerView `json:"offers"`
}

func (s *Commercial) shopState(ctx context.Context, p account.State, known string, now time.Time) (CommercialResult, error) {
	var groups []storeView
	byPeriod := make(map[string]map[string]int64)
	for _, group := range s.rules.stores {
		if known != "" && known != group.ID {
			continue
		}
		out := storeView{ID: group.ID, Name: group.Name, MinVIP: group.MinVIP}
		for _, raw := range group.Offers {
			offer := s.rules.offers[raw.ID]
			period, err := purchasePeriod(offer.Period, p.OpenedAt, now, s.rules.spec.Pass.Days)
			if err != nil {
				return CommercialResult{}, err
			}
			list := byPeriod[period]
			if list == nil {
				list, err = s.repo.Buckets(ctx, p.Role, period)
				if err != nil {
					return CommercialResult{}, err
				}
				byPeriod[period] = list
			}
			left := max(0, offer.Limit-list["offer:"+offer.ID])
			available := p.VIP >= offer.VIP && openDay(p.OpenedAt, now) >= offer.Day && left > 0
			out.Offers = append(out.Offers, offerView{offer, left, available, offer.VIP})
		}
		groups = append(groups, out)
	}
	if len(groups) == 0 {
		return CommercialResult{}, ErrCommercialMissing
	}
	return commercialResult(groups)
}

func (s *Commercial) buyOffer(ctx context.Context, p account.State, c CommercialCommand, now time.Time) (CommercialResult, error) {
	offer := s.rules.offers[c.Key]
	if offer.ID == "" || c.Count <= 0 {
		return CommercialResult{}, ErrCommercialInvalid
	}
	if p.VIP < offer.VIP || openDay(p.OpenedAt, now) < offer.Day {
		return CommercialResult{}, ErrCommercialLocked
	}
	period, err := purchasePeriod(offer.Period, p.OpenedAt, now, s.rules.spec.Pass.Days)
	if err != nil {
		return CommercialResult{}, err
	}
	box := "offer:" + offer.ID
	bought, err := s.repo.Bucket(ctx, p.Role, period, box)
	if err != nil {
		return CommercialResult{}, err
	}
	if c.Count > offer.Limit-bought {
		return CommercialResult{}, ErrCommercialLocked
	}
	costs, err := scaledCommercial(offer.Price, c.Count, -1)
	if err != nil {
		return CommercialResult{}, err
	}
	grants, err := scaledCommercial(offer.Grants, c.Count, 1)
	if err != nil {
		return CommercialResult{}, err
	}
	if err := s.assets.ApplyWithReason(ctx, p.Role, commercialKey("shop", c.RequestID), "commercial.shop", costs); err != nil {
		return CommercialResult{}, err
	}
	if err := s.issue(ctx, p.Role, commercialKey("shop.reward", c.RequestID), "shop.reward", grants); err != nil {
		return CommercialResult{}, err
	}
	if err := s.repo.PutBucket(ctx, p.Role, period, box, bought+c.Count); err != nil {
		return CommercialResult{}, err
	}
	return commercialResult(struct {
		Remaining int64             `json:"remaining"`
		Grants    []inventory.Delta `json:"grants"`
	}{offer.Limit - bought - c.Count, grants})
}

func scaledCommercial(rows []inventory.Delta, count, sign int64) ([]inventory.Delta, error) {
	out := make([]inventory.Delta, 0, len(rows))
	for _, row := range rows {
		if count <= 0 || row.Amount <= 0 || row.Amount > math.MaxInt64/count {
			return nil, ErrCommercialInvalid
		}
		row.Amount *= count * sign
		out = append(out, row)
	}
	return out, nil
}
