-- +goose Up
-- Kupo v2.1 — Imágenes de marca del negocio (logo y hero banner) en Object Storage S3/R2 (ADR 0009)

ALTER TABLE businesses
    ADD COLUMN IF NOT EXISTS logo_url TEXT,
    ADD COLUMN IF NOT EXISTS logo_object_key TEXT,
    ADD COLUMN IF NOT EXISTS hero_image_url TEXT,
    ADD COLUMN IF NOT EXISTS hero_object_key TEXT;

ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_logo_pair,
    DROP CONSTRAINT IF EXISTS chk_businesses_hero_pair,
    DROP CONSTRAINT IF EXISTS chk_businesses_logo_url_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_hero_url_len;

ALTER TABLE businesses
    ADD CONSTRAINT chk_businesses_logo_pair CHECK ((logo_url IS NULL) = (logo_object_key IS NULL)),
    ADD CONSTRAINT chk_businesses_hero_pair CHECK ((hero_image_url IS NULL) = (hero_object_key IS NULL)),
    ADD CONSTRAINT chk_businesses_logo_url_len CHECK (logo_url IS NULL OR char_length(logo_url) <= 500),
    ADD CONSTRAINT chk_businesses_hero_url_len CHECK (hero_image_url IS NULL OR char_length(hero_image_url) <= 500);

-- +goose Down
ALTER TABLE businesses
    DROP CONSTRAINT IF EXISTS chk_businesses_hero_url_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_logo_url_len,
    DROP CONSTRAINT IF EXISTS chk_businesses_hero_pair,
    DROP CONSTRAINT IF EXISTS chk_businesses_logo_pair,
    DROP COLUMN IF EXISTS hero_object_key,
    DROP COLUMN IF EXISTS hero_image_url,
    DROP COLUMN IF EXISTS logo_object_key,
    DROP COLUMN IF EXISTS logo_url;
