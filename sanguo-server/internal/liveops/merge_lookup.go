package liveops

import (
	"context"
	"sanguo-server/internal/account"
	"sanguo-server/internal/pkg/dbtx"
)

func (s *MergeService) ArchivedRoleCards(ctx context.Context, accountID string) ([]account.RoleCard, error) {
	if accountID == "" {
		return nil, ErrMergeInvalid
	}
	rows, err := dbtx.Queryer(ctx, s.db).QueryContext(ctx, `SELECT server_id,origin_server_id,player_id,nickname,avatar,level
		FROM merge_cold_players WHERE account_id=? ORDER BY origin_server_id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []account.RoleCard
	for rows.Next() {
		role := account.RoleCard{Archived: true}
		if err := rows.Scan(&role.ServerID, &role.OriginServerID, &role.RoleID, &role.Nickname, &role.Avatar, &role.Level); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}
