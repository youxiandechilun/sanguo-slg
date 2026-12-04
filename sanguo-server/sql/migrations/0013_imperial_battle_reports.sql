USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE imperial_battle_reports (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    battle_key VARBINARY(64) NOT NULL,
    payload_json MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    UNIQUE KEY uk_imperial_battle_report_key (server_id, battle_key),
    CHECK (JSON_VALID(payload_json))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE imperial_battle_report_roles (
    report_id BIGINT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    played_at DATETIME(6) NOT NULL,
    viewer_side TINYINT UNSIGNED NOT NULL,
    winner_side TINYINT NOT NULL,
    PRIMARY KEY (report_id, viewer_side),
    KEY idx_imperial_recent_reports
        (origin_server_id, role_id, played_at, report_id, viewer_side, winner_side),
    FOREIGN KEY (report_id) REFERENCES imperial_battle_reports (id) ON DELETE CASCADE,
    CHECK (viewer_side IN (0, 1) AND winner_side IN (-1, 0, 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
