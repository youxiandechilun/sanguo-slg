package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"sanguo-server/internal/model"
)

type GeneralGranter interface {
	GrantGenerals(ctx context.Context, role Role, requestID string, generalID int, quantity int64) error
	GrantGeneralStars(ctx context.Context, role Role, requestID string, generalID, targetStar int) error
}

type StaminaRefresher interface {
	SyncStamina(ctx context.Context, role Role) error
}

type Service struct {
	repo            Repository
	catalog         *Catalog
	generals        GeneralGranter
	staminaRefresh  StaminaRefresher
	legacyEquipment LegacyEquipmentSalvageSource
	now             func() time.Time
	events          model.EventRecorder
	watchedAssets   []string
	balanceChanged  func(context.Context, Role)
}

func NewService(repo Repository, catalog *Catalog) *Service {
	return &Service{repo: repo, catalog: catalog, now: time.Now}
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service { s.events = events; return s }

// WithGeneralGranter connects the roster service before the inventory service accepts requests.
func (s *Service) WithGeneralGranter(granter GeneralGranter) *Service {
	s.generals = granter
	return s
}

// WithStaminaRefresh connects account recovery before the inventory service accepts requests.
func (s *Service) WithStaminaRefresh(refresher StaminaRefresher) *Service {
	s.staminaRefresh = refresher
	return s
}

func (s *Service) Balance(ctx context.Context, role Role, asset string) (int64, error) {
	if !validRole(role) {
		return 0, ErrInvalid
	}
	index := walletIndex(asset)
	if item := s.catalog.items[asset]; item.Kind == "" || item.Kind == "general" || (item.Kind == "progress" && index < 0) {
		return 0, ErrInvalid
	}
	var balance int64
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		wallet, err := s.repo.LockWallet(ctx, role)
		if err != nil {
			return err
		}
		if index >= 0 {
			balance = wallet[index]
			return nil
		}
		rows, err := s.repo.Stacks(ctx, role, []string{asset})
		if err != nil {
			return err
		}
		balance = stackBalance(rows, asset)
		return nil
	})
	return balance, err
}

func (s *Service) List(ctx context.Context, role Role, afterID int64) (Bag, error) {
	if !validRole(role) || afterID < 0 {
		return Bag{}, ErrInvalid
	}
	var bag Bag
	err := s.repo.Within(ctx, func(ctx context.Context) error {
		wallet, err := s.repo.LockWallet(ctx, role)
		if err != nil {
			return err
		}
		stacks, err := s.repo.Stacks(ctx, role, nil)
		if err != nil {
			return err
		}
		parcelPage, err := s.repo.ListOverflow(ctx, role, s.now().UTC(), afterID, overflowPage+1)
		if err != nil {
			return err
		}
		bag.Balances = make([]Balance, 0, len(walletAssets)+len(stacks))
		for i, asset := range walletAssets {
			bag.Balances = append(bag.Balances, Balance{asset, wallet[i]})
		}
		bag.Balances = append(bag.Balances, stacks...)
		bag.Overflow = parcelPage
		if bag.Overflow == nil {
			bag.Overflow = []Parcel{}
		}
		if len(parcelPage) > overflowPage {
			bag.Overflow = parcelPage[:overflowPage]
			bag.NextOverflow = strconv.FormatInt(bag.Overflow[overflowPage-1].ID, 10)
		}
		return nil
	})
	return bag, err
}

func (s *Service) Apply(ctx context.Context, role Role, requestID string, deltas []Delta) error {
	return s.ApplyWithReason(ctx, role, requestID, "inventory.apply", deltas)
}

// ApplyWithReason records the trusted gameplay source of the movement alongside the request ID.
func (s *Service) ApplyWithReason(ctx context.Context, role Role, requestID, reason string, deltas []Delta) error {
	return s.applyWithReason(ctx, role, requestID, reason, deltas, true)
}

// ApplyWithoutOverflow rejects the entire grant when any stack cannot fit its share.
func (s *Service) ApplyWithoutOverflow(ctx context.Context, role Role, requestID, reason string, deltas []Delta) error {
	return s.applyWithReason(ctx, role, requestID, reason, deltas, false)
}

func (s *Service) applyWithReason(ctx context.Context, role Role, requestID, reason string, deltas []Delta, allowOverflow bool) error {
	if len(deltas) == 0 || len(deltas) > maxMovements || !validKey(reason, 64) {
		return ErrInvalid
	}
	namespace := reason
	if !allowOverflow {
		namespace = "no_overflow\x00" + reason
	}
	signature, err := fingerprint(namespace, deltas)
	if err != nil {
		return err
	}
	return s.mutate(ctx, role, requestID, reason, signature, func(ctx context.Context, wallet Wallet, now time.Time) (Mutation, error) {
		if !allowOverflow {
			return s.movementWithoutOverflow(ctx, role, wallet, deltas, now)
		}
		return s.movement(ctx, role, wallet, deltas, now)
	})
}

func (s *Service) Open(ctx context.Context, role Role, requestID string, req OpenRequest) error {
	const reason = "inventory.open"
	signature, err := fingerprint(reason, req)
	if err != nil {
		return err
	}
	return s.repo.Within(ctx, func(ctx context.Context) error {
		var generals []generalGrant
		err := s.mutate(ctx, role, requestID, reason, signature, func(ctx context.Context, wallet Wallet, now time.Time) (Mutation, error) {
			deltas, grants, err := s.catalog.opening(req)
			if err != nil {
				return Mutation{}, err
			}
			if len(grants) > 0 && s.generals == nil {
				return Mutation{}, ErrUnavailable
			}
			if s.staminaRefresh != nil && slices.ContainsFunc(deltas, isStaminaGrant) {
				if err := s.staminaRefresh.SyncStamina(ctx, role); err != nil {
					return Mutation{}, err
				}
				wallet, err = s.repo.LockWallet(ctx, role)
				if err != nil {
					return Mutation{}, err
				}
			}
			generals = grants
			return s.movement(ctx, role, wallet, deltas, now)
		})
		if err != nil {
			return err
		}
		// Settle roster rewards after staging the bag movement so nested shard grants see the staged balances.
		for i, grant := range generals {
			childID := derivedRequestID("inventory/open", requestID, i)
			if grant.targetStar > 0 {
				err = s.generals.GrantGeneralStars(ctx, role, childID, grant.id, grant.targetStar)
			} else {
				err = s.generals.GrantGenerals(ctx, role, childID, grant.id, grant.quantity)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func isStaminaGrant(delta Delta) bool {
	return delta.Asset == Stamina && delta.Amount > 0
}

func (s *Service) Exchange(ctx context.Context, role Role, requestID string, req ExchangeRequest) error {
	const reason = "inventory.exchange"
	signature, err := fingerprint(reason, req)
	if err != nil {
		return err
	}
	return s.mutate(ctx, role, requestID, reason, signature, func(ctx context.Context, wallet Wallet, now time.Time) (Mutation, error) {
		x, exists := s.catalog.exchanges[[2]string{req.From, req.To}]
		if !exists {
			return Mutation{}, ErrInvalid
		}
		debit, err := multiply(x.Cost[0].Amount, req.Units)
		if err != nil {
			return Mutation{}, err
		}
		credit, err := multiply(x.Grants[0].Amount, req.Units)
		if err != nil {
			return Mutation{}, err
		}
		return s.movement(ctx, role, wallet, []Delta{{req.From, -debit}, {req.To, credit}}, now)
	})
}

func (s *Service) ClaimOverflow(ctx context.Context, role Role, requestID string, parcelID int64) error {
	const reason = "inventory.claim_overflow"
	if parcelID <= 0 {
		return ErrInvalid
	}
	signature, err := fingerprint(reason, parcelID)
	if err != nil {
		return err
	}
	return s.mutate(ctx, role, requestID, reason, signature, func(ctx context.Context, _ Wallet, now time.Time) (Mutation, error) {
		parcel, err := s.repo.Overflow(ctx, role, now, parcelID)
		if err != nil {
			return Mutation{}, err
		}
		stacks, err := s.repo.Stacks(ctx, role, []string{parcel.Asset})
		if err != nil {
			return Mutation{}, err
		}
		before := stackBalance(stacks, parcel.Asset)
		take := min(parcel.Amount, s.catalog.stackLimit-before)
		if take <= 0 {
			return Mutation{}, ErrOverflow
		}
		parcel.Amount -= take
		return Mutation{
			Stacks: []Balance{{parcel.Asset, before + take}},
			Claim:  &parcel,
			Lines: []LedgerLine{
				{parcel.Asset, -take, parcel.Amount, scopeOverflow},
				{parcel.Asset, take, before + take, scopeWallet},
			},
		}, nil
	})
}

// RecordGeneralGrant audits the one-time permanent identity posted by the roster service in the same transaction.
func (s *Service) RecordGeneralGrant(ctx context.Context, role Role, requestID string, generalID int) error {
	return s.RecordGeneralGrants(ctx, role, requestID, []int{generalID})
}

func (s *Service) RecordGeneralGrants(ctx context.Context, role Role, requestID string, generalIDs []int) error {
	if len(generalIDs) == 0 || len(generalIDs) > maxMovements {
		return ErrInvalid
	}
	lines := make([]LedgerLine, 0, len(generalIDs))
	for _, generalID := range generalIDs {
		id := "general_" + strconv.Itoa(generalID)
		if s.catalog.items[id].Kind != "general" {
			return ErrInvalid
		}
		lines = append(lines, LedgerLine{id, 1, 1, scopeRoster})
	}
	return s.auditRoster(ctx, role, requestID, "inventory.general_grant", lines)
}

func (s *Service) RecordGeneralStars(ctx context.Context, role Role, requestID string, generalID, delta, after int) error {
	id := strconv.Itoa(generalID)
	if s.catalog.items["general_"+id].Kind != "general" || delta <= 0 || after < delta {
		return ErrInvalid
	}
	line := LedgerLine{"general_star_" + id, int64(delta), int64(after), scopeRoster}
	return s.auditRoster(ctx, role, requestID, "inventory.general_stars", []LedgerLine{line})
}

func (s *Service) auditRoster(ctx context.Context, role Role, requestID, reason string, lines []LedgerLine) error {
	signature, err := fingerprint(reason, lines)
	if err != nil {
		return err
	}
	return s.mutate(ctx, role, requestID, reason, signature, func(context.Context, Wallet, time.Time) (Mutation, error) {
		return Mutation{Lines: lines}, nil
	})
}

func (s *Service) movement(ctx context.Context, role Role, wallet Wallet, deltas []Delta, now time.Time) (Mutation, error) {
	assets, err := s.catalog.movementAssets(deltas)
	if err != nil {
		return Mutation{}, err
	}
	var stacks []Balance
	if len(assets) > 0 {
		stacks, err = s.repo.Stacks(ctx, role, assets)
		if err != nil {
			return Mutation{}, err
		}
	}
	return s.catalog.plan(wallet, stacks, deltas, now)
}

func (s *Service) movementWithoutOverflow(ctx context.Context, role Role, wallet Wallet, deltas []Delta, now time.Time) (Mutation, error) {
	change, err := s.movement(ctx, role, wallet, deltas, now)
	if err == nil && len(change.Overflow) > 0 {
		return Mutation{}, ErrOverflow
	}
	return change, err
}

func (s *Service) mutate(ctx context.Context, role Role, key, reason string, signature [32]byte,
	calculate func(context.Context, Wallet, time.Time) (Mutation, error),
) error {
	if !validRole(role) || !validKey(key, maxRequestID) {
		return ErrInvalid
	}
	return s.repo.Within(ctx, func(ctx context.Context) error {
		// The shared players row is locked first by every role mutation, including nested domain calls.
		wallet, err := s.repo.LockWallet(ctx, role)
		if err != nil {
			return err
		}
		seen, exists, err := s.repo.FindReceipt(ctx, role, key)
		if err != nil {
			return err
		}
		if exists {
			if seen == signature {
				return nil
			}
			return ErrConflict
		}
		now := s.now().UTC()
		mutation, err := calculate(ctx, wallet, now)
		if err != nil {
			return err
		}
		if err := s.repo.Store(ctx, role, Receipt{key, signature, reason, now}, mutation); err != nil {
			return err
		}
		if err := s.recordInventoryFacts(ctx, role, key, reason, now, mutation.Lines); err != nil {
			return err
		}
		s.invalidateBalances(ctx, role, mutation.Lines)
		return nil
	})
}

func fingerprint[T any](reason string, input T) ([32]byte, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return [32]byte{}, fmt.Errorf("inventory: encode receipt: %w", err)
	}
	return sha256.Sum256(append([]byte(reason+"\x00"), payload...)), nil
}

func derivedRequestID(namespace, requestID string, ordinal int) string {
	sum := sha256.Sum256([]byte(namespace + "\x00" + requestID + "\x00" + strconv.Itoa(ordinal)))
	return "inventory.internal:" + hex.EncodeToString(sum[:])
}
