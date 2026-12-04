USE sanguo_slg;
SET time_zone = '+00:00';
SET time_zone = '+00:00';

ALTER TABLE game_mail
    ADD COLUMN category VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD COLUMN expires_at DATETIME(3) NULL,
    DROP KEY idx_game_mail_unclaimed,
    ADD KEY idx_game_mail_unclaimed (origin_server_id, role_id, ranked, claimed_at, expires_at, category),
    ADD CONSTRAINT chk_game_mail_category CHECK
        (category IN ('system', 'rank_reward', 'purchase', 'social', 'merge'));

-- Use source metadata only. Historical expiration remains unset so migration
-- preserves pending assets and the original mail and ledger receipts.
UPDATE game_mail SET category = 'rank_reward' WHERE ranked = TRUE;

UPDATE game_mail SET category = 'merge'
    WHERE category IS NULL AND request_id LIKE _binary'merge:%'
    AND REGEXP_LIKE(CONVERT(request_id USING ascii), '^merge:[0-9]+:(role|legion|restore-name):[0-9]+$', 'c');
