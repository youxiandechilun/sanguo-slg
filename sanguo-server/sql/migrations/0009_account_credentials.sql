-- Preserve accounts created by earlier local game servers.
USE sanguo_slg;

CREATE TABLE IF NOT EXISTS account_credentials (
    username VARCHAR(32) NOT NULL PRIMARY KEY,
    account_id VARCHAR(64) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_account_credentials_account_id (account_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
