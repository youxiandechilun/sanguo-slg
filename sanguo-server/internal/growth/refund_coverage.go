package growth

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

// refundCoverage ties the progression that would be reset to its exact
// refundable debits. A new receipt cannot prove an older investment.
type refundCoverage struct {
	Fingerprint string           `json:"fingerprint"`
	Total       map[string]int64 `json:"total"`
}

type refundableFingerprint struct {
	Level, Potential, Divine, Awakening, Passive, Ultimate, Weapon int
	Talents                                                        []string
}

func refundableState(h Hero) refundableFingerprint {
	out := refundableFingerprint{
		Level: max(0, h.Level-1), Potential: h.Potential, Divine: h.Divine,
		Awakening: h.Awakening, Passive: max(0, h.PassiveLevel-1),
		Ultimate: max(0, h.UltimateLevel-1), Weapon: h.WeaponRank,
	}
	for _, branch := range sorted(h.Talents) {
		for node, rank := range h.Talents[branch] {
			if rank != 0 {
				out.Talents = append(out.Talents, branch, strconv.Itoa(node), strconv.Itoa(rank))
			}
		}
	}
	return out
}

func (s refundableFingerprint) hasSpend() bool {
	return s.Level != 0 || s.Potential != 0 || s.Divine != 0 || s.Awakening != 0 ||
		s.Passive != 0 || s.Ultimate != 0 || s.Weapon != 0 || len(s.Talents) != 0
}

func (s refundableFingerprint) signature() string {
	values := []int{s.Level, s.Potential, s.Divine, s.Awakening, s.Passive, s.Ultimate, s.Weapon}
	var payload strings.Builder
	for _, value := range values {
		payload.WriteString(strconv.Itoa(value))
		payload.WriteByte(0)
	}
	for _, point := range s.Talents {
		payload.WriteString(strconv.Itoa(len(point)))
		payload.WriteByte(':')
		payload.WriteString(point)
		payload.WriteByte(0)
	}
	sum := sha256.Sum256([]byte(payload.String()))
	return hex.EncodeToString(sum[:])
}

func extendRefundCoverage(state refundableFingerprint, previous refundCoverage, costs []inventory.Delta) (refundCoverage, error) {
	total := maps.Clone(previous.Total)
	if total == nil {
		total = make(map[string]int64)
	}
	for _, d := range costs {
		if d.Amount < 0 {
			if d.Amount == math.MinInt64 || -d.Amount > math.MaxInt64-total[d.Asset] {
				return refundCoverage{}, ErrOperationInvalid
			}
			total[d.Asset] += -d.Amount
		}
	}
	return refundCoverage{Fingerprint: state.signature(), Total: total}, nil
}

func verifyGrowthRefund(hero Hero, coverage refundCoverage, refunds []inventory.Delta) error {
	state := refundableState(hero)
	if !state.hasSpend() && len(refunds) == 0 {
		return nil
	}
	invalid := func() error {
		return fmt.Errorf("%w: %w", ErrOperationConflict, ErrGrowthRefundUnverified)
	}
	if !state.hasSpend() || len(refunds) == 0 || len(coverage.Total) == 0 || coverage.Fingerprint != state.signature() {
		return invalid()
	}
	actual := make(map[string]int64, len(refunds))
	for _, row := range refunds {
		if row.Asset == "" || row.Amount <= 0 || row.Amount > math.MaxInt64-actual[row.Asset] {
			return invalid()
		}
		actual[row.Asset] += row.Amount
	}
	if !maps.Equal(coverage.Total, actual) {
		return invalid()
	}
	return nil
}
