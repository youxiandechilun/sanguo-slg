-- BI 按原区与业务日查询。原区在合服和冷档恢复后保持稳定。
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE players ADD KEY idx_players_bi_day (origin_server_id, created_at, player_id);
ALTER TABLE merge_cold_players ADD KEY idx_cold_players_bi_day (origin_server_id, created_at, player_id);
ALTER TABLE game_role_activity_days ADD KEY idx_role_activity_bi_day (origin_server_id, day_key, role_id);
ALTER TABLE currency_ledger ADD KEY idx_currency_bi_day (origin_server_id, created_at);
ALTER TABLE commercial_orders ADD KEY idx_commercial_bi_paid (origin_server_id, paid_micros);
ALTER TABLE commercial_orders ADD KEY idx_commercial_bi_refund (origin_server_id, refund_event_micros);
ALTER TABLE growth_operation_receipts ADD KEY idx_growth_bi_day (origin_server_id, created_at);
ALTER TABLE pve_receipts ADD KEY idx_pve_bi_day (origin_server_id, mode, created_at);
ALTER TABLE recruit_receipts ADD KEY idx_recruit_bi_day (origin_server_id, request_scope, created_at);
ALTER TABLE game_chat_reviews
    ADD KEY idx_chat_open_bi_day (origin_server_id, created_at),
    ADD KEY idx_chat_review_bi_day (origin_server_id, reviewed_at);
