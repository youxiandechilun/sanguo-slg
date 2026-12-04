package liveops

import (
	"context"
	"database/sql"
	"errors"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *ChatMySQLRepo) relation(ctx context.Context, server int64, pair chatPair) (chatRelation, error) {
	out := chatRelation{Pair: pair}
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id,friends,requester,block_flags FROM game_chat_relations
		WHERE server_id=? AND role_low=? AND role_high=?`, server, pair.Low, pair.High).Scan(&out.ID, &out.Friend, &out.Requester, &out.Blocks)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	return out, err
}

func (r *ChatMySQLRepo) AcceptedFriend(ctx context.Context, role model.Role, other int64) (bool, error) {
	relation, err := r.relation(ctx, role.ServerID, makeChatPair(role.RoleID, other))
	return relation.Friend && relation.Blocks == 0, err
}

func (r *ChatMySQLRepo) saveRelation(ctx context.Context, server int64, value chatRelation) error {
	if value.ID == 0 {
		id, err := r.ids.Next()
		if err != nil {
			return err
		}
		_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_chat_relations(id,server_id,role_low,role_high,friends,requester,block_flags)
			VALUES(?,?,?,?,?,?,?)`, id, server, value.Pair.Low, value.Pair.High, value.Friend, value.Requester, value.Blocks)
		return err
	}
	if !value.Friend && value.Requester == 0 && value.Blocks == 0 {
		_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `DELETE FROM game_chat_relations WHERE server_id=? AND id=?`, server, value.ID)
		return err
	}
	_, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE game_chat_relations SET friends=?,requester=?,block_flags=? WHERE server_id=? AND id=?`, value.Friend, value.Requester, value.Blocks, server, value.ID)
	return err
}

func (r *ChatMySQLRepo) contacts(ctx context.Context, role model.Role, limit int) ([]ChatContact, error) {
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, `SELECT role_low,role_high,friends,requester,block_flags FROM game_chat_relations
		WHERE server_id=? AND (role_low=? OR role_high=?)
		AND (friends=1 OR requester>0 OR (role_low=? AND (block_flags&1)>0) OR (role_high=? AND (block_flags&2)>0)) ORDER BY id DESC LIMIT ?`,
		role.ServerID, role.RoleID, role.RoleID, role.RoleID, role.RoleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]ChatContact, 0, min(16, limit))
	for rows.Next() {
		var value chatRelation
		if err := rows.Scan(&value.Pair.Low, &value.Pair.High, &value.Friend, &value.Requester, &value.Blocks); err != nil {
			return nil, err
		}
		list = append(list, value.contact(role.RoleID))
	}
	return list, rows.Err()
}

func (r *ChatMySQLRepo) relationCounts(ctx context.Context, role model.Role) (friends, blocks int, err error) {
	err = dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COALESCE(SUM(friends),0),COALESCE(SUM((role_low=? AND (block_flags&1)>0) OR (role_high=? AND (block_flags&2)>0)),0)
		FROM game_chat_relations WHERE server_id=? AND (role_low=? OR role_high=?)`, role.RoleID, role.RoleID, role.ServerID, role.RoleID, role.RoleID).Scan(&friends, &blocks)
	return friends, blocks, err
}

func (r *ChatMySQLRepo) PendingFriendCount(ctx context.Context, role model.Role) (int, error) {
	var count int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COUNT(*) FROM game_chat_relations
		WHERE server_id=? AND friends=0 AND block_flags=0 AND requester>0
		AND ((role_low=? AND requester=role_high) OR (role_high=? AND requester=role_low))`, role.ServerID, role.RoleID, role.RoleID).Scan(&count)
	return count, err
}

func (r *ChatMySQLRepo) spendInvite(ctx context.Context, role model.Role, day, cap int) error {
	var used int
	tx := dbtx.Queryer(ctx, r.db)
	err := tx.QueryRowContext(ctx, `SELECT attempts FROM game_chat_invites WHERE origin_server_id=? AND role_id=? AND day_key=?`, role.OriginServerID, role.RoleID, day).Scan(&used)
	if errors.Is(err, sql.ErrNoRows) {
		id, err := r.ids.Next()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO game_chat_invites(id,server_id,origin_server_id,role_id,day_key,attempts)VALUES(?,?,?,?,?,1)`, id, role.ServerID, role.OriginServerID, role.RoleID, day)
		return err
	}
	if err != nil {
		return err
	}
	if used >= cap {
		return ErrChatLimited
	}
	_, err = tx.ExecContext(ctx, `UPDATE game_chat_invites SET attempts=attempts+1 WHERE origin_server_id=? AND role_id=? AND day_key=?`, role.OriginServerID, role.RoleID, day)
	return err
}
