package mail

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strconv"
	"time"
	"unicode/utf8"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type Ledger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}

type Repository interface {
	Enqueue(context.Context, model.Role, int64, string, [32]byte, string, []byte, time.Time, bool) error
	Within(context.Context, model.Role, func(context.Context) error) error
	List(context.Context, model.Role, int64, int) ([]Letter, error)
	UnreadCount(context.Context, model.Role, bool) (int, error)
	Lock(context.Context, model.Role, int64) (Letter, error)
	SetClaimed(context.Context, model.Role, int64, time.Time) error
}

type IDGenerator interface{ Next() (int64, error) }

type Service struct {
	repo    Repository
	assets  Ledger
	ids     IDGenerator
	now     func() time.Time
	changed func(context.Context, model.Role, bool)
}

func NewService(repo Repository, assets Ledger, ids IDGenerator, now func() time.Time) *Service {
	return &Service{repo: repo, assets: assets, ids: ids, now: now}
}

func (s *Service) WithMailboxInvalidator(changed func(context.Context, model.Role, bool)) {
	s.changed = changed
}

func (s *Service) UnreadCount(ctx context.Context, role model.Role) (int, error) {
	return s.repo.UnreadCount(ctx, role, false)
}

func (s *Service) RankUnreadCount(ctx context.Context, role model.Role) (int, error) {
	return s.repo.UnreadCount(ctx, role, true)
}

func (s *Service) Enqueue(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, false)
}

func (s *Service) EnqueueRanked(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, true)
}

func (s *Service) enqueue(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta, ranked bool) error {
	if !validRole(role) || requestID == "" || len(requestID) > 128 || !utf8.ValidString(subject) || utf8.RuneCountInString(subject) < 1 || utf8.RuneCountInString(subject) > 96 || len(grants) > 128 {
		return ErrInvalid
	}
	for _, grant := range grants {
		if grant.Asset == "" || grant.Amount <= 0 {
			return ErrInvalid
		}
	}
	if len(grants) == 0 {
		grants = []inventory.Delta{}
	}
	payload, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	fingerprint := sha256.Sum256(append([]byte(subject+"\x00"), payload...))
	id, err := s.ids.Next()
	if err != nil {
		return err
	}
	if err := s.repo.Enqueue(ctx, role, id, requestID, fingerprint, subject, payload, s.now().UTC(), ranked); err != nil {
		return err
	}
	if s.changed != nil {
		s.changed(ctx, role, ranked)
		if ranked {
			// Replaying a legacy ranked award can move its existing inbox row.
			s.changed(ctx, role, false)
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, role model.Role, before int64) (Page, error) {
	if !validRole(role) || before < 0 {
		return Page{}, ErrInvalid
	}
	const pageSize = 40
	letters, err := s.repo.List(ctx, role, before, pageSize+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Letters: letters}
	if len(letters) > pageSize {
		page.Letters = letters[:pageSize]
		page.Next = strconv.FormatInt(letters[pageSize-1].ID, 10)
	}
	return page, nil
}

func (s *Service) Claim(ctx context.Context, role model.Role, id int64) (Letter, error) {
	if !validRole(role) || id <= 0 {
		return Letter{}, ErrInvalid
	}
	var result Letter
	err := s.repo.Within(ctx, role, func(ctx context.Context) error {
		letter, err := s.repo.Lock(ctx, role, id)
		if err != nil {
			return err
		}
		if letter.ClaimedAt == nil {
			if len(letter.Grants) != 0 {
				if err = s.assets.ApplyWithReason(ctx, role, "mail:"+strconv.FormatInt(id, 10), "mail.claim", letter.Grants); err != nil {
					return err
				}
			}
			now := s.now().UTC().Truncate(time.Millisecond)
			if err = s.repo.SetClaimed(ctx, role, id, now); err != nil {
				return err
			}
			letter.ClaimedAt = &now
			if s.changed != nil {
				s.changed(ctx, role, letter.Ranked)
			}
		}
		result = letter
		return nil
	})
	if err != nil {
		return Letter{}, err
	}
	return result, nil
}

func validRole(role model.Role) bool {
	return role.RoleID > 0 && role.ServerID > 0 && role.OriginServerID > 0
}
