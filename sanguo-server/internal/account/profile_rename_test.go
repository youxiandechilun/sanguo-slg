package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sanguo-server/internal/inventory"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/gamehttp"
)

func (m *accountMemory) SetNickname(ctx context.Context, role model.Role, nickname, key string) error {
	data, done := m.read(ctx)
	defer done()
	row, ok := data.roles[role.RoleID]
	if !ok || row.state.Role != role {
		return ErrNotFound
	}
	for id, other := range data.roles {
		if id != role.RoleID && other.state.ServerID == role.ServerID && other.key == key {
			return ErrRoleConflict
		}
	}
	row.key = key
	row.state.Nickname = nickname
	data.roles[role.RoleID] = row
	return nil
}

func TestRenameRoleNormalizesChargesAndReplays(t *testing.T) {
	service, memory, _, role := fixture(t)
	service.WithNicknameWriter(memory)
	ctx := context.Background()
	requireRenameState := func(name string, balance int64) {
		t.Helper()
		state, err := memory.State(ctx, role)
		cards, ledgerErr := memory.Balance(ctx, role, "rename_card")
		if err != nil || ledgerErr != nil || state.Nickname != name || cards != balance {
			t.Fatalf("nickname=%q cards=%d errors=%v/%v; want %q/%d", state.Nickname, cards, err, ledgerErr, name, balance)
		}
	}
	if _, err := service.RenameRole(ctx, role, "rename", "改名申请"); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("without rename card: %v", err)
	}
	requireRenameState("测试账号", 0)
	if _, found, err := memory.Command(ctx, role, "rename"); err != nil || found {
		t.Fatalf("failed transaction left its receipt: found=%t error=%v", found, err)
	}
	other, err := service.CreateRole(ctx, "another-account", 1001, "Ａbc", "create-other")
	if err != nil {
		t.Fatal(err)
	}
	if err := memory.Apply(ctx, role, "rename-card-grant", []inventory.Delta{{Asset: "rename_card", Amount: 2}}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RenameRole(ctx, role, "name-taken", "  aＢc "); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("normalized duplicate: %v", err)
	}
	requireRenameState("测试账号", 2)

	raw := "  改名成功  "
	result, err := service.RenameRole(ctx, role, "rename", raw)
	if err != nil || result.Role != role || result.Nickname != "改名成功" || result.Level != 1 {
		t.Fatalf("rename response=%+v error=%v", result, err)
	}
	requireRenameState("改名成功", 1)
	prior, err := service.RenameRole(ctx, role, "rename", raw)
	if err != nil || prior != result {
		t.Fatalf("replay=%+v error=%v; first=%+v", prior, err, result)
	}
	if _, err := service.RenameRole(ctx, role, "rename", "改名成功"); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("changed payload reused request id: %v", err)
	}
	if _, err := service.RenameRole(ctx, role, "unchanged", "改名成功"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unchanged display: %v", err)
	}
	if _, err := service.ClaimMeal(ctx, role, "rename", 1); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("shared account receipt allowed reuse by another operation: %v", err)
	}
	selected, err := service.SelectRole(ctx, "fixture-account", 1001)
	if err != nil || selected.Role != result {
		t.Fatalf("role selection did not recover renamed role: %+v %v", selected.Role, err)
	}
	state, err := memory.State(ctx, other.Role)
	if err != nil || state.Nickname != "Ａbc" {
		t.Fatalf("other role nickname=%q error=%v", state.Nickname, err)
	}
	requireRenameState("改名成功", 1)
}

func TestRenameRouteUsesAuthenticatedRole(t *testing.T) {
	service, memory, _, role := fixture(t)
	service.WithNicknameWriter(memory)
	ctx := context.Background()
	if err := memory.Apply(ctx, role, "rename-card-for-http", []inventory.Delta{{Asset: "rename_card", Amount: 1}}); err != nil {
		t.Fatal(err)
	}
	selection, err := service.SelectRole(ctx, "fixture-account", 1001)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewHandler(service).Register(mux, func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token, _ := gamehttp.Bearer(r.Header.Get("Authorization"))
			authenticated, err := service.Authenticate(r.Context(), token)
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next(w, r.WithContext(gamehttp.WithRole(r.Context(), authenticated)))
		}
	})
	call := func(token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/game/v1/account.profile.rename", strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		out := httptest.NewRecorder()
		mux.ServeHTTP(out, r)
		return out
	}
	const validBody = `{"request_id":"rename-http","nickname":"新玩家"}`
	if out := call("", validBody); out.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous code=%d", out.Code)
	}
	if out := call(selection.Token, `{"request_id":"rename-http","nickname":"新玩家","role_id":9}`); out.Code != http.StatusBadRequest {
		t.Fatalf("role override code=%d", out.Code)
	}
	out := call(selection.Token, validBody)
	var envelope struct {
		Code int      `json:"code"`
		Data RoleCard `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &envelope); err != nil || out.Code != http.StatusOK || envelope.Code != 0 ||
		envelope.Data.Role != role || envelope.Data.Nickname != "新玩家" {
		t.Fatalf("authenticated response=%d %s error=%v", out.Code, out.Body, err)
	}
}

func TestConcurrentRenameReservesOneLogicalServerName(t *testing.T) {
	service, memory, _, first := fixture(t)
	service.WithNicknameWriter(memory)
	ctx := context.Background()
	second, err := service.CreateRole(ctx, "second-rename-account", 1001, "另一玩家", "create-other")
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		role model.Role
		err  error
	}
	outcomes := make(chan outcome, 2)
	for _, role := range []model.Role{first, second.Role} {
		if err := memory.Apply(ctx, role, "rename-card-for-race", []inventory.Delta{{Asset: "rename_card", Amount: 1}}); err != nil {
			t.Fatal(err)
		}
		go func() {
			_, err := service.RenameRole(ctx, role, "same-request-on-independent-role", "争先")
			outcomes <- outcome{role: role, err: err}
		}()
	}
	var successes int
	for range 2 {
		reply := <-outcomes
		cards, err := memory.Balance(ctx, reply.role, "rename_card")
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case reply.err == nil && cards == 0:
			successes++
		case errors.Is(reply.err, ErrRoleConflict) && cards == 1:
		default:
			t.Fatalf("role=%d error=%v cards=%d", reply.role.RoleID, reply.err, cards)
		}
	}
	if successes != 1 {
		t.Fatalf("duplicate nickname race had %d successful claims", successes)
	}
}

func TestStoredAccountCommandResultReadsLegacyReceipts(t *testing.T) {
	legacy := []byte(`{"level":7,"account_exp":123,"main_clears":3,"stamina":99,"stamina_buys":1}`)
	result := MutationResult{}
	persisted := storedAccountCommandResult{MutationResult: &result}
	if err := json.Unmarshal(legacy, &persisted); err != nil || persisted.RenamedRole != nil ||
		result != (MutationResult{Level: 7, Experience: 123, MainClears: 3, Stamina: 99, StaminaBuys: 1}) {
		t.Fatalf("legacy receipt result=%+v error=%v", persisted, err)
	}
	encoded, err := json.Marshal(persisted)
	if err != nil || string(encoded) != string(legacy) {
		t.Fatalf("legacy receipt encoded %q error=%v", encoded, err)
	}
}
