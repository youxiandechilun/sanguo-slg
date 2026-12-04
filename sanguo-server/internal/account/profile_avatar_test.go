package account

import (
	"context"
	"errors"
	"slices"
	"testing"

	"sanguo-server/internal/model"
)

func (m *accountMemory) SetAvatar(ctx context.Context, role model.Role, avatar string) error {
	data, done := m.read(ctx)
	defer done()
	row, ok := data.roles[role.RoleID]
	if !ok || row.state.Role != role {
		return ErrNotFound
	}
	row.state.Avatar = avatar
	data.roles[role.RoleID] = row
	return nil
}

func TestAvatarChoicesRequireOwnedConfiguredGenerals(t *testing.T) {
	service, memory, _, role := fixture(t)
	ctx := context.Background()
	service.WithAvatarProfile(memory, func(_ context.Context, owner model.Role) ([]int, error) {
		if owner == role {
			return []int{6201, 3401, 3401}, nil
		}
		return nil, nil
	})
	expected := []AvatarOption{{ID: "officer"}, {ID: "general_3401", GeneralID: 3401}, {ID: "general_6201", GeneralID: 6201}}
	for _, sample := range []struct {
		stored, selected string
	}{
		{"officer", "officer"},
		{"3401", "general_3401"},
		{"general_6201", "general_6201"},
		{"general_6101", "officer"},
		{"legacy_portrait_name", "officer"},
	} {
		if err := memory.SetAvatar(ctx, role, sample.stored); err != nil {
			t.Fatal(err)
		}
		list, err := service.AvatarChoices(ctx, role)
		if err != nil || list.Avatar != sample.selected || !slices.Equal(list.Options, expected) {
			t.Fatalf("stored avatar %q selected list=%+v error=%v; want %q %v", sample.stored, list, err, sample.selected, expected)
		}
	}
	other, err := service.CreateRole(ctx, "other-avatar-role", 1001, "另一角色", "other-avatar-create")
	if err != nil {
		t.Fatal(err)
	}
	list, err := service.AvatarChoices(ctx, other.Role)
	if err != nil || list.Avatar != "officer" || !slices.Equal(list.Options, expected[:1]) {
		t.Fatalf("other role sees avatar choices %+v error=%v", list, err)
	}
}

func TestSetAvatarUsesOwnershipAndProfileReceipt(t *testing.T) {
	service, memory, _, role := fixture(t)
	ctx := context.Background()
	service.WithAvatarProfile(memory, func(_ context.Context, owner model.Role) ([]int, error) {
		if owner == role {
			return []int{3401}, nil
		}
		return nil, nil
	})
	if _, err := service.SetAvatar(ctx, role, "path", "https://example.com/avatar.png"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("external avatar asset: %v", err)
	}
	if _, err := service.SetAvatar(ctx, role, "missing", "general_6401"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unowned general avatar: %v", err)
	}
	result, err := service.SetAvatar(ctx, role, "select", "3401")
	if err != nil || result.Avatar != "general_3401" || result.Role != role {
		t.Fatalf("avatar selection=%+v error=%v", result, err)
	}
	if _, err := service.ClaimMeal(ctx, role, "select", 1); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("profile receipt is not shared with other account commands: %v", err)
	}
	if _, err := service.SetAvatar(ctx, role, "select", "officer"); !errors.Is(err, ErrRequestConflict) {
		t.Fatalf("changed avatar with same request ID: %v", err)
	}
	if _, err := service.SetAvatar(ctx, role, "default", "officer"); err != nil {
		t.Fatal(err)
	}
	replay, err := service.SetAvatar(ctx, role, "select", "3401")
	if err != nil || replay != result {
		t.Fatalf("original avatar receipt=%+v error=%v", replay, err)
	}
	status, err := service.Status(ctx, role)
	if err != nil || status.Avatar != "officer" {
		t.Fatalf("replayed avatar mutated current state: %q error=%v", status.Avatar, err)
	}
}
