-- +goose Up
CREATE TABLE accounts (
    username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    password_hash CHAR(60) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    role ENUM('platform_admin', 'tenant_owner') NOT NULL,
    tenant_id BIGINT NULL,

    PRIMARY KEY (username),
    CONSTRAINT uq_accounts_tenant_id UNIQUE KEY (tenant_id),
    CONSTRAINT fk_accounts_tenant
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT chk_accounts_role_scope CHECK (
        (role = 'platform_admin' AND tenant_id IS NULL)
        OR (role = 'tenant_owner' AND tenant_id IS NOT NULL)
    ),
    CONSTRAINT chk_accounts_username_nonblank CHECK (CHAR_LENGTH(TRIM(username)) > 0),
    CONSTRAINT chk_accounts_password_hash_length CHECK (CHAR_LENGTH(password_hash) = 60)
);

INSERT INTO accounts (username, password_hash, role, tenant_id)
SELECT username, password_hash, 'tenant_owner', id
FROM tenants;

ALTER TABLE tenants
    DROP CHECK chk_tenants_password_hash_length,
    DROP CHECK chk_tenants_username_nonblank,
    DROP INDEX uq_tenants_username,
    DROP COLUMN password_hash,
    DROP COLUMN username;

-- +goose Down
-- The previous schema requires credentials on every tenant.
CREATE TEMPORARY TABLE IF NOT EXISTS account_rollback_check (
    missing_accounts BIGINT NOT NULL,
    CONSTRAINT chk_account_rollback_requires_all_tenants CHECK (missing_accounts = 0)
);

INSERT INTO account_rollback_check (missing_accounts)
SELECT COUNT(*)
FROM tenants
LEFT JOIN accounts ON accounts.tenant_id = tenants.id
WHERE accounts.tenant_id IS NULL;

DROP TEMPORARY TABLE account_rollback_check;

ALTER TABLE tenants
    ADD COLUMN username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NULL,
    ADD COLUMN password_hash CHAR(60) CHARACTER SET ascii COLLATE ascii_bin NULL;

UPDATE tenants
JOIN accounts ON accounts.tenant_id = tenants.id
SET tenants.username = accounts.username,
    tenants.password_hash = accounts.password_hash;

ALTER TABLE tenants
    MODIFY COLUMN username VARCHAR(64) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    MODIFY COLUMN password_hash CHAR(60) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ADD CONSTRAINT uq_tenants_username UNIQUE KEY (username),
    ADD CONSTRAINT chk_tenants_username_nonblank CHECK (CHAR_LENGTH(TRIM(username)) > 0),
    ADD CONSTRAINT chk_tenants_password_hash_length CHECK (CHAR_LENGTH(password_hash) = 60);

DROP TABLE accounts;
