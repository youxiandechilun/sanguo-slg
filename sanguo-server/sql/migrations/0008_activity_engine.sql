-- Generic activity state, event deduplication, and action receipts.
USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE activity_player_states (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    activity_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    cycle_key VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state_json JSON NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    UNIQUE KEY uq_activity_player_cycle (origin_server_id, role_id, activity_id, cycle_key),
    KEY idx_activity_player_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE activity_event_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    event_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    occurred_at DATETIME(6) NOT NULL,
    UNIQUE KEY uq_activity_role_event (origin_server_id, role_id, event_id),
    KEY idx_activity_event_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE activity_action_receipts (
    id BIGINT NOT NULL PRIMARY KEY,
    server_id INT NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    request_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    result_json JSON NOT NULL,
    created_at DATETIME(6) NOT NULL,
    UNIQUE KEY uq_activity_role_request (origin_server_id, role_id, request_id),
    KEY idx_activity_action_route (server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
