package liveops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

// The leading ! cannot appear in a client request ID. Keep these records
// independent of the original successful client receipt.
func entitlementClaimReceipt(source string) string {
	return "!" + commercialKey("paid.entitlement.claim", source)
}

func (s *Commercial) saveEntitlementClaim(ctx context.Context, role model.Role, source string, delivered, repaid []inventory.Delta) error {
	id := entitlementClaimReceipt(source)
	result, err := commercialResult(orderFulfillment{Delivered: delivered, Repaid: repaid})
	if err != nil {
		return err
	}
	return s.repo.SaveReceipt(ctx, role, id, sha256.Sum256([]byte(id)), result)
}

type refundableEntitlement struct {
	period string
	fund   bool
	base   bool
	plus   bool
}

func (s *Commercial) refundableEntitlements(ctx context.Context, role model.Role, row paymentRow) (refundableEntitlement, error) {
	if row.SKU == "growth_fund" {
		orders, err := s.repo.PaidEntitlements(ctx, role, time.Time{}, time.Time{})
		return refundableEntitlement{period: "lifetime", fund: orders[row.SKU]}, err
	}
	if !isPassSKU(row.SKU) {
		return refundableEntitlement{}, nil
	}
	state, err := s.accounts.Progress(ctx, role)
	if err != nil {
		return refundableEntitlement{}, err
	}
	period, effective, err := s.paidPassState(ctx, state, time.UnixMicro(row.PaidMicros))
	if err != nil {
		return refundableEntitlement{}, err
	}
	premium, plus := passAccess(effective)
	return refundableEntitlement{period: period, base: premium, plus: plus}, nil
}

func (s *Commercial) addLostEntitlementDebt(ctx context.Context, role model.Role, row paymentRow,
	before refundableEntitlement, profile *commercialProfile) error {
	if !before.fund && !before.base && !before.plus {
		return nil
	}
	after, err := s.refundableEntitlements(ctx, role, row)
	if err != nil || before == after {
		return err
	}
	claimed, err := s.repo.Buckets(ctx, role, before.period)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(claimed))
	for key, count := range claimed {
		if count > 0 && (before.fund && !after.fund && strings.HasPrefix(key, "fund:") ||
			before.base && !after.base && strings.HasPrefix(key, "pass:premium:") ||
			before.plus && !after.plus && strings.HasPrefix(key, "pass:plus:")) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		if err := s.addEntitlementClaimDebt(ctx, role, before.period, key, profile); err != nil {
			return err
		}
	}
	return nil
}

func (s *Commercial) addEntitlementClaimDebt(ctx context.Context, role model.Role, period, key string, profile *commercialProfile) error {
	marker := "debt:" + key
	count, err := s.repo.Bucket(ctx, role, period, marker)
	if err != nil || count != 0 {
		return err
	}
	source := commercialKey(period, key)
	id := entitlementClaimReceipt(source)
	hash, receipt, found, err := s.repo.Receipt(ctx, role, id)
	if err != nil {
		return err
	}
	if found {
		if hash != sha256.Sum256([]byte(id)) {
			return ErrCommercialConflict
		}
		var grant orderFulfillment
		if err := json.Unmarshal(receipt.Data, &grant); err != nil {
			return err
		}
		if err := addCommercialDebt(profile, grant.Delivered); err != nil {
			return err
		}
		if err := addCommercialDebt(profile, grant.Repaid); err != nil {
			return err
		}
	} else if history, ok := s.repo.(interface {
		PaidClaimLedger(context.Context, model.Role, string, string) ([]inventory.Delta, error)
	}); ok {
		kind := "pass"
		if strings.HasPrefix(key, "fund:") {
			kind = "fund"
		}
		grants, err := history.PaidClaimLedger(ctx, role, source, kind)
		if err != nil {
			return err
		}
		if err := addCommercialDebt(profile, grants); err != nil {
			return err
		}
	}
	return s.repo.PutBucket(ctx, role, period, marker, 1)
}

// Legacy receipts do not link the client request ID to the entitlement. The
// inventory source is deterministic. Only actual positive ledger lines count.
func (r *CommercialRepo) PaidClaimLedger(ctx context.Context, role model.Role, source, kind string) ([]inventory.Delta, error) {
	const query = `SELECT currency_type,delta FROM currency_ledger
WHERE origin_server_id=? AND player_id=? AND request_id=? AND reason=? AND delta>0
ORDER BY line_no`
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, role.OriginServerID, role.RoleID, source, "commercial."+kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var grants []inventory.Delta
	for rows.Next() {
		var grant inventory.Delta
		if err := rows.Scan(&grant.Asset, &grant.Amount); err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}
