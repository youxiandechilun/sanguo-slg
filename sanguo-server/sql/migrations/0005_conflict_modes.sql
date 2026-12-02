-- Batch 4：社稷百城、九州沙盘、小精军团与洛阳皇城。
USE sanguo_slg;
SET time_zone = '+00:00';

-- 社稷占城快照、每小时结算余数、原区身份与周赛事实。
ALTER TABLE sheji_cities
    ADD COLUMN owner_origin_server_id INT NULL,
    ADD COLUMN revision BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN last_paid_at DATETIME NULL,
    ADD COLUMN resource_remainder JSON NULL,
    ADD COLUMN score_remainder BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN score_per_hour BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN defense_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
    ADD CONSTRAINT chk_sheji_defense_json CHECK (defense_json IS NULL OR JSON_VALID(defense_json));

UPDATE sheji_cities AS c LEFT JOIN players AS p ON p.player_id=c.owner_player_id
SET c.owner_origin_server_id=COALESCE(p.origin_server_id,c.server_id),c.last_paid_at=c.occupied_at
WHERE c.owner_player_id IS NOT NULL;

CREATE TABLE sheji_seasons (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    week_key INT NOT NULL,
    UNIQUE KEY uk_sheji_season_server (server_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sheji_orders (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    quantity BIGINT NOT NULL,
    resume_at_seconds BIGINT NOT NULL,
    free_normal_used BOOLEAN NOT NULL,
    tutorial_finished BOOLEAN NOT NULL,
    UNIQUE KEY uk_sheji_orders_role (origin_server_id,role_id),
    KEY idx_sheji_orders_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sheji_scores (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    week_key INT NOT NULL,
    score BIGINT NOT NULL,
    reached_seconds BIGINT NOT NULL,
    final_rank INT NULL,
    UNIQUE KEY uk_sheji_score_role (server_id,week_key,origin_server_id,role_id),
    KEY idx_sheji_score_rank (server_id,week_key,score DESC,reached_seconds,role_id),
    KEY idx_sheji_score_final (server_id,week_key,final_rank)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE sheji_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_sheji_request (origin_server_id,role_id,request_id),
    KEY idx_sheji_receipt_route (server_id,role_id),
    CHECK (JSON_VALID(result_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_weeks (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 week_key INT NOT NULL,
 shard_count INT NOT NULL DEFAULT 0,
 prepared BOOLEAN NOT NULL DEFAULT FALSE,
 cancelled BOOLEAN NOT NULL DEFAULT FALSE,
 UNIQUE KEY uk_sandtable_week (server_id,week_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_signups (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 week_key INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 shard_number INT NOT NULL DEFAULT 0,
 body MEDIUMBLOB NOT NULL,
 UNIQUE KEY uk_sandtable_signup (origin_server_id,role_id,week_key),
 KEY idx_sandtable_signup_order (server_id,week_key,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_maps (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 week_key INT NOT NULL,
 shard_number INT NOT NULL,
 settled BOOLEAN NOT NULL DEFAULT FALSE,
 body MEDIUMBLOB NOT NULL,
 UNIQUE KEY uk_sandtable_map (server_id,week_key,shard_number),
 KEY idx_sandtable_active (server_id,settled,week_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_requests (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 request_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 fingerprint BINARY(32) NOT NULL,
 body MEDIUMBLOB NOT NULL,
 UNIQUE KEY uk_sandtable_request (origin_server_id,role_id,request_id),
 KEY idx_sandtable_request_route (server_id,role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_reports (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 map_id BIGINT NOT NULL,
 body MEDIUMBLOB NOT NULL,
 KEY idx_sandtable_report_lookup (map_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sandtable_deliveries (
 id BIGINT NOT NULL PRIMARY KEY,
 server_id INT NOT NULL,
 map_id BIGINT NOT NULL,
 origin_server_id INT NOT NULL,
 role_id BIGINT NOT NULL,
 event_key VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 pending BOOLEAN NOT NULL DEFAULT TRUE,
 body MEDIUMBLOB NOT NULL,
 UNIQUE KEY uk_sandtable_delivery (origin_server_id,role_id,event_key),
 KEY idx_sandtable_delivery_pending (server_id,pending,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS imperial_locks (
    server_id INT NOT NULL,
    lock_key VARBINARY(64) NOT NULL,
    PRIMARY KEY (server_id, lock_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS imperial_state (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    scope_id BIGINT NOT NULL,
    state_key VARBINARY(64) NOT NULL,
    body_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_imperial_state (server_id, scope_id, state_key),
    CHECK (JSON_VALID(body_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS imperial_commands (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_imperial_command (origin_server_id,role_id,request_id),
    KEY idx_imperial_commands_server (server_id,role_id),
    CHECK (JSON_VALID(result_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE players ADD COLUMN last_login_at DATETIME(6) NULL;
