ALTER TABLE imperial_state
    ADD COLUMN legion_application_id BIGINT GENERATED ALWAYS AS (
        CASE WHEN state_key = 'member' AND JSON_TYPE(JSON_EXTRACT(body_json, '$.application')) IN ('INTEGER', 'UNSIGNED INTEGER')
             THEN CAST(JSON_UNQUOTE(JSON_EXTRACT(body_json, '$.application')) AS SIGNED)
        END
    ) VIRTUAL,
    ADD KEY idx_imperial_legion_application (server_id, legion_application_id, scope_id);
