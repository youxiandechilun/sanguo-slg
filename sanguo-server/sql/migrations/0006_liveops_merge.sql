-- Batch 5：运营、聊天与审核、活跃统计、合服水位和冷档。
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE players ADD KEY idx_players_legion_chat (server_id,legion_id,player_id);

CREATE TABLE game_role_activity_days (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 day_key INT NOT NULL,
 UNIQUE KEY uk_game_role_day (origin_server_id,role_id,day_key),
 KEY idx_game_role_activity_day (server_id,day_key,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_messages (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 peer_role_id BIGINT NOT NULL DEFAULT 0,
 legion_id BIGINT NOT NULL DEFAULT 0,
 channel VARCHAR(12) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 message_state TINYINT UNSIGNED NOT NULL DEFAULT 0,
 at_second BIGINT NOT NULL,
 text_hash BINARY(32) NOT NULL,
 stranger BOOLEAN NOT NULL DEFAULT FALSE,
 body_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 KEY idx_chat_channel (server_id,channel,id DESC),
 KEY idx_chat_legion (server_id,channel,legion_id,id DESC),
 KEY idx_chat_role_channel (origin_server_id,role_id,channel,id DESC),
 KEY idx_chat_stranger (origin_server_id,role_id,channel,text_hash,stranger,at_second,peer_role_id),
 CHECK (JSON_VALID(body_json) AND message_state BETWEEN 0 AND 2)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE chat_action_receipts (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 request_id VARBINARY(64) NOT NULL,
 fingerprint BINARY(32) NOT NULL,
 result_json JSON NOT NULL,
 UNIQUE KEY uk_chat_receipt (origin_server_id,role_id,request_id),
 KEY idx_chat_receipt_server (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_mutes (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 until_second BIGINT NOT NULL,
 UNIQUE KEY uk_chat_mute (origin_server_id,role_id),
 KEY idx_chat_mute_server (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_reviews (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 message_id BIGINT NOT NULL,
 reason VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 decision VARCHAR(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 reviewer VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 review_role VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 appealed_at DATETIME(6) NULL,
 reviewed_at DATETIME(6) NULL,
 UNIQUE KEY uk_chat_review_message (message_id),
 KEY idx_chat_review_server (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_relations (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 role_low BIGINT NOT NULL,
 role_high BIGINT NOT NULL,
 friends BOOLEAN NOT NULL DEFAULT FALSE,
 requester BIGINT NOT NULL DEFAULT 0,
 block_flags TINYINT UNSIGNED NOT NULL DEFAULT 0,
 UNIQUE KEY uk_chat_pair (server_id,role_low,role_high),
 KEY idx_chat_high (server_id,role_high,id),
 CHECK (role_low < role_high AND block_flags <= 3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_invites (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 day_key INT NOT NULL,
 attempts SMALLINT UNSIGNED NOT NULL,
 UNIQUE KEY uk_chat_invite_day (origin_server_id,role_id,day_key),
 KEY idx_chat_invite_server (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_chat_outbox (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 payload MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 published BOOLEAN NOT NULL DEFAULT FALSE,
 KEY idx_chat_delivery (published,id),
 CHECK (JSON_VALID(payload))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_notice_sources (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 event_key VARBINARY(64) NOT NULL,
 UNIQUE KEY uk_notice_source (origin_server_id,role_id,event_key),
 KEY idx_notice_source_server (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_notice_windows (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 kind VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 subject VARBINARY(128) NOT NULL,
 last_at BIGINT NOT NULL,
 UNIQUE KEY uk_notice_window (server_id,kind,subject)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_profiles (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    state_json JSON NOT NULL,
    UNIQUE KEY uk_commercial_profile (origin_server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_orders (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    channel VARBINARY(32) NOT NULL,
    order_id VARBINARY(128) NOT NULL,
    sku_id VARBINARY(64) NOT NULL,
    paid_fen BIGINT NOT NULL,
    paid_score BIGINT NOT NULL,
    paid_micros BIGINT NOT NULL,
    posted_micros BIGINT NOT NULL,
    refund_micros BIGINT NOT NULL DEFAULT 0,
    refund_event_micros BIGINT NOT NULL DEFAULT 0,
    delivered_json JSON NOT NULL,
    UNIQUE KEY uk_commercial_channel_order (channel,order_id),
    KEY idx_commercial_time (server_id,paid_micros,posted_micros),
    KEY idx_commercial_role_orders (origin_server_id,role_id,paid_micros),
    CHECK (paid_fen > 0 AND paid_score >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_buckets (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    period_key VARBINARY(64) NOT NULL,
    bucket_key VARBINARY(128) NOT NULL,
    amount BIGINT NOT NULL,
    UNIQUE KEY uk_commercial_bucket (origin_server_id,role_id,period_key,bucket_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_commands (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    UNIQUE KEY uk_commercial_command (origin_server_id,role_id,request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_metric_events (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    source_key VARBINARY(128) NOT NULL,
    metric VARBINARY(64) NOT NULL,
    value BIGINT NOT NULL,
    occurred_micros BIGINT NOT NULL,
    absolute BOOLEAN NOT NULL,
    UNIQUE KEY uk_commercial_metric_event (origin_server_id,role_id,metric,source_key),
    KEY idx_commercial_metric_window (server_id,metric,occurred_micros)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_merge_windows (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    opened_micros BIGINT NOT NULL,
    KEY idx_commercial_merge_window (server_id,opened_micros)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS commercial_settlements (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    period_key VARBINARY(64) NOT NULL,
    settled BOOLEAN NOT NULL DEFAULT FALSE,
    snapshot_json JSON NULL,
    UNIQUE KEY uk_commercial_settlement (server_id,period_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE liveops_task_profiles (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    opening_end_seconds BIGINT NOT NULL,
    opening_closed BOOLEAN NOT NULL DEFAULT FALSE,
    profile_json JSON NOT NULL,
    UNIQUE KEY uk_liveops_task_profile (origin_server_id,role_id),
    KEY idx_liveops_task_deadline (server_id,opening_closed,opening_end_seconds,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE liveops_task_days (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    business_day INT NOT NULL,
    progress_json JSON NOT NULL,
    UNIQUE KEY uk_liveops_task_day (origin_server_id,role_id,business_day),
    KEY idx_liveops_task_day_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE liveops_task_events (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    event_id VARBINARY(128) NOT NULL,
    event_at DATETIME(6) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    UNIQUE KEY uk_liveops_task_event (origin_server_id,role_id,event_id),
    KEY idx_liveops_task_event_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE liveops_task_uniques (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    metric VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    subject VARBINARY(64) NOT NULL,
    UNIQUE KEY uk_liveops_task_unique (origin_server_id,role_id,metric,subject),
    KEY idx_liveops_task_unique_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE liveops_task_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    UNIQUE KEY uk_liveops_task_receipt (origin_server_id,role_id,request_id),
    KEY idx_liveops_task_receipt_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 可审计的合服计划、冻结窗、角色集合与演武重排暂存。
CREATE TABLE merge_batches (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    monday_key INT NOT NULL,
    freeze_from DATETIME(6) NOT NULL,
    freeze_until DATETIME(6) NOT NULL,
    batch_status TINYINT NOT NULL,
    plan_json JSON NOT NULL,
    applied_at DATETIME(6) NULL,
    UNIQUE KEY uk_merge_request (request_id),
    KEY idx_merge_expiry (batch_status,freeze_until,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE merge_batch_servers (
    batch_id BIGINT NOT NULL,
    server_id INT NOT NULL,
    prior_status TINYINT NOT NULL,
    PRIMARY KEY (batch_id,server_id),
    KEY idx_merge_server (server_id,batch_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE merge_batch_roles (
    batch_id BIGINT NOT NULL,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    PRIMARY KEY (batch_id,role_id),
    KEY idx_merge_population (server_id,batch_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE merge_arena_rank_stage (
    batch_id BIGINT NOT NULL,
    server_id INT NOT NULL,
    seat_id BIGINT NOT NULL,
    new_rank INT NOT NULL,
    PRIMARY KEY (batch_id,seat_id),
    UNIQUE KEY uk_merge_arena_position (batch_id,new_rank)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 冷档只移出角色主档和当前演武席位，原角色资产、流水与领取历史原位保存。
CREATE TABLE merge_cold_players LIKE players;
ALTER TABLE merge_cold_players
    ADD COLUMN archived_batch_id BIGINT NOT NULL,
    ADD COLUMN archived_at DATETIME(6) NOT NULL,
    DROP INDEX uk_player_server_nickname,
    ADD KEY idx_merge_cold_route (server_id,player_id),
    ADD KEY idx_merge_cold_account (account_id, origin_server_id);

CREATE TABLE merge_cold_arena LIKE arena_seats;
ALTER TABLE merge_cold_arena
    DROP INDEX uk_arena_rank,
    ADD COLUMN archived_batch_id BIGINT NOT NULL;
-- 军团创建旧入口沿用可空值，首次迁移会固化其赛区归属。
ALTER TABLE legions ADD COLUMN origin_server_id INT NULL;
UPDATE legions SET origin_server_id=server_id WHERE origin_server_id IS NULL;
