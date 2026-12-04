package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

type Assets interface {
	ApplyWithReason(context.Context, model.Role, string, string, []inventory.Delta) error
	Balance(context.Context, model.Role, string) (int64, error)
}

type IDGenerator interface {
	Next() (int64, error)
}

type ImperialAvailability interface {
	IsOpen(context.Context, model.Role, time.Time) (bool, error)
}

type PanelInvalidator interface {
	MarkGrowthDirty(context.Context, model.Role) error
}

type RoleRestorer interface {
	RestoreIfArchived(context.Context, string, int64) error
	ArchivedRoleCards(context.Context, string) ([]RoleCard, error)
}

type Service struct {
	repo           Repository
	nicknames      nicknameWriter
	avatars        avatarWriter
	roster         avatarRoster
	appearance     *appearanceService
	assets         Assets
	provider       IdentityProvider
	passwords      PasswordStore
	issuer         CredentialIssuer
	ids            IDGenerator
	now            func() time.Time
	rules          *Rules
	imperial       ImperialAvailability
	panels         PanelInvalidator
	events         model.EventRecorder
	tutorialTiming TutorialTiming
	restorer       RoleRestorer
	legionRank     func(context.Context, model.Role, int64, int64) error
}

func NewService(repo Repository, assets Assets, provider IdentityProvider, ids IDGenerator, now func() time.Time, rules *Rules) *Service {
	if now == nil {
		now = clock.Now
	}
	return &Service{repo: repo, assets: assets, provider: provider, ids: ids, now: now, rules: rules}
}

// WithImperialAvailability attaches the authoritative imperial schedule at startup.
func (s *Service) WithImperialAvailability(schedule ImperialAvailability) *Service {
	s.imperial = schedule
	return s
}

func (s *Service) WithPanelInvalidator(panels PanelInvalidator) *Service {
	s.panels = panels
	return s
}

func (s *Service) WithGameEvents(events model.EventRecorder) *Service { s.events = events; return s }

func (s *Service) WithRoleRestorer(restorer RoleRestorer) *Service { s.restorer = restorer; return s }

func (s *Service) identify(ctx context.Context, credential string) (Identity, error) {
	if s.provider == nil || credential == "" {
		return Identity{}, ErrUnauthorized
	}
	identity, err := s.provider.Verify(ctx, credential)
	if err != nil {
		return Identity{}, err
	}
	if !validChannelID(identity.AccountID) || !identity.ExpiresAt.After(s.now()) {
		return Identity{}, ErrUnauthorized
	}
	return identity, nil
}

func (s *Service) Login(ctx context.Context, credential string) (LoginResult, error) {
	identity, err := s.identify(ctx, credential)
	if err != nil {
		return LoginResult{}, err
	}
	servers, err := s.repo.Servers(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	roles, err := s.repo.Roles(ctx, identity.AccountID)
	if err != nil {
		return LoginResult{}, err
	}
	if s.restorer != nil {
		archived, err := s.restorer.ArchivedRoleCards(ctx, identity.AccountID)
		if err != nil {
			return LoginResult{}, err
		}
		roles = append(roles, archived...)
		slices.SortFunc(roles, func(a, b RoleCard) int {
			if a.OriginServerID < b.OriginServerID {
				return -1
			}
			if a.OriginServerID > b.OriginServerID {
				return 1
			}
			return 0
		})
	}
	return LoginResult{Servers: servers, Roles: roles}, nil
}

func (s *Service) resolveServer(ctx context.Context, originID int64) (Server, error) {
	if originID <= 0 {
		return Server{}, ErrInvalid
	}
	var visited [32]int64
	id := originID
	for i := range visited {
		for _, previous := range visited[:i] {
			if id == previous {
				return Server{}, ErrUnavailable
			}
		}
		visited[i] = id
		server, err := s.repo.Server(ctx, id)
		if err != nil {
			return Server{}, err
		}
		switch server.Status {
		case ServerOpen, ServerRecommended:
			if server.OpenedAt.After(s.now()) {
				return Server{}, ErrUnavailable
			}
			return server, nil
		case ServerMaintenance:
			return Server{}, ErrMaintenance
		case ServerMerged:
			if server.TargetID <= 0 {
				return Server{}, ErrUnavailable
			}
			id = server.TargetID
		default:
			return Server{}, ErrUnavailable
		}
	}
	return Server{}, ErrUnavailable
}

func (s *Service) CreateRole(ctx context.Context, credential string, originID int64, nickname, requestID string) (RoleCard, error) {
	if !validRequest(requestID) {
		return RoleCard{}, ErrInvalid
	}
	identity, err := s.identify(ctx, credential)
	if err != nil {
		return RoleCard{}, err
	}
	displayName, nameKey, err := s.rules.nickname(nickname)
	if err != nil {
		return RoleCard{}, err
	}
	if originID <= 0 {
		return RoleCard{}, ErrInvalid
	}
	if s.restorer != nil {
		if err := s.restorer.RestoreIfArchived(ctx, identity.AccountID, originID); err != nil {
			return RoleCard{}, err
		}
	}
	var role RoleCard
	err = s.repo.Within(ctx, func(tx context.Context) error {
		server, err := s.resolveServer(tx, originID)
		if err != nil {
			return err
		}
		existing, existingKey, err := s.repo.Role(tx, identity.AccountID, originID)
		if err == nil {
			if existingKey != nameKey {
				return ErrRoleConflict
			}
			role = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if server.ID != originID {
			return ErrUnavailable
		}
		roleID, err := s.ids.Next()
		if err != nil {
			return err
		}
		role = RoleCard{
			Role:     model.Role{ServerID: server.ID, OriginServerID: originID, RoleID: roleID},
			Nickname: displayName, Avatar: s.rules.character.Avatar, Level: s.rules.character.Level,
		}
		state := State{RoleCard: role, MainClears: s.rules.character.Clears, Experience: s.rules.thresholds[role.Level-1]}
		if err := s.repo.CreateRole(tx, identity.AccountID, nameKey, state); err != nil {
			return err
		}
		if err := s.recordTutorialTransition(tx, State{}, state, s.now()); err != nil {
			return err
		}
		if err := s.assets.ApplyWithReason(tx, role.Role, assetRequest("create", requestID), "account.create", s.rules.startGrants); err != nil {
			return err
		}
		if s.events == nil {
			return nil
		}
		return s.events.RecordGameEvent(tx, role.Role, model.GameEvent{ID: model.EventKey("account.create", requestID),
			Contests: []model.ContestFact{{Metric: "account_level", Score: int64(role.Level), Absolute: true}}})
	})
	if errors.Is(err, ErrRoleConflict) {
		// A concurrent creation of the same role may have won the unique key.
		existing, key, retryErr := s.repo.Role(ctx, identity.AccountID, originID)
		if retryErr == nil && key == nameKey {
			return existing, nil
		}
		if retryErr != nil && !errors.Is(retryErr, ErrNotFound) {
			return RoleCard{}, retryErr
		}
	}
	if err != nil {
		return RoleCard{}, err
	}
	return role, nil
}

func (s *Service) SelectRole(ctx context.Context, credential string, originID int64) (SelectedRole, error) {
	identity, err := s.identify(ctx, credential)
	if err != nil {
		return SelectedRole{}, err
	}
	if originID <= 0 {
		return SelectedRole{}, ErrInvalid
	}
	if s.restorer != nil {
		if err = s.restorer.RestoreIfArchived(ctx, identity.AccountID, originID); err != nil {
			return SelectedRole{}, err
		}
	}
	var out SelectedRole
	err = s.repo.Within(ctx, func(tx context.Context) error {
		server, err := s.resolveServer(tx, originID)
		if err != nil {
			return err
		}
		role, _, err := s.repo.Role(tx, identity.AccountID, originID)
		if err != nil {
			return err
		}
		if role.ServerID != server.ID {
			return ErrUnavailable
		}
		sessionID, err := s.ids.Next()
		if err != nil {
			return err
		}
		activityID, err := s.ids.Next()
		if err != nil {
			return err
		}
		day := clock.DayStart(s.now())
		date := day.Year()*10000 + int(day.Month())*100 + day.Day()
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		token := "gs1." + base64.RawURLEncoding.EncodeToString(raw[:])
		session := Session{ID: sessionID, ActivityID: activityID, Day: date, Role: role.Role, AccountID: identity.AccountID,
			Digest: sha256.Sum256([]byte(token)), ExpiresAt: identity.ExpiresAt.UTC().Truncate(time.Second)}
		if err := s.repo.PutSession(tx, session); err != nil {
			return err
		}
		if s.events != nil {
			event := model.GameEvent{ID: model.EventKey("account.login", strconv.Itoa(date)),
				Progress: []model.ProgressFact{{Metric: "login", Amount: 1}}}
			if err := s.events.RecordGameEvent(tx, role.Role, event); err != nil {
				return err
			}
		}
		out = SelectedRole{Role: role, Token: token, ExpiresAt: session.ExpiresAt}
		return nil
	})
	if err != nil {
		return SelectedRole{}, err
	}
	return out, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (model.Role, error) {
	payload, ok := strings.CutPrefix(token, "gs1.")
	if !ok || len(payload) != 43 {
		return model.Role{}, ErrUnauthorized
	}
	var raw [32]byte
	if n, err := base64.RawURLEncoding.Strict().Decode(raw[:], []byte(payload)); err != nil || n != len(raw) {
		return model.Role{}, ErrUnauthorized
	}
	return s.repo.SessionRole(ctx, sha256.Sum256([]byte(token)), s.now())
}

func IsRoleToken(token string) bool {
	return strings.HasPrefix(token, "gs1.")
}

func (s *Service) Progress(ctx context.Context, role model.Role) (State, error) {
	return s.repo.State(ctx, role)
}
