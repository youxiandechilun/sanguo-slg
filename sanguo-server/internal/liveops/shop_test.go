package liveops

import (
	"context"
	"errors"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestShopCarryoverWindowsAndVIPGates(t *testing.T) {
	s, m, now := commerceFixture(t)
	ctx := context.Background()
	role := m.source.Role
	cmd := CommercialCommand{Action: "shop_buy", RequestID: "vip-at-zero", Key: "vip_black_market_advanced_recruit_token", Count: 1}
	if _, err := s.Execute(ctx, role, cmd); !errors.Is(err, ErrCommercialLocked) {
		t.Fatalf("black market VIP gate %v", err)
	}
	m.source.VIP = 6
	cmd.Key, cmd.RequestID, cmd.Count = "vip_black_market_advanced_recruit_token", "stacks", 2
	if _, err := s.Execute(ctx, role, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, role, cmd); err != nil {
		t.Fatal(err)
	}
	if m.stacks[inventory.Gold] != 9700 || m.stacks["advanced_recruit_token"] != 2 {
		t.Fatalf("dedup %+v", m.stacks)
	}
	cmd.RequestID = "limit"
	if _, err := s.Execute(ctx, role, cmd); !errors.Is(err, ErrCommercialLocked) {
		t.Fatalf("daily shop limit %v", err)
	}
	cmd.RequestID, cmd.Key, cmd.Count = "early", "general_store_gem_choice_all_1", 1
	if _, err := s.Execute(ctx, role, cmd); !errors.Is(err, ErrCommercialLocked) {
		t.Fatalf("opening day gate %v", err)
	}
	*now = now.Add(48 * time.Hour)
	cmd.RequestID, cmd.Key, cmd.Count = "after-reset", "vip_black_market_advanced_recruit_token", 1
	if _, err := s.Execute(ctx, role, cmd); err != nil {
		t.Fatal(err)
	}
	if m.stacks["advanced_recruit_token"] != 3 {
		t.Fatalf("next window %+v", m.stacks)
	}
}
