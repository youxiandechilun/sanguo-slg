package operations

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sanguo-server/internal/model"
	"sanguo-server/internal/pkg/clock"
	"sanguo-server/internal/pkg/dbtx"
	"sanguo-server/internal/pkg/gamehttp"
	"sanguo-server/internal/pkg/response"
)

type WorldAnalytics struct {
	db      *sql.DB
	version string
}

func NewWorldAnalytics(db *sql.DB, configDir string) (*WorldAnalytics, error) {
	hash := sha256.New()
	for _, name := range []string{"campaign.json", "imperial_rules.json", "legion_operations.json", "sandtable_map.json", "sandtable_rules.json", "stratagems.json"} {
		data, err := os.ReadFile(filepath.Join(configDir, name))
		if err != nil {
			return nil, fmt.Errorf("read world telemetry configuration %s: %w", name, err)
		}
		_, _ = hash.Write([]byte(name))
		_, _ = hash.Write([]byte{0})
		checksum := sha256.Sum256(data)
		_, _ = hash.Write(checksum[:])
	}
	return &WorldAnalytics{db: db, version: hex.EncodeToString(hash.Sum(nil))}, nil
}

func (a *WorldAnalytics) RecordWorldFact(ctx context.Context, fact model.WorldFact) error {
	return a.RecordWorldFacts(ctx, []model.WorldFact{fact})
}

func (a *WorldAnalytics) RecordWorldFacts(ctx context.Context, facts []model.WorldFact) error {
	const insert = `INSERT INTO game_bi_world_events(logical_server_id,event_id,event_kind,origin_server_id,role_id,occurred_at,config_version,fact_json) VALUES `
	const duplicate = ` ON DUPLICATE KEY UPDATE event_id=game_bi_world_events.event_id`
	const placeholders = `(?,?,?,?,?,?,?,?)`
	for len(facts) > 0 {
		count := min(128, len(facts))
		args := make([]any, 0, count*8)
		for _, fact := range facts[:count] {
			body, err := json.Marshal(fact.Payload)
			if err != nil {
				return fmt.Errorf("encode world BI fact: %w", err)
			}
			args = append(args, fact.Role.ServerID, fact.ID, fact.Payload.WorldKind(), fact.Role.OriginServerID, fact.Role.RoleID,
				fact.At.UTC(), a.version, string(body))
		}
		query := insert + placeholders + strings.Repeat(","+placeholders, count-1) + duplicate
		if _, err := dbtx.Queryer(ctx, a.db).ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("write world BI facts: %w", err)
		}
		facts = facts[count:]
	}
	return nil
}

type worldCursor struct {
	At time.Time `json:"server_time_utc"`
	ID string    `json:"event_id"`
}

type worldQuery struct {
	ServerID int64        `json:"logical_server_id"`
	Day      string       `json:"day"`
	Kind     string       `json:"event_kind,omitempty"`
	Limit    int          `json:"limit,omitempty"`
	Before   *worldCursor `json:"before,omitempty"`
}

type worldRow struct {
	worldCursor
	ServerID int64           `json:"logical_server_id"`
	Origin   int64           `json:"origin_server_id,omitempty"`
	Kind     string          `json:"event_kind"`
	Version  string          `json:"config_version,omitempty"`
	Facts    json.RawMessage `json:"facts"`
}

type worldPage struct {
	Events []worldRow   `json:"events"`
	Next   *worldCursor `json:"next_before,omitempty"`
}

func WorldBIRoute(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in worldQuery
		if !gamehttp.Decode(w, r, &in) {
			return
		}
		day, err := time.ParseInLocation(time.DateOnly, in.Day, clock.Location())
		if err != nil || day.Year() < 2000 || in.ServerID <= 0 || in.ServerID > math.MaxInt32 || in.Limit < 0 || in.Limit > 200 || !knownWorldKind(in.Kind) {
			response.Fail(w, http.StatusBadRequest, 40098, "请输入有效逻辑区、业务日和事件类型")
			return
		}
		end := day.AddDate(0, 0, 1).UTC()
		if in.Before == nil {
			in.Before = &worldCursor{At: end}
		} else if in.Before.At.Before(day) || !in.Before.At.Before(end) || !validText(in.Before.ID, 96) || in.Before.ID == "" {
			response.Fail(w, http.StatusBadRequest, 40098, "无效的世界事件游标")
			return
		}
		if in.Limit == 0 {
			in.Limit = 100
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		page, err := readWorldBI(ctx, db, in, day.UTC(), end)
		if err != nil {
			slog.ErrorContext(ctx, "read BI world events", "err", err)
			response.Fail(w, http.StatusServiceUnavailable, 50398, "BI 数据暂不可用")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		response.OK(w, page)
	}
}

func knownWorldKind(kind string) bool {
	switch kind {
	case "", "auction_settle", "imperial_result", "merge_commit", "sandtable_register", "sandtable_tactic", "sandtable_score":
		return true
	}
	return false
}

func readWorldBI(ctx context.Context, db *sql.DB, in worldQuery, from, to time.Time) (worldPage, error) {
	const query = `WITH events AS (
	 SELECT w.logical_server_id,w.origin_server_id,w.event_kind,w.event_id,w.occurred_at,w.config_version,
	 CASE WHEN w.event_kind='sandtable_register' THEN JSON_SET(w.fact_json,'$.shard_id',NULLIF((
	 SELECT t.shard_number FROM sandtable_signups AS t WHERE t.origin_server_id=w.origin_server_id AND t.role_id=w.role_id
	 AND t.week_key=CAST(JSON_UNQUOTE(JSON_EXTRACT(w.fact_json,'$.season_id')) AS UNSIGNED)),0)) ELSE w.fact_json END AS fact_json
	 FROM game_bi_world_events AS w WHERE w.logical_server_id=? AND w.occurred_at>=? AND w.occurred_at<? AND (?='' OR w.event_kind=?)
	 UNION ALL
	 SELECT server_id,0,_ascii'merge_commit' COLLATE ascii_bin,CAST(CONCAT('merge:',id) AS BINARY),applied_at,
	 CAST(COALESCE(JSON_UNQUOTE(JSON_EXTRACT(plan_json,'$.config_version')),'') AS CHAR(96) CHARACTER SET ascii) COLLATE ascii_bin,JSON_OBJECT(
	 'batch_id',JSON_UNQUOTE(JSON_EXTRACT(plan_json,'$.request.batch_id')),
	 'source_ids',JSON_EXTRACT(plan_json,'$.request.source_ids'),'target_id',server_id,
	 'ledger_delta',CAST(CAST(JSON_UNQUOTE(JSON_EXTRACT(plan_json,'$.after.ledger_delta')) AS DECIMAL(65,0))-
	 CAST(JSON_UNQUOTE(JSON_EXTRACT(plan_json,'$.before.ledger_delta')) AS DECIMAL(65,0)) AS CHAR))
	 FROM merge_batches WHERE server_id=? AND batch_status=3 AND applied_at>=? AND applied_at<? AND (?='' OR ?='merge_commit')
	 ) SELECT logical_server_id,origin_server_id,event_kind,event_id,occurred_at,config_version,fact_json FROM events
	 WHERE occurred_at<? OR (occurred_at=? AND event_id<?) ORDER BY occurred_at DESC,event_id DESC LIMIT ?`
	cursor := in.Before.At.UTC()
	rows, err := db.QueryContext(ctx, query, in.ServerID, from, to, in.Kind, in.Kind, in.ServerID, from, to, in.Kind, in.Kind,
		cursor, cursor, in.Before.ID, in.Limit+1)
	if err != nil {
		return worldPage{}, err
	}
	defer rows.Close()
	page := worldPage{Events: make([]worldRow, 0, in.Limit)}
	for rows.Next() {
		if len(page.Events) == in.Limit {
			page.Next = &page.Events[len(page.Events)-1].worldCursor
			break
		}
		var event worldRow
		var facts []byte
		if err := rows.Scan(&event.ServerID, &event.Origin, &event.Kind, &event.ID, &event.At, &event.Version, &facts); err != nil {
			return worldPage{}, err
		}
		event.Facts = facts
		page.Events = append(page.Events, event)
	}
	return page, rows.Err()
}
