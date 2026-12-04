-- Report history indexes settled battle receipts without rewriting their payloads.
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE arena_receipts
    ADD COLUMN played_at DATETIME(6) NULL DEFAULT NULL,
    ADD COLUMN has_report TINYINT UNSIGNED GENERATED ALWAYS AS (
        CASE WHEN JSON_TYPE(JSON_EXTRACT(result_json, '$.replay')) = 'OBJECT'
            AND JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) IN ('-1', '0', '1')
            AND JSON_TYPE(JSON_EXTRACT(result_json, '$.replay.events')) = 'ARRAY'
            AND JSON_TYPE(JSON_EXTRACT(result_json, '$.replay.final_units')) = 'ARRAY'
            AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.stale')), 'false') = 'false'
            THEN 1 ELSE 0 END
    ) VIRTUAL,
    ADD COLUMN report_is_practice TINYINT UNSIGNED GENERATED ALWAYS AS (
        CASE WHEN JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.practice')) = 'true' THEN 1 ELSE 0 END
    ) VIRTUAL,
    ADD COLUMN report_winner_side TINYINT GENERATED ALWAYS AS (
        CASE WHEN has_report = 1
            THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) AS SIGNED)
            ELSE NULL END
    ) VIRTUAL;

ALTER TABLE sheji_receipts
    ADD COLUMN played_at DATETIME(6) NULL DEFAULT NULL,
    ADD COLUMN has_report TINYINT UNSIGNED GENERATED ALWAYS AS (
        CASE WHEN JSON_TYPE(JSON_EXTRACT(result_json, '$.replay')) = 'OBJECT'
            AND JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) IN ('-1', '0', '1')
            AND JSON_TYPE(JSON_EXTRACT(result_json, '$.replay.events')) = 'ARRAY'
            AND JSON_TYPE(JSON_EXTRACT(result_json, '$.replay.final_units')) = 'ARRAY'
            AND JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.outcome')) IN ('win', 'loss', 'timeout')
            THEN 1 ELSE 0 END
    ) VIRTUAL,
    ADD COLUMN report_winner_side TINYINT GENERATED ALWAYS AS (
        CASE WHEN has_report = 1
            THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) AS SIGNED)
            ELSE NULL END
    ) VIRTUAL;

-- Old receipts lack a timestamp. Use the 2025-01-01 UTC Snowflake epoch and
-- 22 worker/sequence bits only when the worker's persisted reservation covers
-- the timestamp. Leave unverified receipts accessible by their request IDs.
UPDATE arena_receipts r
JOIN game_snowflake_nodes n ON n.node_id = ((r.id >> 12) & 1023)
SET r.played_at = TIMESTAMPADD(MICROSECOND, (r.id >> 22) * 1000, TIMESTAMP '2025-01-01 00:00:00')
WHERE r.has_report = 1 AND r.id > 0 AND (r.id >> 22) BETWEEN 1 AND n.last_millisecond
    AND (r.id >> 22) <= TIMESTAMPDIFF(MICROSECOND, TIMESTAMP '2025-01-01 00:00:00',
        UTC_TIMESTAMP(6) + INTERVAL 2 MINUTE) DIV 1000;

UPDATE sheji_receipts r
JOIN game_snowflake_nodes n ON n.node_id = ((r.id >> 12) & 1023)
SET r.played_at = TIMESTAMPADD(MICROSECOND, (r.id >> 22) * 1000, TIMESTAMP '2025-01-01 00:00:00')
WHERE r.has_report = 1 AND r.id > 0 AND (r.id >> 22) BETWEEN 1 AND n.last_millisecond
    AND (r.id >> 22) <= TIMESTAMPDIFF(MICROSECOND, TIMESTAMP '2025-01-01 00:00:00',
        UTC_TIMESTAMP(6) + INTERVAL 2 MINUTE) DIV 1000;

ALTER TABLE arena_receipts
    MODIFY COLUMN played_at DATETIME(6) NULL DEFAULT CURRENT_TIMESTAMP(6),
    ADD KEY idx_arena_recent_reports
        (origin_server_id, role_id, has_report, played_at, id, report_is_practice, report_winner_side);

ALTER TABLE sheji_receipts
    MODIFY COLUMN played_at DATETIME(6) NULL DEFAULT CURRENT_TIMESTAMP(6),
    ADD KEY idx_sheji_recent_reports
        (origin_server_id, role_id, has_report, played_at, id, report_winner_side);
