-- 跨玩法 BI 事实使用发生服索引。合服事实直接读取已提交的管理回执。
USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE game_bi_world_events (
    logical_server_id INT NOT NULL,
    event_id VARBINARY(96) NOT NULL,
    event_kind VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    occurred_at DATETIME(6) NOT NULL,
    config_version VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    fact_json JSON NOT NULL,
    PRIMARY KEY (logical_server_id, event_id),
    KEY idx_bi_world_time (logical_server_id, occurred_at, event_id),
    KEY idx_bi_world_kind_time (logical_server_id, event_kind, occurred_at, event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE merge_batches ADD KEY idx_merge_bi_time (server_id,batch_status,applied_at,id);
