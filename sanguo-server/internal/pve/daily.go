package pve

import (
	"context"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/clock"
)

const dailyMode = "daily"

type dailyDefinition struct {
	ID        string
	Name      string
	Encounter string `json:"encounter_id"`
	Level     int    `json:"unlock_acc_lv"`
	Day       int    `json:"unlock_day"`
}

type dailyTier struct {
	Tier  int
	Level int                          `json:"unlock_acc_lv"`
	Power int64                        `json:"rec_power"`
	Drops map[string][]inventory.Delta `json:"drops_by_dungeon"`
}

type dailyBonus struct {
	Dungeon string `json:"dungeon_id"`
	From    int    `json:"from_tier"`
	Item    string `json:"item_id"`
	Base    int64  `json:"base_quantity"`
	Growth  int64  `json:"per_tier_above_min"`
}

type dailyModeRules struct {
	deps        Dependencies
	battles     *campaignTables
	definitions []dailyDefinition
	byID        map[string]dailyDefinition
	tiers       []dailyTier
	attempts    int
	prices      []int64
	vip         []routineVIPConfig
}

type dailyDungeonProgress struct {
	Cleared uint16 `json:"cleared_tiers"`
	Used    int    `json:"used,omitempty"`
	Bought  int    `json:"bought,omitempty"`
}

type dailyProgress struct {
	Day      int                             `json:"day"`
	Dungeons map[string]dailyDungeonProgress `json:"dungeons"`
}

type dailyTierEntry struct {
	Tier    int               `json:"tier"`
	Level   int               `json:"unlock_level"`
	Power   int64             `json:"recommended_power"`
	Allowed bool              `json:"unlocked"`
	Cleared bool              `json:"cleared"`
	Drops   []inventory.Delta `json:"drops"`
}

type dailyEntry struct {
	Key           string           `json:"dungeon"`
	Name          string           `json:"name"`
	Level         int              `json:"unlock_level"`
	Day           int              `json:"unlock_day"`
	Allowed       bool             `json:"unlocked"`
	Remaining     int              `json:"remaining_attempts"`
	Bought        int              `json:"bought_attempts"`
	PurchaseLeft  int              `json:"purchases_remaining"`
	NextPrice     int64            `json:"next_price,omitempty"`
	Tiers         []dailyTierEntry `json:"tiers,omitempty"`
	HighestSweep  int              `json:"highest_cleared_tier,omitempty"`
	Completed     int              `json:"completed,omitempty"`
	CompletedTier int              `json:"completed_tier,omitempty"`
}

func LoadDaily(dir string, deps Dependencies) (DungeonMode, error) {
	var data struct {
		Attempts int               `json:"daily_dungeons_free_attempts"`
		Dungeons []dailyDefinition `json:"daily_dungeons"`
		Tiers    []dailyTier       `json:"daily_dungeon_tiers"`
		Rules    struct {
			Prices  []int64      `json:"buy_gold"`
			Tail    string       `json:"buy_tail"`
			Bonus   []dailyBonus `json:"bonus_schedule"`
			Stamina int64
		} `json:"daily_rules"`
	}
	if err := readRoutineJSON(dir, "pve_dungeons", &data); err != nil {
		return nil, err
	}
	if data.Attempts <= 0 || len(data.Dungeons) == 0 || len(data.Tiers) == 0 || len(data.Tiers) > 16 || len(data.Rules.Prices) == 0 ||
		data.Rules.Tail != "repeat_last" || data.Rules.Stamina != 0 {
		return nil, fmt.Errorf("invalid daily resource dungeon settings")
	}
	vip, err := loadRoutineVIP(dir)
	if err != nil {
		return nil, err
	}
	battles, err := loadCampaignTables(dir)
	if err != nil {
		return nil, err
	}
	m := &dailyModeRules{deps: deps, battles: battles, vip: vip, definitions: data.Dungeons, byID: make(map[string]dailyDefinition),
		tiers: data.Tiers, attempts: data.Attempts, prices: data.Rules.Prices}
	for _, price := range m.prices {
		if price <= 0 {
			return nil, fmt.Errorf("invalid daily resource price")
		}
	}
	for _, d := range m.definitions {
		if d.ID == "" || m.byID[d.ID].ID != "" || d.Level < 1 || d.Day < 1 || d.Name == "" {
			return nil, fmt.Errorf("invalid dungeon %q", d.ID)
		}
		if _, err := battles.npcs(d.Encounter, 1, 0, m.tiers[0].Power, 1, false); err != nil {
			return nil, err
		}
		m.byID[d.ID] = d
	}
	for i, tier := range m.tiers {
		if tier.Tier != i+1 || tier.Level < 1 || tier.Power < 1 || len(tier.Drops) != len(m.definitions) {
			return nil, fmt.Errorf("invalid difficulty %d", tier.Tier)
		}
		for _, d := range m.definitions {
			if len(tier.Drops[d.ID]) == 0 {
				return nil, fmt.Errorf("missing rewards for %s tier %d", d.ID, tier.Tier)
			}
			for _, row := range tier.Drops[d.ID] {
				if row.Asset == "" || row.Asset == "weapon_soul" || row.Amount <= 0 {
					return nil, fmt.Errorf("invalid reward for %s tier %d", d.ID, tier.Tier)
				}
			}
		}
	}
	for _, b := range data.Rules.Bonus {
		if m.byID[b.Dungeon].ID == "" || b.Item == "" || b.Item == "weapon_soul" || b.From <= 0 || b.From > len(m.tiers) || b.Base <= 0 ||
			b.Growth < 0 || b.Growth > (math.MaxInt64-b.Base)/int64(len(m.tiers)) {
			return nil, fmt.Errorf("invalid daily bonus for %s", b.Dungeon)
		}
		for i := b.From - 1; i < len(m.tiers); i++ {
			t := m.tiers[i]
			amt := b.Base + int64(t.Tier-b.From)*b.Growth
			rows, err := routineRewards(t.Drops[b.Dungeon], []inventory.Delta{{Asset: b.Item, Amount: amt}}, 1)
			if err != nil {
				return nil, err
			}
			t.Drops[b.Dungeon] = rows
		}
	}
	return m, nil
}

func (*dailyModeRules) ID() string                  { return dailyMode }
func (*dailyModeRules) ReadOnly(action string) bool { return action == "list" }

func (m *dailyModeRules) load(ctx context.Context, p Player) (dailyProgress, error) {
	state, _, err := LoadState[dailyProgress](ctx, m.deps.State, p.Role, m.ID(), "progress")
	if state.Dungeons == nil {
		state.Dungeons = make(map[string]dailyDungeonProgress)
	}
	if day := routineDay(p.Now); day != state.Day {
		state.Day = day
		for key, row := range state.Dungeons {
			row.Used, row.Bought = 0, 0
			state.Dungeons[key] = row
		}
	}
	return state, err
}

func dailyServerDay(now, opened time.Time) int {
	return max(1, 1+int(clock.DayStart(now).Sub(clock.DayStart(opened))/(24*time.Hour)))
}

func dailyUnlocked(p Player, d dailyDefinition) bool {
	return p.Level >= d.Level && dailyServerDay(p.Now, p.OpenedAt) >= d.Day
}

func (d dailyDungeonProgress) cleared(tier int) bool {
	return tier >= 1 && tier <= 16 && d.Cleared&(1<<uint(tier-1)) != 0
}

func (m *dailyModeRules) remaining(d dailyDungeonProgress) int {
	return max(0, m.attempts+d.Bought-d.Used)
}

func (m *dailyModeRules) best(p Player, d dailyDefinition, s dailyDungeonProgress) int {
	if !dailyUnlocked(p, d) {
		return 0
	}
	for i := len(m.tiers) - 1; i >= 0; i-- {
		tier := m.tiers[i]
		if p.Level >= tier.Level && s.cleared(tier.Tier) {
			return tier.Tier
		}
	}
	return 0
}

func (m *dailyModeRules) Validate(ctx context.Context, p Player, c Command) error {
	if p.VIP < 0 || p.VIP >= len(m.vip) {
		return ErrInvalid
	}
	if c.Action == "list" {
		if c.Key != "" && m.byID[c.Key].ID == "" {
			return ErrNotFound
		}
		return nil
	}
	state, err := m.load(ctx, p)
	if err != nil {
		return err
	}
	if c.Action == "sweep_all" {
		if c.Key != "" || c.Difficulty != 0 || c.Count != 0 {
			return ErrInvalid
		}
		if !m.vip[p.VIP].Unlocks.DailySweep {
			return ErrLocked
		}
		for _, d := range m.definitions {
			s := state.Dungeons[d.ID]
			if m.remaining(s) > 0 && m.best(p, d, s) > 0 {
				return nil
			}
		}
		return ErrConflict
	}
	d := m.byID[c.Key]
	if d.ID == "" {
		return ErrNotFound
	}
	if !dailyUnlocked(p, d) {
		return ErrLocked
	}
	count, err := routineCount(c.Count)
	if err != nil {
		return err
	}
	status := state.Dungeons[d.ID]
	if c.Action == "buy" {
		if c.Difficulty != 0 {
			return ErrInvalid
		}
		if m.vip[p.VIP].Buys == 0 {
			return ErrLocked
		}
		if count > m.vip[p.VIP].Buys-status.Bought {
			return ErrConflict
		}
		return nil
	}
	if c.Difficulty < 1 || c.Difficulty > len(m.tiers) {
		return ErrInvalid
	}
	tier := m.tiers[c.Difficulty-1]
	if p.Level < tier.Level {
		return ErrLocked
	}
	switch c.Action {
	case "challenge":
		if count != 1 {
			return ErrInvalid
		}
	case "sweep":
		if !status.cleared(tier.Tier) {
			return ErrLocked
		}
	default:
		return ErrInvalid
	}
	if count > m.remaining(status) {
		return ErrConflict
	}
	return nil
}

func (m *dailyModeRules) BuildEncounter(_ context.Context, _ Player, c Command) (*Encounter, error) {
	if c.Action != "challenge" {
		return nil, nil
	}
	if c.Difficulty < 1 || c.Difficulty > len(m.tiers) {
		return nil, ErrInvalid
	}
	d, t := m.byID[c.Key], m.tiers[c.Difficulty-1]
	units, err := m.battles.npcs(d.Encounter, 1, 0, t.Power, 1, false)
	if err != nil {
		return nil, err
	}
	return &Encounter{Scene: "pve_daily", Power: t.Power, Defenders: units}, nil
}

func (m *dailyModeRules) SettleRewards(ctx context.Context, p Player, c Command, o *Outcome) (Result, error) {
	state, err := m.load(ctx, p)
	if err != nil {
		return Result{}, err
	}
	switch c.Action {
	case "list":
		return m.list(p, c, state)
	case "challenge":
		if o == nil {
			return Result{}, ErrConflict
		}
		if !o.Won {
			entry := m.entry(p, m.byID[c.Key], state.Dungeons[c.Key], false)
			result, err := ResultData(entry)
			attachRoutineReplay(&result, o)
			return result, err
		}
	case "buy":
		return m.buy(ctx, p, c, state)
	case "sweep", "sweep_all":
	default:
		return Result{}, ErrInvalid
	}
	return m.sweep(ctx, p, c, o, state)
}

func (m *dailyModeRules) buy(ctx context.Context, p Player, c Command, state dailyProgress) (Result, error) {
	d := m.byID[c.Key]
	row := state.Dungeons[c.Key]
	count, err := routineCount(c.Count)
	if err != nil {
		return Result{}, err
	}
	var total int64
	for range count {
		price := m.prices[min(row.Bought, len(m.prices)-1)]
		if price > math.MaxInt64-total {
			return Result{}, ErrInvalid
		}
		total += price
		row.Bought++
	}
	if err := m.deps.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "buy"), "pve.daily.buy",
		[]inventory.Delta{{Asset: inventory.Gold, Amount: -total}}); err != nil {
		return Result{}, err
	}
	state.Dungeons[c.Key] = row
	if err := SaveState(ctx, m.deps.State, p.Role, m.ID(), "progress", state); err != nil {
		return Result{}, err
	}
	return ResultData(m.entry(p, d, row, false))
}

func (m *dailyModeRules) sweep(ctx context.Context, p Player, c Command, o *Outcome, state dailyProgress) (Result, error) {
	count, err := routineCount(c.Count)
	if err != nil {
		return Result{}, err
	}
	keys := m.definitions
	if c.Action != "sweep_all" {
		keys = []dailyDefinition{m.byID[c.Key]}
	}
	entries := make([]dailyEntry, 0, len(keys))
	var ledger []inventory.Delta
	for _, d := range keys {
		progress := state.Dungeons[d.ID]
		tier, uses := c.Difficulty, count
		if c.Action == "sweep_all" {
			tier, uses = m.best(p, d, progress), m.remaining(progress)
			if uses == 0 || tier == 0 {
				continue
			}
		}
		ledger, err = routineRewards(ledger, m.tiers[tier-1].Drops[d.ID], int64(uses))
		if err != nil {
			return Result{}, err
		}
		if c.Action == "challenge" {
			progress.Cleared |= 1 << uint(tier-1)
		}
		progress.Used += uses
		state.Dungeons[d.ID] = progress
		entry := m.entry(p, d, progress, false)
		entry.Completed, entry.CompletedTier = uses, tier
		entries = append(entries, entry)
	}
	if len(ledger) == 0 {
		return Result{}, ErrConflict
	}
	if err := m.deps.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "reward"), "pve.daily.reward", ledger); err != nil {
		return Result{}, err
	}
	if err := SaveState(ctx, m.deps.State, p.Role, m.ID(), "progress", state); err != nil {
		return Result{}, err
	}
	result, err := ResultData(entries)
	result.Rewards = ledger
	attachRoutineReplay(&result, o)
	var completed int64
	for _, entry := range entries {
		count := int64(entry.Completed)
		completed += count
		switch entry.Key {
		case "forge", "training":
			result.recordProgress(entry.Key+"_dungeon_clear", count)
		case "library":
			result.recordProgress("library_clear", count)
		}
	}
	result.recordProgress("dungeon_clear", completed)
	return result, err
}

func (m *dailyModeRules) list(p Player, c Command, s dailyProgress) (Result, error) {
	var entries []dailyEntry
	for _, d := range m.definitions {
		if c.Key != "" && c.Key != d.ID {
			continue
		}
		entries = append(entries, m.entry(p, d, s.Dungeons[d.ID], true))
	}
	return ResultData(entries)
}

func (m *dailyModeRules) entry(p Player, d dailyDefinition, progress dailyDungeonProgress, includeTiers bool) dailyEntry {
	entry := dailyEntry{Key: d.ID, Name: d.Name, Level: d.Level, Day: d.Day, Allowed: dailyUnlocked(p, d), Remaining: m.remaining(progress),
		Bought: progress.Bought, PurchaseLeft: max(0, m.vip[p.VIP].Buys-progress.Bought), HighestSweep: m.best(p, d, progress)}
	if entry.Allowed && entry.PurchaseLeft > 0 {
		entry.NextPrice = m.prices[min(progress.Bought, len(m.prices)-1)]
	}
	if includeTiers {
		entry.Tiers = make([]dailyTierEntry, 0, len(m.tiers))
		for _, t := range m.tiers {
			entry.Tiers = append(entry.Tiers, dailyTierEntry{Tier: t.Tier, Level: max(t.Level, d.Level), Power: t.Power,
				Allowed: entry.Allowed && p.Level >= t.Level, Cleared: progress.cleared(t.Tier), Drops: t.Drops[d.ID]})
		}
	}
	return entry
}
