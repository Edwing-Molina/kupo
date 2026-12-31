-- +goose Up
-- Kupo v2.3 — Enlace oficial opcional de Google Maps del negocio (RF14, RF23, ADR 0011)

ALTER TABLE businesses
    ADD COLUMN IF NOT EXISTS maps_url TEXT;

ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_maps_url_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_maps_url_https;

ALTER TABLE businesses
    ADD CONSTRAINT chk_businesses_maps_url_len CHECK (maps_url IS NULL OR char_length(maps_url) <= 500),
    ADD CONSTRAINT chk_businesses_maps_url_https CHECK (maps_url IS NULL OR maps_url ~ '^https://');

-- +goose Down
ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_maps_url_https,
    DROP CONSTRAINT IF EXISTS chk_businesses_maps_url_len,
    DROP COLUMN IF EXISTS maps_url;
