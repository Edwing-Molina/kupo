package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	appauth "cupones-app/internal/application/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PasswordResetRepo persiste y consume atómicamente tokens de recuperación de contraseña en PostgreSQL.
type PasswordResetRepo struct {
	pool *pgxpool.Pool
}

// NewPasswordResetRepo construye el repositorio de tokens de recuperación.
func NewPasswordResetRepo(pool *pgxpool.Pool) *PasswordResetRepo {
	return &PasswordResetRepo{pool: pool}
}

// CreateResetToken inserta un nuevo token hasheado de recuperación.
func (r *PasswordResetRepo) CreateResetToken(ctx context.Context, t appauth.PasswordResetToken) error {
	const q = `
		INSERT INTO password_reset_tokens (id, user_id, user_type, token_hash, expires_at, used_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		t.ID, t.UserID, t.UserType, t.TokenHash, t.ExpiresAt, t.UsedAt, t.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert password reset token: %w", err)
	}
	return nil
}

// ConsumeResetToken marca atómicamente como usado un token vigente y devuelve sus datos.
func (r *PasswordResetRepo) ConsumeResetToken(ctx context.Context, tokenHash string, now time.Time) (*appauth.PasswordResetToken, error) {
	const q = `
		UPDATE password_reset_tokens
		SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		RETURNING id, user_id, user_type, token_hash, expires_at, used_at, created_at
	`
	var t appauth.PasswordResetToken
	err := querier(ctx, r.pool).QueryRow(ctx, q, tokenHash, now).Scan(
		&t.ID, &t.UserID, &t.UserType, &t.TokenHash, &t.ExpiresAt, &t.UsedAt, &t.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, appauth.ErrInvalidResetToken
	}
	if err != nil {
		return nil, fmt.Errorf("consume password reset token: %w", err)
	}
	return &t, nil
}

// InvalidateResetTokensForUser marca como usados los tokens pendientes anteriores del mismo usuario.
func (r *PasswordResetRepo) InvalidateResetTokensForUser(ctx context.Context, userID, userType string, now time.Time) error {
	const q = `
		UPDATE password_reset_tokens
		SET used_at = $3
		WHERE user_id = $1 AND user_type = $2 AND used_at IS NULL
	`
	if _, err := querier(ctx, r.pool).Exec(ctx, q, userID, userType, now); err != nil {
		return fmt.Errorf("invalidate password reset tokens: %w", err)
	}
	return nil
}
