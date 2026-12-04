-- 保存开启 BI 采集后的角色事实。原区和发生服均按写入时保留。
USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE game_bi_role_events (
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    event_kind ENUM('account_level_up','first_sheji_occupy') NOT NULL,
    event_key VARBINARY(64) NOT NULL,
    logical_server_id INT NOT NULL,
    occurred_at DATETIME(6) NOT NULL,
    fact_value INT NOT NULL,
    PRIMARY KEY (origin_server_id, role_id, event_kind, event_key),
    KEY idx_bi_role_event_day (origin_server_id, occurred_at, event_kind, fact_value),
    CHECK (fact_value > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE game_bi_ftue_steps (
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    step_id VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    started_at DATETIME(6) NOT NULL,
    completed_at DATETIME(6) NULL,
    completed_server_id INT NULL,
    PRIMARY KEY (origin_server_id, role_id, step_id),
    KEY idx_bi_ftue_completed_day (origin_server_id, completed_at, step_id),
    CHECK ((completed_at IS NULL) = (completed_server_id IS NULL)),
    CHECK (completed_at IS NULL OR completed_at >= started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
