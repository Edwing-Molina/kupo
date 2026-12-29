-- +goose Up
-- Kupo v2.0 — Ubicación/marca de negocio y soporte nativo Apple Wallet + Google Wallet (ADR 0007, ADR 0008)

ALTER TABLE businesses
    ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS address TEXT,
    ADD COLUMN IF NOT EXISTS relevant_text TEXT,
    ADD COLUMN IF NOT EXISTS brand_color CHAR(7);

ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_coords_pair,
    DROP CONSTRAINT IF EXISTS chk_businesses_coords_range,
    DROP CONSTRAINT IF EXISTS chk_businesses_address_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_relevant_text_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_brand_color;

ALTER TABLE businesses
    ADD CONSTRAINT chk_businesses_coords_pair CHECK ((latitude IS NULL) = (longitude IS NULL)),
    ADD CONSTRAINT chk_businesses_coords_range CHECK (
        latitude IS NULL OR (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180)
    ),
    ADD CONSTRAINT chk_businesses_address_len CHECK (address IS NULL OR char_length(address) <= 200),
    ADD CONSTRAINT chk_businesses_relevant_text_len CHECK (relevant_text IS NULL OR char_length(relevant_text) <= 120),
    ADD CONSTRAINT chk_businesses_brand_color CHECK (brand_color IS NULL OR brand_color ~ '^#[0-9A-F]{6}$');

CREATE TABLE IF NOT EXISTS wallet_passes (
    id                 UUID PRIMARY KEY,
    business_id        UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id        UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    platform           TEXT NOT NULL CHECK (platform IN ('APPLE', 'GOOGLE')),
    serial_number      UUID NOT NULL UNIQUE,
    auth_token_salt    BYTEA,
    google_object_id   TEXT UNIQUE,
    last_event_message TEXT NOT NULL DEFAULT '',
    updated_at         TIMESTAMPTZ NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_wallet_passes_biz_cust_platform UNIQUE (business_id, customer_id, platform),
    CONSTRAINT chk_wallet_passes_apple_salt CHECK (
        platform <> 'APPLE' OR (auth_token_salt IS NOT NULL AND octet_length(auth_token_salt) >= 16)
    ),
    CONSTRAINT chk_wallet_passes_google_obj CHECK (
        (platform = 'GOOGLE' AND google_object_id IS NOT NULL) OR
        (platform = 'APPLE'  AND google_object_id IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_wallet_passes_business_platform
    ON wallet_passes (business_id, platform);

CREATE TABLE IF NOT EXISTS apple_pass_registrations (
    wallet_pass_id    UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE,
    device_library_id TEXT NOT NULL CHECK (device_library_id ~ '^[A-Za-z0-9_-]{1,128}$'),
    push_token        TEXT NOT NULL CHECK (push_token ~ '^[0-9A-Fa-f]{32,256}$'),
    created_at        TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (wallet_pass_id, device_library_id)
);

CREATE INDEX IF NOT EXISTS idx_apple_pass_registrations_device
    ON apple_pass_registrations (device_library_id);

CREATE TABLE IF NOT EXISTS wallet_push_quota_logs (
    id             UUID PRIMARY KEY,
    wallet_pass_id UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE,
    reason         TEXT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_wallet_push_quota_pass_date
    ON wallet_push_quota_logs (wallet_pass_id, created_at DESC);

CREATE TABLE IF NOT EXISTS wallet_notifications (
    id                UUID PRIMARY KEY,
    wallet_pass_id    UUID NOT NULL REFERENCES wallet_passes(id) ON DELETE CASCADE,
    coupon_id         UUID NOT NULL REFERENCES coupons(id) ON DELETE CASCADE,
    notification_type TEXT NOT NULL CHECK (notification_type IN ('COUPON_EXPIRING')),
    status            TEXT NOT NULL CHECK (status IN ('PENDING', 'SENT', 'FAILED')),
    created_at        TIMESTAMPTZ NOT NULL,
    sent_at           TIMESTAMPTZ,
    CONSTRAINT uq_wallet_notifications_pass_coupon_type UNIQUE (wallet_pass_id, coupon_id, notification_type)
);

-- +goose Down
DROP TABLE IF EXISTS wallet_notifications;
DROP TABLE IF EXISTS wallet_push_quota_logs;
DROP TABLE IF EXISTS apple_pass_registrations;
DROP TABLE IF EXISTS wallet_passes;

ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_brand_color,
    DROP CONSTRAINT IF EXISTS chk_businesses_relevant_text_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_address_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_coords_range,
    DROP CONSTRAINT IF EXISTS chk_businesses_coords_pair,
    DROP COLUMN IF EXISTS brand_color,
    DROP COLUMN IF EXISTS relevant_text,
    DROP COLUMN IF EXISTS address,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude;
