package account

import (
	"context"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) SetAvatar(ctx context.Context, role model.Role, avatar string) error {
	updated, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE players SET avatar=?
		WHERE player_id=? AND server_id=? AND origin_server_id=?`, avatar, role.RoleID, role.ServerID, role.OriginServerID)
	if err != nil {
		return err
	}
	affected, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrNotFound
	}
	return nil
}
