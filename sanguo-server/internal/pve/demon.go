package pve

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

const demonMode = "demon_boss"

type demonBoss struct {
	ID        string           `json:"boss_id"`
	Name      string           `json:"name"`
	Weekdays  []int            `json:"weekdays"`
	Troop     battle.TroopType `json:"troop"`
	Encounter string           `json:"encounter_id"`
	Trait     string           `json:"trait"`
}

type demonMilestone struct {
	Tier    int               `json:"tier"`
	Minimum int64             `json:"min_damage"`
	Rewards []inventory.Delta `json:"grants"`
}

type demonRankRewards struct {
	Min     int               `json:"min"`
	Max     *int              `json:"max"`
	Rewards []inventory.Delta `json:"grants"`
}

type demonRules struct {
	Level      int                `json:"unlock_acc_lv"`
	Day        int                `json:"unlock_day"`
	Free       int                `json:"daily_free_attempts"`
	Extra      int                `json:"daily_buy_limit"`
	Gold       []int64            `json:"buy_gold"`
	Seconds    int                `json:"battle_seconds"`
	Infinite   bool               `json:"infinite_hp"`
	RankingAt  string             `json:"rank_settle_time"`
	Rotation   []demonBoss        `json:"weekly_rotation"`
	Milestones []demonMilestone   `json:"damage_milestones"`
	Ranks      []demonRankRewards `json:"daily_rank_rewards"`
}

type demonProgress struct {
	Used      int    `json:"attempts_used"`
	Purchased int    `json:"attempts_bought"`
	Total     int64  `json:"total_damage"`
	Best      int64  `json:"best_damage"`
	Claimed   uint32 `json:"claimed_mask"`
}

type DemonRank struct {
	ID           int64      `json:"-"`
	Role         model.Role `json:"-"`
	PlayerID     int64      `json:"role_id,string"`
	Position     int        `json:"position"`
	Damage       int64      `json:"damage"`
	FirstReached time.Time  `json:"first_reached_at"`
}

type DemonRanking interface {
	Score(context.Context, model.Role, int, int64, time.Time) error
	Rankings(context.Context, int64, int, int) ([]DemonRank, error)
	PendingDays(context.Context, int64, int) ([]int, error)
	Seal(context.Context, int64, int) error
	Unpaid(context.Context, int64, int, int) ([]DemonRank, error)
	Deliver(context.Context, DemonRank, func(context.Context, model.Role, int) error) error
	Complete(context.Context, int64, int) error
}

type DemonRankedMailbox interface {
	EnqueueRanked(context.Context, model.Role, string, string, []inventory.Delta) error
}

type DemonMode struct {
	config       demonRules
	dep          Dependencies
	ranking      DemonRanking
	mailbox      DemonRankedMailbox
	rotation     [7]demonBoss
	enemies      map[string]battle.SquadUnit
	hour, minute int
}

func (m *DemonMode) WithRankedMailbox(mailbox DemonRankedMailbox) {
	m.mailbox = mailbox
}

func LoadDemon(dir string, dep Dependencies, rank DemonRanking) (*DemonMode, error) {
	var data struct {
		Demon demonRules `json:"demon_boss"`
	}
	if err := readRoutineJSON(dir, "pve_dungeons", &data); err != nil {
		return nil, err
	}
	m := &DemonMode{config: data.Demon, dep: dep, ranking: rank, enemies: make(map[string]battle.SquadUnit)}
	cutoff, err := time.Parse("15:04", m.config.RankingAt)
	if err != nil {
		return nil, fmt.Errorf("invalid demon rank cutoff: %w", err)
	}
	m.hour, m.minute = cutoff.Hour(), cutoff.Minute()
	if m.config.Level < 1 || m.config.Day < 1 || m.config.Free < 1 || m.config.Seconds < 1 || !m.config.Infinite || len(m.config.Gold) != m.config.Extra || len(m.config.Milestones) == 0 || len(m.config.Milestones) > 32 {
		return nil, fmt.Errorf("invalid demon challenge settings")
	}
	for _, price := range m.config.Gold {
		if price <= 0 {
			return nil, fmt.Errorf("invalid demon buy price")
		}
	}
	var previous int64
	for i, row := range m.config.Milestones {
		if row.Tier != i+1 || row.Minimum <= previous || !validSpecialRewards(row.Rewards) {
			return nil, fmt.Errorf("invalid demon milestone %d", row.Tier)
		}
		previous = row.Minimum
	}
	next := 1
	for i, row := range m.config.Ranks {
		if row.Min != next || !validSpecialRewards(row.Rewards) || (row.Max == nil) != (i == len(m.config.Ranks)-1) {
			return nil, fmt.Errorf("invalid demon rank range %d", i)
		}
		if row.Max != nil {
			if *row.Max < row.Min {
				return nil, fmt.Errorf("invalid demon rank maximum %d", i)
			}
			next = *row.Max + 1
		}
	}
	if len(m.config.Ranks) == 0 {
		return nil, fmt.Errorf("missing demon rank rewards")
	}
	encounters, err := loadSpecialEncounters(dir)
	if err != nil {
		return nil, err
	}
	for _, row := range m.config.Rotation {
		enemy, err := encounters.demon(row)
		if err != nil {
			return nil, err
		}
		if _, exists := m.enemies[row.ID]; exists {
			return nil, fmt.Errorf("duplicate demon boss %q", row.ID)
		}
		m.enemies[row.ID] = enemy
		for _, weekday := range row.Weekdays {
			if weekday < 1 || weekday > 7 || m.rotation[weekday-1].ID != "" {
				return nil, fmt.Errorf("invalid demon weekday %d", weekday)
			}
			m.rotation[weekday-1] = row
		}
	}
	for _, row := range m.rotation {
		if row.ID == "" {
			return nil, fmt.Errorf("missing boss weekday")
		}
	}
	return m, nil
}

func (*DemonMode) ID() string { return demonMode }

func (*DemonMode) ReadOnly(action string) bool { return action == "status" || action == "rank" }

func (m *DemonMode) boss(at time.Time) demonBoss {
	return m.rotation[(int(at.In(clock.Location()).Weekday())+6)%7]
}

func (m *DemonMode) cutoff(at time.Time) time.Time {
	y, month, day := at.In(clock.Location()).Date()
	return time.Date(y, month, day, m.hour, m.minute, 0, 0, clock.Location())
}

func (m *DemonMode) load(ctx context.Context, p Player) (demonProgress, error) {
	s, _, err := LoadState[demonProgress](ctx, m.dep.State, p.Role, m.ID(), strconv.Itoa(routineDay(p.Now)))
	return s, err
}

func (m *DemonMode) Validate(ctx context.Context, p Player, c Command) error {
	if !specialUnlocked(p, m.config.Level, m.config.Day) {
		return ErrLocked
	}
	switch c.Action {
	case "status":
		return nil
	case "rank":
		if c.Count < 0 || c.Count > 100 {
			return ErrInvalid
		}
		return nil
	case "buy", "challenge", "claim":
	default:
		return ErrInvalid
	}
	if c.Count < 0 || c.Count > 1 {
		return ErrInvalid
	}
	s, err := m.load(ctx, p)
	if err != nil {
		return err
	}
	switch c.Action {
	case "buy":
		if s.Purchased >= m.config.Extra {
			return ErrLocked
		}
	case "challenge":
		if s.Used >= m.config.Free+s.Purchased {
			return ErrLocked
		}
	case "claim":
		if c.Stage <= 0 || c.Stage > len(m.config.Milestones) {
			return ErrInvalid
		}
		if s.Total < m.config.Milestones[c.Stage-1].Minimum {
			return ErrLocked
		}
		if s.Claimed&(1<<uint(c.Stage-1)) != 0 {
			return ErrConflict
		}
	}
	return nil
}

func (m *DemonMode) BuildEncounter(_ context.Context, p Player, c Command) (*Encounter, error) {
	if c.Action != "challenge" {
		return nil, nil
	}
	boss := m.boss(p.Now)
	return &Encounter{Scene: m.ID(), DefenderUnits: []battle.SquadUnit{m.enemies[boss.ID]}, DurationSeconds: m.config.Seconds, InfiniteHealth: true, Mechanic: boss.ID}, nil
}

func (m *DemonMode) SettleRewards(ctx context.Context, p Player, c Command, o *Outcome) (Result, error) {
	date := routineDay(p.Now)
	if c.Action == "rank" {
		limit := c.Count
		if limit == 0 {
			limit = 30
		}
		if m.ranking == nil {
			return Result{}, ErrLocked
		}
		rows, err := m.ranking.Rankings(ctx, p.Role.ServerID, date, limit)
		if err != nil {
			return Result{}, err
		}
		return ResultData(rows)
	}
	s, err := m.load(ctx, p)
	if err != nil {
		return Result{}, err
	}
	var rewards []inventory.Delta
	switch c.Action {
	case "status":
		return m.result(p, s, nil, nil)
	case "buy":
		price := m.config.Gold[s.Purchased]
		debit := []inventory.Delta{{Asset: inventory.Gold, Amount: -price}}
		if err := m.dep.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "buy"), "pve.demon.buy", debit); err != nil {
			return Result{}, err
		}
		s.Purchased++
	case "claim":
		rewards = m.config.Milestones[c.Stage-1].Rewards
		if err := m.dep.Assets.ApplyWithReason(ctx, p.Role, LedgerKey(m.ID(), c.RequestID, "milestone"), "pve.demon.milestone", rewards); err != nil {
			return Result{}, err
		}
		s.Claimed |= 1 << uint(c.Stage-1)
	case "challenge":
		if o == nil || o.Damage < 0 {
			return Result{}, ErrConflict
		}
		s.Used++
		if o.Damage > math.MaxInt64-s.Total {
			s.Total = math.MaxInt64
		} else {
			s.Total += o.Damage
		}
		s.Best = max(s.Best, o.Damage)
		if o.Damage > 0 && p.Now.Before(m.cutoff(p.Now)) && m.ranking != nil {
			if err := m.ranking.Score(ctx, p.Role, date, o.Damage, p.Now); err != nil {
				return Result{}, err
			}
		}
	}
	if err := SaveState(ctx, m.dep.State, p.Role, m.ID(), strconv.Itoa(date), s); err != nil {
		return Result{}, err
	}
	return m.result(p, s, rewards, o)
}

func (m *DemonMode) result(p Player, s demonProgress, rewards []inventory.Delta, o *Outcome) (Result, error) {
	result, err := ResultData(struct {
		demonProgress
		Date       int              `json:"date"`
		Boss       demonBoss        `json:"boss"`
		Remaining  int              `json:"attempts_remaining"`
		NextPrice  int64            `json:"next_buy_gold,omitempty"`
		SettlesAt  time.Time        `json:"settles_at"`
		Milestones []demonMilestone `json:"milestones"`
	}{s, routineDay(p.Now), m.boss(p.Now), m.config.Free + s.Purchased - s.Used, m.nextBuy(s), m.cutoff(p.Now), m.config.Milestones})
	result.Rewards = rewards
	attachRoutineReplay(&result, o)
	return result, err
}

func (m *DemonMode) nextBuy(s demonProgress) int64 {
	if s.Purchased >= m.config.Extra {
		return 0
	}
	return m.config.Gold[s.Purchased]
}

func (m *DemonMode) rewards(rank int) []inventory.Delta {
	for _, tier := range m.config.Ranks {
		if rank >= tier.Min && (tier.Max == nil || rank <= *tier.Max) {
			return tier.Rewards
		}
	}
	return nil
}

func (m *DemonMode) SettleDue(ctx context.Context, serverID int64, at time.Time) error {
	if m.ranking == nil || serverID <= 0 {
		return ErrInvalid
	}
	day := routineDay(at)
	if at.Before(m.cutoff(at)) {
		day = routineDay(at.In(clock.Location()).AddDate(0, 0, -1))
	}
	due, err := m.ranking.PendingDays(ctx, serverID, day)
	if err != nil {
		return err
	}
	var result error
	for _, date := range due {
		if err := m.settleDay(ctx, serverID, date); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (m *DemonMode) settleDay(ctx context.Context, serverID int64, date int) error {
	if err := m.ranking.Seal(ctx, serverID, date); err != nil {
		return err
	}
	rows, err := m.ranking.Unpaid(ctx, serverID, date, 128)
	if err != nil {
		return err
	}
	var result error
	for _, row := range rows {
		if err := m.ranking.Deliver(ctx, row, func(tx context.Context, role model.Role, rank int) error {
			rewards := m.rewards(rank)
			if len(rewards) == 0 {
				return ErrConflict
			}
			key := LedgerKey(m.ID(), strconv.FormatInt(serverID, 10)+":"+strconv.Itoa(date), "rank")
			if err := m.dep.Assets.ApplyWithReason(tx, role, key, "pve.demon.rank", rewards); err != nil {
				return err
			}
			if m.mailbox != nil {
				subject := fmt.Sprintf("魔将讨伐第%d名，奖励已发放", rank)
				return m.mailbox.EnqueueRanked(tx, role, key, subject, nil)
			}
			return nil
		}); err != nil {
			result = errors.Join(result, err)
		}
	}
	if result != nil {
		return result
	}
	return m.ranking.Complete(ctx, serverID, date)
}
