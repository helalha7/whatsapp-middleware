-- +goose Up
CREATE TABLE services (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    name VARCHAR(120) NOT NULL,
    description VARCHAR(500) NULL,
    duration_minutes SMALLINT UNSIGNED NOT NULL,
    price DECIMAL(10,2) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    version INT NOT NULL DEFAULT 1,

    CONSTRAINT fk_services_tenant
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
    CONSTRAINT chk_services_duration CHECK (duration_minutes > 0),
    CONSTRAINT chk_services_price CHECK (price >= 0),
    CONSTRAINT chk_services_version CHECK (version > 0)
);

CREATE TABLE service_hours (
    service_id BIGINT NOT NULL,
    day_of_week TINYINT UNSIGNED NOT NULL,
    opens_at TIME NOT NULL,
    closes_at TIME NOT NULL,

    PRIMARY KEY (service_id, day_of_week, opens_at),
    CONSTRAINT fk_service_hours_service
        FOREIGN KEY (service_id) REFERENCES services(id) ON DELETE CASCADE,
    CONSTRAINT chk_service_hours_day CHECK (day_of_week BETWEEN 0 AND 6),
    CONSTRAINT chk_service_hours_interval
        CHECK (opens_at >= '00:00:00' AND opens_at < closes_at AND closes_at <= '24:00:00')
);

-- +goose Down
DROP TABLE service_hours;
DROP TABLE services;
