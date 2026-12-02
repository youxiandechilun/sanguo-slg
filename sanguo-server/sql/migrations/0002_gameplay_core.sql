-- Batch 1：账号、资产账本、双招募馆。基于 0001_init_schema.sql。
-- MySQL DDL 会分步提交。执行前检查同一逻辑服无重复规范昵称，并保留备份。
USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE game_snowflake_nodes (
    node_id          SMALLINT UNSIGNED NOT NULL PRIMARY KEY,
    server_id        INT NOT NULL,
    last_millisecond BIGINT NOT NULL,
    CHECK (node_id <= 1023 AND last_millisecond >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 账号路由、主公进度、体力计时和新手引导。体力资产列由背包迁移补充。
ALTER TABLE players
    ADD COLUMN origin_server_id INT NULL AFTER server_id,
    MODIFY COLUMN account_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    ADD COLUMN nickname_key VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NULL AFTER nickname,
    ADD COLUMN avatar VARCHAR(32) NOT NULL DEFAULT 'officer' AFTER nickname_key,
    ADD COLUMN main_clears INT NOT NULL DEFAULT 0,
    ADD COLUMN vip_level TINYINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN stamina_anchor BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN stamina_cap_bonus BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN stamina_day INT NOT NULL DEFAULT 0,
    ADD COLUMN stamina_meals TINYINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN stamina_buys TINYINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN ftue_flags TINYINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN opening_offer_shown BOOLEAN NOT NULL DEFAULT FALSE;

-- 保留原区角色身份，旧进度字段存当前关卡编号。
UPDATE players SET origin_server_id = server_id, nickname_key = TRIM(nickname),
    main_clears = GREATEST(0, main_stage_id - 1)
WHERE origin_server_id IS NULL;

ALTER TABLE players
    DROP INDEX uk_server_account,
    ADD UNIQUE KEY uk_player_origin_account (origin_server_id, account_id),
    ADD UNIQUE KEY uk_player_server_nickname (server_id, nickname_key),
    ADD KEY idx_player_account_origins (account_id, origin_server_id);

CREATE TABLE game_account_sessions (
    session_id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    account_id VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    token_digest BINARY(32) NOT NULL,
    expires_at_seconds BIGINT NOT NULL,
    UNIQUE KEY uk_game_session_account (account_id),
    UNIQUE KEY uk_game_session_token (token_digest)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_account_commands (
    command_id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(64) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    UNIQUE KEY uk_game_account_request (origin_server_id, role_id, request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 两项新增货币与体力共用角色资产行。
ALTER TABLE players
    ADD COLUMN sandtable_merit BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN imperial_seal BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN stamina BIGINT NOT NULL DEFAULT 0;

ALTER TABLE currency_ledger
    ADD COLUMN origin_server_id INT NULL,
    ADD COLUMN request_id VARBINARY(128) NULL,
    ADD COLUMN line_no SMALLINT UNSIGNED NULL,
    ADD COLUMN balance_scope VARCHAR(12) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'wallet',
    MODIFY COLUMN currency_type VARCHAR(64) NOT NULL,
    ADD UNIQUE KEY uk_currency_ledger_request (origin_server_id, player_id, request_id, line_no);

-- 旧流水缺少请求及明细序号，保留既有审计记录并补写可追溯原区。
UPDATE currency_ledger AS l
LEFT JOIN players AS p ON p.player_id = l.player_id
SET l.origin_server_id = COALESCE(p.origin_server_id, l.server_id)
WHERE l.origin_server_id IS NULL;

CREATE TABLE IF NOT EXISTS inventory_stacks (
    id                BIGINT       NOT NULL PRIMARY KEY,
    server_id         INT          NOT NULL,
    origin_server_id  INT          NOT NULL,
    player_id         BIGINT       NOT NULL,
    asset_code        VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    amount            BIGINT       NOT NULL,
    UNIQUE KEY uk_inventory_stack (origin_server_id, player_id, asset_code),
    KEY idx_inventory_stacks_server (server_id, player_id),
    CHECK (amount > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS inventory_receipts (
    id                BIGINT        NOT NULL PRIMARY KEY,
    server_id         INT           NOT NULL,
    origin_server_id  INT           NOT NULL,
    player_id         BIGINT        NOT NULL,
    request_id        VARBINARY(128) NOT NULL,
    fingerprint       BINARY(32)    NOT NULL,
    created_at        DATETIME(3)   NOT NULL,
    UNIQUE KEY uk_inventory_request (origin_server_id, player_id, request_id),
    KEY idx_inventory_receipts_server (server_id, player_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS inventory_overflow (
    id                BIGINT       NOT NULL PRIMARY KEY,
    server_id         INT          NOT NULL,
    origin_server_id  INT          NOT NULL,
    player_id         BIGINT       NOT NULL,
    asset_code        VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    amount            BIGINT       NOT NULL,
    expires_at        DATETIME(3)  NOT NULL,
    source_request_id VARBINARY(128) NOT NULL,
    UNIQUE KEY uk_inventory_overflow (origin_server_id, player_id, source_request_id, asset_code, id),
    KEY idx_inventory_overflow_role (origin_server_id, player_id, id),
    KEY idx_inventory_overflow_server (server_id, expires_at),
    CHECK (amount > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Recruit owns lifetime counters by original role. server_id records the current route at each write.
ALTER TABLE player_generals
    ADD COLUMN star TINYINT UNSIGNED NOT NULL DEFAULT 1 AFTER general_cfg_id;

CREATE TABLE IF NOT EXISTS recruit_hall_state (
    id               BIGINT      NOT NULL PRIMARY KEY,
    server_id        INT         NOT NULL,
    origin_server_id INT         NOT NULL,
    role_id          BIGINT      NOT NULL,
    hall_id          VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    pity_blue        INT         NOT NULL DEFAULT 0,
    pity_purple      INT         NOT NULL DEFAULT 0,
    pity_red         INT         NOT NULL DEFAULT 0,
    copper_date      INT         NOT NULL DEFAULT 0 COMMENT 'Shanghai business day YYYYMMDD',
    copper_used      INT         NOT NULL DEFAULT 0,
    UNIQUE KEY uk_recruit_role_hall (origin_server_id, role_id, hall_id),
    KEY idx_recruit_state_route (server_id, role_id),
    CHECK (pity_blue >= 0 AND pity_purple >= 0 AND pity_red >= 0 AND copper_used >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS recruit_receipts (
    id               BIGINT       NOT NULL PRIMARY KEY,
    server_id        INT          NOT NULL,
    origin_server_id INT          NOT NULL,
    role_id          BIGINT       NOT NULL,
    request_scope    VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_id       VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash     BINARY(32)   NOT NULL,
    hall_id          VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    tutorial_trigger VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    result_json      JSON         NOT NULL,
    created_at       DATETIME(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    UNIQUE KEY uk_recruit_request (origin_server_id, role_id, request_scope, request_id),
    UNIQUE KEY uk_recruit_tutorial (origin_server_id, role_id, hall_id, tutorial_trigger),
    KEY idx_recruit_receipt_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 迁移已有武将星级。优先取武将记录，其次沿用主公名册记录。
UPDATE player_generals AS g
LEFT JOIN players AS p ON p.player_id = g.player_id
SET g.star = CASE
    WHEN JSON_UNQUOTE(JSON_EXTRACT(g.growth_json, '$.stars')) REGEXP '^[1-5]$'
        THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(g.growth_json, '$.stars')) AS UNSIGNED)
    WHEN JSON_UNQUOTE(JSON_EXTRACT(p.global_growth, CONCAT('$.owned_stars."', g.general_cfg_id, '"'))) REGEXP '^[1-5]$'
        THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(p.global_growth, CONCAT('$.owned_stars."', g.general_cfg_id, '"'))) AS UNSIGNED)
    ELSE 1
END;

ALTER TABLE player_generals ADD CONSTRAINT chk_player_general_star CHECK (star BETWEEN 1 AND 5);
