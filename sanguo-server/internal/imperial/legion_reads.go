package imperial

import (
	"context"
	"errors"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
)

const applicationPageSize = 50

type legionSelfView struct {
	Office              int   `json:"office"`
	ApplicationLegionID int64 `json:"application_legion_id,string,omitempty"`
	JoinAfter           int64 `json:"join_after,omitempty"`
}

type applicationPage struct {
	Applications []LegionApplication `json:"applications"`
	NextAfterID  int64               `json:"next_after_id,string,omitempty"`
}

type clanView struct {
	Legion  Legion          `json:"legion"`
	Members []Member        `json:"members"`
	Info    legionInfo      `json:"info"`
	Self    legionSelfView  `json:"self"`
	Daily   legionDailyView `json:"daily"`
}

func (s *Service) readLegion(ctx context.Context, role model.Role, cmd Command) (Result, error) {
	var result Result
	err := s.repo.Within(ctx, func(tx context.Context) error {
		p, err := s.accounts.Progress(tx, role)
		if err != nil {
			return err
		}
		if cmd.Action == "applications" {
			result, err = s.legionApplications(tx, p, cmd)
		} else {
			result, err = s.legionStatus(tx, p, s.now())
		}
		return err
	})
	return result, err
}

func (s *Service) legionStatus(ctx context.Context, p account.State, now time.Time) (Result, error) {
	meta, err := load[legionRole](ctx, s.repo, p.ServerID, p.RoleID, "member")
	if err != nil {
		return Result{}, err
	}
	var self legionSelfView
	if meta.JoinAfter > now.Unix() {
		self.JoinAfter = meta.JoinAfter
	}
	if p.LegionID <= 0 {
		if meta.Application > 0 {
			_, err := s.repo.Legion(ctx, p.ServerID, meta.Application)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return Result{}, err
			}
			if err == nil {
				self.ApplicationLegionID = meta.Application
			}
		}
		daily, err := s.legionDaily(ctx, p, meta, now)
		if err != nil {
			return Result{}, err
		}
		return resultData(struct {
			LegionID int64           `json:"legion_id"`
			Self     legionSelfView  `json:"self"`
			Daily    legionDailyView `json:"daily"`
		}{Self: self, Daily: daily})
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	member, ok := findMember(roster, p.RoleID)
	if !ok || member.Role != p.Role {
		return Result{}, ErrPermission
	}
	self.Office = member.Office
	info, err := load[legionInfo](ctx, s.repo, l.ServerID, l.ID, "info")
	if err != nil {
		return Result{}, err
	}
	daily, err := s.legionDaily(ctx, p, meta, now)
	if err != nil {
		return Result{}, err
	}
	return resultData(clanView{Legion: l, Members: roster, Info: info, Self: self, Daily: daily})
}

func (s *Service) legionApplications(ctx context.Context, p account.State, cmd Command) (Result, error) {
	if cmd.Legion != 0 {
		return Result{}, ErrInvalid
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	member, ok := findMember(roster, p.RoleID)
	if !ok || member.Role != p.Role || member.Office < deputyRole {
		return Result{}, ErrPermission
	}
	rows, err := s.repo.Applications(ctx, l, p.RoleID, cmd.Target, applicationPageSize+1)
	if err != nil {
		return Result{}, err
	}
	if rows == nil {
		rows = []LegionApplication{}
	}
	page := applicationPage{Applications: rows}
	if len(rows) > applicationPageSize {
		page.Applications = rows[:applicationPageSize]
		page.NextAfterID = page.Applications[applicationPageSize-1].RoleID
	}
	return resultData(page)
}
