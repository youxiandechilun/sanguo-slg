package inventory

import (
	"context"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"
)

type testRepo struct {
	mutex sync.Mutex
	state testState
}

type testState struct {
	next  int64
	roles map[[2]int64]testBag
}

type testBag struct {
	wallet   Wallet
	stacks   map[string]int64
	receipts map[string][32]byte
	parcels  map[int64]Parcel
	ledger   []LedgerLine
}

type testKey struct{}

func scope(role Role) [2]int64 { return [2]int64{role.OriginServerID, role.RoleID} }

func (r *testRepo) Within(ctx context.Context, fn func(context.Context) error) error {
	if state, _ := ctx.Value(testKey{}).(*testState); state != nil {
		return fn(ctx)
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	next := testState{next: r.state.next, roles: make(map[[2]int64]testBag, len(r.state.roles))}
	for key, current := range r.state.roles {
		next.roles[key] = testBag{
			wallet: current.wallet, stacks: maps.Clone(current.stacks), receipts: maps.Clone(current.receipts),
			parcels: maps.Clone(current.parcels), ledger: slices.Clone(current.ledger),
		}
	}
	if err := fn(context.WithValue(ctx, testKey{}, &next)); err != nil {
		return err
	}
	r.state = next
	return nil
}

func (r *testRepo) LockWallet(ctx context.Context, role Role) (Wallet, error) {
	bag, exists := ctx.Value(testKey{}).(*testState).roles[scope(role)]
	if !exists {
		return Wallet{}, ErrNotFound
	}
	return bag.wallet, nil
}

func (r *testRepo) FindReceipt(ctx context.Context, role Role, requestID string) ([32]byte, bool, error) {
	signature, exists := ctx.Value(testKey{}).(*testState).roles[scope(role)].receipts[requestID]
	return signature, exists, nil
}

func (r *testRepo) Stacks(ctx context.Context, role Role, assets []string) ([]Balance, error) {
	var out []Balance
	for asset, amount := range ctx.Value(testKey{}).(*testState).roles[scope(role)].stacks {
		if len(assets) == 0 || slices.Contains(assets, asset) {
			out = append(out, Balance{asset, amount})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Asset < out[j].Asset })
	return out, nil
}

func (r *testRepo) ListOverflow(ctx context.Context, role Role, now time.Time, afterID int64, limit int) ([]Parcel, error) {
	var out []Parcel
	for _, parcel := range ctx.Value(testKey{}).(*testState).roles[scope(role)].parcels {
		if parcel.ID > afterID && parcel.ExpiresAt.After(now) {
			out = append(out, parcel)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *testRepo) Overflow(ctx context.Context, role Role, now time.Time, parcelID int64) (Parcel, error) {
	p := ctx.Value(testKey{}).(*testState).roles[scope(role)].parcels[parcelID]
	if !p.ExpiresAt.After(now) {
		return Parcel{}, ErrNotFound
	}
	return p, nil
}

func (r *testRepo) Store(ctx context.Context, role Role, receipt Receipt, change Mutation) error {
	state := ctx.Value(testKey{}).(*testState)
	bag := state.roles[scope(role)]
	bag.receipts[receipt.RequestID] = receipt.Fingerprint
	if change.Wallet != nil {
		bag.wallet = *change.Wallet
	}
	for _, stack := range change.Stacks {
		if stack.Amount == 0 {
			delete(bag.stacks, stack.Asset)
		} else {
			bag.stacks[stack.Asset] = stack.Amount
		}
	}
	if change.Claim != nil {
		if change.Claim.Amount == 0 {
			delete(bag.parcels, change.Claim.ID)
		} else {
			bag.parcels[change.Claim.ID] = *change.Claim
		}
	}
	for _, grant := range change.Overflow {
		state.next++
		grant.ID = state.next
		bag.parcels[grant.ID] = grant
	}
	bag.ledger = append(bag.ledger, change.Lines...)
	state.roles[scope(role)] = bag
	return nil
}
