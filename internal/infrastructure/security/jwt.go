package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	domainauth "cupones-app/internal/domain/auth"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// AccessTokenTTL define el tiempo de vida corto del JWT de acceso (ADR 0003).
	AccessTokenTTL = 15 * time.Minute
	// RefreshTokenTTL define el tiempo de vida del refresh token opaco rotativo.
	RefreshTokenTTL = 7 * 24 * time.Hour
)

type jwtClaims struct {
	Role       domainauth.Role `json:"role"`
	BusinessID string          `json:"bid,omitempty"`
	jwt.RegisteredClaims
}

// JWTManager emite y verifica Access Tokens HS256 y Refresh Tokens opacos hasheados con SHA-256.
type JWTManager struct {
	secret []byte
}

// NewJWTManager valida un secreto mínimo de 32 bytes y construye el gestor JWT HS256.
func NewJWTManager(secret string) (*JWTManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	return &JWTManager{secret: []byte(secret)}, nil
}

// SignAccessToken firma un JWT HS256 con los claims mínimos del dominio.
func (m *JWTManager) SignAccessToken(claims domainauth.Claims, now time.Time) (string, error) {
	issuedAt := now.UTC()
	payload := jwtClaims{
		Role:       claims.Role,
		BusinessID: claims.BusinessID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   claims.UserID,
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(AccessTokenTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, payload)
	return token.SignedString(m.secret)
}

// VerifyAccessToken valida firma, algoritmo exacto HS256 (previniendo alg=none) y expiración.
func (m *JWTManager) VerifyAccessToken(tokenString string, now time.Time) (domainauth.Claims, error) {
	var parsed jwtClaims
	token, err := jwt.ParseWithClaims(
		tokenString,
		&parsed,
		func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, fmt.Errorf("unexpected signing method: %s", t.Method.Alg())
			}
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(now.UTC),
	)
	if err != nil || !token.Valid || strings.TrimSpace(parsed.Subject) == "" {
		return domainauth.Claims{}, domainauth.ErrUnauthorized
	}

	return domainauth.Claims{
		UserID:     parsed.Subject,
		Role:       parsed.Role,
		BusinessID: parsed.BusinessID,
	}, nil
}

// NewRefreshToken genera un token aleatorio de 32 bytes (URL-safe) y su hash SHA-256 en hexadecimal.
func (m *JWTManager) NewRefreshToken() (raw string, hashHex string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashRefreshToken(raw), nil
}

// HashToken implementa auth.TokenSigner delegando en HashRefreshToken.
func (m *JWTManager) HashToken(raw string) string {
	return HashRefreshToken(raw)
}

// HashRefreshToken calcula el digest SHA-256 en hexadecimal de un refresh token opaco.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
