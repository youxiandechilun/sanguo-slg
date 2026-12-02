package liveops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/dbtx"
)

func (r *ChatMySQLRepo) queue(ctx context.Context, item chatDelivery) error {
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = dbtx.Queryer(ctx, r.db).ExecContext(ctx, `INSERT INTO game_chat_outbox(id,server_id,payload) VALUES(?,?,?)`, item.ID, item.Server, data)
	return err
}

type pendingChat struct {
	id, server int64
	payload    []byte
}

func (r *ChatMySQLRepo) pending(ctx context.Context, limit int) ([]pendingChat, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,server_id,payload FROM game_chat_outbox WHERE published=FALSE ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pendingChat
	for rows.Next() {
		var item pendingChat
		if err := rows.Scan(&item.id, &item.server, &item.payload); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *ChatMySQLRepo) published(ctx context.Context, ids []any) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `UPDATE game_chat_outbox SET published=TRUE WHERE id IN (?`+strings.Repeat(",?", len(ids)-1)+")", ids...)
	return err
}

type ChatDispatcher struct {
	repo  *ChatMySQLRepo
	redis *redis.Client
	hub   *chatHub
	wake  chan struct{}
}

func NewChatDispatcher(repo *ChatMySQLRepo, client *redis.Client, queue int) *ChatDispatcher {
	return &ChatDispatcher{repo: repo, redis: client, hub: newChatHub(queue), wake: make(chan struct{}, 1)}
}

func (d *ChatDispatcher) Wake() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *ChatDispatcher) Close() { d.hub.close() }

func (d *ChatDispatcher) Run(ctx context.Context) error {
	defer d.Close()
	for ctx.Err() == nil {
		err := d.listen(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			d.logError(ctx, err)
		}
		retry := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			retry.Stop()
			return nil
		case <-retry.C:
		}
	}
	return nil
}

func (d *ChatDispatcher) listen(ctx context.Context) error {
	sub := d.redis.PSubscribe(ctx, "sg:*:game:chat")
	defer sub.Close()
	if _, err := sub.Receive(ctx); err != nil {
		return err
	}
	incoming := sub.Channel(redis.WithChannelSize(128))
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	d.Wake()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, live := <-incoming:
			if !live {
				return fmt.Errorf("chat Redis subscription closed")
			}
			var item chatDelivery
			if err := json.Unmarshal([]byte(event.Payload), &item); err == nil {
				d.hub.send(item)
			}
		case <-d.wake:
			if err := d.flush(ctx); err != nil && ctx.Err() == nil {
				d.logError(ctx, err)
			}
		case <-tick.C:
			if err := d.flush(ctx); err != nil && ctx.Err() == nil {
				d.logError(ctx, err)
			}
		}
	}
}

func (d *ChatDispatcher) flush(ctx context.Context) error {
	const batch = 32
	items, err := d.repo.pending(ctx, batch)
	if err != nil {
		return err
	}
	var ids [batch]any
	n := 0
	var deliveryErr error
	for _, item := range items {
		key := "sg:" + strconv.FormatInt(item.server, 10) + ":game:chat"
		if err = d.redis.Publish(ctx, key, item.payload).Err(); err != nil {
			deliveryErr = err
			break
		}
		ids[n] = item.id
		n++
	}
	if err := d.repo.published(ctx, ids[:n]); err != nil {
		return err
	}
	return deliveryErr
}

func (r *ChatMySQLRepo) reserveNotice(ctx context.Context, role model.Role, event string, notice model.GameNotice, at int64, span int64) (bool, error) {
	tx := dbtx.Queryer(ctx, r.db)
	var previousID int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM game_notice_sources WHERE origin_server_id=? AND role_id=? AND event_key=?`, role.OriginServerID, role.RoleID, event).Scan(&previousID)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	reserveID, err := r.ids.Next()
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO game_notice_sources(id,server_id,origin_server_id,role_id,event_key) VALUES(?,?,?,?,?)`, reserveID, role.ServerID, role.OriginServerID, role.RoleID, event); err != nil {
		return false, err
	}
	id, err := r.ids.Next()
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO game_notice_windows(id,server_id,kind,subject,last_at) VALUES(?,?,?,?,0)
		ON DUPLICATE KEY UPDATE id=id`, id, role.ServerID, notice.Kind, notice.Subject); err != nil {
		return false, err
	}
	var previous int64
	if err := tx.QueryRowContext(ctx, `SELECT last_at FROM game_notice_windows WHERE server_id=? AND kind=? AND subject=? FOR UPDATE`, role.ServerID, notice.Kind, notice.Subject).Scan(&previous); err != nil {
		return false, err
	}
	if at-previous < span {
		return false, nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE game_notice_windows SET last_at=? WHERE server_id=? AND kind=? AND subject=?`, at, role.ServerID, notice.Kind, notice.Subject)
	return err == nil, err
}
