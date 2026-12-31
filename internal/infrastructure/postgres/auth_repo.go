package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	appauth "cupones-app/internal/application/auth"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BusinessRepo persiste y consulta negocios físicos (tenants).
type BusinessRepo struct {
	pool *pgxpool.Pool
}

// NewBusinessRepo crea el repositorio PostgreSQL de negocios.
func NewBusinessRepo(pool *pgxpool.Pool) *BusinessRepo { return &BusinessRepo{pool: pool} }

// Create inserta un nuevo negocio.
func (r *BusinessRepo) Create(ctx context.Context, b *business.Business) error {
	const q = `INSERT INTO businesses (id, name, currency, timezone, created_at) VALUES ($1, $2, $3, $4, $5)`
	_, err := querier(ctx, r.pool).Exec(ctx, q, b.ID, b.Name, string(b.Currency), b.Timezone, b.CreatedAt.UTC())
	return err
}

// GetByID obtiene un negocio por su UUID incluyendo ubicación principal, marca y activos visuales (RF14, RF20, RF23).
func (r *BusinessRepo) GetByID(ctx context.Context, businessID string) (*business.Business, error) {
	const q = `
		SELECT id, name, currency, timezone, latitude, longitude,
		       COALESCE(address, ''), COALESCE(relevant_text, ''), COALESCE(maps_url, ''), COALESCE(brand_color, ''),
		       COALESCE(logo_url, ''), COALESCE(logo_object_key, ''),
		       COALESCE(hero_image_url, ''), COALESCE(hero_object_key, ''),
		       created_at
		FROM businesses
		WHERE id = $1`
	var (
		b                              business.Business
		currency                       string
		lat, lng                       *float64
		addr, relText, mapsURL, bColor string
	)
	err := querier(ctx, r.pool).QueryRow(ctx, q, businessID).Scan(
		&b.ID, &b.Name, &currency, &b.Timezone, &lat, &lng, &addr, &relText, &mapsURL, &bColor,
		&b.LogoURL, &b.LogoObjectKey, &b.HeroImageURL, &b.HeroObjectKey,
		&b.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, business.ErrBusinessNotFound
	}
	if err != nil {
		return nil, err
	}
	b.Currency = vo.Currency(strings.TrimSpace(currency))
	loc, locErr := business.NewLocationWithMapsURL(lat, lng, addr, relText, mapsURL)
	if locErr == nil {
		b.Location = loc
	}
	color, colErr := vo.NewBrandColor(bColor)
	if colErr != nil {
		color = vo.DefaultBrandColor()
	}
	b.BrandColor = color
	b.CreatedAt = b.CreatedAt.UTC()
	return &b, nil
}

// UpdateAssets persiste las URLs públicas y claves inmutables de logo y hero banner (RF20).
func (r *BusinessRepo) UpdateAssets(ctx context.Context, b *business.Business) error {
	const q = `
		UPDATE businesses
		SET logo_url = $2,
		    logo_object_key = $3,
		    hero_image_url = $4,
		    hero_object_key = $5
		WHERE id = $1`

	nullable := func(s string) *string {
		if strings.TrimSpace(s) == "" {
			return nil
		}
		v := strings.TrimSpace(s)
		return &v
	}

	tag, err := querier(ctx, r.pool).Exec(ctx, q,
		b.ID,
		nullable(b.LogoURL),
		nullable(b.LogoObjectKey),
		nullable(b.HeroImageURL),
		nullable(b.HeroObjectKey),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return business.ErrBusinessNotFound
	}
	return nil
}

// UpdateProfile actualiza ubicación principal (geofencing), enlace Maps y color de marca del negocio (RF14/RF23).
func (r *BusinessRepo) UpdateProfile(ctx context.Context, b *business.Business) error {
	const q = `
		UPDATE businesses
		SET latitude = $2,
		    longitude = $3,
		    address = $4,
		    relevant_text = $5,
		    maps_url = $6,
		    brand_color = $7
		WHERE id = $1`

	var (
		lat, lng *float64
		addr     *string
		relText  *string
		mapsURL  *string
		color    *string
	)
	if b.Location != nil {
		if b.Location.Coordinates != nil {
			la := b.Location.Coordinates.Latitude
			ln := b.Location.Coordinates.Longitude
			lat = &la
			lng = &ln
		}
		if b.Location.Address != "" {
			v := b.Location.Address
			addr = &v
		}
		if b.Location.RelevantText != "" {
			v := b.Location.RelevantText
			relText = &v
		}
		if b.Location.MapsURL != "" {
			v := b.Location.MapsURL.String()
			mapsURL = &v
		}
	}
	if b.BrandColor != "" {
		c := b.BrandColor.String()
		color = &c
	}

	tag, err := querier(ctx, r.pool).Exec(ctx, q, b.ID, lat, lng, addr, relText, mapsURL, color)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return business.ErrBusinessNotFound
	}
	return nil
}

// StaffRepo persiste y consulta cuentas de Administrador y Recepción.
type StaffRepo struct {
	pool *pgxpool.Pool
}

// NewStaffRepo crea el repositorio PostgreSQL de personal.
func NewStaffRepo(pool *pgxpool.Pool) *StaffRepo { return &StaffRepo{pool: pool} }

// Create inserta una cuenta de personal validando unicidad de correo.
func (r *StaffRepo) Create(ctx context.Context, u *domainauth.StaffUser) error {
	const q = `
		INSERT INTO staff_users (id, business_id, name, email, password_hash, role, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		u.ID, u.BusinessID, u.Name, u.Email, u.PasswordHash, string(u.Role), string(u.Status), u.CreatedAt.UTC(),
	)
	if isUniqueViolation(err, "") {
		return appauth.ErrEmailAlreadyExists
	}
	return err
}

// GetByID consulta una cuenta de personal estrictamente aislada al businessID.
func (r *StaffRepo) GetByID(ctx context.Context, businessID, staffID string) (*domainauth.StaffUser, error) {
	const q = `
		SELECT id, business_id, name, email, password_hash, role, status, created_at
		FROM staff_users
		WHERE business_id = $1 AND id = $2`
	return scanStaff(querier(ctx, r.pool).QueryRow(ctx, q, businessID, staffID))
}

// GetByEmail consulta una cuenta de personal por correo normalizado para login (RF02).
func (r *StaffRepo) GetByEmail(ctx context.Context, email string) (*domainauth.StaffUser, error) {
	const q = `
		SELECT id, business_id, name, email, password_hash, role, status, created_at
		FROM staff_users
		WHERE LOWER(TRIM(email)) = $1`
	return scanStaff(querier(ctx, r.pool).QueryRow(ctx, q, strings.ToLower(strings.TrimSpace(email))))
}

// GetByIDGlobal consulta una cuenta de personal por PK para rotación de sesión (RF02).
func (r *StaffRepo) GetByIDGlobal(ctx context.Context, staffID string) (*domainauth.StaffUser, error) {
	const q = `
		SELECT id, business_id, name, email, password_hash, role, status, created_at
		FROM staff_users
		WHERE id = $1`
	return scanStaff(querier(ctx, r.pool).QueryRow(ctx, q, staffID))
}

// GetStatusByID consulta el estado actual de un staff por PK para RequireActiveStaff (ADR 0003).
func (r *StaffRepo) GetStatusByID(ctx context.Context, staffID string) (domainauth.StaffStatus, error) {
	const q = `SELECT status FROM staff_users WHERE id = $1`
	var status string
	err := querier(ctx, r.pool).QueryRow(ctx, q, staffID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", appauth.ErrStaffNotFound
	}
	if err != nil {
		return "", err
	}
	return domainauth.StaffStatus(status), nil
}

// ListByBusiness devuelve todo el personal perteneciente al negocio.
func (r *StaffRepo) ListByBusiness(ctx context.Context, businessID string) ([]*domainauth.StaffUser, error) {
	const q = `
		SELECT id, business_id, name, email, password_hash, role, status, created_at
		FROM staff_users
		WHERE business_id = $1
		ORDER BY created_at ASC`
	rows, err := querier(ctx, r.pool).Query(ctx, q, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domainauth.StaffUser
	for rows.Next() {
		u, err := scanStaff(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateStatus actualiza el estado (ACTIVE/INACTIVE) de una cuenta de personal del negocio.
func (r *StaffRepo) UpdateStatus(ctx context.Context, businessID, staffID string, status domainauth.StaffStatus) error {
	const q = `UPDATE staff_users SET status = $3 WHERE business_id = $1 AND id = $2`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, businessID, staffID, string(status))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return appauth.ErrStaffNotFound
	}
	return nil
}

// UpdatePasswordHash actualiza el hash Argon2id de la contraseña de un usuario de personal.
func (r *StaffRepo) UpdatePasswordHash(ctx context.Context, staffID, passwordHash string) error {
	const q = `UPDATE staff_users SET password_hash = $2 WHERE id = $1`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, staffID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return appauth.ErrStaffNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanStaff(row scanner) (*domainauth.StaffUser, error) {
	var u domainauth.StaffUser
	var role, status string
	err := row.Scan(&u.ID, &u.BusinessID, &u.Name, &u.Email, &u.PasswordHash, &role, &status, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, appauth.ErrStaffNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Role = domainauth.Role(role)
	u.Status = domainauth.StaffStatus(status)
	u.CreatedAt = u.CreatedAt.UTC()
	return &u, nil
}

// RefreshToken representa un registro persistido de refresh token hasheado.
type RefreshToken struct {
	ID        string
	UserID    string
	UserType  string
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// RefreshTokenRepo gestiona el ciclo de vida y revocación de refresh tokens.
type RefreshTokenRepo struct {
	pool *pgxpool.Pool
}

// NewRefreshTokenRepo construye el repositorio de refresh tokens.
func NewRefreshTokenRepo(pool *pgxpool.Pool) *RefreshTokenRepo {
	return &RefreshTokenRepo{pool: pool}
}

// CreateToken implementa auth.RefreshTokenStore almacenando un refresh token hasheado.
func (r *RefreshTokenRepo) CreateToken(ctx context.Context, t appauth.StoredRefreshToken) error {
	return r.Create(ctx, RefreshToken{
		ID:        t.ID,
		UserID:    t.UserID,
		UserType:  t.UserType,
		TokenHash: t.TokenHash,
		ExpiresAt: t.ExpiresAt,
		RevokedAt: t.RevokedAt,
		CreatedAt: t.CreatedAt,
	})
}

// GetTokenByHash implementa auth.RefreshTokenStore buscando un refresh token por hash SHA-256.
func (r *RefreshTokenRepo) GetTokenByHash(ctx context.Context, tokenHash string) (*appauth.StoredRefreshToken, error) {
	return r.getTokenByHash(ctx, tokenHash, false)
}

// GetTokenByHashForUpdate bloquea la fila del refresh token (FOR UPDATE) para rotación atómica.
func (r *RefreshTokenRepo) GetTokenByHashForUpdate(ctx context.Context, tokenHash string) (*appauth.StoredRefreshToken, error) {
	return r.getTokenByHash(ctx, tokenHash, true)
}

func (r *RefreshTokenRepo) getTokenByHash(ctx context.Context, tokenHash string, forUpdate bool) (*appauth.StoredRefreshToken, error) {
	t, err := r.getByHash(ctx, tokenHash, forUpdate)
	if err != nil {
		return nil, err
	}
	return &appauth.StoredRefreshToken{
		ID:        t.ID,
		UserID:    t.UserID,
		UserType:  t.UserType,
		TokenHash: t.TokenHash,
		ExpiresAt: t.ExpiresAt,
		RevokedAt: t.RevokedAt,
		CreatedAt: t.CreatedAt,
	}, nil
}

// Create almacena un refresh token hasheado (SHA-256).
func (r *RefreshTokenRepo) Create(ctx context.Context, t RefreshToken) error {
	const q = `
		INSERT INTO refresh_tokens (id, user_id, user_type, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := querier(ctx, r.pool).Exec(ctx, q,
		t.ID, t.UserID, t.UserType, t.TokenHash, t.ExpiresAt.UTC(), t.CreatedAt.UTC(),
	)
	return err
}

// GetByHash busca un refresh token por su hash SHA-256.
func (r *RefreshTokenRepo) GetByHash(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	return r.getByHash(ctx, tokenHash, false)
}

func (r *RefreshTokenRepo) getByHash(ctx context.Context, tokenHash string, forUpdate bool) (*RefreshToken, error) {
	q := `
		SELECT id, user_id, user_type, token_hash, expires_at, revoked_at, created_at
		FROM refresh_tokens
		WHERE token_hash = $1`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	var t RefreshToken
	err := querier(ctx, r.pool).QueryRow(ctx, q, tokenHash).Scan(
		&t.ID, &t.UserID, &t.UserType, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainauth.ErrUnauthorized
	}
	if err != nil {
		return nil, fmt.Errorf("get refresh token: %w", err)
	}
	t.ExpiresAt = t.ExpiresAt.UTC()
	t.CreatedAt = t.CreatedAt.UTC()
	return &t, nil
}

// RevokeByID marca como revocado un refresh token específico verificando que siga activo.
func (r *RefreshTokenRepo) RevokeByID(ctx context.Context, id string, revokedAt time.Time) error {
	const q = `UPDATE refresh_tokens SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`
	tag, err := querier(ctx, r.pool).Exec(ctx, q, id, revokedAt.UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domainauth.ErrUnauthorized
	}
	return nil
}

// RevokeAllForUser revoca todos los refresh tokens activos de un usuario (al desactivar o detectar reuso).
func (r *RefreshTokenRepo) RevokeAllForUser(ctx context.Context, userID, userType string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE user_id = $1 AND user_type = $2 AND revoked_at IS NULL`
	_, err := querier(ctx, r.pool).Exec(ctx, q, userID, userType)
	return err
}
