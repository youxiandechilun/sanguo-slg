package imperial

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"sanguo-server/internal/account"
	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type legionInfo struct {
	FreeJoin     bool   `json:"free_join"`
	Announcement string `json:"announcement,omitempty"`
}

type legionRole struct {
	JoinAfter   int64 `json:"join_after,omitempty"`
	Application int64 `json:"application,omitempty"`
	CheckDay    int   `json:"check_day,omitempty"`
	CheckLegion int64 `json:"check_legion,omitempty"`
	DonationDay int   `json:"donation_day,omitempty"`
	Donated     int64 `json:"donated,omitempty"`
}

func (s *Service) legionCommand(ctx context.Context, p account.State, c Command, now time.Time) (Result, error) {
	actor := p.Role
	switch c.Action {
	case "create":
		return s.create(ctx, p, c, now)
	case "apply":
		return s.apply(ctx, p, c, now)
	}
	l, roster, err := s.clan(ctx, p)
	if err != nil {
		return Result{}, err
	}
	me, ok := findMember(roster, p.RoleID)
	if !ok {
		return Result{}, ErrPermission
	}
	target, hasTarget := findMember(roster, c.Target)
	switch c.Action {
	case "approve":
		if me.Office < deputyRole || c.Target <= 0 {
			return Result{}, ErrPermission
		}
		r, err := s.repo.Role(ctx, l.ServerID, c.Target)
		if err != nil {
			return Result{}, err
		}
		applicant, err := s.accounts.Progress(ctx, r)
		if err != nil {
			return Result{}, err
		}
		meta, err := load[legionRole](ctx, s.repo, r.ServerID, r.RoleID, "member")
		if err != nil {
			return Result{}, err
		}
		if meta.Application != l.ID {
			return Result{}, ErrPermission
		}
		return s.join(ctx, l, applicant, meta, now)
	case "leave", "remove", "disband":
		if s.rules.during(now, "freeze") {
			return Result{}, ErrLocked
		}
		if c.Action == "leave" {
			if me.Office == leaderRole {
				return Result{}, ErrPermission
			}
			target, hasTarget = me, true
		}
		if c.Action == "remove" && (!hasTarget || target.RoleID == me.RoleID || me.Office < deputyRole || me.Office <= target.Office) {
			return Result{}, ErrPermission
		}
		if c.Action == "disband" {
			if me.Office != leaderRole || len(roster) != 1 {
				return Result{}, ErrPermission
			}
			war, err := s.loadWar(ctx, l.ServerID, now)
			if err != nil {
				return Result{}, err
			}
			_, registered := war.Entries[l.ID]
			if registered && now.Sub(weekStart(now)) < s.rules.windows["auction"][1] {
				return Result{}, ErrLocked
			}
			target, hasTarget = me, true
		}
		if !hasTarget {
			return Result{}, ErrNotFound
		}
		if err := s.leave(ctx, l, target.Role, now); err != nil {
			return Result{}, err
		}
		if c.Action == "disband" {
			if err := s.repo.DropLegion(ctx, l); err != nil {
				return Result{}, err
			}
		}
		return resultData(target.Role)
	case "promote", "transfer":
		if me.Office != leaderRole || !hasTarget || target.RoleID == p.RoleID {
			return Result{}, ErrPermission
		}
		if c.Action == "transfer" {
			if err := s.transfer(ctx, l, roster, target, false); err != nil {
				return Result{}, err
			}
			l.Leader = target.RoleID
			return resultData(l)
		}
		if c.Open {
			for _, row := range roster {
				if row.Office == deputyRole && row.RoleID != target.RoleID {
					return Result{}, ErrConflict
				}
			}
			if err := s.repo.SetOffice(ctx, l, target.RoleID, deputyRole); err != nil {
				return Result{}, err
			}
			s.markApplicationRole(ctx, target.Role)
		} else if target.Office == deputyRole {
			if err := s.repo.SetOffice(ctx, l, target.RoleID, memberRole); err != nil {
				return Result{}, err
			}
			s.markApplicationRole(ctx, target.Role)
		}
		return resultData(l)
	case "announce", "admission":
		if c.Action == "announce" && me.Office < deputyRole || c.Action == "admission" && me.Office != leaderRole {
			return Result{}, ErrPermission
		}
		info, err := load[legionInfo](ctx, s.repo, l.ServerID, l.ID, "info")
		if err != nil {
			return Result{}, err
		}
		if c.Action == "announce" {
			info.Announcement = c.Text
		} else {
			info.FreeJoin = c.Open
		}
		if err := store(ctx, s.repo, l.ServerID, l.ID, "info", info); err != nil {
			return Result{}, err
		}
		return resultData(info)
	default:
		return Result{}, fmt.Errorf("%w: %s for %d", ErrInvalid, c.Action, actor.RoleID)
	}
}

func (s *Service) canJoin(ctx context.Context, p account.State, now time.Time) (legionRole, error) {
	m, err := load[legionRole](ctx, s.repo, p.ServerID, p.RoleID, "member")
	if err != nil {
		return m, err
	}
	if p.LegionID != 0 || m.JoinAfter > now.Unix() {
		return m, ErrLocked
	}
	return m, nil
}

func (s *Service) create(ctx context.Context, p account.State, c Command, now time.Time) (Result, error) {
	meta, err := s.canJoin(ctx, p, now)
	if err != nil {
		return Result{}, err
	}
	if p.Level < s.rules.legion.CreateLevel {
		return Result{}, ErrLocked
	}
	name := strings.TrimSpace(c.Name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) == 0 || utf8.RuneCountInString(name) > 64 ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return Result{}, ErrInvalid
	}
	cost := s.rules.legion.CreateGold
	if p.VIP >= s.rules.legion.DiscountVIP {
		cost = s.rules.legion.DiscountGold
	}
	id, err := s.ids.Next()
	if err != nil {
		return Result{}, err
	}
	capacity, err := s.capacity(ctx, p.ServerID)
	if err != nil {
		return Result{}, err
	}
	l := Legion{ID: id, ServerID: p.ServerID, Name: name, Leader: p.RoleID, Capacity: capacity}
	if err := s.move(ctx, p.Role, ledgerID("create", c.RequestID), "create", inventory.Delta{Asset: inventory.Gold, Amount: -cost}); err != nil {
		return Result{}, err
	}
	if err := s.repo.CreateLegion(ctx, l); err != nil {
		return Result{}, err
	}
	if err := s.repo.AddMember(ctx, l, p.Role, leaderRole, now); err != nil {
		return Result{}, err
	}
	if err := s.accounts.SetLegion(ctx, p.Role, 0, l.ID); err != nil {
		return Result{}, err
	}
	if err := store(ctx, s.repo, l.ServerID, l.ID, "info", legionInfo{FreeJoin: c.Open}); err != nil {
		return Result{}, err
	}
	if err := s.clearLegionApplication(ctx, p.Role, meta); err != nil {
		return Result{}, err
	}
	return resultData(l)
}

func (s *Service) capacity(ctx context.Context, server int64) (int, error) {
	merged, err := s.repo.Merged(ctx, server)
	if err != nil {
		return 0, err
	}
	if merged {
		return s.rules.legion.MergedCapacity, nil
	}
	return s.rules.legion.Capacity, nil
}

func (s *Service) apply(ctx context.Context, p account.State, c Command, now time.Time) (Result, error) {
	meta, err := s.canJoin(ctx, p, now)
	if err != nil {
		return Result{}, err
	}
	l, err := s.repo.Legion(ctx, p.ServerID, c.Legion)
	if err != nil {
		return Result{}, err
	}
	info, err := load[legionInfo](ctx, s.repo, l.ServerID, l.ID, "info")
	if err != nil {
		return Result{}, err
	}
	if info.FreeJoin {
		return s.join(ctx, l, p, meta, now)
	}
	previous := meta.Application
	if previous == l.ID {
		return resultData(meta)
	}
	meta.Application = l.ID
	if err := store(ctx, s.repo, p.ServerID, p.RoleID, "member", meta); err != nil {
		return Result{}, err
	}
	if err := s.markLegionApplications(ctx, p.ServerID, previous); err != nil {
		return Result{}, err
	}
	if err := s.markLegionApplications(ctx, p.ServerID, l.ID); err != nil {
		return Result{}, err
	}
	return resultData(meta)
}

func (s *Service) join(ctx context.Context, l Legion, p account.State, meta legionRole, now time.Time) (Result, error) {
	if p.LegionID != 0 || meta.JoinAfter > now.Unix() {
		return Result{}, ErrLocked
	}
	capacity, err := s.capacity(ctx, l.ServerID)
	if err != nil {
		return Result{}, err
	}
	roster, err := s.repo.Members(ctx, l, capacity)
	if err != nil {
		return Result{}, err
	}
	if len(roster) >= capacity {
		return Result{}, ErrConflict
	}
	if l.Capacity != capacity {
		l.Capacity = capacity
		if err := s.repo.UpdateLegion(ctx, l); err != nil {
			return Result{}, err
		}
	}
	if err := s.repo.AddMember(ctx, l, p.Role, memberRole, now); err != nil {
		return Result{}, err
	}
	if err := s.accounts.SetLegion(ctx, p.Role, 0, l.ID); err != nil {
		return Result{}, err
	}
	if err := s.clearLegionApplication(ctx, p.Role, meta); err != nil {
		return Result{}, err
	}
	return resultData(l)
}

func (s *Service) clearLegionApplication(ctx context.Context, role model.Role, state legionRole) error {
	legion := state.Application
	if legion <= 0 {
		return nil
	}
	state.Application = 0
	if err := store(ctx, s.repo, role.ServerID, role.RoleID, "member", state); err != nil {
		return err
	}
	return s.markLegionApplications(ctx, role.ServerID, legion)
}

func (s *Service) leave(ctx context.Context, l Legion, role model.Role, now time.Time) error {
	if now.Sub(weekStart(now)) < s.rules.end {
		if err := s.excludeMember(ctx, l, role, now); err != nil {
			return err
		}
	}
	if err := s.repo.DropMember(ctx, l, role.RoleID); err != nil {
		return err
	}
	if err := s.accounts.SetLegion(ctx, role, l.ID, 0); err != nil {
		return err
	}
	state, err := load[legionRole](ctx, s.repo, l.ServerID, role.RoleID, "member")
	if err != nil {
		return err
	}
	state.JoinAfter = now.Add(time.Duration(s.rules.legion.Cooldown) * time.Hour).Unix()
	state.Application = 0
	if err := store(ctx, s.repo, l.ServerID, role.RoleID, "member", state); err != nil {
		return err
	}
	s.markApplicationRole(ctx, role)
	return nil
}

func (s *Service) excludeMember(ctx context.Context, l Legion, role model.Role, now time.Time) error {
	if err := s.repo.Lock(ctx, l.ServerID, "war"); err != nil {
		return err
	}
	w, err := s.loadWar(ctx, l.ServerID, now)
	if err != nil {
		return err
	}
	entry, ok := w.Entries[l.ID]
	if !ok || !hasParticipant(entry, role.RoleID) {
		return nil
	}
	if err := s.advanceWar(ctx, l.ServerID, &w, now); err != nil {
		return err
	}
	entry = w.Entries[l.ID]
	if entry.Excluded == nil {
		entry.Excluded = make(map[int64]bool)
	}
	entry.Excluded[role.RoleID] = true
	w.Entries[l.ID] = entry
	for _, r := range [][]warRoom{w.Friday, w.Saturday, w.Final} {
		for i := range r {
			if r[i].Frozen {
				continue
			}
			team := r[i].Teams[role.RoleID]
			delete(r[i].Teams, role.RoleID)
			if team.At == "hall" && !s.hallOccupied(r[i], l.ID, role.RoleID) {
				delete(r[i].Nodes, "hall")
			}
		}
	}
	return s.saveWar(ctx, l.ServerID, w)
}

func (s *Service) transfer(ctx context.Context, l Legion, roster []Member, to Member, automatic bool) error {
	if err := s.repo.SetOffice(ctx, l, l.Leader, memberRole); err != nil {
		return err
	}
	if err := s.repo.SetOffice(ctx, l, to.RoleID, leaderRole); err != nil {
		return err
	}
	if previous, ok := findMember(roster, l.Leader); ok {
		s.markApplicationRole(ctx, previous.Role)
	}
	s.markApplicationRole(ctx, to.Role)
	l.Leader = to.RoleID
	if err := s.repo.UpdateLegion(ctx, l); err != nil {
		return err
	}
	if !automatic {
		return nil
	}
	for _, m := range roster {
		key := ledgerID("election", strconv.FormatInt(l.ID, 10), strconv.FormatInt(to.RoleID, 10), strconv.FormatInt(to.Active.Unix(), 10))
		if err := s.mail.EnqueueSocial(ctx, m.Role, key, "军团团长交接", nil); err != nil {
			return err
		}
	}
	return nil
}
