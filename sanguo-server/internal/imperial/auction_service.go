package imperial

import (
	"context"
	"math"
	"math/big"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

func (s *Service) bid(ctx context.Context, p account.State, w *warWeek, c Command, now time.Time) (Result, error) {
	if !w.Settled || !s.rules.during(now, "auction") {
		return Result{}, ErrLocked
	}
	id := c.Legion
	if id == 0 {
		id = p.LegionID
	}
	house, ok := w.Auction[id]
	if !ok {
		return Result{}, ErrNotFound
	}
	found := slices.ContainsFunc(house.Eligible, func(e contribution) bool { return e.Role == p.Role })
	if !found {
		return Result{}, ErrPermission
	}
	if c.Index < 1 || c.Index > len(house.Lots) {
		return Result{}, ErrInvalid
	}
	pos := c.Index - 1
	lot := house.Lots[pos]
	if lot.Done {
		return Result{}, ErrConflict
	}
	profile := s.rules.lot[lot.ID]
	price := c.Amount
	if c.Buyout {
		price = profile.Buyout
	}
	if !validBid(price, lot.Price, profile, s.rules.war.Auction.Raise, c.Buyout) {
		return Result{}, ErrInvalid
	}
	trace := []string{"auction", strconv.Itoa(w.Week), strconv.FormatInt(id, 10), strconv.Itoa(pos), c.RequestID}
	pay := price
	if lot.Buyer == p.Role {
		pay -= lot.Price
	}
	if err := s.move(ctx, p.Role, ledgerID(append(trace, "debit")...), "auction.freeze", inventory.Delta{Asset: inventory.Gold, Amount: -pay}); err != nil {
		return Result{}, err
	}
	if lot.Buyer.RoleID != 0 && lot.Buyer != p.Role {
		if err := s.move(ctx, lot.Buyer, ledgerID(append(trace, strconv.FormatInt(p.RoleID, 10), "refund")...), "auction.refund",
			inventory.Delta{Asset: inventory.Gold, Amount: lot.Price}); err != nil {
			return Result{}, err
		}
	}
	lot.Buyer, lot.Price = p.Role, price
	if price == profile.Buyout {
		if err := s.closeLot(ctx, *w, house, pos, lot, now); err != nil {
			return Result{}, err
		}
		lot.Done = true
	}
	house.Lots[pos] = lot
	w.Auction[id] = house
	return resultData(lot)
}

func validBid(price, previous int64, lot lotRule, raise int64, buyout bool) bool {
	if buyout {
		return price == lot.Buyout && price > previous
	}
	return price >= nextBid(previous, lot.Start, raise) && price <= lot.Buyout
}

func nextBid(current, starting, step int64) int64 {
	if current == 0 {
		return starting
	}
	numerator := new(big.Int).Mul(big.NewInt(current), big.NewInt(step))
	numerator.Add(numerator, big.NewInt(9999))
	increment := numerator.Div(numerator, big.NewInt(10000))
	if !increment.IsInt64() || increment.Int64() > math.MaxInt64-current {
		return math.MaxInt64
	}
	return current + max(1, increment.Int64())
}

func multiplyQuotient(a, b, c int64) int64 {
	if a < 0 || b < 0 || c <= 0 {
		return 0
	}
	result := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	result.Div(result, big.NewInt(c))
	if !result.IsInt64() {
		return math.MaxInt64
	}
	return result.Int64()
}

func sortContributions(rows []contribution) {
	slices.SortFunc(rows, func(a, b contribution) int {
		if a.Points != b.Points {
			return compare(b.Points, a.Points)
		}
		if a.Reached != b.Reached {
			return compare(a.Reached, b.Reached)
		}
		return compare(a.Role.RoleID, b.Role.RoleID)
	})
}

type dividend struct {
	Role      model.Role
	Amount    int64
	Remainder int64
	Position  int
}

func splitAuction(amount int64, eligible []contribution, cfg auctionRules) []dividend {
	if amount <= 0 || len(eligible) == 0 {
		return nil
	}
	eligible = slices.Clone(eligible)
	sortContributions(eligible)
	pool := multiplyQuotient(amount, 10000-cfg.Tax, 10000)
	count := int64(len(eligible))
	top := int64(min(len(eligible), cfg.Top))
	weightSum := top*cfg.TopWeight + (count-top)*cfg.BaseWeight
	if weightSum <= 0 {
		return nil
	}
	divisor := big.NewInt(weightSum)
	parts := make([]dividend, 0, len(eligible))
	var paid int64
	for i, row := range eligible {
		weight := cfg.BaseWeight
		if int64(i) < top {
			weight = cfg.TopWeight
		}
		value := new(big.Int).Mul(big.NewInt(pool), big.NewInt(weight))
		quotient, remainder := new(big.Int), new(big.Int)
		quotient.QuoRem(value, divisor, remainder)
		part := dividend{Role: row.Role, Amount: quotient.Int64(), Remainder: remainder.Int64(), Position: i}
		paid += part.Amount
		parts = append(parts, part)
	}
	order := slices.Clone(parts)
	slices.SortFunc(order, func(a, b dividend) int {
		if a.Remainder != b.Remainder {
			return compare(b.Remainder, a.Remainder)
		}
		if a.Position != b.Position {
			return a.Position - b.Position
		}
		return compare(a.Role.RoleID, b.Role.RoleID)
	})
	for remain := int64(0); remain < pool-paid && remain < int64(len(order)); remain++ {
		parts[order[remain].Position].Amount++
	}
	return parts
}

func (s *Service) closeLot(ctx context.Context, w warWeek, house auctionHouse, index int, lot auctionLot, at time.Time) error {
	if lot.Done || lot.Buyer.RoleID == 0 {
		return nil
	}
	profile := s.rules.lot[lot.ID]
	base := []string{"auction.settlement", strconv.Itoa(w.Week), strconv.FormatInt(house.Legion, 10), strconv.Itoa(index)}
	if err := s.mail.EnqueuePurchase(ctx, lot.Buyer, ledgerID(append(base, "item")...), "军团拍卖成交", []inventory.Delta{{Asset: profile.Item, Amount: profile.Quantity}}); err != nil {
		return err
	}
	var distributed int64
	for _, share := range splitAuction(lot.Price, house.Eligible, s.rules.war.Auction) {
		if share.Amount == 0 {
			continue
		}
		if err := s.mail.Enqueue(ctx, share.Role, ledgerID(append(base, "dividend")...), "军团拍卖分红", []inventory.Delta{{Asset: inventory.Gold, Amount: share.Amount}}); err != nil {
			return err
		}
		distributed += share.Amount
	}
	if s.worldAnalytics != nil {
		fact := model.AuctionSettlement{Season: w.Week, AuctionID: strconv.Itoa(w.Week) + ":" + strconv.FormatInt(house.Legion, 10), LotID: lot.ID,
			LotSlot: index + 1, PriceGold: lot.Price, TaxGold: lot.Price - distributed, PaidGold: distributed}
		return s.worldAnalytics.RecordWorldFact(ctx, model.WorldFact{ID: model.EventKey("imperial.auction.settle", ledgerID(base...)), Role: lot.Buyer, At: at, Payload: fact})
	}
	return nil
}
