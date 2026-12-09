package config_test

import (
	"errors"
	"testing"

	"cupones-app/internal/infrastructure/config"
)

func TestLoadFromEnv(t *testing.T) {
	t.Parallel()

	makeLookup := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	tests := []struct {
		name    string
		env     map[string]string
		wantErr error
	}{
		{
			name: "valid config",
			env: map[string]string{
				"HTTP_ADDR":       ":9090",
				"DATABASE_URL":    "postgres://kupo:pass@localhost:5432/kupo",
				"JWT_SECRET":      "0123456789abcdef0123456789abcdef",
				"COOKIE_SECURE":   "false",
				"ENABLE_SWAGGER":  "true",
				"ALLOWED_ORIGINS": "http://localhost:5173, https://kupo.mx",
			},
		},
		{
			name:    "missing database url",
			env:     map[string]string{"JWT_SECRET": "0123456789abcdef0123456789abcdef"},
			wantErr: config.ErrMissingDatabaseURL,
		},
		{
			name: "short jwt secret",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/kupo",
				"JWT_SECRET":   "too-short",
			},
			wantErr: config.ErrInvalidJWTSecret,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := config.LoadFromEnv(makeLookup(tc.env))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if cfg.HTTPAddr != ":9090" || cfg.CookieSecure || !cfg.EnableSwagger || len(cfg.AllowedOrigins) != 2 {
					t.Fatalf("unexpected cfg = %+v", cfg)
				}
			}
		})
	}
}
