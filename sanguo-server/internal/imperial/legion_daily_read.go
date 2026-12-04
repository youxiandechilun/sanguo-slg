package imperial

import (
	"context"
	"time"

	"sanguo-server/internal/account"
)

type legionDailyView struct {
	Day      int                 `json:"day"`
	CheckIn  *legionCheckInView  `json:"checkin,omitempty"`
	Research *legionResearchView `json:"research,omitempty"`
	Boss     *legionBossView     `json:"boss,omitempty"`
}

type legionCheckInView struct {
	LegionID int64                  `json:"legion_id,string"`
	Signed   bool                   `json:"signed"`
	Progress int64                  `json:"progress"`
	Chests   []legionCheckChestView `json:"chests"`
}

type legionCheckChestView struct {
	Index            int   `json:"index"`
	RequiredProgress int64 `json:"required_progress"`
	Claimed          bool  `json:"claimed"`
	Claimable        bool  `json:"claimable"`
}

type legionResearchView struct {
	Donated    int64                           `json:"donated"`
	DailyLimit int64                           `json:"daily_limit"`
	Remaining  int64                           `json:"remaining"`
	Branches   map[string]legionResearchBranch `json:"branches"`
}

type legionResearchBranch struct {
	Level int   `json:"level"`
	Extra int64 `json:"extra"`
}

type legionBossView struct {
	Open                   bool  `json:"open"`
	AttemptsUsed           int   `json:"attempts_used"`
	AttemptsLimit          int   `json:"attempts_limit"`
	RemainingAttempts      int   `json:"remaining_attempts"`
	Hits                   int   `json:"hits"`
	Damage                 int64 `json:"damage"`
	MaxHP                  int64 `json:"max_hp"`
	RemainingHP            int64 `json:"remaining_hp"`
	ParticipationClaimed   bool  `json:"participation_claimed"`
	ClearClaimed           bool  `json:"clear_claimed"`
	ParticipationClaimable bool  `json:"participation_claimable"`
	ClearClaimable         bool  `json:"clear_claimable"`
}

func (s *Service) legionDaily(ctx context.Context, p account.State, meta legionRole, now time.Time) (legionDailyView, error) {
	day := gameDay(now)
	out := legionDailyView{Day: day}
	signed := meta.CheckDay == day && meta.CheckLegion > 0
	checkLegion := p.LegionID
	if signed {
		// A member can still claim the day's chests from their earlier legion after leaving.
		checkLegion = meta.CheckLegion
	}
	if checkLegion > 0 {
		check, err := load[checkInDay](ctx, s.repo, p.ServerID, checkLegion, dayKey("checkin", day))
		if err != nil {
			return out, err
		}
		row, attended := check.Attended[p.RoleID]
		view := &legionCheckInView{LegionID: checkLegion, Signed: signed && attended, Progress: check.Progress,
			Chests: make([]legionCheckChestView, 0, len(s.rules.legion.Checkin.Chests))}
		for i, cfg := range s.rules.legion.Checkin.Chests {
			claimed := view.Signed && row.Claimed&(uint64(1)<<uint(i)) != 0
			view.Chests = append(view.Chests, legionCheckChestView{
				Index: i + 1, RequiredProgress: cfg.Progress, Claimed: claimed,
				Claimable: view.Signed && !claimed && check.Progress >= cfg.Progress,
			})
		}
		out.CheckIn = view
	}
	if p.LegionID <= 0 {
		return out, nil
	}
	var err error
	out.Research, err = s.legionResearch(ctx, p, meta, day)
	if err != nil {
		return out, err
	}
	out.Boss, err = s.legionBoss(ctx, p, day, now)
	return out, err
}

func (s *Service) legionResearch(ctx context.Context, p account.State, meta legionRole, day int) (*legionResearchView, error) {
	data, err := load[researchState](ctx, s.repo, p.ServerID, p.LegionID, "research")
	if err != nil {
		return nil, err
	}
	cfg := s.rules.legion.Research
	view := &legionResearchView{DailyLimit: cfg.PerDay, Branches: make(map[string]legionResearchBranch, len(cfg.Branches))}
	if meta.DonationDay == day {
		view.Donated = meta.Donated
	}
	view.Remaining = max(0, view.DailyLimit-view.Donated)
	for _, branch := range cfg.Branches {
		row := data[branch.ID]
		view.Branches[branch.ID] = legionResearchBranch{Level: row.Level, Extra: row.Extra}
	}
	return view, nil
}

func (s *Service) legionBoss(ctx context.Context, p account.State, day int, now time.Time) (*legionBossView, error) {
	b, err := load[bossState](ctx, s.repo, p.ServerID, p.LegionID, dayKey("boss", day))
	if err != nil {
		return nil, err
	}
	cfg := s.rules.legion.Boss
	row := b.Rows[p.RoleID]
	participationClaimed := row.Claims&bossParticipationClaim != 0
	clearClaimed := row.Claims&bossClearClaim != 0
	qualified := row.Hits >= cfg.MinimumHits
	return &legionBossView{
		Open: withinBoss(now, cfg.Window), AttemptsUsed: row.Attempts, AttemptsLimit: cfg.Attempts,
		RemainingAttempts: max(0, cfg.Attempts-row.Attempts), Hits: row.Hits, Damage: row.Damage,
		MaxHP: b.Max, RemainingHP: b.HP, ParticipationClaimed: participationClaimed, ClearClaimed: clearClaimed,
		ParticipationClaimable: qualified && !participationClaimed, ClearClaimable: qualified && b.HP == 0 && !clearClaimed,
	}, nil
}
