-- 充值风云榜实时前三换位，使用结算口径计算的榜单龙璧积分。
USE sanguo_slg;
SET time_zone = '+00:00';

CREATE TABLE game_bi_recharge_rank_changes (
    logical_server_id INT NOT NULL,
    source_key VARBINARY(64) NOT NULL,
    position TINYINT UNSIGNED NOT NULL,
    origin_server_id INT NOT NULL,
    role_id BIGINT NOT NULL,
    board VARCHAR(40) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    period_key VARBINARY(96) NOT NULL,
    total_jade BIGINT NOT NULL,
    occurred_at DATETIME(6) NOT NULL,
    PRIMARY KEY (logical_server_id, source_key, position),
    KEY idx_bi_recharge_rank_day (origin_server_id, occurred_at, board, position),
    CHECK (position BETWEEN 1 AND 3 AND total_jade > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
