package liveops

import (
	"context"
	"strings"
	"unicode/utf8"
)

// PublishOperationNotice writes to the system inbox and existing transactional
// Redis outbox. The trusted operations caller owns the batch receipt.
func (s *ChatService) PublishOperationNotice(ctx context.Context, serverID int64, batchID, text string, hasMail bool) (int64, error) {
	if serverID <= 0 || !validChatRequest(batchID) || strings.TrimSpace(text) == "" || !utf8.ValidString(text) || len(text) > 1024 {
		return 0, ErrChatInvalid
	}
	id, err := s.ids.Next()
	if err != nil {
		return 0, err
	}
	entry := "system"
	if hasMail {
		entry = "mail"
	}
	item := ChatMessage{
		ID: id, Channel: chatSystem, Nickname: "运营公告", Text: text, At: s.now().UTC(),
		Notice: &NoticeView{Kind: "operations_announcement", Subject: batchID, Entry: entry, DisplaySeconds: s.rules.Notices.Display},
	}
	if err := s.repo.storeMessage(ctx, chatStored{Message: item, Origin: serverID, Server: serverID}); err != nil {
		return 0, err
	}
	if err := s.deliver(ctx, serverID, item, nil); err != nil {
		return 0, err
	}
	return id, nil
}
