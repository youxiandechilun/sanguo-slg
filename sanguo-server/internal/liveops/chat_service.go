package liveops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
)

type chatRepository interface {
	within(context.Context, model.Role, model.Role, func(context.Context) error) error
	receipt(context.Context, model.Role, string, [32]byte) (ChatResult, bool, error)
	saveReceipt(context.Context, model.Role, string, [32]byte, ChatResult) error
	storeMessage(context.Context, chatStored) error
	history(context.Context, model.Role, string, int64, int64, int64, int) ([]ChatMessage, error)
	lastSend(context.Context, model.Role, string) (int64, error)
	recentStrangers(context.Context, model.Role, [32]byte, int64, int64) (int, bool, error)
	mutedUntil(context.Context, model.Role) (int64, error)
	mute(context.Context, model.Role, int64) error
	openCase(context.Context, model.Role, int64, string, time.Time) error
	appeal(context.Context, model.Role, int64, time.Time) error
	relation(context.Context, int64, chatPair) (chatRelation, error)
	saveRelation(context.Context, int64, chatRelation) error
	contacts(context.Context, model.Role, int) ([]ChatContact, error)
	relationCounts(context.Context, model.Role) (int, int, error)
	spendInvite(context.Context, model.Role, int, int) error
	queue(context.Context, chatDelivery) error
}

type ChatService struct {
	rules         *ChatRules
	repo          chatRepository
	identity      ChatIdentity
	directory     ChatDirectory
	ids           ChatIDs
	now           func() time.Time
	wake          func()
	socialChanged func(context.Context, model.Role)
}

func NewChatService(rules *ChatRules, repo chatRepository, identity ChatIdentity, directory ChatDirectory, ids ChatIDs, now func() time.Time, wake func()) *ChatService {
	if now == nil {
		now = clock.Now
	}
	return &ChatService{rules: rules, repo: repo, identity: identity, directory: directory, ids: ids, now: now, wake: wake}
}

func (s *ChatService) WithSocialInvalidator(changed func(context.Context, model.Role)) {
	s.socialChanged = changed
}

func (s *ChatService) Execute(ctx context.Context, role model.Role, cmd ChatCommand) (ChatResult, error) {
	if role.RoleID <= 0 || role.OriginServerID <= 0 || role.ServerID <= 0 || cmd.PeerID < 0 || cmd.MessageID < 0 || cmd.Before < 0 {
		return ChatResult{}, ErrChatInvalid
	}
	if cmd.Action == "contacts" {
		contacts, err := s.repo.contacts(ctx, role, s.rules.Social.Friends+s.rules.Social.Blocks+2*s.rules.Social.DailyInvites)
		return ChatResult{Contacts: contacts}, err
	}
	if cmd.Action == "history" {
		return s.history(ctx, role, cmd)
	}
	if !validChatRequest(cmd.RequestID) {
		return ChatResult{}, ErrChatInvalid
	}
	var peer model.Role
	switch cmd.Action {
	case "send":
		if !s.rules.channels[cmd.Channel] || cmd.Channel == chatSystem || ((cmd.Channel == chatWhisper) != (cmd.PeerID > 0)) {
			return ChatResult{}, ErrChatInvalid
		}
	case "invite", "accept", "block", "unblock", "remove":
		if cmd.PeerID <= 0 {
			return ChatResult{}, ErrChatInvalid
		}
	case "appeal":
		if cmd.MessageID <= 0 || cmd.PeerID != 0 {
			return ChatResult{}, ErrChatInvalid
		}
	default:
		return ChatResult{}, ErrChatInvalid
	}
	if cmd.PeerID > 0 {
		var err error
		peer, err = s.peer(ctx, role, cmd.PeerID)
		if err != nil {
			return ChatResult{}, err
		}
	}
	data, err := json.Marshal(cmd)
	if err != nil {
		return ChatResult{}, err
	}
	fingerprint := sha256.Sum256(data)
	var out ChatResult
	err = s.repo.within(ctx, role, peer, func(tx context.Context) error {
		previous, found, err := s.repo.receipt(tx, role, cmd.RequestID, fingerprint)
		if err != nil {
			return err
		}
		if found {
			out = previous
			return nil
		}
		at := s.now().UTC().Truncate(time.Second)
		switch cmd.Action {
		case "send":
			out, err = s.send(tx, role, peer, cmd, at)
		case "appeal":
			err = s.repo.appeal(tx, role, cmd.MessageID, at)
			out.Status = "appealed"
		default:
			out, err = s.social(tx, role, peer, cmd.Action, at)
		}
		if err != nil {
			return err
		}
		return s.repo.saveReceipt(tx, role, cmd.RequestID, fingerprint, out)
	})
	if err != nil {
		return ChatResult{}, err
	}
	return out, nil
}

func (s *ChatService) peer(ctx context.Context, role model.Role, id int64) (model.Role, error) {
	if id <= 0 || id == role.RoleID {
		return model.Role{}, ErrChatInvalid
	}
	other, err := s.directory.RoleOnServer(ctx, role.ServerID, id)
	if errors.Is(err, account.ErrNotFound) {
		return model.Role{}, ErrChatNotFound
	}
	return other, err
}

func (s *ChatService) history(ctx context.Context, role model.Role, cmd ChatCommand) (ChatResult, error) {
	if !s.rules.channels[cmd.Channel] || ((cmd.Channel == chatWhisper) != (cmd.PeerID > 0)) {
		return ChatResult{}, ErrChatInvalid
	}
	state, err := s.identity.Progress(ctx, role)
	if err != nil {
		return ChatResult{}, err
	}
	if cmd.Channel == chatLegion && state.LegionID == 0 {
		return ChatResult{}, ErrChatPermission
	}
	if cmd.Channel == chatWhisper {
		peer, err := s.peer(ctx, role, cmd.PeerID)
		if err != nil {
			return ChatResult{}, err
		}
		pair, err := s.repo.relation(ctx, role.ServerID, makeChatPair(role.RoleID, peer.RoleID))
		if err != nil {
			return ChatResult{}, err
		}
		if pair.Blocks != 0 {
			return ChatResult{}, ErrChatPermission
		}
	}
	const limit = 40
	result, err := s.repo.history(ctx, role, cmd.Channel, cmd.PeerID, state.LegionID, cmd.Before, limit+1)
	if err != nil {
		return ChatResult{}, err
	}
	out := ChatResult{Messages: result}
	if len(result) > limit {
		out.Messages = result[:limit]
		out.Next = strconv.FormatInt(result[limit-1].ID, 10)
	}
	return out, nil
}

func (s *ChatService) send(ctx context.Context, role, peer model.Role, cmd ChatCommand, at time.Time) (ChatResult, error) {
	visible, normal, err := chatText(cmd.Text, s.rules.Social.MaxChars)
	if err != nil {
		return ChatResult{}, err
	}
	state, err := s.identity.Progress(ctx, role)
	if err != nil {
		return ChatResult{}, err
	}
	var stranger bool
	var interval, legion int64
	var audience []int64
	switch cmd.Channel {
	case chatWorld:
		if state.Level < s.rules.Social.WorldLevel {
			return ChatResult{}, ErrChatPermission
		}
		interval = s.rules.Social.WorldSeconds
	case chatLegion:
		if state.LegionID <= 0 {
			return ChatResult{}, ErrChatPermission
		}
		legion = state.LegionID
		audience, err = s.directory.LegionAudience(ctx, role.ServerID, legion)
		if err != nil {
			return ChatResult{}, err
		}
		if len(audience) == 0 {
			return ChatResult{}, ErrChatPermission
		}
	case chatWhisper:
		pair, err := s.repo.relation(ctx, role.ServerID, makeChatPair(role.RoleID, peer.RoleID))
		if err != nil {
			return ChatResult{}, err
		}
		stranger = !pair.Friend
		if pair.Blocks != 0 || (stranger && state.Level < s.rules.Social.StrangerLevel) {
			return ChatResult{}, ErrChatPermission
		}
		interval = s.rules.Social.WhisperSeconds
		audience = []int64{role.RoleID, peer.RoleID}
	}
	if interval > 0 {
		previous, err := s.repo.lastSend(ctx, role, cmd.Channel)
		if err != nil {
			return ChatResult{}, err
		}
		if at.Unix()-previous < interval {
			return ChatResult{}, ErrChatLimited
		}
	}
	textHash := sha256.Sum256([]byte(normal))
	shadow, err := s.risk(ctx, role, peer, stranger, at, textHash, normal)
	if err != nil {
		return ChatResult{}, err
	}
	id, err := s.ids.Next()
	if err != nil {
		return ChatResult{}, err
	}
	message := ChatMessage{ID: id, Channel: cmd.Channel, SenderID: role.RoleID, PeerID: cmd.PeerID, Nickname: state.Nickname, Text: visible, At: at}
	stored := chatStored{Message: message, Origin: role.OriginServerID, Server: role.ServerID, Legion: legion, NormalText: textHash, Stranger: stranger}
	if shadow != "" {
		stored.Visibility = chatHeld
		audience = []int64{role.RoleID}
	}
	if err := s.repo.storeMessage(ctx, stored); err != nil {
		return ChatResult{}, err
	}
	if shadow != "" {
		if err := s.repo.openCase(ctx, role, id, shadow, at); err != nil {
			return ChatResult{}, err
		}
	}
	if err := s.deliver(ctx, role.ServerID, message, audience); err != nil {
		return ChatResult{}, err
	}
	return ChatResult{Message: &message}, nil
}

func (s *ChatService) risk(ctx context.Context, role, peer model.Role, stranger bool, at time.Time, hash [32]byte, normal string) (string, error) {
	until, err := s.repo.mutedUntil(ctx, role)
	if err != nil {
		return "", err
	}
	if until > at.Unix() {
		return "temporary_restriction", nil
	}
	if stranger {
		n, seen, err := s.repo.recentStrangers(ctx, role, hash, peer.RoleID, at.Unix()-s.rules.Social.RiskWindow)
		if err != nil {
			return "", err
		}
		if !seen {
			n++
		}
		if n >= s.rules.Social.RiskRecipients {
			if err := s.repo.mute(ctx, role, at.Unix()+60*s.rules.Social.MuteMinutes); err != nil {
				return "", err
			}
			return "repeat_contact", nil
		}
	}
	if contactAndInvitation(normal) {
		return "external_invitation", nil
	}
	return "", nil
}

func (s *ChatService) deliver(ctx context.Context, serverID int64, message ChatMessage, audience []int64) error {
	id, err := s.ids.Next()
	if err != nil {
		return err
	}
	if err = s.repo.queue(ctx, chatDelivery{ID: id, Server: serverID, Audience: audience, Message: message}); err != nil {
		return err
	}
	if s.wake != nil {
		dbtx.AfterCommit(ctx, s.wake)
	}
	return nil
}
