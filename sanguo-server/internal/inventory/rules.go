package inventory

import (
	"math"
	"slices"
	"strconv"
	"time"
)

func walletIndex(asset string) int {
	return slices.Index(walletAssets[:], asset)
}

func validKey(key string, maxBytes int) bool {
	if len(key) == 0 || len(key) > maxBytes {
		return false
	}
	for i := 0; i < len(key); i++ {
		b := key[i]
		if (b < 'a' || b > 'z') && (b < 'A' || b > 'Z') && (b < '0' || b > '9') &&
			b != '-' && b != '_' && b != ':' && b != '.' {
			return false
		}
	}
	return true
}

func validRole(role Role) bool {
	return role.ServerID > 0 && role.OriginServerID > 0 && role.RoleID > 0
}

func levelAsset(id string, level int) string {
	return id + "@" + strconv.Itoa(level)
}

func multiply(unit, count int64) (int64, error) {
	if count <= 0 || unit <= 0 {
		return 0, ErrInvalid
	}
	if count > math.MaxInt64/unit {
		return 0, ErrOverflow
	}
	return unit * count, nil
}

type generalGrant struct {
	id         int
	quantity   int64
	targetStar int
}

func (c *Catalog) opening(req OpenRequest) ([]Delta, []generalGrant, error) {
	i, exists := c.items[req.Asset]
	if !exists || req.Quantity <= 0 {
		return nil, nil, ErrInvalid
	}
	changes := []Delta{{Asset: i.ID, Amount: -req.Quantity}}
	switch i.Kind {
	case "bundle":
		if req.Choice != "" {
			return nil, nil, ErrInvalid
		}
		var generals []generalGrant
		for _, grant := range i.Grants {
			count, err := multiply(grant.Amount, req.Quantity)
			if err != nil {
				return nil, nil, err
			}
			if target := c.items[grant.Asset]; target.Kind == "general" {
				generals = append(generals, generalGrant{id: target.GeneralID, quantity: count})
				continue
			}
			changes = append(changes, Delta{grant.Asset, count})
		}
		return changes, generals, nil
	case "select_one":
		if !slices.Contains(i.Choices, req.Choice) {
			return nil, nil, ErrInvalid
		}
		target := c.items[req.Choice]
		if len(i.Filter.Allowed) > 0 && !slices.Contains(i.Filter.Allowed, target.Quality) {
			return nil, nil, ErrInvalid
		}
		unit := i.Filter.Quantity
		if unit == 0 {
			unit = c.selectorQuantity
		}
		count, err := multiply(unit, req.Quantity)
		if err != nil {
			return nil, nil, err
		}
		if target.Kind == "general" {
			return changes, []generalGrant{{id: target.GeneralID, quantity: count}}, nil
		}
		return append(changes, Delta{target.ID, count}), nil, nil
	case "general_star_select":
		target := c.items[req.Choice]
		if req.Quantity != 1 || target.Kind != "general" || target.Quality != i.EligibleQuality {
			return nil, nil, ErrInvalid
		}
		return changes, []generalGrant{{id: target.GeneralID, targetStar: i.TargetStar}}, nil
	case "stratagem_select":
		for _, id := range i.StratagemIDs {
			if req.Choice == "stratagem_"+strconv.Itoa(id) {
				return append(changes, Delta{levelAsset(req.Choice, i.GrantLevel), req.Quantity}), nil, nil
			}
		}
	}
	return nil, nil, ErrInvalid
}

func (c *Catalog) movementAssets(changes []Delta) ([]string, error) {
	if len(changes) == 0 || len(changes) > maxMovements {
		return nil, ErrInvalid
	}
	var stacks []string
	for _, delta := range changes {
		i, exists := c.items[delta.Asset]
		if !exists || delta.Amount == 0 || i.Kind == "general" || (i.Kind == "progress" && i.ID != Stamina) {
			return nil, ErrInvalid
		}
		if walletIndex(delta.Asset) < 0 && !slices.Contains(stacks, delta.Asset) {
			stacks = append(stacks, delta.Asset)
		}
	}
	return stacks, nil
}

func (c *Catalog) plan(wallet Wallet, stacks []Balance, changes []Delta, now time.Time) (Mutation, error) {
	result := Mutation{Lines: make([]LedgerLine, 0, len(changes))}
	var walletChanged bool
	for _, change := range changes {
		index := walletIndex(change.Asset)
		if index >= 0 {
			var err error
			wallet[index], _, err = applyDelta(wallet[index], change.Amount, math.MaxInt64)
			if err != nil {
				return Mutation{}, err
			}
			result.Lines = append(result.Lines, LedgerLine{change.Asset, change.Amount, wallet[index], scopeWallet})
			walletChanged = true
			continue
		}
		// Keep movements in request order while persisting the final balance of each affected stack.
		stackIndex := slices.IndexFunc(result.Stacks, func(row Balance) bool { return row.Asset == change.Asset })
		if stackIndex < 0 {
			stackIndex = len(result.Stacks)
			result.Stacks = append(result.Stacks, Balance{change.Asset, stackBalance(stacks, change.Asset)})
		}
		stack := &result.Stacks[stackIndex]
		after, overflow, err := applyDelta(stack.Amount, change.Amount, c.stackLimit)
		if err != nil {
			return Mutation{}, err
		}
		stack.Amount = after
		if delta := change.Amount - overflow; delta != 0 {
			result.Lines = append(result.Lines, LedgerLine{change.Asset, delta, after, scopeWallet})
		}
		if overflow > 0 {
			result.Overflow = append(result.Overflow, Parcel{
				Balance: Balance{change.Asset, overflow}, ExpiresAt: now.Add(c.mailDuration),
			})
			result.Lines = append(result.Lines, LedgerLine{change.Asset, overflow, overflow, scopeOverflow})
		}
	}
	if walletChanged {
		result.Wallet = &wallet
	}
	return result, nil
}

func applyDelta(before, delta, limit int64) (after, overflow int64, err error) {
	switch {
	case before < 0 || before > limit:
		return 0, 0, ErrOverflow
	case delta < -before:
		return 0, 0, ErrInsufficient
	case delta > limit-before:
		if limit == math.MaxInt64 {
			return 0, 0, ErrOverflow
		}
		return limit, delta - (limit - before), nil
	default:
		return before + delta, 0, nil
	}
}

func stackBalance(stacks []Balance, asset string) int64 {
	for _, stack := range stacks {
		if stack.Asset == asset {
			return stack.Amount
		}
	}
	return 0
}
