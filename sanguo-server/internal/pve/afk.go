package pve

import (
	"context"
	"fmt"
	"math"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
)

const (
	afkMode           = "afk"
	afkClockKey       = "clock"
	afkBasis    int64 = 10000
	afkUnits    int64 = 3600 * afkBasis
)

type afkRules struct {
	Stages       int     `json:"total_stages"`
	MaxHours     int64   `json:"afk_max_hours"`
	Copper       int64   `json:"afk_copper_base"`
	CopperGrowth float64 `json:"afk_copper_growth"`
	Books        int64   `json:"afk_expbook_base"`
	BooksGrowth  float64 `json:"afk_expbook_growth"`
	QuickHours   int64   `json:"quick_afk_hours"`
	Prices       []int64 `json:"quick_afk_gold"`
	PriceTail    string  `json:"quick_afk_tail"`
	Experience   struct {
		Base     int64
		PerStage int64 `json:"per_cleared_stage"`
	} `json:"afk_account_exp_per_hour"`
	gate  int
	rates [][3]int64
	vip   []afkVIP
}

type afkVIP struct {
	Level   int     `json:"vip"`
	Limit   int     `json:"quick_afk"`
	Bonus   float64 `json:"afk_bonus"`
	bonusBP int64
}

type afkClock struct {
	Stage      int      `json:"stage"`
	LastSecond int64    `json:"last_second"`
	Seconds    int64    `json:"seconds"`
	Credits    [3]int64 `json:"credits"`
	QuickDay   int      `json:"quick_day"`
	QuickUsed  int      `json:"quick_used"`
}

type afkStatus struct {
	Stage        int               `json:"stage"`
	Seconds      int64             `json:"seconds"`
	SecondsLimit int64             `json:"seconds_limit"`
	Available    []inventory.Delta `json:"available"`
	Experience   int64             `json:"account_exp"`
	QuickUsed    int               `json:"quick_used"`
	QuickLimit   int               `json:"quick_limit"`
	NextGold     int64             `json:"next_gold"`
	QuickSeconds int64             `json:"quick_seconds"`
}

type afkResult struct {
	AccountExperience int64 `json:"account_exp"`
	Seconds           int64 `json:"seconds"`
	Quick             bool  `json:"quick"`
	GoldSpent         int64 `json:"gold_spent"`
}

func loadAFKRules(dir string) (*afkRules, error) {
	var cfg struct {
		Main afkRules `json:"main_campaign"`
	}
	if err := readRoutineJSON(dir, "pve_dungeons", &cfg); err != nil {
		return nil, err
	}
	var home campaignHome
	if err := readRoutineJSON(dir, "account_home", &home); err != nil {
		return nil, err
	}
	var commercial struct {
		Levels []afkVIP `json:"vip_levels"`
	}
	if err := readRoutineJSON(dir, "vip_commercial", &commercial); err != nil {
		return nil, err
	}
	r := &cfg.Main
	r.gate = home.Features.AFK.ClearStage
	if r.gate <= 0 || r.gate > r.Stages || r.MaxHours <= 0 || r.MaxHours > math.MaxInt64/3600 ||
		len(r.Prices) == 0 || r.Prices[0] != 0 || r.PriceTail != "repeat_last" || r.QuickHours <= 0 ||
		r.QuickHours > math.MaxInt64/3600 || r.Copper <= 0 || r.Books <= 0 || r.CopperGrowth <= 0 || r.BooksGrowth <= 0 ||
		r.Experience.Base < 0 || r.Experience.PerStage <= 0 || len(commercial.Levels) == 0 {
		return nil, fmt.Errorf("invalid main AFK rules")
	}
	for _, price := range r.Prices {
		if price < 0 {
			return nil, fmt.Errorf("invalid quick AFK price")
		}
	}
	for i := range commercial.Levels {
		vip := &commercial.Levels[i]
		if vip.Level != i || vip.Limit <= 0 || vip.Bonus < 0 || vip.Bonus*float64(afkBasis) >= float64(math.MaxInt64-afkBasis) {
			return nil, fmt.Errorf("invalid VIP AFK tier %d", i)
		}
		vip.bonusBP = int64(math.Round(vip.Bonus * float64(afkBasis)))
	}
	r.vip = commercial.Levels
	r.rates = make([][3]int64, r.Stages+1)
	for stage := 1; stage <= r.Stages; stage++ {
		copper := math.Round(float64(r.Copper) * math.Pow(r.CopperGrowth, float64(stage-1)))
		books := math.Round(float64(r.Books) * math.Pow(r.BooksGrowth, float64(stage-1)))
		if copper >= float64(math.MaxInt64) || books >= float64(math.MaxInt64) ||
			int64(stage) > (math.MaxInt64-r.Experience.Base)/r.Experience.PerStage {
			return nil, fmt.Errorf("invalid AFK rate at stage %d", stage)
		}
		r.rates[stage] = [3]int64{int64(copper), int64(books), r.Experience.Base + int64(stage)*r.Experience.PerStage}
	}
	return r, nil
}

func afkMultiply(a, b int64) (int64, error) {
	if a < 0 || b < 0 || b > 0 && a > math.MaxInt64/b {
		return 0, ErrInvalid
	}
	return a * b, nil
}

func (r *afkRules) credits(stage, vip int, seconds int64) ([3]int64, error) {
	var quantities [3]int64
	if stage < 0 || stage >= len(r.rates) || vip < 0 || vip >= len(r.vip) {
		return quantities, ErrInvalid
	}
	if stage == 0 || seconds == 0 {
		return quantities, nil
	}
	effectiveSeconds, err := afkMultiply(seconds, afkBasis+r.vip[vip].bonusBP)
	if err != nil {
		return quantities, err
	}
	for i, rate := range r.rates[stage] {
		quantities[i], err = afkMultiply(rate, effectiveSeconds)
		if err != nil {
			return quantities, err
		}
	}
	return quantities, nil
}

func (r *afkRules) advance(now time.Time, state *afkClock, stage, vip int) error {
	current := now.Unix()
	if state.LastSecond == 0 {
		state.Stage, state.LastSecond = stage, current
		return nil
	}
	if current <= state.LastSecond {
		return nil
	}
	if state.Stage > 0 {
		elapsed := min(current-state.LastSecond, max(0, r.MaxHours*3600-state.Seconds))
		credits, err := r.credits(state.Stage, vip, elapsed)
		if err != nil {
			return err
		}
		for i, value := range credits {
			if state.Credits[i] > math.MaxInt64-value {
				return ErrInvalid
			}
			state.Credits[i] += value
		}
		state.Seconds += elapsed
	}
	state.Stage, state.LastSecond = stage, current
	return nil
}

func (r *afkRules) switchStage(ctx context.Context, dep Dependencies, p Player, next int) error {
	state, _, err := LoadState[afkClock](ctx, dep.State, p.Role, afkMode, afkClockKey)
	if err != nil {
		return err
	}
	if err := r.advance(p.Now, &state, p.MainClears, p.VIP); err != nil {
		return err
	}
	state.Stage = next
	return SaveState(ctx, dep.State, p.Role, afkMode, afkClockKey, state)
}

func (r *afkRules) quickCost(vip, used int) (int64, bool) {
	if vip < 0 || vip >= len(r.vip) || used < 0 || used >= r.vip[vip].Limit {
		return 0, false
	}
	return r.Prices[min(used, len(r.Prices)-1)], true
}

func afkPayout(credits [3]int64) ([]inventory.Delta, int64) {
	gains := make([]inventory.Delta, 0, 2)
	for i, id := range [...]string{"copper", "expbook"} {
		if amount := credits[i] / afkUnits; amount > 0 {
			gains = append(gains, inventory.Delta{Asset: id, Amount: amount})
		}
	}
	return gains, credits[2] / afkUnits
}

type afkDungeon struct {
	rules        *afkRules
	dependencies Dependencies
}

func LoadAFK(dir string, dep Dependencies) (DungeonMode, error) {
	rules, err := loadAFKRules(dir)
	if err != nil {
		return nil, err
	}
	return &afkDungeon{rules: rules, dependencies: dep}, nil
}

func (*afkDungeon) ID() string                  { return afkMode }
func (*afkDungeon) ReadOnly(action string) bool { return action == "status" }

func (d *afkDungeon) Validate(_ context.Context, p Player, c Command) error {
	switch c.Action {
	case "status", "claim", "quick":
	default:
		return ErrInvalid
	}
	if c.Count != 0 && c.Count != 1 || p.VIP < 0 || p.VIP >= len(d.rules.vip) {
		return ErrInvalid
	}
	if p.MainClears < d.rules.gate {
		return ErrLocked
	}
	return nil
}

func (*afkDungeon) BuildEncounter(context.Context, Player, Command) (*Encounter, error) {
	return nil, nil
}

func (d *afkDungeon) SettleRewards(ctx context.Context, p Player, c Command, _ *Outcome) (Result, error) {
	state, _, err := LoadState[afkClock](ctx, d.dependencies.State, p.Role, afkMode, afkClockKey)
	if err != nil {
		return Result{}, err
	}
	if day := routineDay(p.Now); state.QuickDay < day {
		state.QuickDay, state.QuickUsed = day, 0
	}
	switch c.Action {
	case "quick":
		return d.quick(ctx, p, c, state)
	case "status", "claim":
	default:
		return Result{}, ErrInvalid
	}
	if err := d.rules.advance(p.Now, &state, p.MainClears, p.VIP); err != nil {
		return Result{}, err
	}
	rewards, xp := afkPayout(state.Credits)
	if c.Action == "status" {
		next, _ := d.rules.quickCost(p.VIP, state.QuickUsed)
		return ResultData(afkStatus{Stage: p.MainClears, Seconds: state.Seconds, SecondsLimit: d.rules.MaxHours * 3600,
			Available: rewards, Experience: xp, QuickUsed: state.QuickUsed, QuickLimit: d.rules.vip[p.VIP].Limit,
			NextGold: next, QuickSeconds: d.rules.QuickHours * 3600})
	}
	seconds := state.Seconds
	for i, value := range state.Credits {
		state.Credits[i] = value % afkUnits
	}
	state.Seconds = 0
	return d.pay(ctx, p, c, state, rewards, xp, seconds, 0)
}

func (d *afkDungeon) quick(ctx context.Context, p Player, c Command, state afkClock) (Result, error) {
	gold, valid := d.rules.quickCost(p.VIP, state.QuickUsed)
	if !valid || state.QuickDay != routineDay(p.Now) {
		return Result{}, ErrLocked
	}
	seconds := d.rules.QuickHours * 3600
	credits, err := d.rules.credits(p.MainClears, p.VIP, seconds)
	if err != nil {
		return Result{}, err
	}
	rewards, xp := afkPayout(credits)
	state.QuickUsed++
	return d.pay(ctx, p, c, state, rewards, xp, seconds, gold)
}

func (d *afkDungeon) pay(ctx context.Context, p Player, c Command, state afkClock, rewards []inventory.Delta, xp, seconds, gold int64) (Result, error) {
	moves := rewards
	if gold > 0 {
		moves = append(append([]inventory.Delta(nil), rewards...), inventory.Delta{Asset: "gold", Amount: -gold})
	}
	if len(moves) > 0 {
		err := d.dependencies.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(afkMode, c.RequestID, "assets"), "pve.afk."+c.Action, moves)
		if err != nil {
			return Result{}, err
		}
	}
	if xp > 0 {
		_, err := d.dependencies.Accounts.SettlePVE(ctx, p.Role, LedgerKey(afkMode, c.RequestID, "xp"),
			account.PVESettlement{Mode: account.Passive, Experience: xp})
		if err != nil {
			return Result{}, err
		}
	}
	if err := SaveState(ctx, d.dependencies.State, p.Role, afkMode, afkClockKey, state); err != nil {
		return Result{}, err
	}
	out, err := ResultData(afkResult{AccountExperience: xp, Seconds: seconds, Quick: c.Action == "quick", GoldSpent: gold})
	out.Rewards = rewards
	if xp > 0 || len(rewards) > 0 {
		out.recordProgress("afk_claim", 1)
	}
	return out, err
}
