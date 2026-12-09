-- +goose Up
-- Kupo — Esquema relacional inicial multi-negocio (ADR 0002)

CREATE TABLE IF NOT EXISTS businesses (
    id          UUID PRIMARY KEY,
    name        TEXT NOT NULL CHECK (length(trim(name)) > 0 AND length(name) <= 120),
    currency    CHAR(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    timezone    TEXT NOT NULL CHECK (length(trim(timezone)) > 0),
    created_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS staff_users (
    id            UUID PRIMARY KEY,
    business_id   UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    name          TEXT NOT NULL CHECK (length(trim(name)) > 0),
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('ADMIN', 'RECEPTION')),
    status        TEXT NOT NULL CHECK (status IN ('ACTIVE', 'INACTIVE')),
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_staff_users_business_id
    ON staff_users (business_id);

CREATE TABLE IF NOT EXISTS customers (
    id            UUID PRIMARY KEY,
    name          TEXT NOT NULL CHECK (length(trim(name)) > 0),
    phone         TEXT NOT NULL UNIQUE CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
    email         TEXT UNIQUE,
    password_hash TEXT NOT NULL,
    qr_token      UUID NOT NULL UNIQUE,
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS business_customers (
    business_id UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (business_id, customer_id)
);

CREATE INDEX IF NOT EXISTS idx_business_customers_customer_id
    ON business_customers (customer_id);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL,
    user_type  TEXT NOT NULL CHECK (user_type IN ('STAFF', 'CUSTOMER')),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_active_user
    ON refresh_tokens (user_id, user_type)
    WHERE revoked_at IS NULL;

CREATE TABLE IF NOT EXISTS loyalty_programs (
    business_id        UUID PRIMARY KEY REFERENCES businesses(id) ON DELETE CASCADE,
    stamps_goal        INT NOT NULL CHECK (stamps_goal > 0),
    reward_type        TEXT NOT NULL CHECK (reward_type IN ('PERCENTAGE', 'FIXED_AMOUNT', 'FREE_REWARD')),
    reward_value       BIGINT,
    reward_currency    CHAR(3),
    reward_title       TEXT,
    reward_valid_days  INT NOT NULL CHECK (reward_valid_days > 0),
    stamp_exp_value    INT,
    stamp_exp_unit     TEXT CHECK (stamp_exp_unit IN ('DAYS', 'WEEKS', 'MONTHS', 'YEARS')),
    max_stamps_per_day INT CHECK (max_stamps_per_day IS NULL OR max_stamps_per_day >= 1),
    updated_at         TIMESTAMPTZ NOT NULL,
    CONSTRAINT chk_loyalty_stamp_exp_pair CHECK ((stamp_exp_value IS NULL) = (stamp_exp_unit IS NULL)),
    CONSTRAINT chk_loyalty_stamp_exp_pos  CHECK (stamp_exp_value IS NULL OR stamp_exp_value > 0),
    CONSTRAINT chk_loyalty_reward_config  CHECK (
        (reward_type = 'PERCENTAGE'   AND reward_value BETWEEN 1 AND 100) OR
        (reward_type = 'FIXED_AMOUNT' AND reward_value > 0 AND reward_currency IS NOT NULL) OR
        (reward_type = 'FREE_REWARD'  AND reward_title IS NOT NULL AND length(trim(reward_title)) > 0)
    )
);

CREATE TABLE IF NOT EXISTS coupons (
    id                  UUID PRIMARY KEY,
    business_id         UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id         UUID REFERENCES customers(id) ON DELETE CASCADE,
    code                TEXT NOT NULL CHECK (code ~ '^[A-Z0-9_-]{3,32}$'),
    is_public           BOOLEAN NOT NULL DEFAULT FALSE,
    discount_type       TEXT NOT NULL CHECK (discount_type IN ('PERCENTAGE', 'FIXED_AMOUNT', 'FREE_REWARD')),
    discount_value      BIGINT,
    currency            CHAR(3),
    reward_title        TEXT,
    min_order_amount    BIGINT NOT NULL DEFAULT 0 CHECK (min_order_amount >= 0),
    max_discount_amount BIGINT CHECK (max_discount_amount IS NULL OR max_discount_amount > 0),
    max_uses            INT NOT NULL CHECK (max_uses > 0),
    used_count          INT NOT NULL DEFAULT 0 CHECK (used_count >= 0 AND used_count <= max_uses),
    starts_at           TIMESTAMPTZ NOT NULL,
    expires_at          TIMESTAMPTZ NOT NULL,
    status              TEXT NOT NULL CHECK (status IN ('ACTIVE', 'REVOKED')),
    created_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_coupons_business_code UNIQUE (business_id, code),
    CONSTRAINT chk_coupons_dates        CHECK (expires_at > starts_at),
    CONSTRAINT chk_coupons_personal     CHECK (customer_id IS NULL OR is_public = FALSE),
    CONSTRAINT chk_coupons_discount     CHECK (
        (discount_type = 'PERCENTAGE'   AND discount_value BETWEEN 1 AND 100) OR
        (discount_type = 'FIXED_AMOUNT' AND discount_value > 0 AND currency IS NOT NULL) OR
        (discount_type = 'FREE_REWARD'  AND reward_title IS NOT NULL AND length(trim(reward_title)) > 0)
    )
);

CREATE INDEX IF NOT EXISTS idx_coupons_customer_id
    ON coupons (customer_id)
    WHERE customer_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_coupons_public_active
    ON coupons (business_id, expires_at)
    WHERE is_public = TRUE AND status = 'ACTIVE';

CREATE TABLE IF NOT EXISTS stamps (
    id                         UUID PRIMARY KEY,
    business_id                UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id                UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    granted_by_staff_id        UUID NOT NULL REFERENCES staff_users(id),
    idempotency_key            TEXT NOT NULL,
    expires_at                 TIMESTAMPTZ,
    consumed_at                TIMESTAMPTZ,
    reward_coupon_id           UUID REFERENCES coupons(id),
    triggered_reward_coupon_id UUID REFERENCES coupons(id),
    created_at                 TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_stamps_business_idempotency UNIQUE (business_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_stamps_daily_sargable
    ON stamps (business_id, customer_id, created_at);

CREATE INDEX IF NOT EXISTS idx_stamps_active_fefo
    ON stamps (business_id, customer_id, expires_at ASC NULLS LAST, created_at ASC)
    WHERE consumed_at IS NULL;

CREATE TABLE IF NOT EXISTS redemptions (
    id                   UUID PRIMARY KEY,
    business_id          UUID NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    coupon_id            UUID NOT NULL REFERENCES coupons(id),
    customer_id          UUID NOT NULL REFERENCES customers(id),
    redeemed_by_staff_id UUID NOT NULL REFERENCES staff_users(id),
    idempotency_key      TEXT NOT NULL,
    order_amount         BIGINT NOT NULL CHECK (order_amount >= 0),
    discount_amount      BIGINT NOT NULL CHECK (discount_amount >= 0),
    final_amount         BIGINT NOT NULL CHECK (final_amount >= 0),
    currency             CHAR(3),
    redeemed_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_redemptions_coupon_customer     UNIQUE (coupon_id, customer_id),
    CONSTRAINT uq_redemptions_business_idempotency UNIQUE (business_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_redemptions_business_date
    ON redemptions (business_id, redeemed_at DESC);

CREATE INDEX IF NOT EXISTS idx_redemptions_customer_date
    ON redemptions (customer_id, redeemed_at DESC);

-- +goose Down
DROP TABLE IF EXISTS redemptions;
DROP TABLE IF EXISTS stamps;
DROP TABLE IF EXISTS coupons;
DROP TABLE IF EXISTS loyalty_programs;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS business_customers;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS staff_users;
DROP TABLE IF EXISTS businesses;
