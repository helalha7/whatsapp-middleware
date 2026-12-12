-- +goose Up
CREATE TABLE business_information (
    tenant_id BIGINT NOT NULL,
    name VARCHAR(120) NOT NULL,
    description TEXT NULL,
    address VARCHAR(255) NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jerusalem',
    walk_in_policy VARCHAR(500) NULL,
    latitude DECIMAL(8,6) NULL,
    longitude DECIMAL(9,6) NULL,

    PRIMARY KEY (tenant_id),
    CONSTRAINT fk_business_information_tenant
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT chk_business_information_coordinates CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR (
            latitude IS NOT NULL AND longitude IS NOT NULL
            AND latitude BETWEEN -90 AND 90
            AND longitude BETWEEN -180 AND 180
        )
    )
);

-- +goose Down
DROP TABLE business_information;
