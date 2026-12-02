package recruit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/pkg/gamehttp"
)

func TestTutorialSettlementAndReplay(t *testing.T) {
	s, f, role := newTestService(t)
	ctx := context.Background()
	f.lookup(role).assets["normal_recruit_token"] = 10
	f.lookup(role).allowed[GuidedTen] = true
	ten := DrawRequest{RequestID: "guided", HallID: NormalHall, DrawCount: 10, PaymentMethod: PayToken, TutorialTrigger: GuidedTen}
	first := DrawRequest{RequestID: "first", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayFree, TutorialTrigger: FirstSingle}
	if _, err := s.Draw(ctx, role, ten); !errors.Is(err, ErrTutorial) {
		t.Fatalf("guided draw before free single = %v", err)
	}
	if _, err := s.Draw(ctx, role, first); !errors.Is(err, ErrTutorial) {
		t.Fatalf("free single before trial = %v", err)
	}
	f.lookup(role).allowed[FirstSingle] = true
	firstReceipt, err := s.Draw(ctx, role, first)
	if err != nil {
		t.Fatal(err)
	}
	if got := firstReceipt.Results[0]; got.GeneralID != 3401 || !got.New || got.Star != 1 || got.Shards != 0 || firstReceipt.Pity.Blue != 0 || firstReceipt.Cost.Amount != 0 {
		t.Fatalf("free single = %+v", firstReceipt)
	}
	f.lookup(role).allowed[FirstSingle] = false
	first.RequestID = "another-first-request"
	if retry, err := s.Draw(ctx, role, first); err != nil || !reflect.DeepEqual(retry, firstReceipt) {
		t.Fatalf("free single retry = %+v, %v", retry, err)
	}
	conflict := first
	conflict.TutorialTrigger, conflict.PaymentMethod = "", PayToken
	if _, err := s.Draw(ctx, role, conflict); !errors.Is(err, ErrConflict) {
		t.Fatalf("aliased request ID payload mismatch = %v", err)
	}
	got, err := s.Draw(ctx, role, ten)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 10 || got.Results[9].GeneralID != 3201 || got.Pity.Blue != 0 || got.Cost.Amount != 10 {
		t.Fatalf("guided ten = %+v", got)
	}
	if !got.Results[0].New || got.Results[1].New || got.Results[1].Shards != 100 {
		t.Fatalf("repeat card in one transaction = %+v", got.Results[:2])
	}
	role.ServerID = 2001
	if retry, err := s.Draw(ctx, role, ten); err != nil || !reflect.DeepEqual(retry, got) {
		t.Fatalf("merge route changed same request receipt: %+v, %v", retry, err)
	}
	ten.RequestID = "another-guided-request"
	f.lookup(role).allowed[GuidedTen] = false
	if retry, err := s.Draw(ctx, role, ten); err != nil || !reflect.DeepEqual(retry, got) {
		t.Fatalf("guided once retry = %+v, %v", retry, err)
	}
	owner := f.lookup(role)
	if owner.completed[FirstSingle] != 1 || owner.completed[GuidedTen] != 1 || owner.assets["normal_recruit_token"] != 0 || owner.assets["general_shard_1101"] != 800 || owner.ownership[3401] != 1 || owner.ownership[3201] != 1 || owner.writes != 1 {
		t.Fatalf("unexpected tutorial settlement: %+v", owner)
	}
}

func TestCopperLimitUsesShanghaiDateAndRetriesNeverCharge(t *testing.T) {
	s, f, role := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 15, 59, 59, 0, time.UTC)
	s.now = func() time.Time { return now }
	f.lookup(role).assets["copper"] = 1000000
	ten := DrawRequest{RequestID: "ten-copper", HallID: NormalHall, DrawCount: 10, PaymentMethod: PayCopper}
	if _, err := s.Draw(ctx, role, ten); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Draw(ctx, role, ten); err != nil {
		t.Fatalf("retry after quota exhausted: %v", err)
	}
	one := DrawRequest{RequestID: "one-copper", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayCopper}
	if _, err := s.Draw(ctx, role, one); !errors.Is(err, ErrDailyLimit) {
		t.Fatalf("11th daily copper draw: %v", err)
	}
	now = now.Add(time.Second)
	if _, err := s.Draw(ctx, role, one); err != nil {
		t.Fatalf("post-midnight Shanghai draw: %v", err)
	}
	owner := f.lookup(role)
	if owner.assets["copper"] != 450000 || owner.rooms[NormalHall].CopperUsed != 1 {
		t.Fatalf("unexpected copper amount or usage: %+v", owner)
	}
}

func TestLegacyHardPityRemainsOriginalRoleSpecific(t *testing.T) {
	s, f, role := newTestService(t)
	ctx := context.Background()
	f.lookup(role).legacy = 199
	f.lookup(role).assets["advanced_recruit_token"] = 2
	req := DrawRequest{RequestID: "advanced-200", HallID: AdvancedHall, DrawCount: 1, PaymentMethod: PayToken}
	got, err := s.Draw(ctx, role, req)
	if err != nil || got.Results[0].Quality != "red" || got.Pity != (Pity{}) {
		t.Fatalf("200th advanced = %+v, %v", got, err)
	}
	role.ServerID = 2001
	req.RequestID = "after-red"
	got, err = s.Draw(ctx, role, req)
	if err != nil || got.Results[0].Quality != "green" || got.Pity != (Pity{Purple: 1, Red: 1}) {
		t.Fatalf("repeat route or red reset incorrect: %+v, %v", got, err)
	}
	otherRole := role
	otherRole.OriginServerID, otherRole.RoleID = 1002, 12
	f.lookup(otherRole).assets["advanced_recruit_token"] = 1
	got, err = s.Draw(ctx, otherRole, req)
	if err != nil || got.Results[0].Quality != "green" || got.Pity.Red != 1 || f.lookup(role).rooms[AdvancedHall].Pity.Red != 1 {
		t.Fatalf("request or pity leaked between original roles: %+v, %v", got, err)
	}
}

func TestConcurrentRetryAndRollback(t *testing.T) {
	s, f, role := newTestService(t)
	ctx := context.Background()
	f.lookup(role).assets["normal_recruit_token"] = 1
	req := DrawRequest{RequestID: "retry", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayToken}
	f.failAudit = true
	if _, err := s.Draw(ctx, role, req); !errors.Is(err, errInjected) {
		t.Fatalf("audit rollback expected: %v", err)
	}
	f.failAudit = false
	f.failCommit = true
	if _, err := s.Draw(ctx, role, req); !errors.Is(err, errInjected) {
		t.Fatalf("commit rollback expected: %v", err)
	}
	f.failCommit = false
	owner := f.lookup(role)
	if owner.assets["normal_recruit_token"] != 1 || len(owner.roster) != 0 || len(owner.rooms) != 0 || len(owner.receipts) != 0 {
		t.Fatalf("failed attempts changed state: %+v", owner)
	}
	const calls = 20
	var wait sync.WaitGroup
	for i := 0; i < calls; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			got, err := s.Draw(ctx, role, req)
			if err != nil || len(got.Results) != 1 || got.Results[0].GeneralID != 1101 || !got.Results[0].New {
				t.Errorf("concurrent retry = %+v, %v", got, err)
			}
		}()
	}
	wait.Wait()
	owner = f.lookup(role)
	if owner.assets["normal_recruit_token"] != 0 || owner.ownership[1101] != 1 || owner.rooms[NormalHall].Pity.Blue != 1 || owner.writes != 1 {
		t.Fatalf("concurrent retries settled more than once: %+v", owner)
	}
}

func TestShardSynthesisAndGrantEntitlements(t *testing.T) {
	s, f, role := newTestService(t)
	ctx := context.Background()
	f.lookup(role).assets["general_shard_3101"] = 99
	req := SynthesizeRequest{RequestID: "synthesis", GeneralID: 3101}
	if _, err := s.Synthesize(ctx, role, req); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("99 shards must be insufficient: %v", err)
	}
	f.lookup(role).assets["general_shard_3101"] = 100
	got, err := s.Synthesize(ctx, role, req)
	if err != nil || got.Star != 1 || got.Shards != -100 {
		t.Fatalf("100 shard synthesis: %+v, %v", got, err)
	}
	if retry, err := s.Synthesize(ctx, role, req); err != nil || retry != got {
		t.Fatalf("synthesis replay = %+v, %v", retry, err)
	}
	req.RequestID = "another-synthesis"
	if _, err := s.Synthesize(ctx, role, req); !errors.Is(err, ErrAlreadyOwned) {
		t.Fatalf("synthesis on owned general: %v", err)
	}
	if err := s.GrantGenerals(ctx, role, "mail:mail-id:1", 3101, 3); err != nil {
		t.Fatal(err)
	}
	if err := s.GrantGenerals(ctx, role, "mail:mail-id:1", 3101, 3); err != nil {
		t.Fatalf("replay fixed grant: %v", err)
	}
	if err := s.GrantGenerals(ctx, role, "mail:mail-id:1", 3101, 2); !errors.Is(err, ErrConflict) {
		t.Fatalf("fixed grant payload change: %v", err)
	}
	f.lookup(role).assets["general_shard_4101"] = 80
	if err := s.GrantGeneralStars(ctx, role, "box:line-a", 4101, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.GrantGeneralStars(ctx, role, "box:line-a", 4101, 5); err != nil {
		t.Fatalf("same entitlement replay: %v", err)
	}
	if err := s.GrantGeneralStars(ctx, role, "box:line-b", 4101, 5); !errors.Is(err, ErrAlreadyAtTarget) {
		t.Fatalf("different entitlement on max star: %v", err)
	}
	if err := s.GrantGeneralStars(ctx, role, "box:line-c", 6101, 5); !errors.Is(err, ErrInvalid) {
		t.Fatalf("purple entitlement must exclude gold: %v", err)
	}
	owner := f.lookup(role)
	if owner.assets["general_shard_3101"] != 300 || owner.assets["general_shard_4101"] != 80 || owner.roster[4101].Star != 5 || owner.starGrants[4101] != 4 {
		t.Fatalf("wrong owner, star, or shard balances: %+v", owner)
	}
}

func TestRecruitHandlerRequiresRoleAndDecodesPayload(t *testing.T) {
	s, _, role := newTestService(t)
	mux := http.NewServeMux()
	NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	const path = "/api/game/v1/recruit.draw"
	tests := []struct {
		name string
		body string
		auth bool
		want int
	}{
		{"no role", `{}`, false, http.StatusUnauthorized},
		{"client cannot override role", `{"role_id":12}`, true, http.StatusBadRequest},
		{"insufficient tokens", `{"request_id":"http-try","hall_id":"normal_recruit","draw_count":1,"payment_method":"token"}`, true, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(tt.body))
			if tt.auth {
				req = req.WithContext(gamehttp.WithRole(req.Context(), role))
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.want, w.Body.String())
			}
		})
	}
}
