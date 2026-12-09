package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cupones-app/internal/application"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/clock"
	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/vo"
)

// StaffLookupByEmail consulta cuentas de personal para login y refresco.
type StaffLookupByEmail interface {
	GetByEmail(ctx context.Context, email string) (*domainauth.StaffUser, error)
	GetByIDGlobal(ctx context.Context, staffID string) (*domainauth.StaffUser, error)
}

// CustomerAuthenticator consulta clientes por correo, teléfono E.164 o ID para login y refresco.
type CustomerAuthenticator interface {
	GetByEmail(ctx context.Context, email string) (*customer.Customer, error)
	GetByPhone(ctx context.Context, phone vo.Phone) (*customer.Customer, error)
	GetByID(ctx context.Context, customerID string) (*customer.Customer, error)
}

// StoredRefreshToken representa el estado persistido de un refresh token hasheado.
type StoredRefreshToken struct {
	ID        string
	UserID    string
	UserType  string
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// RefreshTokenStore persiste, bloquea, busca y revoca refresh tokens.
type RefreshTokenStore interface {
	CreateToken(ctx context.Context, t StoredRefreshToken) error
	GetTokenByHash(ctx context.Context, tokenHash string) (*StoredRefreshToken, error)
	GetTokenByHashForUpdate(ctx context.Context, tokenHash string) (*StoredRefreshToken, error)
	RevokeByID(ctx context.Context, id string, revokedAt time.Time) error
	RevokeAllForUser(ctx context.Context, userID, userType string) error
}

// TokenSigner emite Access Tokens JWT HS256 y genera Refresh Tokens opacos hasheados.
type TokenSigner interface {
	SignAccessToken(claims domainauth.Claims, now time.Time) (string, error)
	NewRefreshToken() (raw string, hashHex string, err error)
	HashToken(raw string) string
}

// SessionTokens agrupa el par Access + Refresh emitido al autenticar o rotar sesión.
type SessionTokens struct {
	AccessToken  string
	RefreshToken string
	Claims       domainauth.Claims
}

// SessionService orquesta login de Staff/Cliente, rotación de refresh tokens con detección de reuso y logout (RF02).
type SessionService struct {
	tx         application.TxManager
	staff      StaffLookupByEmail
	customers  CustomerAuthenticator
	tokensRepo RefreshTokenStore
	hasher     PasswordHasher
	signer     TokenSigner
	clk        clock.Clock
	ids        clock.IDGenerator
	refreshTTL time.Duration
	dummyHash  string
}

// NewSessionService construye el servicio de sesiones precomputando un hash dummy anti-timing oracle.
func NewSessionService(
	tx application.TxManager,
	staff StaffLookupByEmail,
	customers CustomerAuthenticator,
	tokensRepo RefreshTokenStore,
	hasher PasswordHasher,
	signer TokenSigner,
	clk clock.Clock,
	ids clock.IDGenerator,
	refreshTTL time.Duration,
) *SessionService {
	dummy, _ := hasher.Hash("kupo-dummy-timing-shield-password")
	return &SessionService{
		tx:         tx,
		staff:      staff,
		customers:  customers,
		tokensRepo: tokensRepo,
		hasher:     hasher,
		signer:     signer,
		clk:        clk,
		ids:        ids,
		refreshTTL: refreshTTL,
		dummyHash:  dummy,
	}
}

// LoginStaff autentica cuentas ADMIN y RECEPTION verificando estado ACTIVE sin timing oracle (RF02, RF03).
func (s *SessionService) LoginStaff(ctx context.Context, email, password string) (SessionTokens, error) {
	if len(password) == 0 || len(password) > 128 {
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	u, err := s.staff.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || !u.IsActive() {
		_, _ = s.hasher.Verify(password, s.dummyHash)
		return SessionTokens{}, domainauth.ErrUnauthorized
	}
	ok, err := s.hasher.Verify(password, u.PasswordHash)
	if err != nil || !ok {
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	claims := domainauth.Claims{UserID: u.ID, Role: u.Role, BusinessID: u.BusinessID}
	return s.issueSession(ctx, claims, "STAFF")
}

// LoginCustomer autentica un Cliente mediante correo o teléfono E.164 + contraseña sin timing oracle (RF02).
func (s *SessionService) LoginCustomer(ctx context.Context, identifier, password string) (SessionTokens, error) {
	id := strings.TrimSpace(identifier)
	if id == "" || len(password) == 0 || len(password) > 128 {
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	var c *customer.Customer
	var err error
	if strings.Contains(id, "@") {
		c, err = s.customers.GetByEmail(ctx, strings.ToLower(id))
	} else {
		phone, phoneErr := vo.NewPhone(id)
		if phoneErr != nil {
			_, _ = s.hasher.Verify(password, s.dummyHash)
			return SessionTokens{}, domainauth.ErrUnauthorized
		}
		c, err = s.customers.GetByPhone(ctx, phone)
	}
	if err != nil {
		_, _ = s.hasher.Verify(password, s.dummyHash)
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	ok, err := s.hasher.Verify(password, c.PasswordHash)
	if err != nil || !ok {
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	claims := domainauth.Claims{UserID: c.ID, Role: domainauth.RoleCustomer}
	return s.issueSession(ctx, claims, "CUSTOMER")
}

// Refresh rota el refresh token bajo bloqueo FOR UPDATE; si detecta reuso, revoca todas las sesiones fuera del rollback.
func (s *SessionService) Refresh(ctx context.Context, rawRefreshToken string) (SessionTokens, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return SessionTokens{}, domainauth.ErrUnauthorized
	}

	now := s.clk.Now().UTC()
	hashHex := s.signer.HashToken(rawRefreshToken)

	var out SessionTokens
	var reuseUserID, reuseUserType string

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		stored, err := s.tokensRepo.GetTokenByHashForUpdate(txCtx, hashHex)
		if err != nil {
			return domainauth.ErrUnauthorized
		}

		// Detección de reuso: marcamos usuario para revocar todas sus sesiones fuera de esta transacción abortada.
		if stored.RevokedAt != nil {
			reuseUserID = stored.UserID
			reuseUserType = stored.UserType
			return domainauth.ErrUnauthorized
		}
		if !stored.ExpiresAt.After(now) {
			return domainauth.ErrUnauthorized
		}

		if err := s.tokensRepo.RevokeByID(txCtx, stored.ID, now); err != nil {
			return domainauth.ErrUnauthorized
		}

		var claims domainauth.Claims
		switch stored.UserType {
		case "STAFF":
			u, err := s.staff.GetByIDGlobal(txCtx, stored.UserID)
			if err != nil || !u.IsActive() {
				return domainauth.ErrUnauthorized
			}
			claims = domainauth.Claims{UserID: u.ID, Role: u.Role, BusinessID: u.BusinessID}
		case "CUSTOMER":
			c, err := s.customers.GetByID(txCtx, stored.UserID)
			if err != nil {
				return domainauth.ErrUnauthorized
			}
			claims = domainauth.Claims{UserID: c.ID, Role: domainauth.RoleCustomer}
		default:
			return domainauth.ErrUnauthorized
		}

		issued, err := s.issueSessionInTx(txCtx, claims, stored.UserType, now)
		if err != nil {
			return err
		}
		out = issued
		return nil
	})
	if err != nil {
		if reuseUserID != "" {
			// Ejecutar en el contexto externo para que la revocación global persista tras el rollback.
			_ = s.tokensRepo.RevokeAllForUser(ctx, reuseUserID, reuseUserType)
		}
		return SessionTokens{}, err
	}
	return out, nil
}

// Logout revoca el refresh token actual si existe.
func (s *SessionService) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	stored, err := s.tokensRepo.GetTokenByHash(ctx, s.signer.HashToken(rawRefreshToken))
	if err != nil {
		return nil
	}
	_ = s.tokensRepo.RevokeByID(ctx, stored.ID, s.clk.Now().UTC())
	return nil
}

func (s *SessionService) issueSession(ctx context.Context, claims domainauth.Claims, userType string) (SessionTokens, error) {
	now := s.clk.Now().UTC()
	var out SessionTokens
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		issued, err := s.issueSessionInTx(txCtx, claims, userType, now)
		if err != nil {
			return err
		}
		out = issued
		return nil
	})
	if err != nil {
		return SessionTokens{}, err
	}
	return out, nil
}

func (s *SessionService) issueSessionInTx(ctx context.Context, claims domainauth.Claims, userType string, now time.Time) (SessionTokens, error) {
	access, err := s.signer.SignAccessToken(claims, now)
	if err != nil {
		return SessionTokens{}, fmt.Errorf("sign access token: %w", err)
	}
	rawRefresh, hashHex, err := s.signer.NewRefreshToken()
	if err != nil {
		return SessionTokens{}, fmt.Errorf("new refresh token: %w", err)
	}
	tokenID, err := s.ids.NewID()
	if err != nil {
		return SessionTokens{}, fmt.Errorf("new refresh token id: %w", err)
	}

	err = s.tokensRepo.CreateToken(ctx, StoredRefreshToken{
		ID:        tokenID,
		UserID:    claims.UserID,
		UserType:  userType,
		TokenHash: hashHex,
		ExpiresAt: now.Add(s.refreshTTL),
		CreatedAt: now,
	})
	if err != nil {
		return SessionTokens{}, fmt.Errorf("store refresh token: %w", err)
	}

	return SessionTokens{
		AccessToken:  access,
		RefreshToken: rawRefresh,
		Claims:       claims,
	}, nil
}
