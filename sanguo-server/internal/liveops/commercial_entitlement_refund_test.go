package liveops

import (
	"context"
	"slices"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestPaidEntitlementRefundRestoresDeliveredAndWithheldGrants(t *testing.T) {
	service, data, now := commerceFixture(t)
	ctx := context.Background()
	role := data.source.Role
	base := payFixture(t, service, data, *now, "test-base", "season_pass_base")
	plus := payFixture(t, service, data, *now, "test-plus", "season_pass_upgrade")
	fund := payFixture(t, service, data, *now, "test-fund", "growth_fund")
	data.source.Level = 30
	if err := service.CreditActivity(ctx, role, *now, "test-activity", 100); err != nil {
		t.Fatal(err)
	}
	data.profile.Debt = map[string]int64{"wash_stone": 7, "forge_stone": 4, "gold": 33}
	premiumClaim := CommercialCommand{Action: "claim", Kind: "pass", Key: "premium", Tier: 1, RequestID: "test-premium-1"}
	plusClaim := CommercialCommand{Action: "claim", Kind: "pass", Key: "plus", Tier: 1, RequestID: "test-plus-1"}
	fundClaim := CommercialCommand{Action: "claim", Kind: "fund", Tier: 20, RequestID: "test-fund-20"}
	original := make([]CommercialResult, 3)
	for i, command := range []CommercialCommand{premiumClaim, plusClaim, fundClaim} {
		out, err := service.Execute(ctx, role, command)
		if err != nil {
			t.Fatal(err)
		}
		original[i] = out
	}
	if len(data.profile.Debt) != 0 {
		t.Fatalf("actual issued claims did not repay old withholding: %+v", data.profile.Debt)
	}
	if _, err := service.Execute(ctx, role, CommercialCommand{Action: "claim", Kind: "fund", Tier: 20,
		RequestID: entitlementClaimReceipt("test")}); err != ErrCommercialInvalid {
		t.Fatalf("internal claim identifiers must be outside the player command namespace: %v", err)
	}
	refund := func(notice PaymentNotice) {
		t.Helper()
		at := now.Add(time.Second)
		notice.Event, notice.IssuedAt, notice.RefundAt = "refunded", at, &at
		raw, signature := paymentPayload(t, notice)
		for range 2 {
			if _, err := service.HandlePayment(ctx, raw, signature); err != nil {
				t.Fatal(err)
			}
		}
	}
	refund(plus)
	if data.profile.Debt["forge_stone"] != 15 || data.profile.Debt["wash_stone"] != 0 || data.profile.Debt["gold"] != 0 {
		t.Fatalf("upgrade refund must only recover the complete lost plus reward: %+v", data.profile.Debt)
	}
	refund(base)
	if data.profile.Debt["forge_stone"] != 15 || data.profile.Debt["tiger_tally"] != 5 || data.profile.Debt["wash_stone"] != 20 {
		t.Fatalf("base refund must recover the issued and withheld base reward without double counting plus: %+v", data.profile.Debt)
	}
	refund(fund)
	if data.profile.Debt[inventory.Gold] != 800 || data.profile.Debt["forge_stone"] != 15 {
		t.Fatalf("fund refund must recover its actual issued and withheld gold: %+v", data.profile.Debt)
	}
	for i, command := range []CommercialCommand{premiumClaim, plusClaim, fundClaim} {
		retry, err := service.Execute(ctx, role, command)
		if err != nil || !slices.Equal(retry.Data, original[i].Data) {
			t.Fatalf("successful client receipt changed after refunds: %s: %v", command.RequestID, err)
		}
	}
}

func TestRefundedPassBaseRevokesDependentUpgradeOnce(t *testing.T) {
	service, data, now := commerceFixture(t)
	ctx := context.Background()
	base := payFixture(t, service, data, *now, "base-first-reversal", "season_pass_base")
	upgrade := payFixture(t, service, data, *now, "upgrade-second-reversal", "season_pass_upgrade")
	if err := service.CreditActivity(ctx, data.source.Role, *now, "refund-base-first-activity", 100); err != nil {
		t.Fatal(err)
	}
	for _, track := range []string{"premium", "plus", "free"} {
		_, err := service.Execute(ctx, data.source.Role, CommercialCommand{
			Action: "claim", Kind: "pass", Key: track, Tier: 1, RequestID: "base-first-claim-" + track,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, notice := range []PaymentNotice{base, upgrade} {
		at := now.Add(time.Second)
		notice.Event, notice.IssuedAt, notice.RefundAt = "refunded", at, &at
		raw, signature := paymentPayload(t, notice)
		if _, err := service.HandlePayment(ctx, raw, signature); err != nil {
			t.Fatal(err)
		}
		if data.profile.Debt["wash_stone"] != 20 || data.profile.Debt["forge_stone"] != 15 ||
			data.profile.Debt["normal_recruit_token"] != 0 {
			t.Fatalf("refunding the base then its dependent upgrade must revoke both paid rewards once: %+v", data.profile.Debt)
		}
	}
}
