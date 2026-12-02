-- Existing inbox entries retain their original receipt and claim identifiers.
USE sanguo_slg;
SET time_zone = '+00:00';

ALTER TABLE game_mail
    ADD COLUMN ranked BOOLEAN NOT NULL DEFAULT FALSE,
    ADD KEY idx_game_mail_unclaimed (origin_server_id, role_id, ranked, claimed_at);

-- The arena namespace was used only by the daily ranked mail producer.
UPDATE game_mail SET ranked=TRUE WHERE request_id LIKE _binary'arena:%';

UPDATE game_mail AS m JOIN sandtable_deliveries AS d
    ON d.origin_server_id=m.origin_server_id AND d.role_id=m.role_id AND d.event_key=m.request_id
    SET m.ranked=TRUE WHERE d.event_key=CONCAT('sandtable:map:', d.map_id, ':rank');

-- Commercial settlement receipt keys identify old rank and milestone mails.
UPDATE game_mail AS m JOIN commercial_buckets AS b
    ON b.origin_server_id=m.origin_server_id AND b.role_id=m.role_id
    AND m.request_id=CONCAT('commercial:', REPLACE(REPLACE(TRIM(TRAILING '=' FROM
        TO_BASE64(UNHEX(SHA2(CONCAT(b.period_key, X'00', b.bucket_key), 256)))), '+', '-'), '/', '_'))
    SET m.ranked=TRUE WHERE b.bucket_key=_binary'rank' OR b.bucket_key LIKE _binary'milestone:%';

UPDATE liveops_task_profiles AS p SET profile_json=JSON_REMOVE(profile_json, '$.dots.source_checked.mail_unread')
    WHERE JSON_CONTAINS_PATH(profile_json, 'one', '$.dots.source_checked.mail_unread');
