package account

import (
	"context"
	"errors"

	"github.com/go-sql-driver/mysql"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *MySQLRepo) SetNickname(ctx context.Context, role model.Role, nickname, key string) error {
	update, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE players SET nickname=?, nickname_key=?
		WHERE player_id=? AND server_id=? AND origin_server_id=?`, nickname, key, role.RoleID, role.ServerID, role.OriginServerID)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrRoleConflict
	}
	if err != nil {
		return err
	}
	n, err := update.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotFound
	}
	return nil
}
