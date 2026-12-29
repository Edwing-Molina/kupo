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
		{
			name: "wallet token secret equal to jwt secret rejected",
			env: map[string]string{
				"DATABASE_URL":        "postgres://localhost/kupo",
				"JWT_SECRET":          "0123456789abcdef0123456789abcdef",
				"WALLET_TOKEN_SECRET": "0123456789abcdef0123456789abcdef",
			},
			wantErr: config.ErrInvalidWalletTokenSecret,
		},
		{
			name: "wallet token secret too short rejected",
			env: map[string]string{
				"DATABASE_URL":        "postgres://localhost/kupo",
				"JWT_SECRET":          "0123456789abcdef0123456789abcdef",
				"WALLET_TOKEN_SECRET": "short",
			},
			wantErr: config.ErrInvalidWalletTokenSecret,
		},
		{
			name: "internal job secret too short in production rejected",
			env: map[string]string{
				"ENV":                 "production",
				"DATABASE_URL":        "postgres://localhost/kupo",
				"JWT_SECRET":          "0123456789abcdef0123456789abcdef",
				"INTERNAL_JOB_SECRET": "short-job-secret",
			},
			wantErr: config.ErrInvalidInternalJobSecret,
		},
		{
			name: "invalid expiry alert window rejected",
			env: map[string]string{
				"DATABASE_URL":               "postgres://localhost/kupo",
				"JWT_SECRET":                 "0123456789abcdef0123456789abcdef",
				"WALLET_EXPIRY_ALERT_WINDOW": "10m",
			},
			wantErr: config.ErrInvalidWalletExpiryWindow,
		},
		{
			name: "invalid trusted proxy hops rejected",
			env: map[string]string{
				"DATABASE_URL":       "postgres://localhost/kupo",
				"JWT_SECRET":         "0123456789abcdef0123456789abcdef",
				"TRUSTED_PROXY_HOPS": "0",
			},
			wantErr: config.ErrInvalidTrustedProxyHops,
		},
		{
			name: "apple wallet requires https PUBLIC_API_URL in production",
			env: map[string]string{
				"ENV":                 "production",
				"DATABASE_URL":        "postgres://localhost/kupo",
				"JWT_SECRET":          "0123456789abcdef0123456789abcdef",
				"WALLET_TOKEN_SECRET": "fedcba9876543210fedcba9876543210",
				"PUBLIC_API_URL":      "http://api.kupo.mx",
				"APPLE_PASS_TYPE_ID":  "pass.com.kupo.loyalty",
				"APPLE_TEAM_ID":       "ABCDE12345",
				"APPLE_PASS_CERT_PEM": "cert",
				"APPLE_PASS_KEY_PEM":  "key",
				"APPLE_WWDR_CERT_PEM": "wwdr",
			},
			wantErr: config.ErrInvalidPublicAPIURL,
		},
		{
			name: "google wallet rejects wildcard origins in production",
			env: map[string]string{
				"ENV":                     "production",
				"DATABASE_URL":            "postgres://localhost/kupo",
				"JWT_SECRET":              "0123456789abcdef0123456789abcdef",
				"ALLOWED_ORIGINS":         "https://*.kupo.mx",
				"GOOGLE_WALLET_ISSUER_ID": "3388001",
				"GOOGLE_WALLET_SA_JSON":   "{}",
			},
			wantErr: config.ErrInvalidGoogleWalletOrigins,
		},
		{
			name: "s3 bucket rejects path traversal",
			env: map[string]string{
				"DATABASE_URL": "postgres://localhost/kupo",
				"JWT_SECRET":   "0123456789abcdef0123456789abcdef",
				"S3_BUCKET":    "../bad/bucket",
			},
			wantErr: config.ErrInvalidS3Config,
		},
		{
			name: "s3 endpoint rejects metadata IP in production",
			env: map[string]string{
				"ENV":                  "production",
				"DATABASE_URL":         "postgres://localhost/kupo",
				"JWT_SECRET":           "0123456789abcdef0123456789abcdef",
				"S3_ENDPOINT":          "https://169.254.169.254",
				"S3_BUCKET":            "kupo-media",
				"S3_ACCESS_KEY_ID":     "key",
				"S3_SECRET_ACCESS_KEY": "secret",
				"S3_PUBLIC_BASE_URL":   "https://pub.r2.dev",
			},
			wantErr: config.ErrInvalidS3Config,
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
