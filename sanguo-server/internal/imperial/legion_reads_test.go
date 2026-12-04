package imperial

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sanguo-server/internal/account"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

type legionReadKey struct {
	server int64
	scope  int64
	key    string
}

type legionReadRepo struct {
	Repository
	states       map[legionReadKey][]byte
	legions      map[int64]Legion
	members      map[int64][]Member
	applications map[int64][]LegionApplication
	reads        int
}

func (r *legionReadRepo) Within(ctx context.Context, run func(context.Context) error) error {
	return run(ctx)
}

func (r *legionReadRepo) Get(_ context.Context, server, scope int64, key string) ([]byte, error) {
	return r.states[legionReadKey{server, scope, key}], nil
}

func (r *legionReadRepo) Legion(_ context.Context, server, id int64) (Legion, error) {
	l, ok := r.legions[id]
	if !ok || l.ServerID != server {
		return Legion{}, ErrNotFound
	}
	return l, nil
}

func (r *legionReadRepo) Members(_ context.Context, l Legion, limit int) ([]Member, error) {
	rows := r.members[l.ID]
	return rows[:min(limit, len(rows))], nil
}

func (r *legionReadRepo) Applications(_ context.Context, l Legion, officer, after int64, limit int) ([]LegionApplication, error) {
	r.reads++
	var rows []LegionApplication
	for _, row := range r.applications[l.ID] {
		if row.RoleID > after {
			rows = append(rows, row)
		}
	}
	return rows[:min(limit, len(rows))], nil
}

type legionReadAccounts struct {
	AccountProgress
	legionByRole map[model.Role]int64
}

func (a legionReadAccounts) Progress(_ context.Context, role model.Role) (account.State, error) {
	return account.State{RoleCard: account.RoleCard{Role: role}, LegionID: a.legionByRole[role]}, nil
}

type legionReadFixture struct {
	rules    *Rules
	repo     *legionReadRepo
	accounts legionReadAccounts
	now      time.Time
	legion   Legion
	leader   model.Role
	deputy   model.Role
	member   model.Role
	outsider model.Role
}

func newLegionReadFixture(t *testing.T) *legionReadFixture {
	t.Helper()
	rules, err := LoadRules(filepath.Join("..", "..", "configs"))
	if err != nil {
		t.Fatal(err)
	}
	const realm = 1001
	const legionID = 9007199254740993
	f := &legionReadFixture{
		rules: rules, now: time.Date(2026, 12, 4, 11, 31, 0, 0, time.UTC),
		legion:   Legion{ID: legionID, ServerID: realm, Name: "测试军团"},
		leader:   model.Role{ServerID: realm, OriginServerID: realm, RoleID: 11},
		deputy:   model.Role{ServerID: realm, OriginServerID: 999, RoleID: 12},
		member:   model.Role{ServerID: realm, OriginServerID: realm, RoleID: 13},
		outsider: model.Role{ServerID: realm, OriginServerID: realm, RoleID: 14},
	}
	f.legion.Leader = f.leader.RoleID
	f.repo = &legionReadRepo{
		states: make(map[legionReadKey][]byte), legions: map[int64]Legion{legionID: f.legion},
		members:      map[int64][]Member{legionID: {{Role: f.leader, Office: leaderRole}, {Role: f.deputy, Office: deputyRole}, {Role: f.member, Office: memberRole}}},
		applications: make(map[int64][]LegionApplication),
	}
	f.accounts.legionByRole = map[model.Role]int64{f.leader: legionID, f.deputy: legionID, f.member: legionID}
	return f
}

func (f *legionReadFixture) put(t *testing.T, scope int64, key string, state any) {
	t.Helper()
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	f.repo.states[legionReadKey{f.legion.ServerID, scope, key}] = data
}

func (f *legionReadFixture) request(t *testing.T, role model.Role, payload string, status, code int, out any) string {
	t.Helper()
	service := NewService(f.rules, f.repo, nil, f.accounts, nil, nil, nil, nil, func() time.Time { return f.now })
	mux := http.NewServeMux()
	NewHandler(service).Register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	req := httptest.NewRequest(http.MethodPost, "/api/game/v1/imperial.command", strings.NewReader(payload))
	if role.RoleID != 0 {
		req = req.WithContext(gamehttp.WithRole(req.Context(), role))
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	var envelope struct {
		Code int    `json:"code"`
		Data Result `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &envelope); err != nil || res.Code != status || envelope.Code != code {
		t.Fatalf("HTTP=%d body=%s decode=%v, want HTTP=%d code=%d", res.Code, res.Body, err, status, code)
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data.Data, out); err != nil {
			t.Fatal(err)
		}
	}
	return string(envelope.Data.Data)
}

func TestLegionStatusRestoresStoredDailyProgressAndResetsAtShanghaiMidnight(t *testing.T) {
	f := newLegionReadFixture(t)
	day := 20261204
	f.put(t, f.member.RoleID, "member", legionRole{CheckDay: day, CheckLegion: f.legion.ID, DonationDay: day, Donated: 17})
	f.put(t, f.legion.ID, "info", legionInfo{Announcement: "军团公告"})
	f.put(t, f.legion.ID, dayKey("checkin", day), checkInDay{Progress: 40, Attended: map[int64]checkInRecord{
		f.member.RoleID: {Role: f.member, Claimed: 1},
	}})
	f.put(t, f.legion.ID, "research", researchState{"attack": {Level: 2, Extra: 7}})
	f.put(t, f.legion.ID, dayKey("boss", day), bossState{Max: 9007199254740993, Rows: map[int64]bossRecord{
		f.member.RoleID: {Role: f.member, Attempts: 1, Hits: 1, Damage: 9007199254740993, Claims: bossParticipationClaim},
	}})
	var status clanView
	const command = `{"action":"status"}`
	f.request(t, f.member, command, http.StatusOK, 0, &status)
	if status.Legion.ID != f.legion.ID || len(status.Members) != 3 || status.Info.Announcement != "军团公告" || status.Self.Office != memberRole {
		t.Fatalf("existing clan status changed: %+v", status)
	}
	check, research, boss := status.Daily.CheckIn, status.Daily.Research, status.Daily.Boss
	if status.Daily.Day != day || check == nil || !check.Signed || check.Progress != 40 || len(check.Chests) != 3 ||
		!check.Chests[0].Claimed || check.Chests[0].Claimable || !check.Chests[1].Claimable || check.Chests[2].Claimable {
		t.Fatalf("day check-in did not restore: %+v", check)
	}
	if research == nil || research.Donated != 17 || research.Remaining != 13 || research.DailyLimit != 30 ||
		len(research.Branches) != 3 || research.Branches["attack"] != (legionResearchBranch{Level: 2, Extra: 7}) {
		t.Fatalf("personal donation or shared branches missing: %+v", research)
	}
	if boss == nil || !boss.Open || boss.AttemptsUsed != 1 || boss.RemainingAttempts != 1 || boss.AttemptsLimit != 2 ||
		boss.Damage != 9007199254740993 || boss.MaxHP != 9007199254740993 || boss.RemainingHP != 0 ||
		!boss.ParticipationClaimed || boss.ParticipationClaimable || boss.ClearClaimed || !boss.ClearClaimable {
		t.Fatalf("boss state did not restore: %+v", boss)
	}
	var deputy clanView
	f.request(t, f.deputy, command, http.StatusOK, 0, &deputy)
	if deputy.Daily.CheckIn.Signed || deputy.Daily.CheckIn.Chests[0].Claimable || deputy.Daily.Research.Donated != 0 ||
		deputy.Daily.Boss.AttemptsUsed != 0 || deputy.Daily.Boss.Damage != 0 || deputy.Daily.Boss.ClearClaimable {
		t.Fatalf("personal state leaked from another member: %+v", deputy.Daily)
	}

	f.now = time.Date(2026, 12, 4, 15, 59, 59, 0, time.UTC)
	var before, after clanView
	f.request(t, f.member, command, http.StatusOK, 0, &before)
	f.now = f.now.Add(time.Second)
	f.request(t, f.member, command, http.StatusOK, 0, &after)
	if before.Daily.Day != day || before.Daily.Boss.Open || before.Daily.Boss.AttemptsUsed != 1 || after.Daily.Day != 20261205 ||
		after.Daily.CheckIn.Signed || after.Daily.CheckIn.Progress != 0 || after.Daily.CheckIn.Chests[0].Claimed ||
		after.Daily.Research.Donated != 0 || after.Daily.Research.Remaining != 30 || after.Daily.Research.Branches["attack"].Level != 2 ||
		after.Daily.Boss.AttemptsUsed != 0 || after.Daily.Boss.RemainingAttempts != 2 || after.Daily.Boss.Damage != 0 ||
		after.Daily.Boss.ParticipationClaimed || after.Daily.Boss.ClearClaimable {
		t.Fatalf("Shanghai midnight did not reset only daily state: before=%+v after=%+v", before.Daily, after.Daily)
	}
}

func TestLegionStatusShowsPendingApplicationAndSameDayChestsAfterLeaving(t *testing.T) {
	f := newLegionReadFixture(t)
	const command = `{"action":"status"}`
	const day = 20261204
	f.put(t, f.outsider.RoleID, "member", legionRole{Application: f.legion.ID})
	var status struct {
		LegionID int64           `json:"legion_id"`
		Self     legionSelfView  `json:"self"`
		Daily    legionDailyView `json:"daily"`
	}
	wire := f.request(t, f.outsider, command, http.StatusOK, 0, &status)
	if status.LegionID != 0 || status.Self.ApplicationLegionID != f.legion.ID || status.Self.Office != 0 || status.Daily.CheckIn != nil ||
		!strings.Contains(wire, `"legion_id":0`) || !strings.Contains(wire, `"application_legion_id":"9007199254740993"`) {
		t.Fatalf("pending application status %s", wire)
	}

	meta := legionRole{CheckDay: day, CheckLegion: f.legion.ID, JoinAfter: f.now.Add(3 * time.Hour).Unix()}
	f.put(t, f.outsider.RoleID, "member", meta)
	f.put(t, f.legion.ID, dayKey("checkin", day), checkInDay{Progress: 20, Attended: map[int64]checkInRecord{
		f.outsider.RoleID: {Role: f.outsider},
	}})
	status.Self = legionSelfView{}
	f.request(t, f.outsider, command, http.StatusOK, 0, &status)
	if status.Self.ApplicationLegionID != 0 || status.Self.JoinAfter != meta.JoinAfter || status.Daily.CheckIn == nil ||
		status.Daily.CheckIn.LegionID != f.legion.ID || !status.Daily.CheckIn.Signed || !status.Daily.CheckIn.Chests[0].Claimable ||
		status.Daily.Research != nil || status.Daily.Boss != nil {
		t.Fatalf("same-day former member state missing: %+v", status)
	}
}

func TestLegionApplicationsRequireOfficerAndPageByDecimalRoleID(t *testing.T) {
	f := newLegionReadFixture(t)
	const first = 9007199254740980
	for i := range applicationPageSize + 1 {
		f.repo.applications[f.legion.ID] = append(f.repo.applications[f.legion.ID], LegionApplication{
			ServerID: f.legion.ServerID, OriginServerID: f.legion.ServerID, RoleID: first + int64(i), Nickname: "申请者", Level: 25,
		})
	}
	const command = `{"action":"applications"}`
	f.request(t, model.Role{}, command, http.StatusUnauthorized, 40185, nil)
	f.request(t, f.outsider, command, http.StatusForbidden, 40385, nil)
	f.request(t, f.member, command, http.StatusForbidden, 40385, nil)
	f.request(t, f.leader, `{"action":"applications","legion_id":"888"}`, http.StatusBadRequest, 40085, nil)
	if f.repo.reads != 0 {
		t.Fatal("an unauthorized request reached the application repository")
	}
	var page applicationPage
	wire := f.request(t, f.leader, command, http.StatusOK, 0, &page)
	if len(page.Applications) != applicationPageSize || page.Applications[0].RoleID != first || page.NextAfterID != first+49 ||
		!strings.Contains(wire, `"role_id":"9007199254740980"`) || !strings.Contains(wire, `"next_after_id":"9007199254741029"`) {
		t.Fatalf("first application page %s", wire)
	}
	page = applicationPage{}
	f.request(t, f.deputy, `{"action":"applications","target_role_id":"9007199254741029"}`, http.StatusOK, 0, &page)
	if len(page.Applications) != 1 || page.Applications[0].RoleID != first+50 || page.NextAfterID != 0 {
		t.Fatalf("deputy application's next page: %+v", page)
	}
	wire = f.request(t, f.deputy, `{"action":"applications","target_role_id":"9007199254741030"}`, http.StatusOK, 0, nil)
	if wire != `{"applications":[]}` {
		t.Fatalf("empty application page did not return an array: %s", wire)
	}
}
