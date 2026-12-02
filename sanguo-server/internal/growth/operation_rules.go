package growth

import (
	"fmt"
	"math"
	"strconv"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) operationRegistry() map[int]operationRule {
	return map[int]operationRule{
		1: r.heroLevel, 2: r.divine, 3: r.awakening, 4: r.heroSkill, 5: r.talent, 6: r.stratagem,
		7: r.equipmentStrength, 8: r.equipmentRefine, 9: r.affix, 10: r.jade, 11: r.weapon, 12: r.seal,
		13: r.barrack, 14: r.elite, 15: r.siegeRank, 16: r.formationRank, 17: r.mountProgress, 18: r.treasureProgress,
		19: r.advisor, 20: r.residence, 21: derived, 22: derived, 23: r.nobilityProgress, 24: r.academyProgress,
		25: r.potential, 26: r.stars, 27: derived, 28: r.lordEquipment, 29: r.banner, 30: r.soul, 31: r.lordArtifact, 32: r.antique,
	}
}

func (r *OperationRules) Plan(state *OperationState, req OperationRequest) (OperationPlan, error) {
	module, ok := r.modules[req.ModuleID]
	if !ok || state == nil || state.Account.Level < 1 || state.Account.Level > r.cap {
		return OperationPlan{}, ErrOperationInvalid
	}
	if state.Account.ServerDay < module.Day {
		return OperationPlan{}, ErrOperationLocked
	}
	if req.Action == "" {
		req.Action = "upgrade"
	}
	needsHero := module.Hero && !wanderingItemOperation(req)
	if needsHero && (state.Hero == nil || req.GeneralID <= 0 || state.Hero.GeneralID != req.GeneralID ||
		r.generals[req.GeneralID].ID == 0) {
		return OperationPlan{}, ErrGrowthOwner
	}
	return r.registry[module.ID](state, req, module)
}

func wanderingItemOperation(req OperationRequest) bool {
	switch req.ModuleID {
	case 6:
		return req.Action == "synthesize" || req.Action == "materialize" || req.Action == "upgrade" && req.GeneralID == 0
	case 7:
		return req.Action == "forge" || req.Action == "upgrade" && req.GeneralID == 0
	case 8:
		return req.GeneralID == 0
	case 10:
		return req.Action == "synthesize"
	case 11:
		return req.Action == "forge" || req.Action == "upgrade" && req.GeneralID == 0
	case 12:
		return req.Action == "forge" || req.Action == "materialize" || req.Action == "upgrade" && req.GeneralID == 0
	default:
		return false
	}
}

func derived(_ *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	if req.Action == "inspect" {
		return OperationPlan{Inspect: true}, nil
	}
	return OperationPlan{}, ErrOperationInvalid
}

func upgradeRank(req OperationRequest, current, cap int) (int, error) {
	if req.Action != "upgrade" || current < 0 || current >= cap {
		return 0, ErrOperationInvalid
	}
	target := req.TargetRank
	if target == 0 {
		target = current + 1
	}
	if target <= current || target > cap {
		return 0, ErrOperationInvalid
	}
	return target, nil
}

func tableCost(c opModule, current, target int) ([]inventory.Delta, error) {
	costs := make([]inventory.Delta, 0, len(c.Costs))
	if current < c.Start || target > c.Cap || target <= current {
		return nil, ErrOperationInvalid
	}
	for _, row := range c.Costs {
		var sum int64
		for _, qty := range row.Amounts[current-c.Start : target-c.Start] {
			if qty > math.MaxInt64-sum {
				return nil, ErrOperationInvalid
			}
			sum += qty
		}
		if sum != 0 {
			costs = append(costs, inventory.Delta{Asset: row.Asset, Amount: -sum})
		}
	}
	return costs, nil
}

func rankSeries(rows []opRank, current, target int) ([]inventory.Delta, error) {
	if current < 0 || target <= current || target > len(rows) {
		return nil, ErrOperationInvalid
	}
	var costs []inventory.Delta
	for _, row := range rows[current:target] {
		for _, line := range row.Cost {
			var err error
			costs, err = accumulateDelta(costs, line.Asset, -line.Amount)
			if err != nil {
				return nil, err
			}
		}
	}
	return costs, nil
}

func accumulateDelta(costs []inventory.Delta, asset string, qty int64) ([]inventory.Delta, error) {
	for i := range costs {
		if costs[i].Asset != asset {
			continue
		}
		old := costs[i].Amount
		if qty > 0 && old > math.MaxInt64-qty || qty < 0 && old < math.MinInt64-qty {
			return nil, ErrOperationInvalid
		}
		costs[i].Amount += qty
		return costs, nil
	}
	return append(costs, inventory.Delta{Asset: asset, Amount: qty}), nil
}

func opMultiply(a, b int64) (int64, error) {
	if a < 0 || b < 0 || (a != 0 && b > math.MaxInt64/a) {
		return 0, ErrOperationInvalid
	}
	return a * b, nil
}

func rankFromTable(req OperationRequest, module opModule, value *int, cap int, refundable bool) (OperationPlan, error) {
	current := max(*value, module.Start)
	target, err := upgradeRank(req, current, min(cap, module.Cap))
	if err != nil {
		return OperationPlan{}, err
	}
	costs, err := tableCost(module, current, target)
	if err != nil {
		return OperationPlan{}, err
	}
	*value = target
	return OperationPlan{Costs: costs, Refundable: refundable}, nil
}

func idKey(id int, key string) string { return strconv.Itoa(id) + ":" + key }

func opMap[K comparable, V any](target *map[K]V) map[K]V {
	if *target == nil {
		*target = make(map[K]V)
	}
	return *target
}

func loadID(value string) (int, error) {
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 || strconv.Itoa(id) != value {
		return 0, ErrOperationInvalid
	}
	return id, nil
}

func getRoll(state *OperationState, n int) (int, error) {
	if state.Roll == nil || n <= 0 {
		return 0, fmt.Errorf("growth entropy unavailable")
	}
	x, err := state.Roll(n)
	if err != nil {
		return 0, err
	}
	if x < 0 || x >= n {
		return 0, fmt.Errorf("growth entropy returned out-of-range value")
	}
	return x, nil
}
