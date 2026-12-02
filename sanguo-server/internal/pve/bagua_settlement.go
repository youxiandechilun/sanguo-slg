package pve

import (
	"context"
	"math"
	"strconv"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

func (m *BaguaMode) SettleRewards(ctx context.Context, p Player, c Command, o *Outcome) (Result, error) {
	s, err := m.load(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if c.Action == "status" {
		return m.result(p, s, nil, nil)
	}
	var result []inventory.Delta
	switch c.Action {
	case "relic":
		s.Relics = append(s.Relics, s.PendingRelics[c.Choice-1])
		s.PendingRelics = nil
	case "revive":
		if c.Key == "paid" {
			debit := []inventory.Delta{{Asset: inventory.Gold, Amount: -m.config.ExtraGold}}
			if err := m.pay(ctx, p, c, "revive", debit); err != nil {
				return Result{}, err
			}
			s.PaidUsed++
		} else {
			s.FreeUsed++
		}
		clear(s.Health)
	case "buy", "skip":
		result, err = m.finishMerchant(ctx, p, c, &s)
		if err != nil {
			return Result{}, err
		}
	case "choose", "challenge":
		result, err = m.settleNode(ctx, p, c, &s, o)
		if err != nil {
			return Result{}, err
		}
	default:
		return Result{}, ErrInvalid
	}
	if err := SaveState(ctx, m.dep.State, p.Role, m.ID(), strconv.Itoa(s.Week), s); err != nil {
		return Result{}, err
	}
	return m.result(p, s, result, o)
}

func (m *BaguaMode) settleNode(ctx context.Context, p Player, c Command, s *mazeProgress, o *Outcome) ([]inventory.Delta, error) {
	choice, err := m.resolveChoice(p, *s, c)
	if err != nil {
		return nil, err
	}
	s.Selected = choice.Index
	node := m.nodes[choice.ID]
	switch choice.ID {
	case "merchant":
		s.Offer = m.merchant(p, *s).ID
		return nil, nil
	case "fountain":
		if err := applyFountain(s, node, c.GeneralID); err != nil {
			return nil, err
		}
	default:
		if o == nil {
			return nil, ErrConflict
		}
		if err := m.carry(s, o); err != nil {
			return nil, err
		}
		if !o.Won {
			return nil, nil
		}
		if choice.ID != "boss" {
			next := m.relicChoices(p, *s, node)
			if choice.ID == "elite" && len(next) > 0 {
				s.Relics = append(s.Relics, next[0])
			} else {
				s.PendingRelics = next
			}
		}
	}
	rewards := m.floorRewards(s.Floor, node)
	if err := m.pay(ctx, p, c, "floor", rewards); err != nil {
		return nil, err
	}
	advanceMaze(s)
	return rewards, nil
}

func (m *BaguaMode) finishMerchant(ctx context.Context, p Player, c Command, s *mazeProgress) ([]inventory.Delta, error) {
	rewards := m.floorRewards(s.Floor, m.nodes["merchant"])
	entry := m.offersByID[s.Offer]
	var transfers []inventory.Delta
	if c.Action == "buy" {
		if entry.ID == "" {
			return nil, ErrLocked
		}
		transfers = make([]inventory.Delta, 0, len(entry.Price)+len(entry.Grants)+len(rewards))
		for _, cost := range entry.Price {
			transfers = append(transfers, inventory.Delta{Asset: cost.Asset, Amount: -cost.Amount})
		}
		rewards = append(rewards, entry.Grants...)
	}
	transfers = append(transfers, rewards...)
	if err := m.pay(ctx, p, c, "merchant", transfers); err != nil {
		return nil, err
	}
	advanceMaze(s)
	return rewards, nil
}

func (m *BaguaMode) pay(ctx context.Context, p Player, c Command, label string, deltas []inventory.Delta) error {
	if len(deltas) == 0 {
		return nil
	}
	return m.dep.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, label), "pve.bagua."+label, deltas)
}

func (m *BaguaMode) floorRewards(floor int, node baguaNode) []inventory.Delta {
	base := m.rewards[floor]
	result := make([]inventory.Delta, 0, len(base))
	bp := int64(math.Round(node.Rewards * basisPoints))
	if bp == 0 {
		bp = basisPoints
	}
	for _, reward := range base {
		result = append(result, inventory.Delta{Asset: reward.Asset, Amount: multiplySpecial(reward.Amount, bp, false)})
	}
	return result
}

func advanceMaze(s *mazeProgress) { s.Floor++; s.Selected = 0; s.Offer = "" }

func applyFountain(s *mazeProgress, node baguaNode, revive int) error {
	if node.Revive > 0 && revive > 0 {
		if h, exists := s.Health[revive]; !exists || h.HP != 0 {
			return ErrInvalid
		}
	} else if node.Revive > 0 {
		for id, h := range s.Health {
			if h.HP == 0 && (revive == 0 || id < revive) {
				revive = id
			}
		}
	}
	bp := int64(math.Round(node.Heal * basisPoints))
	for id, h := range s.Health {
		if h.HP > 0 || id == revive {
			restore := multiplySpecial(h.Max, bp, false)
			h.HP += min(h.Max-h.HP, max(1, restore))
			s.Health[id] = h
		}
	}
	return nil
}

func (m *BaguaMode) relicChoices(p Player, s mazeProgress, node baguaNode) []string {
	owned := make(map[string]bool, len(s.Relics))
	for _, id := range s.Relics {
		owned[id] = true
	}
	candidates := make([]string, 0, len(m.config.Relics))
	for _, r := range m.config.Relics {
		if owned[r.ID] {
			continue
		}
		if r.Quality == node.Quality || node.Quality == "epic" && r.Quality == "rare" {
			candidates = append(candidates, r.ID)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	rng := mazeRandom(p.Role, s.Week, s.Floor, 2)
	rng.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	return candidates[:min(len(candidates), m.config.Choices)]
}

func (m *BaguaMode) merchant(p Player, s mazeProgress) baguaOffer {
	day := specialServerDay(p)
	eligible := make([]baguaOffer, 0, len(m.offers))
	for _, offer := range m.offers {
		if p.VIP >= offer.MinVIP && day >= offer.MinDay {
			eligible = append(eligible, offer)
		}
	}
	if len(eligible) == 0 {
		return baguaOffer{}
	}
	rng := mazeRandom(p.Role, s.Week, s.Floor, 3)
	return eligible[rng.IntN(len(eligible))]
}

func (m *BaguaMode) result(p Player, s mazeProgress, grants []inventory.Delta, o *Outcome) (Result, error) {
	var offer *baguaOffer
	if item := m.offersByID[s.Offer]; item.ID != "" {
		offer = &item
	}
	pending := make([]baguaRelic, 0, len(s.PendingRelics))
	for _, id := range s.PendingRelics {
		pending = append(pending, m.relics[id])
	}
	result, err := ResultData(struct {
		mazeProgress
		Choices      []mazeChoice `json:"choices"`
		Offer        *baguaOffer  `json:"offer,omitempty"`
		RelicChoices []baguaRelic `json:"relic_choices,omitempty"`
		Reset        time.Time    `json:"resets_at"`
		FreeLimit    int          `json:"free_revive_limit"`
		PaidLimit    int          `json:"paid_revive_limit"`
		PaidPrice    int64        `json:"paid_revive_gold"`
	}{s, m.choices(p, s), offer, pending, clock.WeekStart(p.Now).AddDate(0, 0, 7), m.config.FreeRevive, m.config.ExtraRevive, m.config.ExtraGold})
	result.Rewards = grants
	attachRoutineReplay(&result, o)
	return result, err
}
