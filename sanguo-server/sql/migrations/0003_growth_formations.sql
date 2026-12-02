-- Batch 2：养成操作、投入退款明细、五套阵容与防守快照。
USE sanguo_slg;
SET time_zone = '+00:00';

-- 五套预设的独立版本及养成拍平版本。旧预设的修订号为 0。
ALTER TABLE players ADD COLUMN growth_revision BIGINT NOT NULL DEFAULT 0;
ALTER TABLE player_formations ADD COLUMN revision BIGINT NOT NULL DEFAULT 0;

CREATE TABLE formation_defenses (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    mode VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    draft_json JSON NOT NULL,
    snapshot_json JSON NOT NULL,
    UNIQUE KEY uk_formation_defense (origin_server_id, role_id, mode),
    KEY idx_formation_defense_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE formation_commands (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARBINARY(128) NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    UNIQUE KEY uk_formation_command (origin_server_id, role_id, request_id),
    KEY idx_formation_command_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 养成操作版本、预览回执、按实付登记的可退投入，以及可拆换实体。
CREATE TABLE IF NOT EXISTS growth_role_state (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    state_version BIGINT NOT NULL,
    body_json JSON NOT NULL,
    UNIQUE KEY uk_growth_role (origin_server_id, role_id),
    KEY idx_growth_role_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS growth_operation_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    UNIQUE KEY uk_growth_request (origin_server_id, role_id, request_id),
    KEY idx_growth_receipt_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS growth_refundable_spends (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    general_id INT NOT NULL,
    debit_json JSON NOT NULL,
    refund_id BIGINT NULL,
    KEY idx_growth_hero_spend (origin_server_id, role_id, general_id, refund_id),
    KEY idx_growth_spend_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS growth_instances (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    instance_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    kind VARCHAR(24) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    template_id VARCHAR(80) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    owner_general_id INT NOT NULL DEFAULT 0,
    bound_general_id INT NULL,
    slot VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    item_level INT NOT NULL DEFAULT 0,
    body_json JSON NOT NULL,
    UNIQUE KEY uk_growth_instance (origin_server_id, role_id, instance_key),
    UNIQUE KEY uk_growth_bound_general (origin_server_id, role_id, bound_general_id),
    KEY idx_growth_equipped (origin_server_id, role_id, owner_general_id),
    KEY idx_growth_item_route (server_id, role_id),
    CHECK ((kind='hero_artifact' AND template_id='exclusive' AND bound_general_id IS NOT NULL AND bound_general_id>0
            AND (owner_general_id=0 OR owner_general_id=bound_general_id)) OR
           ((kind<>'hero_artifact' OR template_id<>'exclusive') AND bound_general_id IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
