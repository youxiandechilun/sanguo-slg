package mail

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestMailRetentionConfigurationAndExpiredReplay(t *testing.T) {
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil || rules.retention != 30*24*time.Hour {
		t.Fatalf("mail policy: %+v, %v", rules, err)
	}
	ctx := context.Background()
	s, memory, role := newMailTest()
	s.WithRules(rules)
	now := s.now().UTC().Truncate(time.Millisecond)
	expires := now.Add(rules.retention)
	s.now = func() time.Time { return now }
	reward := []inventory.Delta{{Asset: inventory.Gold, Amount: 10}}
	if err := s.Enqueue(ctx, role, "system", "系统奖励", reward); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueRanked(ctx, role, "rank", "排名奖励", reward); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueSocial(ctx, role, "social", "社交通知", nil); err != nil {
		t.Fatal(err)
	}
	page, err := s.List(ctx, role, 0)
	if err != nil || len(page.Letters) != 3 ||
		page.Letters[0].Category != CategorySocial || page.Letters[1].Category != CategoryRankReward || page.Letters[2].Category != CategorySystem {
		t.Fatalf("message categories before deadline: %+v, %v", page, err)
	}
	for _, letter := range page.Letters {
		if letter.ExpiresAt == nil || !letter.ExpiresAt.Equal(expires) {
			t.Fatalf("incorrect display deadline: %+v", letter)
		}
	}
	now = expires.Add(-time.Millisecond)
	if _, err = s.Claim(ctx, role, 1); err != nil {
		t.Fatal(err)
	}
	now = expires
	if page, err = s.List(ctx, role, 0); err != nil || len(page.Letters) != 0 {
		t.Fatalf("expired mail was still visible: %+v, %v", page, err)
	}
	generic, unreadErr := s.UnreadCount(ctx, role)
	ranked, rankedErr := s.RankUnreadCount(ctx, role)
	if unreadErr != nil || rankedErr != nil || generic != 0 || ranked != 0 {
		t.Fatalf("expired mail contributed an unread badge: ordinary=%d, rank=%d, errors %v and %v", generic, ranked, unreadErr, rankedErr)
	}
	if err = s.Enqueue(ctx, role, "system", "系统奖励", reward); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3} {
		if _, err = s.Claim(ctx, role, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("expired or replayed letter %d claim: %v", id, err)
		}
	}
	if len(memory.rows) != 3 || len(memory.events) != 1 || memory.balances[mailBalance{mailOwner(role), inventory.Gold}] != 10 {
		t.Fatal("expired replay replaced the original letter or modified the ledger")
	}
}

func TestProtectedMailRejectsTheWholeCreditAndRetainsUnclaimedAttachments(t *testing.T) {
	ctx := context.Background()
	s, memory, role := newMailTest()
	now := s.now().UTC().Truncate(time.Millisecond)
	s.now = func() time.Time { return now }
	reward := []inventory.Delta{{Asset: inventory.Gold, Amount: 50}, {Asset: "expbook", Amount: 25}}
	if err := s.EnqueuePurchase(ctx, role, "purchase", "未领取购买奖励", reward); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueMerge(ctx, role, "merge", "未领取合服奖励", reward); err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueuePurchase(ctx, role, "notice", "购买通知", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Enqueue(ctx, role, "legacy", "存量来源不明奖励", reward); err != nil {
		t.Fatal(err)
	}
	legacy := memory.rows[4]
	legacy.letter.Category, legacy.letter.ExpiresAt = "", nil
	memory.rows[4] = legacy
	now = now.Add(31 * 24 * time.Hour)
	page, err := s.List(ctx, role, 0)
	if err != nil || len(page.Letters) != 3 || page.Letters[0].ID != 4 || page.Letters[2].ID != 1 {
		t.Fatalf("pending entitlements were lost or an empty notice remained: %+v, %v", page, err)
	}
	if n, err := s.UnreadCount(ctx, role); err != nil || n != 3 {
		t.Fatalf("expected all three pending entitlements to be visible: %d, %v", n, err)
	}
	memory.full = true
	for _, letter := range page.Letters {
		if letter.ExpiresAt != nil {
			t.Fatalf("pending protected letter exposes an expiration: %+v", letter)
		}
		if _, err := s.Claim(ctx, role, letter.ID); !errors.Is(err, ErrCapacity) {
			t.Fatalf("letter %d with full inventory: %v", letter.ID, err)
		}
		if memory.rows[letter.ID].letter.ClaimedAt != nil || len(memory.events) != 0 || len(memory.balances) != 0 {
			t.Fatal("capacity refusal consumed or credited part of the protected entitlement")
		}
	}
	memory.full = false
	for _, id := range []int64{1, 2, 4} {
		if claimed, err := s.Claim(ctx, role, id); err != nil || claimed.ClaimedAt == nil {
			t.Fatalf("protected mail %d could not be claimed after clearing room: %+v, %v", id, claimed, err)
		}
	}
	if _, err := s.Claim(ctx, role, 4); err != nil {
		t.Fatal("legacy claim replay:", err)
	}
	if _, err := s.Claim(ctx, role, 1); !errors.Is(err, ErrNotFound) {
		t.Fatal("out-of-retention purchase claim replay:", err)
	}
	if n, err := s.UnreadCount(ctx, role); err != nil || n != 0 || len(memory.events) != 3 ||
		memory.balances[mailBalance{mailOwner(role), inventory.Gold}] != 150 {
		t.Fatal("protection mail retry duplicated rewards or left an unread badge")
	}
}
