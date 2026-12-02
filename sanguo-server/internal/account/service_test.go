package account

import (
	"context"
	"errors"
	"math"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"sanguo-server/internal/inventory"
)

func TestCreateRetriesAndSelectMergedOrigin(t *testing.T) {
	s, memory, now, originRole := fixture(t)
	ctx := context.Background()
	memory.servers[1002] = Server{ID: 1002, Status: ServerRecommended, OpenedAt: now.Add(-time.Hour)}
	for asset, want := range map[string]int64{"stamina": 120, "copper": 15000, "expbook": 6000} {
		got, err := memory.Balance(ctx, originRole, asset)
		if err != nil || got != want {
			t.Fatalf("%s balance = %d, %v; want %d", asset, got, err, want)
		}
	}
	retry, err := s.CreateRole(ctx, "fixture-account", 1001, " 测试账号 ", "create")
	if err != nil || retry.Role != originRole {
		t.Fatalf("retry = %+v %v", retry, err)
	}
	if got, _ := memory.Balance(ctx, originRole, "stamina"); got != 120 {
		t.Fatalf("creation granted twice: %d", got)
	}
	if _, err := s.CreateRole(ctx, "other-account", 1001, "测试账号", "another"); !errors.Is(err, ErrRoleConflict) {
		t.Fatalf("duplicate name error = %v", err)
	}
	if _, err := s.SelectRole(ctx, "other-account", 1001); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-account selection = %v", err)
	}
	otherOrigin, err := s.CreateRole(ctx, "fixture-account", 1002, "二号账号", "other-origin")
	if err != nil {
		t.Fatal(err)
	}
	mem, unlock := memory.read(ctx)
	old := mem.roles[originRole.RoleID]
	old.state.ServerID = 1002
	mem.roles[originRole.RoleID] = old
	unlock()
	memory.servers[1001] = Server{ID: 1001, Status: ServerMerged, TargetID: 1002, OpenedAt: now.Add(-time.Hour)}
	if _, err := s.CreateRole(ctx, "new-account", 1001, "新的账号", "merged-create"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("creation on merged origin error = %v", err)
	}
	first, err := s.SelectRole(ctx, "fixture-account", 1001)
	if err != nil || first.Role.RoleID != originRole.RoleID || first.Role.ServerID != 1002 || first.Role.OriginServerID != 1001 {
		t.Fatalf("merged routing = %+v %v", first, err)
	}
	second, err := s.SelectRole(ctx, "fixture-account", 1002)
	if err != nil || second.Role != otherOrigin {
		t.Fatalf("second origin selection = %+v %v", second, err)
	}
	if _, err := s.Authenticate(ctx, first.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("replaced token error = %v", err)
	}
	if role, err := s.Authenticate(ctx, second.Token); err != nil || role != otherOrigin.Role {
		t.Fatalf("latest token role = %+v %v", role, err)
	}
	*now = second.ExpiresAt
	if _, err := s.Authenticate(ctx, second.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestStaminaMealConcurrencyAndIdempotency(t *testing.T) {
	s, memory, now, role := fixture(t)
	ctx := context.Background()
	first, err := s.ClaimMeal(ctx, role, "lunch", 1)
	if err != nil || first.Stamina != 180 {
		t.Fatalf("first claim = %+v %v", first, err)
	}
	replayed, err := s.ClaimMeal(ctx, role, "lunch", 1)
	if err != nil || replayed != first {
		t.Fatalf("replayed claim = %+v %v", replayed, err)
	}
	if _, err := s.ClaimMeal(ctx, role, "lunch", 2); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("reused request error = %v", err)
	}

	*now = now.Add(6 * time.Hour) // Dinner window.
	var successful atomic.Int32
	var group sync.WaitGroup
	for i := range 24 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := s.ClaimMeal(ctx, role, "dinner/"+strconv.Itoa(i), 2)
			if err == nil {
				successful.Add(1)
			} else if !errors.Is(err, ErrUnavailable) {
				t.Errorf("concurrent claim error = %v", err)
			}
		}()
	}
	group.Wait()
	balance, err := memory.Balance(ctx, role, inventory.Stamina)
	if err != nil || successful.Load() != 1 || balance != 240 {
		t.Fatalf("successful=%d, stamina=%d, err=%v", successful.Load(), balance, err)
	}
}

func TestStaminaPurchasesAndNaturalRecovery(t *testing.T) {
	s, memory, now, role := fixture(t)
	ctx := context.Background()
	if _, err := s.BuyStamina(ctx, role, "buy1"); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("zero-balance purchase error = %v", err)
	}
	if err := memory.Apply(ctx, role, "test-funded", []inventory.Delta{{Asset: inventory.Gold, Amount: 540}}); err != nil {
		t.Fatal(err)
	}
	for _, request := range []string{"buy1", "buy2"} {
		if _, err := s.BuyStamina(ctx, role, request); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.BuyStamina(ctx, role, "buy3"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("VIP0 purchase limit error = %v", err)
	}
	if result, err := s.UpdateVIP(ctx, role, "paid", 18); err != nil || result.Stamina != 360 {
		t.Fatalf("VIP update = %+v %v", result, err)
	}
	if result, err := s.BuyStamina(ctx, role, "buy3"); err != nil || result.Stamina != 480 {
		t.Fatalf("tier purchase = %+v %v", result, err)
	}
	gold, err := memory.Balance(ctx, role, inventory.Gold)
	if err != nil || gold != 360 {
		t.Fatalf("remaining gold = %d %v", gold, err)
	}
	result, err := s.SettlePVE(ctx, role, "sweep", PVESettlement{Mode: MainRepeat, StaminaSpent: 372})
	if err != nil || result.Stamina != 108 || result.Experience != 3720 {
		t.Fatalf("sweep = %+v %v", result, err)
	}
	*now = now.Add(11*time.Minute + 59*time.Second)
	status, err := s.Status(ctx, role)
	if err != nil || status.Stamina != 109 || status.NextStamina == nil || !status.NextStamina.Equal(now.Add(time.Second)) {
		t.Fatalf("preserved fractional recovery interval = %+v %v", status, err)
	}
	*now = now.Add(time.Second)
	status, err = s.Status(ctx, role)
	if err != nil || status.Stamina != 110 {
		t.Fatalf("second recovered point = %d %v", status.Stamina, err)
	}
	*now = now.Add(48 * time.Hour)
	status, err = s.Status(ctx, role)
	if err != nil || status.Stamina != status.StaminaCap || status.NextStamina != nil || status.StaminaBuys != 0 {
		t.Fatalf("cap or daily reset failed = %+v %v", status, err)
	}
}

func TestTutorialProgressIsAuthoritative(t *testing.T) {
	s, _, _, role := fixture(t)
	ctx := context.Background()
	checkStep := func(want string, available bool) {
		t.Helper()
		status, err := s.Status(ctx, role)
		if err != nil || status.Tutorial != (Tutorial{Step: want, Available: available}) {
			t.Fatalf("tutorial = %+v %v; want %s %t", status.Tutorial, err, want, available)
		}
	}
	checkStep("trial", true)
	if err := s.CheckRecruitTutorial(ctx, role, "free_first_single"); !errors.Is(err, ErrTutorial) {
		t.Fatalf("pre-trial recruit = %v", err)
	}
	if _, err := s.CompleteTutorialTrial(ctx, role, "skip"); err != nil {
		t.Fatal(err)
	}
	checkStep("first_draw", true)
	if err := s.CheckRecruitTutorial(ctx, role, "free_first_single"); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteRecruitTutorial(ctx, role, "free_first_single"); err != nil {
		t.Fatal(err)
	}
	checkStep("deploy", true)
	if err := s.CheckRecruitTutorial(ctx, role, "first_guided_ten"); !errors.Is(err, ErrTutorial) {
		t.Fatalf("pre-clear ten draw = %v", err)
	}
	for stage := 1; stage <= 15; stage++ {
		if stage == 4 {
			checkStep("ten_draw", true)
			if err := s.CompleteRecruitTutorial(ctx, role, "first_guided_ten"); err != nil {
				t.Fatal(err)
			}
			checkStep("terrain", false)
		}
		if stage == 8 {
			checkStep("terrain", true)
			if _, err := s.RecordTutorialTerrain(ctx, role, "terrain", stage); err != nil {
				t.Fatal(err)
			}
			checkStep("home", true)
		}
		result, err := s.SettlePVE(ctx, role, "stage-"+strconv.Itoa(stage), PVESettlement{Mode: MainFirst, MainStage: stage, Experience: 145})
		if err != nil || result.MainClears != stage || result.Stamina != 120 {
			t.Fatalf("first clear %d = %+v %v", stage, result, err)
		}
	}
	checkStep("city", false)
	milestone, err := s.SettlePVE(ctx, role, "account-xp", PVESettlement{Mode: Passive, Experience: math.MaxInt64})
	if err != nil || milestone.Level != 200 {
		t.Fatalf("max account level = %+v %v", milestone, err)
	}
	checkStep("city", true)
	if _, err := s.RecordTutorialCity(ctx, role, "first-city"); err != nil {
		t.Fatal(err)
	}
	checkStep("", false)
}
