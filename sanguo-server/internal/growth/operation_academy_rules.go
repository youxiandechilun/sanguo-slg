package growth

import (
	"fmt"
	"math"
	"math/big"

	"sanguo-server/internal/inventory"
)

type opAcademyCatalog struct {
	Technologies []tech
	Costs        []opAcademyCost
	Formula      struct {
		End int `json:"legacy_end"`
	} `json:"cost_formula"`
	index      map[string]tech
	staminaCap int64
}

type opAcademyCost struct {
	Asset        string             `json:"item_id"`
	Legacy       []canonicalDecimal `json:"legacy_target_1_to_20"`
	Increment    canonicalDecimal   `json:"legacy_terminal_increment"`
	Acceleration canonicalDecimal   `json:"increment_acceleration"`
}

func (a *opAcademyCatalog) prepare() error {
	if a.Formula.End < 1 || len(a.Costs) == 0 || len(a.Technologies) == 0 {
		return fmt.Errorf("invalid academy progression catalog")
	}
	a.index = make(map[string]tech, len(a.Technologies))
	for _, row := range a.Technologies {
		if row.ID == "" || a.index[row.ID].ID != "" {
			return fmt.Errorf("invalid academy technology %q", row.ID)
		}
		a.index[row.ID] = row
	}
	for _, cost := range a.Costs {
		if len(cost.Legacy) != a.Formula.End || cost.Asset == "" {
			return fmt.Errorf("invalid academy history for %q", cost.Asset)
		}
		all := append([]canonicalDecimal{}, cost.Legacy...)
		all = append(all, cost.Increment, cost.Acceleration)
		for _, value := range all {
			n, ok := value.integer()
			if !ok || n.Sign() <= 0 {
				return fmt.Errorf("invalid academy amount for %q", cost.Asset)
			}
		}
	}
	return nil
}

func (a *opAcademyCatalog) price(row opAcademyCost, level *big.Int) *big.Int {
	end := big.NewInt(int64(a.Formula.End))
	if level.Cmp(end) <= 0 {
		value, _ := row.Legacy[level.Int64()-1].integer()
		return value
	}
	d, _ := row.Increment.integer()
	step, _ := row.Acceleration.integer()
	last, _ := row.Legacy[a.Formula.End-1].integer()
	n := new(big.Int).Sub(level, end)
	part := new(big.Int).Add(n, big.NewInt(1))
	part.Mul(part, n).Quo(part, big.NewInt(2)).Mul(part, step)
	return last.Add(last, d.Mul(n, d)).Add(last, part)
}

func academyLevel(account Account, key string) (*big.Int, error) {
	raw, ok := account.Technology[key]
	if !ok {
		return new(big.Int), nil
	}
	level, ok := canonicalDecimal(raw).integer()
	if !ok {
		return nil, ErrOperationConflict
	}
	return level, nil
}

func (r *OperationRules) academyProgress(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	cfg := r.academy
	t := cfg.index[req.Key]
	if t.ID == "" || (req.Action != "deposit" && req.Action != "upgrade") || len(req.Ingredients) == 0 ||
		len(req.Ingredients) > len(cfg.Costs) {
		return OperationPlan{}, ErrOperationInvalid
	}
	if t.Prerequisite != "" {
		level, err := academyLevel(s.Account, t.Prerequisite)
		if err != nil {
			return OperationPlan{}, err
		}
		if level.Cmp(big.NewInt(int64(t.Previous))) < 0 {
			return OperationPlan{}, ErrOperationLocked
		}
	}
	target, err := academyLevel(s.Account, t.ID)
	if err != nil {
		return OperationPlan{}, err
	}
	target.Add(target, big.NewInt(1))
	if req.TargetRank != 0 && target.Cmp(big.NewInt(int64(req.TargetRank))) != 0 {
		return OperationPlan{}, ErrOperationConflict
	}
	targetText := target.String()
	project, exists := s.AcademyProjects[t.ID]
	if exists && project.Target != targetText {
		return OperationPlan{}, ErrOperationConflict
	}
	if !exists {
		project = AcademyProject{Target: targetText, Quoted: make(map[string]string, len(cfg.Costs)), Paid: make(map[string]string, len(cfg.Costs))}
		for _, row := range cfg.Costs {
			project.Quoted[row.Asset] = cfg.price(row, target).String()
			project.Paid[row.Asset] = "0"
		}
	}
	costs, done, err := academyDeposit(project, req.Ingredients)
	if err != nil {
		return OperationPlan{}, err
	}
	plan := OperationPlan{Costs: costs}
	if done {
		opMap(&s.Account.Technology)[t.ID] = targetText
		delete(s.AcademyProjects, t.ID)
		if t.Apply == "stamina" {
			value, err := academyEffect(t, target, cfg.Formula.End)
			if err != nil {
				return OperationPlan{}, err
			}
			points := new(big.Int).Quo(value.Num(), value.Denom())
			limit := big.NewInt(math.MaxInt64 - cfg.staminaCap)
			if points.Cmp(limit) > 0 {
				points = limit
			}
			amount := points.Int64()
			plan.StaminaBonus = &amount
		}
	} else {
		opMap(&s.AcademyProjects)[t.ID] = project
	}
	return plan, nil
}

func academyDeposit(project AcademyProject, rows []Ingredient) ([]inventory.Delta, bool, error) {
	costs := make([]inventory.Delta, 0, len(rows))
	accepted := make(map[string]*big.Int, len(rows))
	for _, item := range rows {
		goal, validGoal := canonicalDecimal(project.Quoted[item.Asset]).integer()
		paid, validPaid := canonicalDecimal(project.Paid[item.Asset]).integer()
		if item.Quantity <= 0 || item.UseReserved || !validGoal || !validPaid || accepted[item.Asset] != nil {
			return nil, false, ErrOperationInvalid
		}
		next := paid.Add(paid, big.NewInt(item.Quantity))
		if next.Cmp(goal) > 0 {
			return nil, false, ErrOperationInvalid
		}
		accepted[item.Asset] = next
		costs = append(costs, inventory.Delta{Asset: item.Asset, Amount: -item.Quantity})
	}
	for asset, quantity := range accepted {
		project.Paid[asset] = quantity.String()
	}
	done := true
	for asset, goal := range project.Quoted {
		done = done && goal == project.Paid[asset]
	}
	return costs, done, nil
}

func academyEffect(t tech, level *big.Int, end int) (*big.Rat, error) {
	rate, ok := new(big.Rat).SetString(t.Rate.N + "/" + t.Rate.D)
	if !ok || rate.Sign() < 0 {
		return nil, fmt.Errorf("invalid academy rate for %s", t.ID)
	}
	scale := new(big.Rat).SetInt(level)
	legacy := big.NewInt(int64(end))
	if t.Curve == "bounded_ratio" && level.Cmp(legacy) > 0 {
		if t.K <= 0 {
			return nil, fmt.Errorf("invalid academy curve for %s", t.ID)
		}
		n := new(big.Int).Sub(level, legacy)
		k := big.NewInt(int64(t.K))
		part := new(big.Rat).SetFrac(new(big.Int).Mul(n, k), new(big.Int).Add(n, k))
		scale.Add(new(big.Rat).SetInt(legacy), part)
	}
	return rate.Mul(rate, scale), nil
}

func adjustEquipmentCopper(s *OperationState, r *OperationRules, plan *OperationPlan) {
	for _, t := range r.academy.Technologies {
		if t.Apply != "equipment_price" {
			continue
		}
		level, err := academyLevel(s.Account, t.ID)
		if err != nil || level.Sign() == 0 {
			return
		}
		effect, err := academyEffect(t, level, r.academy.Formula.End)
		if err != nil || effect.Sign() == 0 {
			return
		}
		factor := new(big.Rat).Sub(big.NewRat(1, 1), effect)
		for i := range plan.Costs {
			item := &plan.Costs[i]
			if item.Asset != inventory.Copper || item.Amount >= 0 {
				continue
			}
			if factor.Sign() <= 0 {
				item.Amount = -1
				continue
			}
			charge := new(big.Rat).Mul(factor, big.NewRat(-item.Amount, 1))
			amount := new(big.Int).Add(charge.Num(), charge.Denom())
			amount.Sub(amount, big.NewInt(1)).Quo(amount, charge.Denom())
			item.Amount = -max(1, amount.Int64())
		}
		return
	}
}
