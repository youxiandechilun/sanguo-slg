package inventory

import (
	"context"
	"slices"
)

// WithBalanceInvalidator binds a startup observer. It receives the mutation
// transaction so it can schedule invalidation after the outer commit.
func (s *Service) WithBalanceInvalidator(assets []string, notify func(context.Context, Role)) *Service {
	s.watchedAssets = slices.Clone(assets)
	s.balanceChanged = notify
	return s
}

func (s *Service) invalidateBalances(ctx context.Context, role Role, lines []LedgerLine) {
	if s.balanceChanged == nil {
		return
	}
	for _, line := range lines {
		if line.Scope == scopeWallet && line.Amount != 0 && slices.Contains(s.watchedAssets, line.Asset) {
			s.balanceChanged(ctx, role)
			return
		}
	}
}

// Balances reads only the requested assets in one wallet view. Missing stacks
// appear as zero. A caller transaction keeps the balance and its own model aligned.
func (s *Service) Balances(ctx context.Context, role Role, assets []string) (map[string]int64, error) {
	if !validRole(role) || len(assets) == 0 || len(assets) > maxMovements {
		return nil, ErrInvalid
	}
	out := make(map[string]int64, len(assets))
	stackIDs := make([]string, 0, len(assets))
	for _, asset := range assets {
		if _, seen := out[asset]; seen {
			continue
		}
		index := walletIndex(asset)
		item := s.catalog.items[asset]
		if item.Kind == "" || item.Kind == "general" || (item.Kind == "progress" && index < 0) {
			return nil, ErrInvalid
		}
		out[asset] = 0
		if index < 0 {
			stackIDs = append(stackIDs, asset)
		}
	}
	err := s.repo.Within(ctx, func(tx context.Context) error {
		wallet, err := s.repo.LockWallet(tx, role)
		if err != nil {
			return err
		}
		for i, asset := range walletAssets {
			if _, requested := out[asset]; requested {
				out[asset] = wallet[i]
			}
		}
		if len(stackIDs) == 0 {
			return nil
		}
		stacks, err := s.repo.Stacks(tx, role, stackIDs)
		if err != nil {
			return err
		}
		for _, row := range stacks {
			out[row.Asset] = row.Amount
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
