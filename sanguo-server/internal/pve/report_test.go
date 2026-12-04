package pve

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/battle"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

type testReportRepo struct {
	role, queriedRole model.Role
	cutoff            time.Time
	limit             int
	summary           BattleReportSummary
}

func (r *testReportRepo) RecentReports(_ context.Context, role model.Role, cutoff time.Time, limit int) ([]BattleReportSummary, error) {
	r.queriedRole, r.cutoff, r.limit = role, cutoff, limit
	if r.role != role {
		return []BattleReportSummary{}, nil
	}
	return []BattleReportSummary{r.summary}, nil
}

func (r *testReportRepo) RecentReport(_ context.Context, role model.Role, id int64, cutoff time.Time, limit int) (Result, error) {
	r.queriedRole, r.cutoff, r.limit = role, cutoff, limit
	if r.role != role || id != r.summary.ID {
		return Result{}, ErrNotFound
	}
	return Result{Replay: &battle.BattleReplay{WinnerSide: r.summary.WinnerSide}}, nil
}

func TestPVEReportWindowAndRoleSession(t *testing.T) {
	s, _, now, role := campaignFixture(t)
	settings, err := LoadReportSettings("../../configs")
	if err != nil || settings != (ReportSettings{RetentionDays: 7, Limit: 50}) {
		t.Fatalf("account report settings=%+v error=%v", settings, err)
	}
	repo := &testReportRepo{role: role, summary: BattleReportSummary{
		ID: 9223372036854775700, Mode: "campaign", PlayedAt: now.UTC().Add(-time.Hour), WinnerSide: 0,
	}}
	s.WithReports(repo, settings)
	mux := http.NewServeMux()
	NewHandler(s).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	request := func(path, body string, actor model.Role) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/game/v1/"+path, strings.NewReader(body))
		if actor.RoleID != 0 {
			r = r.WithContext(gamehttp.WithRole(r.Context(), actor))
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		return out
	}
	if out := request("pve.reports", "{}", model.Role{}); out.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous report list returned %d", out.Code)
	}
	if out := request("pve.reports", `{"role_id":42}`, role); out.Code != http.StatusBadRequest {
		t.Fatalf("client-selected role returned %d", out.Code)
	}
	const reportID = `{"report_id":"9223372036854775700"}`
	if out := request("pve.report", `{"report_id":9223372036854775700}`, role); out.Code != http.StatusBadRequest {
		t.Fatalf("unquoted report id returned %d", out.Code)
	}
	another := role
	another.OriginServerID++
	if out := request("pve.report", reportID, another); out.Code != http.StatusNotFound {
		t.Fatalf("another origin retrieved report with %d", out.Code)
	}
	out := request("pve.reports", "{}", role)
	var list struct {
		Data BattleReportList `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &list); err != nil || out.Code != http.StatusOK ||
		len(list.Data.Reports) != 1 || list.Data.Reports[0] != repo.summary || strings.Contains(out.Body.String(), "events") {
		t.Fatalf("summary list=%d %s error=%v", out.Code, out.Body, err)
	}
	out = request("pve.report", reportID, role)
	var detail struct {
		Data Result `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &detail); err != nil || out.Code != http.StatusOK ||
		detail.Data.Replay == nil || detail.Data.Presentation != nil {
		t.Fatalf("historical report detail=%d %s error=%v", out.Code, out.Body, err)
	}
	if repo.queriedRole != role || !repo.cutoff.Equal(now.UTC().Add(-7*24*time.Hour)) || repo.limit != 50 {
		t.Fatalf("query scope=%+v cutoff=%s limit=%d", repo.queriedRole, repo.cutoff, repo.limit)
	}
}
