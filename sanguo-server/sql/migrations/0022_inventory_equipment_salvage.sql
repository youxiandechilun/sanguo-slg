USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE inventory_equipment_salvage_receipts (
    origin_server_id INT NOT NULL,
    player_id BIGINT NOT NULL,
    request_id VARBINARY(128) NOT NULL,
    instance_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    result_json JSON NOT NULL,
    verified_debits_json JSON NOT NULL,
    PRIMARY KEY (origin_server_id, player_id, request_id),
    UNIQUE KEY uk_inventory_equipment_salvage_instance (origin_server_id, player_id, instance_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
