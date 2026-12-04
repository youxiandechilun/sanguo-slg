package liveops

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

func (s *Commercial) HandlePayment(ctx context.Context, raw []byte, signature string) (CommercialResult, error) {
	if len(s.paymentKey) < 32 {
		return CommercialResult{}, ErrPaymentDisabled
	}
	if len(raw) == 0 || len(raw) > 32<<10 || !verifyPaymentSignature(s.paymentKey, raw, signature) {
		return CommercialResult{}, ErrPaymentSignature
	}
	var n PaymentNotice
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&n); err != nil || d.Decode(&json.RawMessage{}) != io.EOF {
		return CommercialResult{}, ErrCommercialInvalid
	}
	now := s.now().UTC()
	if !safeCommercialRole(n.Role) || !commercialValidKey(n.Channel, 32) || !commercialValidKey(n.Order, 128) ||
		!commercialValidKey(n.SKU, 64) || n.PaidFen <= 0 || n.PaidAt.IsZero() || n.IssuedAt.IsZero() ||
		n.IssuedAt.Before(now.Add(-5*time.Minute)) || n.IssuedAt.After(now.Add(5*time.Minute)) || n.PaidAt.After(n.IssuedAt) ||
		n.PaidAt.UnixMicro() <= 0 {
		return CommercialResult{}, ErrCommercialInvalid
	}
	if n.Event != "paid" && n.Event != "refunded" || n.Event == "paid" && n.RefundAt != nil || n.Event == "refunded" &&
		(n.RefundAt == nil || n.RefundAt.Before(n.PaidAt) || n.RefundAt.After(n.IssuedAt)) {
		return CommercialResult{}, ErrCommercialInvalid
	}
	var out CommercialResult
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		current, err := s.repo.CurrentRole(ctx, n.Role.OriginServerID, n.Role.RoleID)
		if err != nil {
			return err
		}
		if err := s.repo.LockRole(ctx, current); err != nil {
			return err
		}
		row, found, err := s.repo.Order(ctx, n.Channel, n.Order)
		if err != nil {
			return err
		}
		if found && (row.Role != n.Role || row.SKU != n.SKU || row.PaidFen != n.PaidFen || row.PaidMicros != n.PaidAt.UnixMicro()) {
			return ErrCommercialConflict
		}
		if n.Event == "paid" && found || n.Event == "refunded" && found && row.RefundMicros > 0 {
			if n.Event == "refunded" && row.RefundEventMicros != n.RefundAt.UnixMicro() {
				return ErrCommercialConflict
			}
			out, err = paymentAck(row)
			return err
		}
		if n.Event == "refunded" && !found {
			return ErrCommercialMissing
		}
		if !found && n.Role.ServerID != current.ServerID {
			windows, err := s.repo.MergeWindows(ctx, current.ServerID)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(windows, func(w MergeWindow) bool { return n.PaidAt.Before(w.Opened) }) {
				return ErrCommercialMaintenance
			}
		}
		meta, err := s.repo.Profile(ctx, current)
		if err != nil {
			return err
		}
		boards, err := s.paymentRankBefore(ctx, n.Role.ServerID, n.PaidAt, now)
		if err != nil {
			return err
		}
		posted := s.now().UTC()
		if n.Event == "refunded" {
			row, err = s.refund(ctx, current, meta, row, *n.RefundAt, posted)
		} else {
			player, progressErr := s.accounts.Progress(ctx, current)
			if progressErr != nil {
				return progressErr
			}
			row, err = s.pay(ctx, player, n, meta, posted)
		}
		if err != nil {
			return err
		}
		if err := s.paymentRankAfter(ctx, current, boards, n.Channel, n.Order, n.Event, posted); err != nil {
			return err
		}
		if s.events != nil {
			paidAt := time.UnixMicro(row.PaidMicros)
			payment := model.GameEvent{ID: model.EventKey("commercial."+n.Event, n.Channel+"\x00"+n.Order), At: paidAt}
			if n.Event == "refunded" {
				// Reduce the day and activity cycle that contained the original payment.
				payment.Activities = []model.ActivityFact{{Metric: "recharge_fen", Amount: -row.PaidFen, Subject: row.SKU}}
			} else {
				payment.Activities = []model.ActivityFact{
					{Metric: "recharge_fen", Amount: row.PaidFen, Subject: row.SKU},
					{Metric: "recharge_orders", Amount: 1, Subject: row.SKU},
				}
			}
			if err := s.events.RecordGameEvent(ctx, current, payment); err != nil {
				return err
			}
		}
		if s.passChanged != nil && isPassSKU(n.SKU) {
			s.passChanged(ctx, current)
		}
		out, err = paymentAck(row)
		return err
	})
	if err != nil {
		return CommercialResult{}, err
	}
	return out, nil
}

func verifyPaymentSignature(key, raw []byte, value string) bool {
	proof, ok := strings.CutPrefix(value, "v1=")
	if !ok || len(proof) != 2*sha256.Size {
		return false
	}
	bytesValue, err := hex.DecodeString(proof)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	_, err = mac.Write([]byte("sanguo-payment-v1\n"))
	if err != nil {
		return false
	}
	_, err = mac.Write(raw)
	return err == nil && hmac.Equal(bytesValue, mac.Sum(nil))
}

func paymentAck(row paymentRow) (CommercialResult, error) {
	return commercialResult(struct {
		Channel string `json:"channel"`
		Order   string `json:"order_id"`
		State   string `json:"state"`
	}{row.Channel, row.Order, map[bool]string{true: "refunded", false: "paid"}[row.RefundMicros > 0]})
}

func (s *Commercial) pay(ctx context.Context, p account.State, n PaymentNotice, meta commercialProfile, now time.Time) (paymentRow, error) {
	product := s.rules.products[n.SKU]
	if product.ID == "" || n.PaidFen != product.Price {
		return paymentRow{}, ErrCommercialInvalid
	}
	period, err := purchasePeriod(product.Period, p.OpenedAt, n.PaidAt, s.rules.spec.Pass.Days)
	if err != nil {
		return paymentRow{}, err
	}
	if product.Period == "opening_day" && openDay(p.OpenedAt, n.PaidAt) != product.Day {
		return paymentRow{}, ErrCommercialLocked
	}
	if err := s.checkProduct(ctx, p.Role, product, period); err != nil {
		return paymentRow{}, err
	}
	if n.PaidFen > math.MaxInt64-meta.PaidFen {
		return paymentRow{}, ErrCommercialConflict
	}
	meta.PaidFen += n.PaidFen
	if len(s.rules.spec.First) > 0 && meta.PaidFen >= s.rules.spec.First[0].RMB*100 &&
		(meta.FirstPaidMicros == 0 || meta.FirstPaidMicros > n.PaidAt.UnixMicro()) {
		meta.FirstPaidMicros = n.PaidAt.UnixMicro()
	}
	disburse := append(slices.Clone(product.Grants), product.Immediate...)
	row := paymentRow{Role: n.Role, Channel: n.Channel, Order: n.Order, SKU: n.SKU, PaidFen: n.PaidFen,
		Score: n.PaidFen * s.rules.spec.Conversion / 100, PaidMicros: n.PaidAt.UnixMicro(), PostedMicros: now.UnixMicro()}
	heldPoints := min(row.Score, meta.PointDebt)
	row.Score -= heldPoints
	meta.PointDebt -= heldPoints
	key := commercialKey("payment", n.Channel, n.Order)
	bonus, err := s.singleOrderBonus(ctx, p.Role, n.PaidAt, n.PaidFen)
	if err != nil {
		return row, err
	}
	disburse = append(disburse, bonus...)
	row.Delivered, row.Repaid = applyCommercialDebt(&meta, disburse)
	if err := s.issue(ctx, p.Role, key, "payment", row.Delivered); err != nil {
		return row, err
	}
	if err := s.repo.InsertOrder(ctx, row); err != nil {
		return row, err
	}
	if err := s.repo.SaveProfile(ctx, p.Role, meta); err != nil {
		return row, err
	}
	if target := s.rules.vipFor(meta.PaidFen); target > p.VIP {
		if _, err := s.accounts.UpdateVIP(ctx, p.Role, commercialKey(key, "vip"), target); err != nil {
			return row, err
		}
	}
	return row, nil
}

func (s *Commercial) checkProduct(ctx context.Context, role model.Role, p commercialProduct, period string) error {
	if p.Limit == 0 {
		return nil
	}
	owned, err := s.repo.Buckets(ctx, role, period)
	if err != nil {
		return err
	}
	if owned["sku:"+p.ID] >= p.Limit {
		return ErrCommercialConflict
	}
	for _, id := range p.Excludes {
		if owned["sku:"+id] > 0 {
			return ErrCommercialConflict
		}
	}
	if owned["sku:daily_all"] > 0 && slices.Contains(s.rules.products["daily_all"].Excludes, p.ID) {
		return ErrCommercialConflict
	}
	if p.Prerequisite != "" && owned["sku:"+p.Prerequisite] == 0 {
		return ErrCommercialLocked
	}
	switch p.ID {
	case "season_pass_base":
		if owned["sku:season_pass_plus"] != 0 {
			return ErrCommercialConflict
		}
	case "season_pass_plus":
		if owned["sku:season_pass_base"] != 0 {
			return ErrCommercialConflict
		}
	case "season_pass_upgrade":
		if owned["sku:season_pass_plus"] != 0 {
			return ErrCommercialConflict
		}
	}
	return s.repo.PutBucket(ctx, role, period, "sku:"+p.ID, owned["sku:"+p.ID]+1)
}

func (s *Commercial) singleOrderBonus(ctx context.Context, role model.Role, paidAt time.Time, fen int64) ([]inventory.Delta, error) {
	spec := s.rules.event.Single
	where := "single:" + commerceDay(commerceWeek(paidAt))
	for i := len(spec.Tiers) - 1; i >= 0; i-- {
		row := spec.Tiers[i]
		if fen < row.Fen {
			continue
		}
		bucket := "tier:" + strconv.Itoa(i+1)
		num, err := s.repo.Bucket(ctx, role, where, bucket)
		if err != nil {
			return nil, err
		}
		if num >= spec.Limit {
			return nil, nil
		}
		if err := s.repo.PutBucket(ctx, role, where, bucket, num+1); err != nil {
			return nil, err
		}
		return row.Grants, nil
	}
	return nil, nil
}

func (s *Commercial) refund(ctx context.Context, role model.Role, profile commercialProfile, row paymentRow, refundAt, posted time.Time) (paymentRow, error) {
	refunded := profile.PaidFen - row.PaidFen
	if refunded < 0 {
		return row, ErrCommercialConflict
	}
	before, err := s.refundableEntitlements(ctx, role, row)
	if err != nil {
		return row, err
	}
	if err := addCommercialDebt(&profile, row.Delivered); err != nil {
		return row, err
	}
	if err := addCommercialDebt(&profile, row.Repaid); err != nil {
		return row, err
	}
	withheld := row.PaidFen*s.rules.spec.Conversion/100 - row.Score
	if withheld < 0 || withheld > math.MaxInt64-profile.PointDebt {
		return row, ErrCommercialConflict
	}
	profile.PointDebt += withheld
	if row.Score > 0 {
		paidAt := time.UnixMicro(row.PaidMicros)
		windows, err := s.rankWindows(ctx, row.Role.ServerID, paidAt)
		if err != nil {
			return row, err
		}
		for _, w := range windows {
			if w.Metric != paidMetric || paidAt.Before(w.Start) || !paidAt.Before(w.End) || posted.Before(w.Ready) {
				continue
			}
			buckets, err := s.repo.Buckets(ctx, role, w.Key)
			if err != nil {
				return row, err
			}
			awarded := false
			for key, value := range buckets {
				if value > 0 && (key == "rank" || strings.HasPrefix(key, "milestone:")) {
					awarded = true
					break
				}
			}
			if awarded {
				if row.Score > math.MaxInt64-profile.PointDebt {
					return row, ErrCommercialConflict
				}
				profile.PointDebt += row.Score
				break
			}
		}
	}
	for _, tier := range s.rules.spec.First {
		line := strconv.Itoa(tier.Tier)
		if refunded >= tier.RMB*100 || profile.PaidFen < tier.RMB*100 {
			continue
		}
		claimed, err := s.repo.Bucket(ctx, role, "lifetime", "first:"+line)
		if err != nil {
			return row, err
		}
		if claimed == 0 {
			continue
		}
		_, err = s.oneClaim(ctx, role, "lifetime", "first.debt:"+line)
		if errors.Is(err, ErrCommercialConflict) {
			continue
		}
		if err != nil {
			return row, err
		}
		if err := addCommercialDebt(&profile, tier.Grants); err != nil {
			return row, err
		}
	}
	profile.PaidFen = refunded
	row.RefundMicros, row.RefundEventMicros = posted.UnixMicro(), refundAt.UnixMicro()
	if err := s.repo.RefundOrder(ctx, row); err != nil {
		return row, err
	}
	if err := s.addLostEntitlementDebt(ctx, role, row, before, &profile); err != nil {
		return row, err
	}
	return row, s.repo.SaveProfile(ctx, role, profile)
}
