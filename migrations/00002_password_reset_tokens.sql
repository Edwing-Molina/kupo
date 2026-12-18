-- +goose Up
-- Tokens de recuperación de contraseña de un solo uso (expiran en 30 min)

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL,
    user_type  TEXT NOT NULL CHECK (user_type IN ('STAFF', 'CUSTOMER')),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_password_reset_tokens_active_user
    ON password_reset_tokens (user_id, user_type)
    WHERE used_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS password_reset_tokens;
