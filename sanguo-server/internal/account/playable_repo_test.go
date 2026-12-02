package account

import (
	"context"
	"errors"
	"testing"
)

func TestPlayableRolesRejectsInvalidRange(t *testing.T) {
	repo := &MySQLRepo{}
	for _, tc := range []struct {
		server, after int64
		level, limit  int
	}{
		{0, 0, 40, 100},
		{1001, -1, 40, 100},
		{1001, 0, 0, 100},
		{1001, 0, 40, 0},
		{1001, 0, 40, maxPlayableRolePage + 1},
	} {
		if _, err := repo.PlayableRoles(context.Background(), tc.server, tc.level, tc.after, tc.limit); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid role cursor %v returned %v", tc, err)
		}
	}
}
