-- Keep command receipts and their original payloads for idempotent recovery.
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE pve_receipts
    ADD COLUMN has_replay TINYINT UNSIGNED GENERATED ALWAYS AS (
        CASE WHEN JSON_TYPE(JSON_EXTRACT(result_json, '$.replay')) = 'OBJECT'
            AND JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) IN ('-1', '0', '1')
            THEN 1 ELSE 0 END
    ) VIRTUAL,
    ADD COLUMN replay_winner_side TINYINT GENERATED ALWAYS AS (
        CASE WHEN has_replay = 1
            THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(result_json, '$.replay.winner_side')) AS SIGNED)
            ELSE NULL END
    ) VIRTUAL;

-- Ascending columns support a backward range scan in played-at and receipt order.
ALTER TABLE pve_receipts
    ADD KEY idx_pve_recent_reports
        (origin_server_id, role_id, has_replay, created_at, id, mode, replay_winner_side);
