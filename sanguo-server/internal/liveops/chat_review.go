package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type ChatReview struct {
	MessageID    int64  `json:"message_id,string"`
	Reviewer     string `json:"reviewer"`
	Role         string `json:"role"`
	Decision     string `json:"decision"`
	ValidThrough int64  `json:"expires_at"`
}

type reviewRepository interface {
	reviewedMessage(context.Context, int64) (chatStored, error)
	decideMessage(context.Context, int64, ChatReview, time.Time) (bool, error)
}

func (s *ChatService) Review(ctx context.Context, command ChatReview) error {
	if command.MessageID <= 0 || !validChatRequest(command.Reviewer) || !s.rules.reviewers[command.Role] || (command.Decision != "allow" && command.Decision != "remove") {
		return ErrChatInvalid
	}
	repo, ok := s.repo.(reviewRepository)
	if !ok {
		return ErrChatPermission
	}
	stored, err := repo.reviewedMessage(ctx, command.MessageID)
	if err != nil {
		return err
	}
	actor := model.Role{ServerID: stored.Server, OriginServerID: stored.Origin, RoleID: stored.Message.SenderID}
	var peer model.Role
	if stored.Message.PeerID > 0 {
		peer, err = s.peer(ctx, actor, stored.Message.PeerID)
		if err != nil && command.Decision == "allow" {
			return err
		}
	}
	return s.repo.within(ctx, actor, peer, func(ctx context.Context) error {
		var audience []int64
		if command.Decision == "allow" {
			state, err := s.identity.Progress(ctx, actor)
			if err != nil {
				return err
			}
			switch stored.Message.Channel {
			case chatWorld:
				if state.Level < s.rules.Social.WorldLevel {
					return ErrChatPermission
				}
			case chatLegion:
				if state.LegionID == 0 || state.LegionID != stored.Legion {
					return ErrChatPermission
				}
				audience, err = s.directory.LegionAudience(ctx, actor.ServerID, stored.Legion)
				if err != nil {
					return err
				}
				if len(audience) == 0 {
					return ErrChatPermission
				}
			case chatWhisper:
				if peer.RoleID == 0 {
					return ErrChatPermission
				}
				relation, err := s.repo.relation(ctx, actor.ServerID, makeChatPair(actor.RoleID, peer.RoleID))
				if err != nil {
					return err
				}
				if relation.Blocks != 0 || !relation.Friend && state.Level < s.rules.Social.StrangerLevel {
					return ErrChatPermission
				}
				audience = []int64{peer.RoleID}
			default:
				return ErrChatPermission
			}
		}
		changed, err := repo.decideMessage(ctx, stored.Message.ID, command, s.now())
		if err != nil || !changed || command.Decision != "allow" {
			return err
		}
		return s.deliver(ctx, actor.ServerID, stored.Message, audience)
	})
}

func (r *ChatMySQLRepo) reviewedMessage(ctx context.Context, id int64) (chatStored, error) {
	var stored chatStored
	var raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT m.server_id,m.origin_server_id,m.legion_id,m.message_state,m.body_json
		FROM game_chat_messages m JOIN game_chat_reviews v ON v.message_id=m.id WHERE m.id=?`, id).
		Scan(&stored.Server, &stored.Origin, &stored.Legion, &stored.Visibility, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return chatStored{}, ErrChatNotFound
	}
	if err != nil {
		return chatStored{}, err
	}
	err = json.Unmarshal(raw, &stored.Message)
	return stored, err
}

func (r *ChatMySQLRepo) decideMessage(ctx context.Context, id int64, command ChatReview, when time.Time) (bool, error) {
	var decision, reviewer string
	tx := dbtx.Queryer(ctx, r.db)
	err := tx.QueryRowContext(ctx, `SELECT decision,reviewer FROM game_chat_reviews WHERE message_id=? FOR UPDATE`, id).Scan(&decision, &reviewer)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrChatNotFound
	}
	if err != nil {
		return false, err
	}
	if decision != "" {
		if decision == command.Decision && reviewer == command.Reviewer {
			return false, nil
		}
		return false, ErrChatConflict
	}
	if _, err = tx.ExecContext(ctx, `UPDATE game_chat_reviews SET decision=?,reviewer=?,review_role=?,reviewed_at=? WHERE message_id=?`,
		command.Decision, command.Reviewer, command.Role, when.UTC(), id); err != nil {
		return false, err
	}
	state := chatRejected
	if command.Decision == "allow" {
		state = chatVisible
	}
	_, err = tx.ExecContext(ctx, `UPDATE game_chat_messages SET message_state=? WHERE id=?`, state, id)
	return err == nil, err
}
