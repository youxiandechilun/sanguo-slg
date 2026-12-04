package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

type ChatMySQLRepo struct {
	db  *sql.DB
	ids ChatIDs
}

func NewChatMySQLRepo(db *sql.DB, ids ChatIDs) *ChatMySQLRepo {
	return &ChatMySQLRepo{db: db, ids: ids}
}

func (r *ChatMySQLRepo) within(ctx context.Context, actor, peer model.Role, fn func(context.Context) error) error {
	return dbtx.Within(ctx, r.db, func(ctx context.Context) error {
		order := [2]model.Role{actor, peer}
		if peer.RoleID > 0 && peer.RoleID < actor.RoleID {
			order = [2]model.Role{peer, actor}
		}
		for _, role := range order {
			if role.RoleID == 0 {
				continue
			}
			var id int64
			err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT player_id FROM players
				WHERE player_id=? AND server_id=? AND origin_server_id=? FOR UPDATE`, role.RoleID, role.ServerID, role.OriginServerID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrChatNotFound
			}
			if err != nil {
				return err
			}
		}
		return fn(ctx)
	})
}

func (r *ChatMySQLRepo) receipt(ctx context.Context, role model.Role, key string, match [32]byte) (ChatResult, bool, error) {
	var mark [32]byte
	var hash, raw []byte
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT fingerprint,result_json FROM chat_action_receipts
		WHERE origin_server_id=? AND role_id=? AND request_id=?`, role.OriginServerID, role.RoleID, key).Scan(&hash, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatResult{}, false, nil
	}
	if err != nil {
		return ChatResult{}, false, err
	}
	if len(hash) != len(mark) {
		return ChatResult{}, false, ErrChatConflict
	}
	copy(mark[:], hash)
	if mark != match {
		return ChatResult{}, false, ErrChatConflict
	}
	var result ChatResult
	err = json.Unmarshal(raw, &result)
	return result, err == nil, err
}

func (r *ChatMySQLRepo) saveReceipt(ctx context.Context, role model.Role, key string, hash [32]byte, result ChatResult) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO chat_action_receipts(id,server_id,origin_server_id,role_id,request_id,fingerprint,result_json)
		VALUES(?,?,?,?,?,?,?)`, id, role.ServerID, role.OriginServerID, role.RoleID, key, hash[:], data)
	return err
}

func (r *ChatMySQLRepo) storeMessage(ctx context.Context, record chatStored) error {
	m := record.Message
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_chat_messages
		(id,server_id,origin_server_id,role_id,peer_role_id,legion_id,channel,message_state,at_second,text_hash,stranger,body_json)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, m.ID, record.Server, record.Origin, m.SenderID, m.PeerID, record.Legion, m.Channel, record.Visibility, m.At.Unix(), record.NormalText[:], record.Stranger, body)
	return err
}

func (r *ChatMySQLRepo) history(ctx context.Context, role model.Role, channel string, peer, legion, before int64, limit int) ([]ChatMessage, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	query := `SELECT body_json FROM game_chat_messages WHERE server_id=? AND channel=? AND id<?
		AND (message_state=0 OR (role_id=? AND message_state=1))`
	var args []any
	args = append(args, role.ServerID, channel, before, role.RoleID)
	switch channel {
	case chatLegion:
		query += ` AND legion_id=?`
		args = append(args, legion)
	case chatWhisper:
		query += ` AND ((role_id=? AND peer_role_id=?) OR (role_id=? AND peer_role_id=?))`
		args = append(args, role.RoleID, peer, peer, role.RoleID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := dbtx.Queryer(ctx, r.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ChatMessage, 0, limit)
	for rows.Next() {
		var raw []byte
		var message ChatMessage
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			return nil, err
		}
		result = append(result, message)
	}
	return result, rows.Err()
}

func (r *ChatMySQLRepo) lastSend(ctx context.Context, role model.Role, channel string) (int64, error) {
	var at int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT at_second FROM game_chat_messages
		WHERE origin_server_id=? AND role_id=? AND channel=? ORDER BY id DESC LIMIT 1`, role.OriginServerID, role.RoleID, channel).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return at, err
}

func (r *ChatMySQLRepo) recentStrangers(ctx context.Context, role model.Role, hash [32]byte, peer, since int64) (int, bool, error) {
	var count, seen int
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT COUNT(DISTINCT peer_role_id),COALESCE(MAX(peer_role_id=?),0)
		FROM game_chat_messages WHERE origin_server_id=? AND role_id=? AND channel='whisper' AND stranger=1 AND text_hash=? AND at_second>=?`,
		peer, role.OriginServerID, role.RoleID, hash[:], since).Scan(&count, &seen)
	return count, seen == 1, err
}

func (r *ChatMySQLRepo) mutedUntil(ctx context.Context, role model.Role) (int64, error) {
	var until int64
	err := dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT until_second FROM game_chat_mutes WHERE origin_server_id=? AND role_id=?`, role.OriginServerID, role.RoleID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return until, err
}

func (r *ChatMySQLRepo) mute(ctx context.Context, role model.Role, until int64) error {
	id, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_chat_mutes(id,server_id,origin_server_id,role_id,until_second)
		VALUES(?,?,?,?,?) AS incoming
		ON DUPLICATE KEY UPDATE until_second=GREATEST(game_chat_mutes.until_second,incoming.until_second)`,
		id, role.ServerID, role.OriginServerID, role.RoleID, until)
	return err
}

func (r *ChatMySQLRepo) openCase(ctx context.Context, role model.Role, id int64, reason string, at time.Time) error {
	caseID, err := r.ids.Next()
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_chat_reviews(id,server_id,origin_server_id,role_id,message_id,reason,created_at)
		VALUES(?,?,?,?,?,?,?)`, caseID, role.ServerID, role.OriginServerID, role.RoleID, id, reason, at.UTC())
	return err
}

func (r *ChatMySQLRepo) appeal(ctx context.Context, role model.Role, id int64, at time.Time) error {
	result, err := dbtx.Queryer(ctx, r.db).ExecContext(ctx, `UPDATE game_chat_reviews SET appealed_at=COALESCE(appealed_at,?)
		WHERE origin_server_id=? AND role_id=? AND message_id=?`, at.UTC(), role.OriginServerID, role.RoleID, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n > 0 {
		return err
	}
	var found int64
	err = dbtx.Queryer(ctx, r.db).QueryRowContext(ctx, `SELECT id FROM game_chat_reviews WHERE origin_server_id=? AND role_id=? AND message_id=?`, role.OriginServerID, role.RoleID, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrChatNotFound
	}
	return err
}
