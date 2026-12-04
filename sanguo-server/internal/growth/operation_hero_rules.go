package growth

import (
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) heroLevel(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	return rankFromTable(req, m, &s.Hero.Level, min(s.Account.Level, r.cap), true)
}

func (r *OperationRules) divine(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	target, err := upgradeRank(req, s.Hero.Divine, m.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	if s.Hero.Level < r.hero.Divine.Rows[target-1].HeroLevel {
		return OperationPlan{}, ErrOperationLocked
	}
	costs, err := rankSeries(r.hero.Divine.Rows, s.Hero.Divine, target)
	if err != nil {
		return OperationPlan{}, err
	}
	s.Hero.Divine = target
	return OperationPlan{Costs: costs, TargetRank: target, Refundable: true}, nil
}

func (r *OperationRules) awakening(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	if req.Action == "exchange" {
		if len(req.Ingredients) != 1 || req.Ingredients[0].Asset != r.hero.Awakening.Exchange.Input.Asset || req.Ingredients[0].UseReserved {
			return OperationPlan{}, ErrOperationInvalid
		}
		recipe := r.hero.Awakening.Exchange
		batches := req.Ingredients[0].Quantity
		if batches <= 0 {
			return OperationPlan{}, ErrOperationInvalid
		}
		cost, err := opMultiply(recipe.Input.Amount, batches)
		if err != nil {
			return OperationPlan{}, err
		}
		gain, err := opMultiply(recipe.Output.Amount, batches)
		if err != nil {
			return OperationPlan{}, err
		}
		return OperationPlan{Costs: []inventory.Delta{{Asset: recipe.Input.Asset, Amount: -cost}, {Asset: recipe.Output.Asset, Amount: gain}}}, nil
	}
	target, err := upgradeRank(req, s.Hero.Awakening, m.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	costs, err := rankSeries(r.hero.Awakening.Rows, s.Hero.Awakening, target)
	if err != nil {
		return OperationPlan{}, err
	}
	s.Hero.Awakening = target
	peak := opMap(&s.Account.PeakAwakening)
	peak[s.Hero.GeneralID] = max(peak[s.Hero.GeneralID], target)
	return OperationPlan{Costs: costs, TargetRank: target, Refundable: true}, nil
}

func (r *OperationRules) heroSkill(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	switch req.Key {
	case "passive":
		return rankFromTable(req, m, &s.Hero.PassiveLevel, s.Account.Level, true)
	case "ultimate":
		return rankFromTable(req, m, &s.Hero.UltimateLevel, s.Account.Level, true)
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
}

func (r *OperationRules) talent(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	branch := r.detail.TalentEffects[req.Key]
	node, err := loadID(req.Slot)
	if err != nil || node > len(branch) {
		return OperationPlan{}, ErrOperationInvalid
	}
	nodes := s.Hero.Talents[req.Key]
	if len(nodes) == 0 {
		nodes = make([]int, len(branch))
	}
	if len(nodes) != len(branch) {
		return OperationPlan{}, ErrOperationConflict
	}
	if node > 1 && nodes[node-2] < 3 {
		return OperationPlan{}, ErrOperationLocked
	}
	plan, err := rankFromTable(req, m, &nodes[node-1], m.Cap, true)
	if err != nil {
		return OperationPlan{}, err
	}
	opMap(&s.Hero.Talents)[req.Key] = nodes
	return plan, nil
}

func (r *OperationRules) potential(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	target, err := upgradeRank(req, s.Hero.Potential, m.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	costs, err := rankSeries(r.hero.Potential.Rows, s.Hero.Potential, target)
	if err != nil {
		return OperationPlan{}, err
	}
	s.Hero.Potential = target
	return OperationPlan{Costs: costs, TargetRank: target, Refundable: true}, nil
}

func (r *OperationRules) stars(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	current := s.Hero.Stars
	if current <= 0 || current >= len(r.hero.Stars.Rows) {
		return OperationPlan{}, ErrOperationInvalid
	}
	target, err := upgradeRank(req, current, m.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	var cost int64
	for _, row := range r.hero.Stars.Rows[current:target] {
		cost += row.Cost
	}
	asset := strings.ReplaceAll(r.hero.Stars.Pattern, "<general_id>", strconv.Itoa(s.Hero.GeneralID))
	if r.items[asset].Kind != "general_shard" || cost <= 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	s.Hero.Stars = target
	opMap(&s.Account.OwnedStars)[s.Hero.GeneralID] = target
	return OperationPlan{Costs: []inventory.Delta{{Asset: asset, Amount: -cost}}, TargetRank: target}, nil
}
