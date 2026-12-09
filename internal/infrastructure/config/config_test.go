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
		name           string
		env            map[string]string
		wantErr        error
		wantEnv        string
		wantPort       string
		wantAddr       string
		wantOriginsLen int
	}{
		{
			name: "valid config with explicit HTTP_ADDR",
			env: map[string]string{
				"ENV":             "production",
				"HTTP_ADDR":       ":9090",
				"DATABASE_URL":    "postgres://kupo:pass@localhost:5432/kupo",
				"JWT_SECRET":      "0123456789abcdef0123456789abcdef",
				"COOKIE_SECURE":   "false",
				"ENABLE_SWAGGER":  "true",
				"ALLOWED_ORIGINS": "http://localhost:5173, https://kupo.mx",
			},
			wantEnv:        "production",
			wantPort:       "8080",
			wantAddr:       ":9090",
			wantOriginsLen: 2,
		},
		{
			name: "cloud run PORT overrides default addr",
			env: map[string]string{
				"ENV":          "PRODUCTION",
				"PORT":         "8081",
				"DATABASE_URL": "postgres://kupo:pass@ep-pooler.neon.tech/kupo?sslmode=require",
				"JWT_SECRET":   "0123456789abcdef0123456789abcdef",
			},
			wantEnv:        "production",
			wantPort:       "8081",
			wantAddr:       ":8081",
			wantOriginsLen: 0,
		},
		{
			name: "defaults for local development",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/kupo",
				"JWT_SECRET":   "0123456789abcdef0123456789abcdef",
			},
			wantEnv:        "development",
			wantPort:       "8080",
			wantAddr:       ":8080",
			wantOriginsLen: 2,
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
				if cfg.Env != tc.wantEnv || cfg.Port != tc.wantPort || cfg.HTTPAddr != tc.wantAddr || len(cfg.AllowedOrigins) != tc.wantOriginsLen {
					t.Fatalf("unexpected cfg = %+v", cfg)
				}
			}
		})
	}
}
