package recruit

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	weightTotal  = 10000
	maxDrawCount = 10
)

// Rules contains immutable indexes. Each request uses the same snapshot.
type Rules struct {
	halls        map[HallID]hall
	tutorials    map[string]tutorialRule
	pool         [qualityCount][]general
	generals     map[int]general
	initialStar  int
	maxStar      int
	unlockShards int64
	duplicate    int64
	starGift     map[quality]int
}

func LoadRules(dir string) (*Rules, error) {
	var recruitConfig struct {
		Halls    []hall `json:"halls"`
		Sampling struct {
			QualityOrder []string       `json:"quality_order"`
			Tutorials    []tutorialRule `json:"tutorial_overrides"`
		} `json:"sampling"`
	}
	if err := readConfig(dir, "gacha_pools.json", &recruitConfig); err != nil {
		return nil, err
	}
	var roster []struct {
		ID            int    `json:"id"`
		Quality       string `json:"quality"`
		ObtainChannel string `json:"obtain_channel"`
	}
	if err := readConfig(dir, "generals.json", &roster); err != nil {
		return nil, err
	}
	var items struct {
		Items []struct {
			ID         string `json:"item_id"`
			Kind       string `json:"kind"`
			GeneralID  int    `json:"general_id"`
			Quality    string `json:"eligible_quality"`
			TargetStar int    `json:"target_star"`
		} `json:"items"`
		Rewards struct {
			InitialStar  int   `json:"initial_star"`
			MaxStar      int   `json:"max_star"`
			UnlockShards int64 `json:"unlock_shards"`
			Duplicate    int64 `json:"duplicate_shards"`
		} `json:"general_reward_rules"`
	}
	if err := readConfig(dir, "items.json", &items); err != nil {
		return nil, err
	}
	if len(recruitConfig.Sampling.QualityOrder) != len(qualities) {
		return nil, fmt.Errorf("invalid recruit quality order")
	}
	for i, label := range recruitConfig.Sampling.QualityOrder {
		if label != qualities[i] {
			return nil, fmt.Errorf("invalid recruit quality order at %q", label)
		}
	}
	r := &Rules{
		halls: make(map[HallID]hall, len(recruitConfig.Halls)), tutorials: make(map[string]tutorialRule),
		generals: make(map[int]general, len(roster)), starGift: make(map[quality]int),
		initialStar: items.Rewards.InitialStar, maxStar: items.Rewards.MaxStar,
		unlockShards: items.Rewards.UnlockShards, duplicate: items.Rewards.Duplicate,
	}
	if r.initialStar < 1 || r.maxStar <= r.initialStar || r.unlockShards <= 0 || r.duplicate <= 0 {
		return nil, fmt.Errorf("invalid general reward configuration")
	}
	shards := make(map[int]string, len(roster))
	itemKinds := make(map[string]string, len(items.Items))
	for _, item := range items.Items {
		itemKinds[item.ID] = item.Kind
		if item.Kind == "general_shard" {
			if item.GeneralID <= 0 || item.ID == "" || shards[item.GeneralID] != "" {
				return nil, fmt.Errorf("invalid recruit shard %q", item.ID)
			}
			shards[item.GeneralID] = item.ID
		}
		if item.Kind == "general_star_select" {
			tier, ok := parseQuality(item.Quality)
			if !ok || item.TargetStar > r.maxStar || item.TargetStar <= r.initialStar || r.starGift[tier] != 0 {
				return nil, fmt.Errorf("invalid recruit entitlement %q", item.ID)
			}
			r.starGift[tier] = item.TargetStar
		}
	}
	for _, entry := range roster {
		tier, ok := parseQuality(entry.Quality)
		if !ok || entry.ID <= 0 || r.generals[entry.ID].id != 0 || shards[entry.ID] == "" {
			return nil, fmt.Errorf("invalid recruit roster entry %d", entry.ID)
		}
		g := general{id: entry.ID, quality: tier, shard: shards[entry.ID]}
		r.generals[entry.ID] = g
		if tier != gold && (entry.ObtainChannel == string(NormalHall) || entry.ObtainChannel == string(AdvancedHall)) {
			r.pool[tier] = append(r.pool[tier], g)
		}
	}
	for _, h := range recruitConfig.Halls {
		if _, exists := r.halls[h.HallID]; exists || itemKinds[h.CostItem] != "material" {
			return nil, fmt.Errorf("invalid recruit hall %q", h.HallID)
		}
		if err := r.prepareHall(&h); err != nil {
			return nil, err
		}
		r.halls[h.HallID] = h
	}
	if len(r.halls) != 2 || len(recruitConfig.Sampling.Tutorials) != 2 {
		return nil, fmt.Errorf("incomplete recruit configuration")
	}
	for _, tutorial := range recruitConfig.Sampling.Tutorials {
		g, ok := r.generals[tutorial.GeneralID]
		if !ok || g.quality != blue || tutorial.HallID != NormalHall || r.tutorials[tutorial.Trigger].Slot != 0 {
			return nil, fmt.Errorf("invalid tutorial recruit %q", tutorial.Trigger)
		}
		switch tutorial.Trigger {
		case FirstSingle:
			if tutorial.Slot != 1 || tutorial.Charged || tutorial.CostQuantity != 0 || tutorial.CostItem != "" {
				return nil, fmt.Errorf("invalid tutorial first single payment")
			}
		case GuidedTen:
			if tutorial.Slot != maxDrawCount || !tutorial.Charged || tutorial.CostItem != r.halls[NormalHall].CostItem || tutorial.CostQuantity != int64(tutorial.Slot) {
				return nil, fmt.Errorf("invalid guided ten payment")
			}
		default:
			return nil, fmt.Errorf("unknown recruit tutorial %q", tutorial.Trigger)
		}
		r.tutorials[tutorial.Trigger] = tutorial
	}
	return r, nil
}

func readConfig[T any](dir, name string, output *T) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, output); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func parseQuality(label string) (quality, bool) {
	for q, value := range qualities {
		if value == label {
			return quality(q), true
		}
	}
	return 0, false
}

func (r *Rules) prepareHall(h *hall) error {
	var minQuality, maxQuality quality
	switch h.HallID {
	case NormalHall:
		minQuality, maxQuality = white, blue
		if h.CopperSingleCost <= 0 || h.CopperSingleCost > math.MaxInt64/maxDrawCount || h.CopperDailyLimit < maxDrawCount || h.PityBlue <= 0 || h.PityPurple != 0 || h.PityRed != 0 {
			return fmt.Errorf("invalid normal recruit payment or pity rules")
		}
	case AdvancedHall:
		minQuality, maxQuality = green, red
		if h.GoldSingleCost <= 0 || h.GoldTenCost <= 0 || h.PityBlue != 0 || h.PityPurple <= 0 || h.PityRed < h.PityPurple {
			return fmt.Errorf("invalid advanced recruit payment or pity rules")
		}
	default:
		return fmt.Errorf("unknown recruit hall %q", h.HallID)
	}
	if len(h.Allowed) != int(maxQuality-minQuality)+1 {
		return fmt.Errorf("invalid allowed recruit qualities for %q", h.HallID)
	}
	var allowed [qualityCount]bool
	for _, label := range h.Allowed {
		q, ok := parseQuality(label)
		if !ok || q < minQuality || q > maxQuality || allowed[q] {
			return fmt.Errorf("invalid recruit quality %q for %q", label, h.HallID)
		}
		allowed[q] = true
	}
	for label := range h.Weights {
		if _, ok := parseQuality(label); !ok {
			return fmt.Errorf("unknown weighted recruit quality %q", label)
		}
	}
	total := 0
	for q, label := range qualities {
		weight := h.Weights[label]
		if weight < 0 || weight > weightTotal || (weight > 0) != allowed[q] || (weight > 0 && len(r.pool[q]) == 0) {
			return fmt.Errorf("invalid recruit weight for %q in %q", label, h.HallID)
		}
		total += weight
		h.cumulative[q] = total
	}
	if total != weightTotal {
		return fmt.Errorf("recruit weights for %q must sum to %d", h.HallID, weightTotal)
	}
	return nil
}

func validRequestID(id string, limit int) bool {
	if len(id) == 0 || len(id) > limit {
		return false
	}
	return strings.IndexFunc(id, func(r rune) bool { return r < '!' || r > '~' }) == -1
}

func (r *Rules) drawTerms(req DrawRequest) (hall, tutorialRule, Cost, error) {
	h, ok := r.halls[req.HallID]
	if !ok || !validRequestID(req.RequestID, 64) || (req.DrawCount != 1 && req.DrawCount != maxDrawCount) {
		return hall{}, tutorialRule{}, Cost{}, ErrInvalid
	}
	if req.TutorialTrigger != "" {
		tut, ok := r.tutorials[req.TutorialTrigger]
		if !ok || tut.HallID != req.HallID || tut.Slot != req.DrawCount || (!tut.Charged && req.PaymentMethod != PayFree) || (tut.Charged && req.PaymentMethod != PayToken) {
			return hall{}, tutorialRule{}, Cost{}, ErrInvalid
		}
		return h, tut, Cost{Asset: tut.CostItem, Amount: tut.CostQuantity}, nil
	}
	var cost Cost
	switch req.PaymentMethod {
	case PayToken:
		cost = Cost{Asset: h.CostItem, Amount: int64(req.DrawCount)}
	case PayCopper:
		if req.HallID != NormalHall {
			return hall{}, tutorialRule{}, Cost{}, ErrInvalid
		}
		cost = Cost{Asset: string(PayCopper), Amount: h.CopperSingleCost * int64(req.DrawCount)}
	case PayGold:
		if req.HallID != AdvancedHall {
			return hall{}, tutorialRule{}, Cost{}, ErrInvalid
		}
		amount := h.GoldSingleCost
		if req.DrawCount == maxDrawCount {
			amount = h.GoldTenCost
		}
		cost = Cost{Asset: string(PayGold), Amount: amount}
	default:
		return hall{}, tutorialRule{}, Cost{}, ErrInvalid
	}
	return h, tutorialRule{}, cost, nil
}

func (h hall) selectQuality(roll int, pity Pity) (quality, bool) {
	q := white
	for roll > h.cumulative[q] {
		q++
	}
	selected := q
	switch {
	case h.PityRed > 0 && pity.Red >= h.PityRed-1:
		selected = max(q, red)
	case h.PityPurple > 0 && pity.Purple >= h.PityPurple-1:
		selected = max(q, purple)
	case h.PityBlue > 0 && pity.Blue >= h.PityBlue-1:
		selected = max(q, blue)
	}
	return selected, selected > q
}

func advancePity(pity *Pity, h hall, actual quality) {
	if h.PityBlue > 0 {
		pity.Blue = nextPity(pity.Blue, h.PityBlue, blue, actual)
	}
	if h.PityPurple > 0 {
		pity.Purple = nextPity(pity.Purple, h.PityPurple, purple, actual)
	}
	if h.PityRed > 0 {
		pity.Red = nextPity(pity.Red, h.PityRed, red, actual)
	}
}

func nextPity(current, limit int, floor, actual quality) int {
	if actual >= floor {
		return 0
	}
	return min(current+1, limit-1)
}

func (h hall) initialPity(legacyRed int) Pity {
	return Pity{Red: max(0, min(legacyRed, h.PityRed-1))}
}

func copperBusinessDay(now time.Time) int {
	year, month, day := now.Date()
	return year*10000 + int(month)*100 + day
}

func applyDailyCopper(state *HallState, now time.Time, quantity, limit int) error {
	date := copperBusinessDay(now)
	if date > state.CopperDate {
		state.CopperDate = date
		state.CopperUsed = 0
	}
	if state.CopperDate != date || quantity > limit-state.CopperUsed {
		return ErrDailyLimit
	}
	state.CopperUsed += quantity
	return nil
}
