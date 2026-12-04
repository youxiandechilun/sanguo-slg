package recruit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/pkg/gamehttp"
)

func TestRecruitStatusProjectsLegacyPityWithoutCreatingRecords(t *testing.T) {
	service, domain, role := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	record := domain.lookup(role)
	record.legacy = 240

	result, err := service.Status(ctx, role)
	if err != nil || result.BusinessDay != 20261204 ||
		result.Halls != ([2]HallStatus{{HallID: NormalHall}, {HallID: AdvancedHall, Pity: Pity{Red: 199}}}) ||
		result.Copper != (CopperStatus{DailyLimit: 10, Remaining: 10}) || result.Tutorials != (TutorialStatus{}) {
		t.Fatalf("fresh recruit status=%+v error=%v", result, err)
	}
	if len(record.rooms) != 0 || len(record.receipts) != 0 || len(record.roster) != 0 || record.writes != 0 ||
		service.ids.(*fakeIDs).seq.Load() != 0 {
		t.Fatal("a status read wrote recruit data or allocated an ID")
	}

	record.rooms[AdvancedHall] = HallState{ID: 42, Pity: Pity{Purple: 3, Red: 41}}
	role.ServerID = 2001
	result, err = service.Status(ctx, role)
	if err != nil || result.Halls[1].Pity != (Pity{Purple: 3, Red: 41}) {
		t.Fatalf("stored pity on current server after logical routing=%+v error=%v", result, err)
	}
}

func TestRecruitStatusTracksShanghaiQuotaAndTutorialReceipts(t *testing.T) {
	service, domain, role := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 15, 59, 59, 0, time.UTC)
	service.now = func() time.Time { return now }
	record := domain.lookup(role)
	record.allowed[FirstSingle], record.allowed[GuidedTen] = true, true
	record.assets["normal_recruit_token"] = 10
	record.assets["copper"] = 100_000
	read := func() RecruitStatus {
		t.Helper()
		result, err := service.Status(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := read().Tutorials; got != (TutorialStatus{FirstSingle: true}) {
		t.Fatalf("guided ten unlocked without the first draw receipt: %+v", got)
	}
	first := DrawRequest{RequestID: "first-status-example", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayFree, TutorialTrigger: FirstSingle}
	if _, err := service.Draw(ctx, role, first); err != nil {
		t.Fatal(err)
	}
	record.assets["normal_recruit_token"] = 9
	if got := read().Tutorials; got != (TutorialStatus{}) {
		t.Fatalf("guided ten with nine passes or completed first draw available: %+v", got)
	}
	record.assets["normal_recruit_token"] = 10
	if got := read().Tutorials; got != (TutorialStatus{GuidedTen: true}) {
		t.Fatalf("eligible guided ten status=%+v", got)
	}
	draw, err := service.Draw(ctx, role, DrawRequest{
		RequestID: "copper-status-example", HallID: NormalHall, DrawCount: 1, PaymentMethod: PayCopper,
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeMidnight := read()
	if beforeMidnight.BusinessDay != 20261203 || beforeMidnight.Copper.Remaining != 9 || beforeMidnight.Halls[0].Pity != draw.Pity {
		t.Fatalf("status after a copper draw=%+v receipt=%+v", beforeMidnight, draw)
	}
	previous := record.rooms[NormalHall]
	receipts, writes := len(record.receipts), record.writes
	now = now.Add(time.Second)
	afterMidnight := read()
	if afterMidnight.BusinessDay != 20261204 || afterMidnight.Copper.Remaining != 10 || afterMidnight.Halls[0].Pity != draw.Pity {
		t.Fatalf("post-midnight status=%+v", afterMidnight)
	}
	if record.rooms[NormalHall] != previous || len(record.receipts) != receipts || record.writes != writes {
		t.Fatal("daily status reset modified persisted state or made an asset movement")
	}
	if _, err := service.Draw(ctx, role, DrawRequest{
		RequestID: "ten-status-example", HallID: NormalHall, DrawCount: 10, PaymentMethod: PayToken, TutorialTrigger: GuidedTen,
	}); err != nil {
		t.Fatal(err)
	}
	if got := read().Tutorials; got != (TutorialStatus{}) {
		t.Fatalf("already claimed tutorials are still available: %+v", got)
	}
}

func TestRecruitStatusHTTPUsesOnlyRoleSession(t *testing.T) {
	service, _, role := newTestService(t)
	mux := http.NewServeMux()
	NewHandler(service).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	post := func(payload string, authenticated bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/game/v1/recruit.status", strings.NewReader(payload))
		if authenticated {
			req = req.WithContext(gamehttp.WithRole(req.Context(), role))
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, req)
		return out
	}
	if result := post("{}", false); result.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status request returned %d", result.Code)
	}
	if result := post(`{"role_id":"42"}`, true); result.Code != http.StatusBadRequest {
		t.Fatalf("status request with client supplied role returned %d", result.Code)
	}
	out := post("{}", true)
	var response struct {
		Code int           `json:"code"`
		Data RecruitStatus `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &response); err != nil || out.Code != http.StatusOK || response.Code != 0 ||
		response.Data.Halls[0].HallID != NormalHall || response.Data.Halls[1].HallID != AdvancedHall {
		t.Fatalf("status response=%d %s decode error=%v", out.Code, out.Body, err)
	}
}
