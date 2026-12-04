package mail

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
)

type Ledger interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
}

type exactLedger interface {
	ApplyWithoutOverflow(context.Context, model.Role, string, string, []inventory.Delta) error
}

type delivery struct {
	ID              int64
	Key             string
	Hash            [32]byte
	Subject         string
	Payload         []byte
	Created, Expiry time.Time
	Category        Category
}

type Repository interface {
	Enqueue(context.Context, model.Role, delivery) error
	Within(context.Context, model.Role, func(context.Context) error) error
	List(context.Context, model.Role, time.Time, int64, int) ([]Letter, error)
	UnreadCount(context.Context, model.Role, time.Time, bool) (int, error)
	Lock(context.Context, model.Role, time.Time, int64) (Letter, error)
	SetClaimed(context.Context, model.Role, int64, time.Time) error
}

type IDGenerator interface{ Next() (int64, error) }

type Service struct {
	repo    Repository
	assets  Ledger
	ids     IDGenerator
	now     func() time.Time
	changed func(context.Context, model.Role, bool)
	rules   Rules
}

func NewService(repo Repository, assets Ledger, ids IDGenerator, now func() time.Time) *Service {
	return &Service{repo: repo, assets: assets, ids: ids, now: now, rules: Rules{retention: 30 * 24 * time.Hour}}
}

func (s *Service) WithRules(rules Rules) *Service {
	s.rules = rules
	return s
}

func (s *Service) WithMailboxInvalidator(changed func(context.Context, model.Role, bool)) {
	s.changed = changed
}

func (s *Service) UnreadCount(ctx context.Context, role model.Role) (int, error) {
	return s.repo.UnreadCount(ctx, role, s.now().UTC(), false)
}

func (s *Service) RankUnreadCount(ctx context.Context, role model.Role) (int, error) {
	return s.repo.UnreadCount(ctx, role, s.now().UTC(), true)
}

func (s *Service) Enqueue(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, CategorySystem)
}

func (s *Service) EnqueueRanked(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, CategoryRankReward)
}

func (s *Service) EnqueuePurchase(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, CategoryPurchase)
}

func (s *Service) EnqueueSocial(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, CategorySocial)
}

func (s *Service) EnqueueMerge(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta) error {
	return s.enqueue(ctx, role, requestID, subject, grants, CategoryMerge)
}

func (s *Service) enqueue(ctx context.Context, role model.Role, requestID, subject string, grants []inventory.Delta, category Category) error {
	length := utf8.RuneCountInString(subject)
	if !validRole(role) || !category.valid() || requestID == "" || len(requestID) > 128 ||
		!utf8.ValidString(subject) || length < 1 || length > 96 || len(grants) > 128 {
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
	now := s.now().UTC().Truncate(time.Millisecond)
	if err := s.repo.Enqueue(ctx, role, delivery{id, requestID, fingerprint, subject, payload, now, now.Add(s.rules.retention), category}); err != nil {
		return err
	}
	if s.changed != nil {
		ranked := category == CategoryRankReward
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
	letters, err := s.repo.List(ctx, role, s.now().UTC(), before, pageSize+1)
	if err != nil {
		return Page{}, err
	}
	page := Page{Letters: letters}
	if len(letters) > pageSize {
		page.Letters = letters[:pageSize]
		page.Next = strconv.FormatInt(letters[pageSize-1].ID, 10)
	}
	for i := range page.Letters {
		page.Letters[i] = page.Letters[i].inboxView()
	}
	return page, nil
}

func (s *Service) Claim(ctx context.Context, role model.Role, id int64) (Letter, error) {
	if !validRole(role) || id <= 0 {
		return Letter{}, ErrInvalid
	}
	var result Letter
	err := s.repo.Within(ctx, role, func(ctx context.Context) error {
		now := s.now().UTC().Truncate(time.Millisecond)
		letter, err := s.repo.Lock(ctx, role, now, id)
		if err != nil {
			return err
		}
		if letter.ClaimedAt == nil {
			if err := s.grant(ctx, role, letter); err != nil {
				return err
			}
			if err = s.repo.SetClaimed(ctx, role, id, now); err != nil {
				return err
			}
			letter.ClaimedAt = &now
			if s.changed != nil {
				s.changed(ctx, role, letter.Ranked)
			}
		}
		result = letter.inboxView()
		return nil
	})
	if err != nil {
		return Letter{}, err
	}
	return result, nil
}

func (s *Service) grant(ctx context.Context, role model.Role, letter Letter) error {
	if len(letter.Grants) == 0 {
		return nil
	}
	const reason = "mail.claim"
	key := "mail:" + strconv.FormatInt(letter.ID, 10)
	if !letter.protectsGrants() {
		return s.assets.ApplyWithReason(ctx, role, key, reason, letter.Grants)
	}
	exact, ok := s.assets.(exactLedger)
	if !ok {
		return errors.New("mail: protected grants require an exact inventory credit")
	}
	err := exact.ApplyWithoutOverflow(ctx, role, key, reason, letter.Grants)
	if errors.Is(err, inventory.ErrOverflow) {
		return ErrCapacity
	}
	return err
}

func validRole(role model.Role) bool {
	return role.RoleID > 0 && role.ServerID > 0 && role.OriginServerID > 0
}
