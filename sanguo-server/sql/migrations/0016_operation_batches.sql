-- Durable original operational request and result scoped to the logical recipient realm.
USE sanguo_slg;

CREATE TABLE IF NOT EXISTS game_operation_batches (
    server_id INT NOT NULL,
    batch_id VARBINARY(64) NOT NULL,
    fingerprint CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    operator_id VARCHAR(64) NOT NULL,
    request_json JSON NOT NULL,
    result_json JSON NULL,
    committed_at DATETIME(6) NULL,
    PRIMARY KEY (server_id,batch_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
