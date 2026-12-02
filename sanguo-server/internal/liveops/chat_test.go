package liveops

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"sanguo-server/internal/model"
)

func TestChatNormalizesExternalContactAndRequiresInvitation(t *testing.T) {
	for _, row := range []struct {
		text string
		held bool
	}{
		{"微 V 群", false}, {"我的微信：ＡＢＣＤＥ１２３４", false}, {"来我们服，入群 ＱＱ：１２３４５６７８９", true},
		{"加入我们 https://example.com", true}, {"招募队友，欢迎来打副本", false},
	} {
		_, normal, err := chatText(row.text, 160)
		if err != nil || contactAndInvitation(normal) != row.held {
			t.Errorf("held=%v; %v", row.held, err)
		}
	}
}

type chatRiskFixture struct {
	chatRepository
	until int64
	count int
	seen  bool
}

func (r *chatRiskFixture) mutedUntil(context.Context, model.Role) (int64, error) { return r.until, nil }
func (r *chatRiskFixture) recentStrangers(context.Context, model.Role, [32]byte, int64, int64) (int, bool, error) {
	return r.count, r.seen, nil
}
func (r *chatRiskFixture) mute(_ context.Context, _ model.Role, until int64) error {
	r.until = until
	return nil
}

func TestStrangerLimitCountsDistinctRecipientsAndExpires(t *testing.T) {
	rules, err := LoadChatRules("../../configs")
	if err != nil {
		t.Fatal(err)
	}
	repo := &chatRiskFixture{count: rules.Social.RiskRecipients - 1, seen: true}
	svc := NewChatService(rules, repo, nil, nil, nil, time.Now, nil)
	actor := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 1}
	target := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 2}
	at := time.Unix(100000, 0)
	text := "一起下本"
	hash := sha256.Sum256([]byte(text))
	if why, err := svc.risk(context.Background(), actor, target, true, at, hash, text); err != nil || why != "" {
		t.Fatal(why, err)
	}
	repo.seen = false
	if why, err := svc.risk(context.Background(), actor, target, true, at, hash, text); err != nil || why != "repeat_contact" {
		t.Fatal(why, err)
	}
	if repo.until != at.Add(30*time.Minute).Unix() {
		t.Fatalf("temporary restriction until %d", repo.until)
	}
	if why, err := svc.risk(context.Background(), actor, target, false, at.Add(time.Minute), hash, text); err != nil || why != "temporary_restriction" {
		t.Fatal(why, err)
	}
	if why, err := svc.risk(context.Background(), actor, target, false, at.Add(30*time.Minute), hash, text); err != nil || why != "" {
		t.Fatal(why, err)
	}
}

func TestSocketAudienceAndBoundedNoticeQueue(t *testing.T) {
	h := newChatHub(5)
	a := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 11}
	b := model.Role{ServerID: 1, OriginServerID: 1, RoleID: 12}
	for _, role := range []model.Role{a, b} {
		h.peers[role] = &chatSocket{regular: make(chan ChatMessage, 3), notices: make(chan ChatMessage, 5)}
	}
	secret := chatDelivery{ID: 1, Server: 1, Audience: []int64{a.RoleID}, Message: ChatMessage{ID: 1, Text: "held"}}
	h.send(secret)
	h.send(secret)
	if len(h.peers[a].regular) != 1 || len(h.peers[b].regular) != 0 {
		t.Fatal("shadow audience leaked or duplicate delivered")
	}
	for i := int64(2); i < 9; i++ {
		h.send(chatDelivery{ID: i, Server: 1, Message: ChatMessage{ID: i, Notice: &NoticeView{Kind: "recruit_red"}}})
	}
	if len(h.peers[a].notices) != 5 || (<-h.peers[a].notices).ID != 4 {
		t.Fatal("public notice queue exceeded capacity or retained stale item")
	}
}
