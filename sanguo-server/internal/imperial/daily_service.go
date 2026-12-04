package imperial

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/battle"
	"sanguo-server/internal/formation"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type checkInRecord struct {
	Role    model.Role
	Claimed uint64
}

type checkInDay struct {
	Progress int64
	Attended map[int64]checkInRecord
}

type researchRecord struct {
	Level int
	Extra int64
}
type researchState map[string]researchRecord

type bossRecord struct {
	Role     model.Role
	Attempts int
	Hits     int
	Damage   int64
	Claims   uint8
}

type bossState struct {
	Max, HP int64
	Rows    map[int64]bossRecord
}

const (
	bossParticipationClaim uint8 = 1 << iota
	bossClearClaim
)

func dayKey(prefix string, day int) string { return fmt.Sprintf("%s:%d", prefix, day) }

func (s *Service) dailyCommand(ctx context.Context, p account.State, c Command, now time.Time) (Result, error) {
	meta, err := load[legionRole](ctx, s.repo, p.ServerID, p.RoleID, "member")
	if err != nil {
		return Result{}, err
	}
	day := gameDay(now)
	if c.Action == "claim_checkin" {
		if meta.CheckDay != day || meta.CheckLegion == 0 {
			return Result{}, ErrLocked
		}
		return s.claimCheckIn(ctx, p.Role, meta.CheckLegion, day, c.Index)
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	if _, ok := findMember(roster, p.RoleID); !ok {
		return Result{}, ErrPermission
	}
	switch c.Action {
	case "checkin":
		return s.checkIn(ctx, p, l, meta, day, c)
	case "research":
		return s.research(ctx, p, l, meta, day, c)
	case "boss":
		return s.hitBoss(ctx, p, l, roster, c, now)
	case "boss_claim":
		return s.claimBoss(ctx, p, l, c, now)
	default:
		return Result{}, ErrInvalid
	}
}

func (s *Service) checkIn(ctx context.Context, p account.State, l Legion, meta legionRole, day int, c Command) (Result, error) {
	cfg := s.rules.legion.Checkin
	if c.Index < 1 || c.Index > len(cfg.Tiers) {
		return Result{}, ErrInvalid
	}
	if meta.CheckDay == day {
		return Result{}, ErrConflict
	}
	tier := cfg.Tiers[c.Index-1]
	if err := s.move(ctx, p.Role, ledgerID("checkin", c.RequestID), "checkin", inventory.Delta{Asset: tier.Currency, Amount: -tier.Cost}); err != nil {
		return Result{}, err
	}
	key := dayKey("checkin", day)
	current, err := load[checkInDay](ctx, s.repo, l.ServerID, l.ID, key)
	if err != nil {
		return Result{}, err
	}
	if current.Attended == nil {
		current.Attended = make(map[int64]checkInRecord)
	}
	current.Progress += tier.Progress
	current.Attended[p.RoleID] = checkInRecord{Role: p.Role}
	meta.CheckDay, meta.CheckLegion = day, l.ID
	if err := store(ctx, s.repo, l.ServerID, l.ID, key, current); err != nil {
		return Result{}, err
	}
	if err := store(ctx, s.repo, p.ServerID, p.RoleID, "member", meta); err != nil {
		return Result{}, err
	}
	return resultData(current.Progress)
}

func (s *Service) claimCheckIn(ctx context.Context, role model.Role, legionID int64, day, index int) (Result, error) {
	chests := s.rules.legion.Checkin.Chests
	if index < 1 || index > len(chests) {
		return Result{}, ErrInvalid
	}
	key := dayKey("checkin", day)
	dayState, err := load[checkInDay](ctx, s.repo, role.ServerID, legionID, key)
	if err != nil {
		return Result{}, err
	}
	row, ok := dayState.Attended[role.RoleID]
	bit := uint64(1) << uint(index-1)
	chest := chests[index-1]
	if !ok || row.Claimed&bit != 0 || dayState.Progress < chest.Progress {
		return Result{}, ErrLocked
	}
	items := rewards(chest.Items)
	if err := s.move(ctx, role, ledgerID("checkin.chest", strconv.Itoa(day), strconv.Itoa(index)), "checkin.chest", items...); err != nil {
		return Result{}, err
	}
	row.Claimed |= bit
	dayState.Attended[role.RoleID] = row
	if err := store(ctx, s.repo, role.ServerID, legionID, key, dayState); err != nil {
		return Result{}, err
	}
	return resultData(items)
}

func (s *Service) research(ctx context.Context, p account.State, l Legion, meta legionRole, day int, c Command) (Result, error) {
	cfg := s.rules.legion.Research
	known := false
	for _, branch := range cfg.Branches {
		known = known || branch.ID == c.Key
	}
	if !known || c.Amount <= 0 {
		return Result{}, ErrInvalid
	}
	if meta.DonationDay != day {
		meta.DonationDay, meta.Donated = day, 0
	}
	if c.Amount > cfg.PerDay-meta.Donated {
		return Result{}, ErrLocked
	}
	data, err := load[researchState](ctx, s.repo, l.ServerID, l.ID, "research")
	if err != nil {
		return Result{}, err
	}
	if data == nil {
		data = make(researchState)
	}
	row := data[c.Key]
	if row.Level < 0 || row.Level >= cfg.Max {
		return Result{}, ErrLocked
	}
	if cfg.Cost <= 0 || c.Amount > math.MaxInt64/cfg.Cost || c.Amount > math.MaxInt64-row.Extra {
		return Result{}, ErrInvalid
	}
	cost := c.Amount * cfg.Cost
	if err := s.move(ctx, p.Role, ledgerID("research", c.RequestID), "research", inventory.Delta{Asset: inventory.Copper, Amount: -cost}); err != nil {
		return Result{}, err
	}
	row.Extra += c.Amount
	for row.Level < cfg.Max && row.Extra >= cfg.Thresholds[row.Level] {
		row.Extra -= cfg.Thresholds[row.Level]
		row.Level++
	}
	meta.Donated += c.Amount
	data[c.Key] = row
	if err := store(ctx, s.repo, l.ServerID, l.ID, "research", data); err != nil {
		return Result{}, err
	}
	if err := store(ctx, s.repo, p.ServerID, p.RoleID, "member", meta); err != nil {
		return Result{}, err
	}
	return resultData(row)
}

func withinBoss(now time.Time, window phase) bool {
	local := now.In(weekStart(now).Location())
	clockFace := local.Format("15:04")
	return clockFace >= window[0] && clockFace < window[1]
}

func (s *Service) hitBoss(ctx context.Context, p account.State, l Legion, roster []Member, c Command, now time.Time) (Result, error) {
	cfg := s.rules.legion.Boss
	if !withinBoss(now, cfg.Window) {
		return Result{}, ErrLocked
	}
	key := dayKey("boss", gameDay(now))
	current, err := load[bossState](ctx, s.repo, l.ServerID, l.ID, key)
	if err != nil {
		return Result{}, err
	}
	row := current.Rows[p.RoleID]
	if row.Attempts >= cfg.Attempts || current.Max > 0 && current.HP == 0 {
		return Result{}, ErrLocked
	}
	team, err := s.teams.Capture(ctx, p.Role, formation.Imperial)
	if err != nil {
		return Result{}, err
	}
	units, err := team.BattleUnits(0, 0)
	if err != nil {
		return Result{}, err
	}
	if len(units) != 6 {
		return Result{}, ErrLocked
	}
	if current.Max == 0 {
		var sum int64
		for _, m := range roster {
			if m.Active.Before(now.AddDate(0, 0, -7)) {
				continue
			}
			other := team
			if m.RoleID != p.RoleID {
				other, err = s.teams.Capture(ctx, m.Role, formation.Imperial)
				if errors.Is(err, formation.ErrNotReady) {
					continue
				}
				if err != nil {
					return Result{}, err
				}
			}
			if len(other.Power) > 0 && other.Power[0] > 0 {
				if other.Power[0] > math.MaxInt64-sum {
					return Result{}, ErrConflict
				}
				sum += other.Power[0]
			}
		}
		if sum <= 0 || cfg.HP <= 0 || sum > math.MaxInt64/cfg.HP {
			return Result{}, ErrLocked
		}
		current.Max, current.HP = sum*cfg.HP, sum*cfg.HP
		current.Rows = make(map[int64]bossRecord)
	}
	version, rules := s.source()
	if rules == nil || version != "" && version != team.Source.CatalogVersion {
		return Result{}, ErrConflict
	}
	boss := units[0]
	boss.UnitID, boss.Row, boss.Col, boss.Side, boss.Carry = "legion-boss", 1, 3, 1, nil
	boss.Stats[battle.StatHP] = float64(current.Max)
	seed, err := battleSeed()
	if err != nil {
		return Result{}, err
	}
	request := battle.BattleRequest{Seed: seed, SceneType: "pve", Attackers: units, Defenders: []battle.SquadUnit{boss}}
	replay := battle.SimulateWithScenario(request, rules, battle.Scenario{InfiniteDefender: true})
	actual := min(current.HP, damageOn(replay, units, boss.UnitID))
	current.HP -= actual
	row.Attempts++
	row.Role = p.Role
	if actual > 0 {
		row.Damage += actual
		row.Hits++
	}
	current.Rows[p.RoleID] = row
	if err := store(ctx, s.repo, l.ServerID, l.ID, key, current); err != nil {
		return Result{}, err
	}
	result, err := resultData(struct {
		HP        int64 `json:"remaining_hp"`
		Damage    int64 `json:"damage"`
		Remaining int   `json:"remaining_attempts"`
	}{
		current.HP, actual, cfg.Attempts - row.Attempts})
	result.Replay = &replay
	result.Presentation = request.Presentation(team.Source.CatalogVersion)
	result.Presentation.SceneType = "legion_boss"
	return result, err
}

func battleSeed() (int64, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(raw[:])), nil
}

func damageOn(replay battle.BattleReplay, actors []battle.SquadUnit, target string) int64 {
	var damage int64
	for _, e := range replay.Events {
		if e.TargetID != target || e.Damage <= 0 || e.Type == "shield" {
			continue
		}
		for _, a := range actors {
			if e.ActorID == a.UnitID || strings.HasPrefix(e.ActorID, a.UnitID+"/decoy/") {
				damage += min(e.Damage, math.MaxInt64-damage)
				break
			}
		}
	}
	return damage
}

func (s *Service) claimBoss(ctx context.Context, p account.State, l Legion, c Command, now time.Time) (Result, error) {
	day := gameDay(now)
	key := dayKey("boss", day)
	b, err := load[bossState](ctx, s.repo, l.ServerID, l.ID, key)
	if err != nil {
		return Result{}, err
	}
	row := b.Rows[p.RoleID]
	if row.Hits < s.rules.legion.Boss.MinimumHits {
		return Result{}, ErrLocked
	}
	cfg := s.rules.legion.Boss
	var grant itemMap
	var bit uint8
	switch c.Key {
	case "participation":
		bit, grant = bossParticipationClaim, cfg.Participation
	case "clear":
		if b.HP != 0 {
			return Result{}, ErrLocked
		}
		bit, grant = bossClearClaim, cfg.Clear
	default:
		return Result{}, ErrInvalid
	}
	if row.Claims&bit != 0 {
		return Result{}, ErrConflict
	}
	items := rewards(grant)
	if err := s.move(ctx, p.Role, ledgerID("boss.claim", key, c.Key), "boss.claim", items...); err != nil {
		return Result{}, err
	}
	row.Claims |= bit
	b.Rows[p.RoleID] = row
	if err := store(ctx, s.repo, l.ServerID, l.ID, key, b); err != nil {
		return Result{}, err
	}
	return resultData(items)
}

func (s *Service) settleOneLegion(ctx context.Context, l Legion, now time.Time) error {
	roster, err := s.repo.Members(ctx, l, s.rules.legion.MergedCapacity+1)
	if err != nil {
		return err
	}
	leader, exists := findMember(roster, l.Leader)
	cutoff := now.Add(-time.Duration(s.rules.legion.Inactive) * time.Hour)
	if exists && !leader.Active.After(cutoff) {
		eligible := make([]Member, 0, len(roster))
		for _, m := range roster {
			if m.RoleID != l.Leader && !m.Active.Before(cutoff) {
				eligible = append(eligible, m)
			}
		}
		sort.Slice(eligible, func(i, j int) bool {
			a, b := eligible[i], eligible[j]
			if a.Office != b.Office {
				return a.Office > b.Office
			}
			if a.Power != b.Power {
				return a.Power > b.Power
			}
			if !a.Joined.Equal(b.Joined) {
				return a.Joined.Before(b.Joined)
			}
			return a.RoleID < b.RoleID
		})
		if len(eligible) > 0 {
			if err := s.transfer(ctx, l, roster, eligible[0], true); err != nil {
				return err
			}
		}
	}
	return s.mailCheckIn(ctx, l, gameDay(now.AddDate(0, 0, -1)))
}

func (s *Service) mailCheckIn(ctx context.Context, l Legion, day int) error {
	key := dayKey("checkin", day)
	value, err := load[checkInDay](ctx, s.repo, l.ServerID, l.ID, key)
	if err != nil || len(value.Attended) == 0 {
		return err
	}
	for id, row := range value.Attended {
		for i, chest := range s.rules.legion.Checkin.Chests {
			bit := uint64(1) << uint(i)
			if row.Claimed&bit != 0 || value.Progress < chest.Progress {
				continue
			}
			trace := ledgerID("checkin.chest", strconv.Itoa(day), strconv.Itoa(i+1))
			if err := s.mail.Enqueue(ctx, row.Role, trace, "军团每日签到宝箱", rewards(chest.Items)); err != nil {
				return err
			}
			row.Claimed |= bit
		}
		value.Attended[id] = row
	}
	return store(ctx, s.repo, l.ServerID, l.ID, key, value)
}
