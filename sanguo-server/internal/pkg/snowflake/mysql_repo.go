package snowflake

import (
	"context"
	"database/sql"
	"errors"

	"sanguo-server/internal/pkg/dbtx"
)

type MySQLRepo struct {
	db       *sql.DB
	serverID int64
}

// Use a dedicated small DB pool, since callers can ask for IDs inside a transaction.
func NewMySQLRepo(db *sql.DB, serverID int64) *MySQLRepo {
	return &MySQLRepo{db: db, serverID: serverID}
}

func (r *MySQLRepo) Reserve(ctx context.Context, node uint16, minimum int64) (first, last int64, err error) {
	err = dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		tx := dbtx.Queryer(ctx, r.db)
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_snowflake_nodes (node_id, server_id, last_millisecond)
			VALUES (?, ?, 0) ON DUPLICATE KEY UPDATE node_id = node_id`, node, r.serverID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRowContext(ctx, `SELECT last_millisecond FROM game_snowflake_nodes WHERE node_id = ? FOR UPDATE`, node).Scan(&used); err != nil {
			return err
		}
		first = max(minimum, used+1)
		if first > millisecondLimit {
			return errors.New("snowflake timestamp exhausted")
		}
		last = min(millisecondLimit, first+reservationWindow-1)
		_, err := tx.ExecContext(ctx, `UPDATE game_snowflake_nodes SET server_id = ?, last_millisecond = ? WHERE node_id = ?`, r.serverID, last, node)
		return err
	})
	return first, last, err
}
