-- Appearance survives routing and cold restoration under the original role identity.
USE sanguo_slg;

CREATE TABLE IF NOT EXISTS account_appearance (
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    frame_id VARBINARY(32) NOT NULL,
    title_id VARBINARY(32) NOT NULL,
    earned_json JSON NOT NULL,
    PRIMARY KEY (origin_server_id, role_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
