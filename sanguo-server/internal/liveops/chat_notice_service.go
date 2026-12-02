package liveops

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"sanguo-server/internal/model"
)

type noticeStore interface {
	reserveNotice(context.Context, model.Role, string, model.GameNotice, int64, int64) (bool, error)
}

func (s *ChatService) RecordNotice(ctx context.Context, role model.Role, eventID string, at time.Time, notice model.GameNotice) error {
	if !validChatRequest(eventID) || !s.rules.notices[notice.Kind] || notice.Subject == "" || len(notice.Subject) > 128 || notice.Entry == "" || len(notice.Entry) > 64 || strings.TrimSpace(notice.Text) == "" || len(notice.Text) > 1024 {
		return ErrChatInvalid
	}
	repo, ok := s.repo.(noticeStore)
	if !ok {
		return ErrChatInvalid
	}
	if at.IsZero() {
		at = s.now()
	}
	return s.repo.within(ctx, role, model.Role{}, func(ctx context.Context) error {
		visible, err := repo.reserveNotice(ctx, role, eventID, notice, at.Unix(), s.rules.Notices.Collapse)
		if err != nil || !visible {
			return err
		}
		state, err := s.identity.Progress(ctx, role)
		if err != nil {
			return err
		}
		id, err := s.ids.Next()
		if err != nil {
			return err
		}
		message := ChatMessage{ID: id, Channel: chatSystem, SenderID: role.RoleID, Nickname: state.Nickname, Text: notice.Text, At: at.UTC(), Notice: &NoticeView{
			Kind: notice.Kind, Subject: notice.Subject, Entry: notice.Entry, DisplaySeconds: s.rules.Notices.Display}}
		if err := s.repo.storeMessage(ctx, chatStored{Message: message, Origin: role.OriginServerID, Server: role.ServerID}); err != nil {
			return err
		}
		return s.deliver(ctx, role.ServerID, message, nil)
	})
}

func (*ChatDispatcher) logError(ctx context.Context, err error) {
	slog.WarnContext(ctx, "game chat delivery will retry", "err", err)
}
