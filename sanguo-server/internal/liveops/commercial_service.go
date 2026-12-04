package liveops

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type Commercial struct {
	rules             *CommercialRules
	repo              CommercialRepository
	accounts          CommercialAccounts
	assets            CommercialLedger
	roster            CommercialRoster
	mail              CommercialMail
	paymentKey        []byte
	now               func() time.Time
	events            model.EventRecorder
	passChanged       func(context.Context, model.Role)
	rankTitles        openingTitleWriter
	rankTitleEvidence openingTitleEvidence
	rankAnalytics     rechargeRankAnalytics
}

func NewCommercial(rules *CommercialRules, repo CommercialRepository, accounts CommercialAccounts, assets CommercialLedger, roster CommercialRoster,
	mail CommercialMail, paymentKey []byte, now func() time.Time) *Commercial {
	return &Commercial{rules: rules, repo: repo, accounts: accounts, assets: assets, roster: roster, mail: mail, paymentKey: append([]byte(nil), paymentKey...), now: now}
}

func (s *Commercial) WithGameEvents(recorder model.EventRecorder) *Commercial {
	s.events = recorder
	return s
}

type rechargeRankAnalytics interface {
	RecordRechargeRank(context.Context, model.Role, string, time.Time, model.RechargeRankFact) error
}

func (s *Commercial) WithRechargeRankAnalytics(analytics rechargeRankAnalytics) *Commercial {
	s.rankAnalytics = analytics
	return s
}

func commercialKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "commercial:" + base64.RawURLEncoding.EncodeToString(sum[:])
}

func commercialValidKey(value string, limit int) bool {
	if len(value) == 0 || len(value) > limit {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ':' || r == '.' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func safeCommercialRole(role model.Role) bool {
	return role.RoleID > 0 && role.ServerID > 0 && role.OriginServerID > 0
}

func (s *Commercial) Execute(ctx context.Context, role model.Role, c CommercialCommand) (CommercialResult, error) {
	if !safeCommercialRole(role) || len(c.Key) > 128 || len(c.Kind) > 64 || c.Tier < 0 || c.Day < 0 || c.Count < 0 {
		return CommercialResult{}, ErrCommercialInvalid
	}
	switch c.Action {
	case "products":
		return commercialResult(s.rules.spec.Products)
	case "status", "shop", "ranking":
		player, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return CommercialResult{}, err
		}
		if c.Action == "shop" {
			return s.shopState(ctx, player, c.Key, s.now())
		}
		if c.Action == "ranking" {
			return s.rankingState(ctx, player, c.Key, s.now())
		}
		return s.status(ctx, player, s.now())
	}
	if !commercialValidKey(c.RequestID, 64) {
		return CommercialResult{}, ErrCommercialInvalid
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return CommercialResult{}, err
	}
	digest := sha256.Sum256(raw)
	var result CommercialResult
	err = s.repo.Within(ctx, func(ctx context.Context) error {
		if err := s.repo.LockRole(ctx, role); err != nil {
			return err
		}
		previous, out, found, err := s.repo.Receipt(ctx, role, c.RequestID)
		if err != nil {
			return err
		}
		if found {
			if previous != digest {
				return ErrCommercialConflict
			}
			result = out
			return nil
		}
		player, err := s.accounts.Progress(ctx, role)
		if err != nil {
			return err
		}
		switch c.Action {
		case "claim":
			result, err = s.claim(ctx, player, c, s.now())
		case "shop_buy":
			result, err = s.buyOffer(ctx, player, c, s.now())
		default:
			return ErrCommercialInvalid
		}
		if err != nil {
			return err
		}
		if c.Action == "claim" && c.Kind == "pass" && s.passChanged != nil {
			s.passChanged(ctx, role)
		}
		return s.repo.SaveReceipt(ctx, role, c.RequestID, digest, result)
	})
	if err != nil {
		return CommercialResult{}, err
	}
	return result, nil
}

func (s *Commercial) status(ctx context.Context, p account.State, now time.Time) (CommercialResult, error) {
	meta, err := s.repo.Profile(ctx, p.Role)
	if err != nil {
		return CommercialResult{}, err
	}
	_, pass, err := s.paidPassState(ctx, p, now)
	if err != nil {
		return CommercialResult{}, err
	}
	cards, err := s.repo.CardOrders(ctx, p.Role)
	if err != nil {
		return CommercialResult{}, err
	}
	silver := s.cardWindows(cards, "silver_card")
	supreme := s.cardWindows(cards, "supreme_card")
	claims, err := s.claimStatus(ctx, p, meta, pass, silver, supreme, now)
	if err != nil {
		return CommercialResult{}, err
	}
	return commercialResult(struct {
		NetPaidFen      int64            `json:"net_paid_fen"`
		VIP             commercialVIP    `json:"vip"`
		Pass            map[string]int64 `json:"pass"`
		PassLevel       int64            `json:"pass_level"`
		Claims          []claimStatus    `json:"claims"`
		Silver, Supreme []MonthlyWindow
	}{meta.PaidFen, s.rules.perks(p.VIP), pass, pass["experience"] / s.rules.spec.Pass.ExpLevel, claims, silver, supreme})
}

func (s *Commercial) issue(ctx context.Context, role model.Role, key, reason string, grants []inventory.Delta) error {
	var stacks []inventory.Delta
	for i, row := range grants {
		if row.Amount <= 0 {
			return ErrCommercialInvalid
		}
		item := s.rules.items[row.Asset]
		if item.Kind == "general" {
			child := commercialKey(key, "whole", strconv.Itoa(i))
			if err := s.roster.GrantGenerals(ctx, role, child, item.General, row.Amount); err != nil {
				return err
			}
		} else {
			stacks = append(stacks, row)
		}
	}
	if len(stacks) == 0 {
		return nil
	}
	return s.assets.ApplyWithReason(ctx, role, key, "commercial."+reason, stacks)
}

func (s *Commercial) queue(ctx context.Context, role model.Role, key, subject string, grants []inventory.Delta,
	deliver func(context.Context, model.Role, string, string, []inventory.Delta) error,
) error {
	var stacks []inventory.Delta
	for i, row := range grants {
		item := s.rules.items[row.Asset]
		if item.Kind == "general" {
			child := commercialKey(key, "roster.mail", strconv.Itoa(i))
			if err := s.roster.GrantGenerals(ctx, role, child, item.General, row.Amount); err != nil {
				return err
			}
		} else {
			stacks = append(stacks, row)
		}
	}
	return deliver(ctx, role, key, subject, stacks)
}

func (s *Commercial) oneClaim(ctx context.Context, role model.Role, period, key string) (string, error) {
	claimed, err := s.repo.Bucket(ctx, role, period, key)
	if err != nil {
		return "", err
	}
	if claimed != 0 {
		return "", ErrCommercialConflict
	}
	if err := s.repo.PutBucket(ctx, role, period, key, 1); err != nil {
		return "", err
	}
	return commercialKey(period, key), nil
}

func (s *Commercial) takeDebt(meta *commercialProfile, rows []inventory.Delta) []inventory.Delta {
	out, _ := applyCommercialDebt(meta, rows)
	return out
}

func applyCommercialDebt(meta *commercialProfile, rows []inventory.Delta) ([]inventory.Delta, []inventory.Delta) {
	out := make([]inventory.Delta, 0, len(rows))
	var repaid []inventory.Delta
	for _, r := range rows {
		if previous := meta.Debt[r.Asset]; previous > 0 {
			held := min(previous, r.Amount)
			repaid = append(repaid, inventory.Delta{Asset: r.Asset, Amount: held})
			r.Amount -= held
			meta.Debt[r.Asset] -= held
			if meta.Debt[r.Asset] == 0 {
				delete(meta.Debt, r.Asset)
			}
		}
		if r.Amount != 0 {
			out = append(out, r)
		}
	}
	return out, repaid
}

func addCommercialDebt(meta *commercialProfile, rows []inventory.Delta) error {
	if meta.Debt == nil {
		meta.Debt = make(map[string]int64)
	}
	for _, r := range rows {
		old := meta.Debt[r.Asset]
		if r.Amount > math.MaxInt64-old {
			return ErrCommercialConflict
		}
		meta.Debt[r.Asset] = old + r.Amount
	}
	return nil
}
