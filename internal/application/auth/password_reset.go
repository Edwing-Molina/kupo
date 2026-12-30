package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"cupones-app/internal/application"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/clock"
	"cupones-app/internal/domain/customer"
)

const (
	// PasswordResetTTL es la vigencia máxima de un enlace de recuperación de contraseña.
	PasswordResetTTL = 30 * time.Minute
	// passwordResetEmailTimeout acota el tiempo máximo de envío SMTP (RNF11 / ADR 0006).
	passwordResetEmailTimeout = 5 * time.Second
)

var (
	// ErrInvalidResetToken indica que el token de recuperación no existe, expiró o ya fue utilizado.
	ErrInvalidResetToken = errors.New("invalid or expired password reset token")
	// ErrResetWeakPassword indica que la nueva contraseña está fuera del rango seguro [8, 128] bytes.
	ErrResetWeakPassword = errors.New("password must be between 8 and 128 characters")
)

// EmailSender envía correos transaccionales (puerto de salida).
type EmailSender interface {
	SendPasswordReset(ctx context.Context, toEmail, resetURL string) error
}

// PasswordResetToken representa un token de recuperación persistido (solo hash SHA-256).
type PasswordResetToken struct {
	ID        string
	UserID    string
	UserType  string // "STAFF" o "CUSTOMER"
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// PasswordResetStore gestiona tokens de recuperación de un solo uso.
type PasswordResetStore interface {
	CreateResetToken(ctx context.Context, t PasswordResetToken) error
	ConsumeResetToken(ctx context.Context, tokenHash string, now time.Time) (*PasswordResetToken, error)
	InvalidateResetTokensForUser(ctx context.Context, userID, userType string, now time.Time) error
}

// StaffPasswordUpdater permite consultar staff por correo y actualizar su hash de contraseña.
type StaffPasswordUpdater interface {
	GetByEmail(ctx context.Context, email string) (*domainauth.StaffUser, error)
	UpdatePasswordHash(ctx context.Context, staffID, passwordHash string) error
}

// CustomerPasswordUpdater permite consultar clientes por correo y actualizar su hash de contraseña.
type CustomerPasswordUpdater interface {
	GetByEmail(ctx context.Context, email string) (*customer.Customer, error)
	UpdatePasswordHash(ctx context.Context, customerID, passwordHash string) error
}

// ResetTokenGenerator genera y hashea tokens criptográficos opacos.
type ResetTokenGenerator interface {
	NewRefreshToken() (raw string, hashHex string, err error)
	HashToken(raw string) string
}

// PasswordResetService orquesta la solicitud y confirmación de recuperación de contraseña.
type PasswordResetService struct {
	tx         application.TxManager
	staff      StaffPasswordUpdater
	customers  CustomerPasswordUpdater
	resetStore PasswordResetStore
	tokensRepo RefreshTokenStore
	hasher     PasswordHasher
	tokGen     ResetTokenGenerator
	mailer     EmailSender
	clk        clock.Clock
	ids        clock.IDGenerator
	appBaseURL string
	logger     *slog.Logger
}

// SetLogger configura opcionalmente un logger estructurado para registrar errores técnicos SMTP sin PII/tokens.
func (s *PasswordResetService) SetLogger(l *slog.Logger) {
	s.logger = l
}

// NewPasswordResetService construye el servicio de recuperación de contraseña.
func NewPasswordResetService(
	tx application.TxManager,
	staff StaffPasswordUpdater,
	customers CustomerPasswordUpdater,
	resetStore PasswordResetStore,
	tokensRepo RefreshTokenStore,
	hasher PasswordHasher,
	tokGen ResetTokenGenerator,
	mailer EmailSender,
	clk clock.Clock,
	ids clock.IDGenerator,
	appBaseURL string,
) *PasswordResetService {
	return &PasswordResetService{
		tx:         tx,
		staff:      staff,
		customers:  customers,
		resetStore: resetStore,
		tokensRepo: tokensRepo,
		hasher:     hasher,
		tokGen:     tokGen,
		mailer:     mailer,
		clk:        clk,
		ids:        ids,
		appBaseURL: strings.TrimRight(strings.TrimSpace(appBaseURL), "/"),
	}
}

// RequestReset inicia el flujo de recuperación de contraseña.
// Por seguridad (anti-enumeración), devuelve nil si el correo no pertenece a ninguna cuenta activa.
func (s *PasswordResetService) RequestReset(ctx context.Context, rawEmail string) error {
	normalized := strings.ToLower(strings.TrimSpace(rawEmail))
	if normalized == "" {
		return domainauth.ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || !strings.EqualFold(parsed.Address, normalized) || !strings.Contains(normalized, "@") {
		return domainauth.ErrInvalidEmail
	}

	userID, userType, found, err := s.findAccountByEmail(ctx, normalized)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	rawToken, tokenHash, err := s.tokGen.NewRefreshToken()
	if err != nil {
		return fmt.Errorf("generate reset token: %w", err)
	}
	tokenID, err := s.ids.NewID()
	if err != nil {
		return fmt.Errorf("generate reset token id: %w", err)
	}

	now := s.clk.Now().UTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.resetStore.InvalidateResetTokensForUser(txCtx, userID, userType, now); err != nil {
			return fmt.Errorf("invalidate previous reset tokens: %w", err)
		}
		return s.resetStore.CreateResetToken(txCtx, PasswordResetToken{
			ID:        tokenID,
			UserID:    userID,
			UserType:  userType,
			TokenHash: tokenHash,
			ExpiresAt: now.Add(PasswordResetTTL),
			CreatedAt: now,
		})
	})
	if err != nil {
		return err
	}

	resetURL := fmt.Sprintf("%s/reset-password?token=%s", s.appBaseURL, rawToken)
	sendCtx, cancel := context.WithTimeout(ctx, passwordResetEmailTimeout)
	defer cancel()
	if err := s.mailer.SendPasswordReset(sendCtx, normalized, resetURL); err != nil {
		// Anti-enumeración (RF13 / ADR 0006): no exponer fallos SMTP como oráculo de existencia ni loggear token/URL.
		if s.logger != nil {
			s.logger.Warn("password reset email delivery failed", "err", err)
		}
		return nil
	}
	return nil
}

// ResetPassword valida y consume atómicamente el token, actualiza la contraseña y revoca sesiones activas.
func (s *PasswordResetService) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return ErrInvalidResetToken
	}
	if len(newPassword) < 8 || len(newPassword) > 128 {
		return ErrResetWeakPassword
	}

	newHash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}

	tokenHash := s.tokGen.HashToken(trimmed)
	now := s.clk.Now().UTC()

	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		tok, err := s.resetStore.ConsumeResetToken(txCtx, tokenHash, now)
		if err != nil {
			return err
		}

		switch tok.UserType {
		case "STAFF":
			if err := s.staff.UpdatePasswordHash(txCtx, tok.UserID, newHash); err != nil {
				return fmt.Errorf("update staff password: %w", err)
			}
		case "CUSTOMER":
			if err := s.customers.UpdatePasswordHash(txCtx, tok.UserID, newHash); err != nil {
				return fmt.Errorf("update customer password: %w", err)
			}
		default:
			return ErrInvalidResetToken
		}

		if err := s.tokensRepo.RevokeAllForUser(txCtx, tok.UserID, tok.UserType); err != nil {
			return fmt.Errorf("revoke active sessions: %w", err)
		}
		return nil
	})
}

func (s *PasswordResetService) findAccountByEmail(ctx context.Context, email string) (string, string, bool, error) {
	st, err := s.staff.GetByEmail(ctx, email)
	if err == nil && st != nil && st.Status == domainauth.StaffStatusActive {
		return st.ID, "STAFF", true, nil
	}
	if err != nil && !errors.Is(err, ErrStaffNotFound) {
		return "", "", false, fmt.Errorf("lookup staff by email: %w", err)
	}

	cust, err := s.customers.GetByEmail(ctx, email)
	if err == nil && cust != nil {
		return cust.ID, "CUSTOMER", true, nil
	}
	if err != nil && !errors.Is(err, customer.ErrCustomerNotFound) {
		return "", "", false, fmt.Errorf("lookup customer by email: %w", err)
	}

	return "", "", false, nil
}
