package liveops

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type TaskService struct {
	rules      *TaskRules
	repo       taskRepository
	accounts   taskAccounts
	assets     taskAssets
	mail       taskMailbox
	now        func() time.Time
	activity   TaskActivitySink
	history    VerifiedTaskHistorySource
	redSources map[string]*redPointSource
}

func NewTaskService(rules *TaskRules, repo taskRepository, accounts taskAccounts, assets taskAssets, mail taskMailbox, now func() time.Time) *TaskService {
	if now == nil {
		now = clock.Now
	}
	return &TaskService{rules: rules, repo: repo, accounts: accounts, assets: assets, mail: mail, now: now}
}

func (s *TaskService) WithActivitySink(sink TaskActivitySink) *TaskService {
	s.activity = sink
	return s
}

func taskRole(role model.Role) bool {
	return role.ServerID > 0 && role.OriginServerID > 0 && role.RoleID > 0
}
func taskNumber(n int) string      { return strconv.Itoa(n) }
func openingPrizeKey(n int) string { return "opening-milestone:" + taskNumber(n) }

func taskKey(id string, limit int) bool {
	if len(id) < 1 || len(id) > limit {
		return false
	}
	for _, r := range id {
		if r < '!' || r > '~' {
			return false
		}
	}
	return true
}

func businessDate(at time.Time) int {
	y, m, d := at.In(clock.Location()).Date()
	return y*10000 + int(m)*100 + d
}

func taskLocalDay(created, at time.Time) int {
	start, end := clock.DayStart(created), clock.DayStart(at)
	return int(end.Sub(start)/(24*time.Hour)) + 1
}

func taskLedgerKey(scope, key string, period int) string {
	digest := sha256.Sum256([]byte(scope + "\x00" + key + "\x00" + taskNumber(period)))
	return "tasks:" + base64.RawURLEncoding.EncodeToString(digest[:])
}

func taskAdd(old, delta int64) int64 { return old + min(delta, math.MaxInt64-old) }

func ensureTaskMap[K comparable, V any](stored map[K]V) map[K]V {
	if stored == nil {
		return make(map[K]V)
	}
	return stored
}

func (s *TaskService) profile(ctx context.Context, role model.Role, created time.Time) (taskProfile, error) {
	profile, err := s.repo.TaskProfile(ctx, role)
	if err != nil {
		return profile, err
	}
	if profile.EndUnix == 0 {
		profile.EndUnix = clock.DayStart(created).AddDate(0, 0, s.rules.OpeningWindow.EndDay-1).Unix()
	}
	profile.Life = ensureTaskMap(profile.Life)
	profile.Opening = ensureTaskMap(profile.Opening)
	profile.Claimed = ensureTaskMap(profile.Claimed)
	profile.Dots.External = ensureTaskMap(profile.Dots.External)
	profile.Dots.ExternalAt = ensureTaskMap(profile.Dots.ExternalAt)
	profile.Dots.Ready = ensureTaskMap(profile.Dots.Ready)
	return profile, nil
}

func (s *TaskService) day(ctx context.Context, role model.Role, key int) (taskDaily, error) {
	day, err := s.repo.TaskDay(ctx, role, key)
	if err != nil {
		return day, err
	}
	day.Counts = ensureTaskMap(day.Counts)
	day.Done = ensureTaskMap(day.Done)
	day.Claimed = ensureTaskMap(day.Claimed)
	return day, nil
}

func (s *TaskService) observeAccount(p *taskProfile, profile account.State, at time.Time) bool {
	changed := false
	for _, sample := range [...]TaskProgress{
		{Metric: "account_level", Amount: int64(profile.Level)},
		{Metric: "main_stages", Amount: int64(profile.MainClears)},
		{Metric: "chapters_cleared", Amount: int64(profile.MainClears / s.rules.ChapterSize)},
	} {
		if s.observe(p, sample.Metric, sample.Amount, true, !p.Closed && at.Unix() < p.EndUnix) {
			changed = true
		}
	}
	return changed
}

func (s *TaskService) observe(p *taskProfile, metric TaskMetric, amount int64, gauge, opening bool) bool {
	if amount <= 0 {
		return false
	}
	update := func(values map[TaskMetric]int64) bool {
		old := values[metric]
		next := taskAdd(old, amount)
		if gauge {
			next = max(old, amount)
		}
		if next == old {
			return false
		}
		values[metric] = next
		return true
	}
	changed := update(p.Life)
	if opening && update(p.Opening) {
		changed = true
	}
	if changed {
		s.rules.goalBadges(p, metric)
	}
	return changed
}

type taskRead func(taskProfile, taskDaily, time.Time, time.Time) error

func (s *TaskService) read(ctx context.Context, role model.Role, fn taskRead) error {
	if !taskRole(role) {
		return ErrTaskInvalid
	}
	return s.repo.WithTaskRole(ctx, role, func(tx context.Context, created time.Time) error {
		at := s.now()
		profile, err := s.profile(tx, role, created)
		if err != nil {
			return err
		}
		day, err := s.day(tx, role, businessDate(at))
		if err != nil {
			return err
		}
		snapshot, err := s.accounts.Progress(tx, role)
		if err != nil {
			return err
		}
		changed := s.observeAccount(&profile, snapshot, at)
		backfilled, err := s.backfill(tx, role, &profile, at)
		if err != nil {
			return err
		}
		changed = changed || backfilled
		var late []taskLateAward
		if late, err = s.closeOpening(&profile, at); err != nil {
			return err
		}
		if err := s.sendLate(tx, role, created, late); err != nil {
			return err
		}
		checked, countsChanged, err := s.refreshExternalBadges(tx, snapshot, at, &profile.Dots)
		if err != nil {
			return err
		}
		version := profile.Dots.Version
		s.rules.refreshBadges(&profile, day, taskLocalDay(created, at), countsChanged)
		if profile.ID == 0 || changed || checked || version != profile.Dots.Version || late != nil {
			if err := s.repo.PutTaskProfile(tx, role, profile); err != nil {
				return err
			}
		}
		return fn(profile, day, created, at)
	})
}

type taskLateAward struct {
	threshold int
	grants    []inventory.Delta
}

func (s *TaskService) closeOpening(p *taskProfile, at time.Time) ([]taskLateAward, error) {
	if p.Closed || at.Unix() < p.EndUnix {
		return nil, nil
	}
	p.Closed = true
	late := make([]taskLateAward, 0, len(s.rules.Milestones))
	for _, reward := range s.rules.Milestones {
		key := openingPrizeKey(reward.Completed)
		if p.OpeningCount < reward.Completed || p.Claimed[key] {
			continue
		}
		p.Claimed[key] = true
		late = append(late, taskLateAward{reward.Completed, reward.Grants})
	}
	return late, nil
}

func (s *TaskService) sendLate(ctx context.Context, role model.Role, created time.Time, late []taskLateAward) error {
	for _, reward := range late {
		key := taskLedgerKey(TaskOpeningMilestone, taskNumber(reward.threshold), businessDate(created))
		if err := s.mail.Enqueue(ctx, role, key, "开服狂欢里程碑补发", reward.grants); err != nil {
			return err
		}
	}
	return nil
}

func (s *TaskService) SettleDue(ctx context.Context, serverID int64, at time.Time) error {
	if serverID <= 0 {
		return ErrTaskInvalid
	}
	const page = 64
	var cursor int64
	var errs error
	for {
		roles, err := s.repo.DueTaskRoles(ctx, serverID, at.Unix(), cursor, page)
		if err != nil {
			return errors.Join(errs, err)
		}
		for _, role := range roles {
			cursor = role.RoleID
			err := s.repo.WithTaskRole(ctx, role, func(tx context.Context, created time.Time) error {
				profile, err := s.profile(tx, role, created)
				if err != nil {
					return err
				}
				late, err := s.closeOpening(&profile, at)
				if err != nil || late == nil {
					return err
				}
				current, err := s.day(tx, role, businessDate(at))
				if err != nil {
					return err
				}
				s.rules.refreshBadges(&profile, current, taskLocalDay(created, at), false)
				if err := s.repo.PutTaskProfile(tx, role, profile); err != nil {
					return err
				}
				return s.sendLate(tx, role, created, late)
			})
			if err != nil {
				errs = errors.Join(errs, err)
			}
			if ctx.Err() != nil {
				return errors.Join(errs, ctx.Err())
			}
		}
		if len(roles) < page {
			return errs
		}
	}
}

func hashTaskPayload[T any](value T) ([32]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(raw), nil
}
