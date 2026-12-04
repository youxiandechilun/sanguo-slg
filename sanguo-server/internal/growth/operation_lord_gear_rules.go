package growth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"sanguo-server/internal/inventory"
)

func (r *OperationRules) lordEquipment(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	equipment := r.lord.Equipment
	index := slices.IndexFunc(equipment.Slots, func(slot lordSlot) bool { return slot.ID == req.Slot })
	if index < 0 {
		return OperationPlan{}, ErrOperationInvalid
	}
	slot := equipment.Slots[index]
	if s.Account.Level < slot.Min || s.Account.ClearedStage < slot.Stage {
		return OperationPlan{}, ErrOperationLocked
	}
	piece := s.Account.LordEquipment[req.Slot]
	var path *int
	var rows []map[string]int64
	var cap int
	switch req.Key {
	case "strengthen":
		path, rows, cap = &piece.Enhance, equipment.Strength.Rows, min(equipment.Caps.Enhance, s.Account.Level)
	case "refine":
		path, rows, cap = &piece.Refine, equipment.Refine.Rows, min(equipment.Caps.Refine, piece.Enhance/5)
	case "gem":
		if piece.Enhance < equipment.Gem.Open {
			return OperationPlan{}, ErrOperationLocked
		}
		if err := lordChoice(req, equipment.Gem.Choices, &piece.GemID); err != nil {
			return OperationPlan{}, err
		}
		path, rows, cap = &piece.GemLevel, equipment.Gem.Rows, min(equipment.Caps.Gem, piece.Enhance/equipment.Gem.Open)
	case "inscription":
		if piece.Refine < equipment.Inscription.Open {
			return OperationPlan{}, ErrOperationLocked
		}
		if err := lordChoice(req, equipment.Inscription.Scripts, &piece.InscriptionID); err != nil {
			return OperationPlan{}, err
		}
		path, rows, cap = &piece.InscriptionLevel, equipment.Inscription.Rows, min(equipment.Caps.Inscription, piece.Refine/equipment.Inscription.Open)
	default:
		return OperationPlan{}, ErrOperationInvalid
	}
	if req.Action == "switch" {
		if req.Key != "gem" && req.Key != "inscription" {
			return OperationPlan{}, ErrOperationInvalid
		}
		opMap(&s.Account.LordEquipment)[req.Slot] = piece
		return OperationPlan{}, nil
	}
	target, err := upgradeRank(req, *path, cap)
	if err != nil {
		return OperationPlan{}, err
	}
	if target > len(rows) {
		return OperationPlan{}, ErrOperationInvalid
	}
	costs, err := mappedCosts(rows[*path:target], "level")
	if err != nil {
		return OperationPlan{}, err
	}
	*path = target
	opMap(&s.Account.LordEquipment)[req.Slot] = piece
	plan := OperationPlan{Costs: costs, TargetRank: target}
	adjustEquipmentCopper(s, r, &plan)
	return plan, nil
}

func lordChoice(req OperationRequest, options []choice, current *string) error {
	if req.ItemID == "" {
		if req.Action == "switch" || *current == "" {
			return ErrOperationInvalid
		}
		return nil
	}
	if !slices.ContainsFunc(options, func(option choice) bool { return option.ID == req.ItemID }) ||
		req.Action != "switch" && *current != "" && req.ItemID != *current {
		return ErrOperationInvalid
	}
	*current = req.ItemID
	return nil
}

func mappedCosts(rows []map[string]int64, excluded string) ([]inventory.Delta, error) {
	var costs []inventory.Delta
	for _, row := range rows {
		for key, quantity := range row {
			if key == excluded || quantity == 0 {
				continue
			}
			if quantity < 0 {
				return nil, ErrOperationInvalid
			}
			var err error
			costs, err = accumulateDelta(costs, key, -quantity)
			if err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(costs, func(a, b inventory.Delta) int { return strings.Compare(a.Asset, b.Asset) })
	return costs, nil
}

func (r *OperationRules) banner(s *OperationState, req OperationRequest, _ opModule) (OperationPlan, error) {
	cfg := r.lord.Banner
	if s.Account.Level < cfg.Level {
		return OperationPlan{}, ErrOperationLocked
	}
	current := max(s.Account.BannerStars, cfg.Start)
	target, err := upgradeRank(req, current, cfg.Cap)
	if err != nil {
		return OperationPlan{}, err
	}
	rows := make([]map[string]int64, 0, target-current)
	for _, row := range cfg.Rows[current:target] {
		rows = append(rows, row.Cost)
	}
	costs, err := mappedCosts(rows, "")
	if err != nil {
		return OperationPlan{}, err
	}
	s.Account.BannerStars = target
	return OperationPlan{Costs: costs, TargetRank: target}, nil
}

func (r *OperationRules) soul(s *OperationState, req OperationRequest, m opModule) (OperationPlan, error) {
	cfg := r.lord.Soul
	if s.Account.Level < cfg.Level {
		return OperationPlan{}, ErrOperationLocked
	}
	if (req.Action != "refine" && req.Action != "preview") || len(req.Ingredients) == 0 || len(req.Ingredients) > 100 {
		return OperationPlan{}, ErrOperationInvalid
	}
	curves := cfg.Curve.Rows
	if s.Account.SoulLevel < 0 || s.Account.SoulLevel >= cfg.Curve.Max || len(curves) == 0 {
		return OperationPlan{}, ErrOperationConflict
	}
	key := idKey(m.ID, "soul_xp")
	current := s.Numbers[key]
	if s.Account.SoulLevel > 0 {
		current = max(current, curves[s.Account.SoulLevel-1].Total)
	}
	limit := curves[len(curves)-1].Total
	if current >= limit {
		return OperationPlan{}, ErrOperationConflict
	}
	inputs, err := r.soulInputs(s, req)
	if err != nil {
		return OperationPlan{}, err
	}
	q, err := soulQuote(current, inputs)
	if err != nil {
		return OperationPlan{}, err
	}
	if req.Action == "refine" && req.Quote != q {
		return OperationPlan{}, ErrGrowthVersion
	}
	result := OperationPlan{Inspect: req.Action == "preview", Quote: q}
	var overflow int64
	for _, row := range inputs {
		if current >= limit {
			break
		}
		needed := limit - current
		used := min(row.Quantity, (needed+row.XP-1)/row.XP)
		gain, err := opMultiply(used, row.XP)
		if err != nil || gain > math.MaxInt64-current {
			return OperationPlan{}, ErrOperationInvalid
		}
		current += gain
		if current > limit {
			overflow = current - limit
			current = limit
		}
		result.Costs = append(result.Costs, inventory.Delta{Asset: row.Asset, Amount: -used})
	}
	if !result.Inspect {
		numbers := opMap(&s.Numbers)
		numbers[key] = current
		numbers[idKey(m.ID, "soul_overflow")] += overflow
		s.Account.SoulLevel = slices.IndexFunc(curves, func(row struct {
			Level int
			Total int64 `json:"total_xp"`
		}) bool {
			return row.Total > current
		})
		if s.Account.SoulLevel < 0 {
			s.Account.SoulLevel = cfg.Curve.Max
		}
	}
	return result, nil
}

type soulEntry struct {
	Asset                 string
	Quantity, Balance, XP int64
	Stars                 int
	UseReserved           bool
}

func (r *OperationRules) soulInputs(s *OperationState, req OperationRequest) ([]soulEntry, error) {
	cfg := r.lord.Soul
	out := make([]soulEntry, 0, len(req.Ingredients))
	positions := make(map[string]int, len(req.Ingredients))
	for _, line := range req.Ingredients {
		id, err := loadID(strings.TrimPrefix(line.Asset, "general_shard_"))
		unit := cfg.Experience[r.generals[id].Quality]
		if err != nil || r.items[line.Asset].Kind != cfg.Kind || line.Quantity <= 0 || unit <= 0 {
			return nil, ErrOperationInvalid
		}
		if index, ok := positions[line.Asset]; ok {
			prior := &out[index]
			if prior.UseReserved != line.UseReserved || prior.Quantity > math.MaxInt64-line.Quantity {
				return nil, ErrOperationInvalid
			}
			prior.Quantity += line.Quantity
			continue
		}
		positions[line.Asset] = len(out)
		out = append(out, soulEntry{Asset: line.Asset, Quantity: line.Quantity, Balance: s.Balances[line.Asset], XP: unit,
			Stars: s.Account.OwnedStars[id], UseReserved: line.UseReserved})
	}
	for _, row := range out {
		if row.Stars < 0 || row.Stars >= len(cfg.Reserve.Shards) {
			return nil, ErrOperationConflict
		}
		reserve := cfg.Reserve.Shards[row.Stars]
		if row.UseReserved {
			reserve = 0
		}
		if row.Quantity > max(0, row.Balance-reserve) {
			return nil, ErrOperationLocked
		}
	}
	return out, nil
}

func soulQuote(xp int64, inputs []soulEntry) (string, error) {
	state := struct {
		XP    string
		Input []soulEntry
	}{strconv.FormatInt(xp, 10), inputs}
	data, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
