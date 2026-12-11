-- +goose Up
ALTER TABLE tenants
    ADD COLUMN username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    ADD COLUMN password_hash CHAR(60) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ADD CONSTRAINT uq_tenants_username UNIQUE KEY (username),
    ADD CONSTRAINT chk_tenants_username_nonblank CHECK (CHAR_LENGTH(TRIM(username)) > 0),
    ADD CONSTRAINT chk_tenants_password_hash_length CHECK (CHAR_LENGTH(password_hash) = 60);

-- +goose Down
ALTER TABLE tenants
    DROP CHECK chk_tenants_password_hash_length,
    DROP CHECK chk_tenants_username_nonblank,
    DROP INDEX uq_tenants_username,
    DROP COLUMN password_hash,
    DROP COLUMN username;
