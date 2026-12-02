package liveops

import (
	"context"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
)

func (s *ChatService) social(ctx context.Context, role, peer model.Role, action string, at time.Time) (ChatResult, error) {
	value, err := s.repo.relation(ctx, role.ServerID, makeChatPair(role.RoleID, peer.RoleID))
	if err != nil {
		return ChatResult{}, err
	}
	initial := value
	switch action {
	case "invite":
		if value.Blocks != 0 {
			return ChatResult{}, ErrChatPermission
		}
		if !value.Friend && value.Requester == 0 {
			local := at.In(clock.Location())
			day := local.Year()*10000 + int(local.Month())*100 + local.Day()
			if err := s.repo.spendInvite(ctx, role, day, s.rules.Social.DailyInvites); err != nil {
				return ChatResult{}, err
			}
			value.Requester = role.RoleID
		}
	case "accept":
		if value.Blocks != 0 {
			return ChatResult{}, ErrChatPermission
		}
		if !value.Friend {
			if value.Requester != peer.RoleID {
				return ChatResult{}, ErrChatPermission
			}
			for _, side := range [2]model.Role{role, peer} {
				friends, _, err := s.repo.relationCounts(ctx, side)
				if err != nil {
					return ChatResult{}, err
				}
				if friends >= s.rules.Social.Friends {
					return ChatResult{}, ErrChatLimited
				}
			}
			value.Friend, value.Requester = true, 0
		}
	case "block":
		if value.Blocks&value.flag(role.RoleID) == 0 {
			_, n, err := s.repo.relationCounts(ctx, role)
			if err != nil {
				return ChatResult{}, err
			}
			if n >= s.rules.Social.Blocks {
				return ChatResult{}, ErrChatLimited
			}
		}
		value.Blocks |= value.flag(role.RoleID)
		value.Friend, value.Requester = false, 0
	case "unblock":
		value.Blocks &^= value.flag(role.RoleID)
	case "remove":
		value.Friend, value.Requester = false, 0
	}
	if value != initial {
		if err := s.repo.saveRelation(ctx, role.ServerID, value); err != nil {
			return ChatResult{}, err
		}
		if s.socialChanged != nil && value.Requester != initial.Requester {
			target := role
			if value.Requester == role.RoleID || initial.Requester == role.RoleID {
				target = peer
			}
			s.socialChanged(ctx, target)
		}
	}
	return ChatResult{Contacts: []ChatContact{value.contact(role.RoleID)}}, nil
}
