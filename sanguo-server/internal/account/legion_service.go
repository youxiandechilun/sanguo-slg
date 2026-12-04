package account

import (
	"context"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type legionWriter interface {
	SetLegion(context.Context, model.Role, int64, int64) error
}

func (s *Service) WithLegionRankProjection(changed func(context.Context, model.Role, int64, int64) error) *Service {
	s.legionRank = changed
	return s
}

// SetLegion is used by the legion domain inside its membership transaction.
func (s *Service) SetLegion(ctx context.Context, role model.Role, previousID, nextID int64) error {
	if previousID < 0 || nextID < 0 || previousID == nextID || role.RoleID <= 0 || role.ServerID <= 0 || role.OriginServerID <= 0 {
		return ErrInvalid
	}
	writer, ok := s.repo.(legionWriter)
	if !ok {
		return ErrUnavailable
	}
	if s.legionRank == nil {
		return writer.SetLegion(ctx, role, previousID, nextID)
	}
	return s.repo.Within(ctx, func(tx context.Context) error {
		if err := writer.SetLegion(tx, role, previousID, nextID); err != nil {
			return err
		}
		return s.legionRank(tx, role, previousID, nextID)
	})
}

func (r *MySQLRepo) SetLegion(ctx context.Context, role model.Role, previousID, nextID int64) error {
	result, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE players SET legion_id=?
		WHERE player_id=? AND server_id=? AND origin_server_id=? AND legion_id=?`,
		nextID, role.RoleID, role.ServerID, role.OriginServerID, previousID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrRoleConflict
	}
	return nil
}
