-- Public leaderboard projections. Players keep their permanent original identity.
USE sanguo_slg;

CREATE TABLE IF NOT EXISTS leaderboard_player_power (
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    strongest BIGINT NOT NULL,
    primary_power BIGINT NOT NULL,
    catalog_version VARBINARY(128) NOT NULL,
    PRIMARY KEY (origin_server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS leaderboard_reached (
    board VARBINARY(12) NOT NULL,
    scope_id INT NOT NULL,
    entity_id BIGINT NOT NULL,
    score DECIMAL(30,0) NOT NULL,
    reached_micros BIGINT NOT NULL,
    PRIMARY KEY (board, scope_id, entity_id, score)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
