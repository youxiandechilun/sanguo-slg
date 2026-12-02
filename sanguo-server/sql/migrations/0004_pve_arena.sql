-- Batch 3：副本状态、回执、演武、魔将结算及跨域奖励邮件。
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE players ADD KEY idx_players_playable_route (server_id, player_id);

CREATE TABLE pve_records (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    mode VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    record_key VARBINARY(80) NOT NULL,
    state_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_pve_state (origin_server_id, role_id, mode, record_key),
    KEY idx_pve_state_route (server_id, role_id),
    CHECK (JSON_VALID(state_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE pve_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    mode VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    UNIQUE KEY uk_pve_receipt (origin_server_id, role_id, request_id),
    KEY idx_pve_receipt_route (server_id, role_id),
    CHECK (JSON_VALID(result_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_mail (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(128) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    subject VARCHAR(96) NOT NULL,
    grants_json JSON NOT NULL,
    created_at DATETIME(3) NOT NULL,
    claimed_at DATETIME(3) NULL,
    UNIQUE KEY uk_game_mail_reward (origin_server_id, role_id, request_id),
    KEY idx_game_mail_inbox (origin_server_id, role_id, id DESC),
    KEY idx_game_mail_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 魔将讨伐以逻辑服和上海自然日结算，原区角色保留投递身份。
CREATE TABLE IF NOT EXISTS pve_demon_periods (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    day_key INT NOT NULL,
    sealed BOOLEAN NOT NULL DEFAULT FALSE,
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE KEY uk_pve_demon_day (server_id,day_key),
    KEY idx_pve_demon_due (server_id,completed,day_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS pve_demon_scores (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    day_key INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    damage BIGINT NOT NULL,
    reached_at DATETIME(6) NOT NULL,
    settlement_rank INT NULL,
    delivered BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE KEY uk_pve_demon_score (server_id,day_key,origin_server_id,role_id),
    KEY idx_pve_demon_score_order (server_id,day_key,damage DESC,reached_at,role_id),
    KEY idx_pve_demon_delivery (server_id,day_key,delivered,settlement_rank),
    CHECK (damage>0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS arena_ladders (
    server_id INT NOT NULL PRIMARY KEY,
    tail_rank INT NOT NULL DEFAULT 0,
    started_ms BIGINT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS arena_seats (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    seat_rank INT NOT NULL,
    best_rank INT NOT NULL,
    revision BIGINT NOT NULL,
    attempt_day INT NOT NULL DEFAULT 0,
    used_attempts SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    next_refresh_ms BIGINT NOT NULL DEFAULT 0,
    UNIQUE KEY uk_arena_role (origin_server_id, role_id),
    UNIQUE KEY uk_arena_rank (server_id, seat_rank),
    KEY idx_arena_server_role (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS arena_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_arena_request (origin_server_id, role_id, request_id),
    KEY idx_arena_receipts_route (server_id, role_id),
    CHECK (JSON_VALID(result_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS arena_days (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    game_day INT NOT NULL,
    snapshot_json JSON NOT NULL,
    delivered BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE KEY uk_arena_day (server_id, game_day),
    KEY idx_arena_day_delivery (server_id, delivered, game_day)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
