package pve

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strconv"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
)

const eliteMode = "elite"

type eliteRules struct {
	Chapters        int
	Bosses          int         `json:"bosses_per_chapter"`
	Stamina         int64       `json:"stamina_per_challenge"`
	Attempts        int         `json:"daily_free_attempts_per_boss"`
	ShardRange      [2]int64    `json:"blue_shard_drop_range"`
	ShardChance     []float64   `json:"shard_chances"`
	Extras          []eliteDrop `json:"extra_independent_drops"`
	Prices          []int64     `json:"reset_gold"`
	ResetAttempts   int         `json:"attempts_per_reset"`
	ResetCap        int         `json:"max_resets_per_boss_daily"`
	Experience      int64       `json:"exp_per_stamina"`
	AttemptConsumed string      `json:"attempt_consumed"`
	SweepRequires   string      `json:"sweep_requires"`
	StarsRef        string      `json:"stars_ref"`
}

type eliteDrop struct {
	Asset  string `json:"item_id"`
	Chance float64
	Amount int64 `json:"quantity"`
}

type eliteStage struct {
	ID        int
	Chapter   int `json:"chapter_id"`
	Name      string
	Encounter string  `json:"encounter_id"`
	Unlock    int     `json:"unlock_stage"`
	Power     int64   `json:"rec_power"`
	Target    int     `json:"target_general_id"`
	Commander int     `json:"commander_general_id"`
	Budget    float64 `json:"budget_multiplier"`
}

type eliteModeRules struct {
	deps                        Dependencies
	rules                       eliteRules
	stages                      []eliteStage
	battles                     *campaignTables
	terrain                     map[int]string
	vip                         []routineVIPConfig
	twoCasualties, threeSeconds int
}

type eliteBossState struct {
	Stars int `json:"stars"`
	Used  int `json:"used,omitempty"`
	Paid  int `json:"paid_resets,omitempty"`
	Free  int `json:"free_resets,omitempty"`
	Day   int `json:"day,omitempty"`
}

type eliteProgress struct {
	Bosses   map[int]eliteBossState `json:"bosses"`
	FreeDay  int                    `json:"free_day,omitempty"`
	FreeUsed int                    `json:"free_used,omitempty"`
}

type eliteEntry struct {
	Boss           int    `json:"boss"`
	Name           string `json:"name"`
	Chapter        int    `json:"chapter"`
	UnlockStage    int    `json:"unlock_stage"`
	Power          int64  `json:"recommended_power"`
	GeneralID      int    `json:"target_general_id"`
	Allowed        bool   `json:"unlocked"`
	Stars          int    `json:"stars"`
	Remaining      int    `json:"remaining_attempts"`
	PaidResets     int    `json:"paid_resets"`
	VIPFreeLeft    int    `json:"vip_free_resets_remaining"`
	Won            bool   `json:"won,omitempty"`
	ChallengeCount int    `json:"challenge_count,omitempty"`
	Experience     int64  `json:"account_exp_granted,omitempty"`
}

func LoadElite(dir string, deps Dependencies) (DungeonMode, error) {
	mode := &eliteModeRules{deps: deps, terrain: map[int]string{}}
	var opts struct {
		Rules eliteRules `json:"elite_campaign"`
		Main  struct {
			Stars struct{ One, Two, Three string }
		} `json:"main_campaign"`
	}
	var catalog routineCampaign
	var err error
	if err = readRoutineJSON(dir, "pve_dungeons", &opts); err != nil {
		return nil, err
	}
	if err = readRoutineJSON(dir, "campaign", &catalog); err != nil {
		return nil, err
	}
	mode.battles, err = loadCampaignTables(dir)
	if err != nil {
		return nil, err
	}
	mode.vip, err = loadRoutineVIP(dir)
	if err != nil {
		return nil, err
	}
	r := opts.Rules
	if r.Chapters <= 0 || r.Bosses <= 0 || len(catalog.Elite) != r.Chapters*r.Bosses || len(catalog.Chapters) != r.Chapters ||
		r.Stamina <= 0 || r.Experience <= 0 || r.Attempts <= 0 || r.ResetAttempts <= 0 || r.ResetCap <= 0 || len(r.Prices) != r.ResetCap ||
		r.ShardRange[0] < 1 || r.ShardRange[1] < r.ShardRange[0] || int64(len(r.ShardChance)) != r.ShardRange[1]-r.ShardRange[0]+1 ||
		r.AttemptConsumed != "victory" || r.SweepRequires != "three_stars" || r.StarsRef != "main_campaign.stars" || opts.Main.Stars.One != "win" {
		return nil, fmt.Errorf("invalid Elite configuration")
	}
	mode.twoCasualties, err = campaignRuleNumber(campaignTwoStars, opts.Main.Stars.Two)
	if err != nil {
		return nil, err
	}
	mode.threeSeconds, err = campaignRuleNumber(campaignThreeStars, opts.Main.Stars.Three)
	if err != nil {
		return nil, err
	}
	for _, price := range r.Prices {
		if price <= 0 {
			return nil, fmt.Errorf("invalid Elite reset price")
		}
	}
	var totalChance float64
	for _, chance := range r.ShardChance {
		if chance <= 0 || chance > 1 {
			return nil, fmt.Errorf("invalid Elite shard probability")
		}
		totalChance += chance
	}
	if math.Abs(totalChance-1) > 1e-9 {
		return nil, fmt.Errorf("Elite shard probabilities do not total 1")
	}
	for _, drop := range r.Extras {
		if drop.Asset == "" || drop.Amount <= 0 || drop.Chance <= 0 || drop.Chance > 1 {
			return nil, fmt.Errorf("invalid Elite independent reward")
		}
	}
	var generals []struct {
		ID      int
		Quality string
	}
	if err := readRoutineJSON(dir, "generals", &generals); err != nil {
		return nil, err
	}
	blue := make(map[int]bool)
	for _, g := range generals {
		if g.Quality == "blue" {
			blue[g.ID] = false
		}
	}
	for _, chapter := range catalog.Chapters {
		mode.terrain[chapter.ID] = chapter.Terrain
	}
	for i, row := range catalog.Elite {
		if _, exists := blue[row.Target]; !exists || row.ID != i+1 || row.Chapter != i/r.Bosses+1 || row.Name == "" ||
			row.Unlock <= 0 || row.Power <= 0 || row.Budget <= 0 || float64(row.Power)*row.Budget >= float64(math.MaxInt64) ||
			mode.terrain[row.Chapter] == "" {
			return nil, fmt.Errorf("invalid Elite stage %d", row.ID)
		}
		if _, err := mode.battles.npcs(row.Encounter, row.Chapter, row.Commander, row.Power, row.Budget, true); err != nil {
			return nil, err
		}
		blue[row.Target] = true
	}
	covered := 0
	for _, found := range blue {
		if found {
			covered++
		}
	}
	expectedCoverage := min(len(blue), len(catalog.Elite))
	if covered < expectedCoverage {
		return nil, fmt.Errorf("elite stages only cover %d/%d blue generals", covered, expectedCoverage)
	}
	mode.rules, mode.stages = r, catalog.Elite
	return mode, nil
}

func (*eliteModeRules) ID() string                  { return eliteMode }
func (*eliteModeRules) ReadOnly(action string) bool { return action == "list" }

func (m *eliteModeRules) load(ctx context.Context, p Player) (eliteProgress, error) {
	state, _, err := LoadState[eliteProgress](ctx, m.deps.State, p.Role, m.ID(), "progress")
	if state.Bosses == nil {
		state.Bosses = make(map[int]eliteBossState)
	}
	if day := routineDay(p.Now); state.FreeDay != day {
		state.FreeDay, state.FreeUsed = day, 0
	}
	return state, err
}

func (s eliteProgress) today(id, day int) eliteBossState {
	b := s.Bosses[id]
	if b.Day != day {
		b.Day, b.Used, b.Free, b.Paid = day, 0, 0, 0
	}
	return b
}

func (m *eliteModeRules) remaining(b eliteBossState) int {
	return max(0, m.rules.Attempts+m.rules.ResetAttempts*(b.Free+b.Paid)-b.Used)
}

func (m *eliteModeRules) Validate(ctx context.Context, p Player, c Command) error {
	if p.VIP < 0 || p.VIP >= len(m.vip) {
		return ErrInvalid
	}
	if c.Action == "list" {
		if c.GeneralID < 0 {
			return ErrInvalid
		}
		return nil
	}
	if c.Stage < 1 || c.Stage > len(m.stages) {
		return ErrInvalid
	}
	row := m.stages[c.Stage-1]
	if p.MainClears < row.Unlock {
		return ErrLocked
	}
	state, err := m.load(ctx, p)
	if err != nil {
		return err
	}
	boss := state.today(row.ID, routineDay(p.Now))
	count, err := routineCount(c.Count)
	if err != nil {
		return err
	}
	switch c.Action {
	case "reset":
		if count != 1 {
			return ErrInvalid
		}
		if state.FreeUsed >= m.vip[p.VIP].Unlocks.EliteReset && boss.Paid >= m.rules.ResetCap {
			return ErrConflict
		}
		return nil
	case "sweep":
		if boss.Stars < 3 || count > 1 && !m.vip[p.VIP].Unlocks.EliteSweep {
			return ErrLocked
		}
	case "challenge":
		if count != 1 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	if count > m.remaining(boss) {
		return ErrConflict
	}
	if err := m.deps.Accounts.SyncStamina(ctx, p.Role); err != nil {
		return err
	}
	stamina, err := m.deps.Assets.Balance(ctx, p.Role, inventory.Stamina)
	if err != nil {
		return err
	}
	if stamina < m.rules.Stamina*int64(count) {
		return inventory.ErrInsufficient
	}
	return nil
}

func (m *eliteModeRules) BuildEncounter(_ context.Context, _ Player, c Command) (*Encounter, error) {
	if c.Action != "challenge" {
		return nil, nil
	}
	if c.Stage < 1 || c.Stage > len(m.stages) {
		return nil, ErrInvalid
	}
	row := m.stages[c.Stage-1]
	units, err := m.battles.npcs(row.Encounter, row.Chapter, row.Commander, row.Power, row.Budget, true)
	if err != nil {
		return nil, err
	}
	return &Encounter{Scene: "pve_elite", Terrain: m.terrain[row.Chapter], Power: row.Power, Defenders: units}, nil
}

func (m *eliteModeRules) SettleRewards(ctx context.Context, p Player, c Command, o *Outcome) (Result, error) {
	state, err := m.load(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if c.Action == "list" {
		return m.list(p, c, state)
	}
	if c.Stage <= 0 || c.Stage > len(m.stages) || p.VIP < 0 || p.VIP >= len(m.vip) {
		return Result{}, ErrInvalid
	}
	row := m.stages[c.Stage-1]
	b := state.today(row.ID, routineDay(p.Now))
	offer := m.vip[p.VIP].Unlocks
	if c.Action == "reset" {
		if state.FreeUsed < offer.EliteReset {
			state.FreeUsed++
			b.Free++
		} else {
			if b.Paid < 0 || b.Paid >= len(m.rules.Prices) {
				return Result{}, ErrConflict
			}
			price := m.rules.Prices[b.Paid]
			debit := []inventory.Delta{{Asset: inventory.Gold, Amount: -price}}
			if err := m.deps.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "reset"), "pve.elite.reset", debit); err != nil {
				return Result{}, err
			}
			b.Paid++
		}
		state.Bosses[row.ID] = b
		if err := SaveState(ctx, m.deps.State, p.Role, m.ID(), "progress", state); err != nil {
			return Result{}, err
		}
		return ResultData(m.entry(p, row, b, state.FreeUsed))
	}
	if c.Action != "challenge" && c.Action != "sweep" {
		return Result{}, ErrInvalid
	}
	if c.Action == "challenge" && o == nil {
		return Result{}, ErrConflict
	}
	won := c.Action == "sweep" || o.Won
	entry := m.entry(p, row, b, state.FreeUsed)
	if !won {
		result, err := ResultData(entry)
		attachRoutineReplay(&result, o)
		return result, err
	}
	count, err := routineCount(c.Count)
	if err != nil {
		return Result{}, err
	}
	if c.Action == "challenge" {
		b.Stars = max(b.Stars, routineStars(o, m.twoCasualties, m.threeSeconds))
	}
	b.Used += count
	state.Bosses[row.ID] = b
	stamina := m.rules.Stamina * int64(count)
	if _, err := m.deps.Accounts.SettlePVE(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "experience"),
		account.PVESettlement{Mode: account.Elite, StaminaSpent: stamina}); err != nil {
		return Result{}, err
	}
	rewards, err := m.rewards(row, p.Seed, count)
	if err != nil {
		return Result{}, err
	}
	if err := m.deps.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "reward"), "pve.elite.reward", rewards); err != nil {
		return Result{}, err
	}
	if err := SaveState(ctx, m.deps.State, p.Role, m.ID(), "progress", state); err != nil {
		return Result{}, err
	}
	entry = m.entry(p, row, b, state.FreeUsed)
	entry.Won, entry.ChallengeCount, entry.Experience = true, count, stamina*m.rules.Experience
	result, err := ResultData(entry)
	result.Rewards = rewards
	attachRoutineReplay(&result, o)
	result.recordProgress("elite_clear", int64(count))
	return result, err
}

func (m *eliteModeRules) rewards(row eliteStage, seed int64, count int) ([]inventory.Delta, error) {
	gen := rand.New(rand.NewSource(seed))
	rewards := []inventory.Delta{{Asset: "general_shard_" + strconv.Itoa(row.Target)}}
	for range count {
		r := gen.Float64()
		shards := m.rules.ShardRange[1]
		for i, chance := range m.rules.ShardChance {
			r -= chance
			if r < 0 {
				shards = m.rules.ShardRange[0] + int64(i)
				break
			}
		}
		rewards[0].Amount += shards
		for _, drop := range m.rules.Extras {
			if gen.Float64() < drop.Chance {
				var err error
				rewards, err = routineRewards(rewards, []inventory.Delta{{Asset: drop.Asset, Amount: drop.Amount}}, 1)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	return rewards, nil
}

func (m *eliteModeRules) list(p Player, c Command, state eliteProgress) (Result, error) {
	out := make([]eliteEntry, 0, len(m.stages))
	for _, row := range m.stages {
		if c.GeneralID == 0 || row.Target == c.GeneralID {
			out = append(out, m.entry(p, row, state.today(row.ID, routineDay(p.Now)), state.FreeUsed))
		}
	}
	if c.GeneralID != 0 && len(out) == 0 {
		return Result{}, ErrNotFound
	}
	return ResultData(out)
}

func (m *eliteModeRules) entry(p Player, row eliteStage, b eliteBossState, freeUsed int) eliteEntry {
	return eliteEntry{Boss: row.ID, Name: row.Name, Chapter: row.Chapter, UnlockStage: row.Unlock, Power: row.Power, GeneralID: row.Target, Allowed: p.MainClears >= row.Unlock,
		Stars: b.Stars, Remaining: m.remaining(b), PaidResets: b.Paid, VIPFreeLeft: max(0, m.vip[p.VIP].Unlocks.EliteReset-freeUsed)}
}

func routineStars(o *Outcome, twoCasualties, threeSeconds int) int {
	if !o.Won {
		return 0
	}
	if len(o.Attackers) == 0 || o.Replay.TickRateHz <= 0 {
		return 1
	}
	known, dead := 0, 0
	for _, actor := range o.Attackers {
		for _, stand := range o.Replay.FinalUnits {
			if stand.Side != 0 || actor.UnitID != stand.UnitID {
				continue
			}
			known++
			if stand.HP == 0 {
				dead++
			}
			break
		}
	}
	if known != len(o.Attackers) || dead > twoCasualties {
		return 1
	}
	if dead == 0 && int64(o.Replay.TotalTicks) <= int64(threeSeconds)*int64(o.Replay.TickRateHz) {
		return 3
	}
	return 2
}
