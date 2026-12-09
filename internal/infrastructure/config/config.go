// Package config carga y valida la configuración del servidor desde variables de entorno.
package config

import (
	"errors"
	"os"
	"strings"
)

var (
	// ErrMissingDatabaseURL indica que DATABASE_URL no está configurada.
	ErrMissingDatabaseURL = errors.New("DATABASE_URL is required")
	// ErrInvalidJWTSecret indica que JWT_SECRET tiene menos de 32 bytes.
	ErrInvalidJWTSecret = errors.New("JWT_SECRET must be at least 32 bytes")
)

// Config agrupa los parámetros de ejecución de la API de Kupo.
type Config struct {
	HTTPAddr       string
	DatabaseURL    string
	JWTSecret      string
	CookieSecure   bool
	EnableSwagger  bool
	AllowedOrigins []string
}

// LoadFromEnv lee y valida la configuración usando el lookup de entorno proporcionado (o os.LookupEnv).
func LoadFromEnv(lookup func(string) (string, bool)) (Config, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}

	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	dbURL := get("DATABASE_URL", "")
	if dbURL == "" {
		return Config{}, ErrMissingDatabaseURL
	}

	jwtSecret := get("JWT_SECRET", "")
	if len(jwtSecret) < 32 {
		return Config{}, ErrInvalidJWTSecret
	}

	cookieSecure := strings.EqualFold(get("COOKIE_SECURE", "true"), "true")
	enableSwagger := strings.EqualFold(get("ENABLE_SWAGGER", "false"), "true")

	rawOrigins := get("ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:8080")
	parts := strings.Split(rawOrigins, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	return Config{
		HTTPAddr:       get("HTTP_ADDR", ":8080"),
		DatabaseURL:    dbURL,
		JWTSecret:      jwtSecret,
		CookieSecure:   cookieSecure,
		EnableSwagger:  enableSwagger,
		AllowedOrigins: origins,
	}, nil
}
