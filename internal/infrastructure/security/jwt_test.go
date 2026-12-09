package security_test

import (
	"errors"
	"testing"
	"time"

	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/infrastructure/security"
)

func TestJWTManagerSignVerifyAndRefresh(t *testing.T) {
	t.Parallel()

	if _, err := security.NewJWTManager("short"); err == nil {
		t.Fatalf("expected error for short secret")
	}

	mgr, err := security.NewJWTManager("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("NewJWTManager err: %v", err)
	}

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	want := domainauth.Claims{
		UserID:     "stf-1",
		Role:       domainauth.RoleReception,
		BusinessID: "biz-1",
	}

	tok, err := mgr.SignAccessToken(want, now)
	if err != nil {
		t.Fatalf("SignAccessToken err: %v", err)
	}

	got, err := mgr.VerifyAccessToken(tok, now.Add(5*time.Minute))
	if err != nil {
		t.Fatalf("VerifyAccessToken err: %v", err)
	}
	if got != want {
		t.Fatalf("got = %+v, want %+v", got, want)
	}

	// Expired token rejected
	if _, err := mgr.VerifyAccessToken(tok, now.Add(20*time.Minute)); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("expired token err = %v, want ErrUnauthorized", err)
	}

	// Wrong secret rejected
	otherMgr, _ := security.NewJWTManager("fedcba9876543210fedcba9876543210")
	if _, err := otherMgr.VerifyAccessToken(tok, now); !errors.Is(err, domainauth.ErrUnauthorized) {
		t.Fatalf("wrong secret err = %v, want ErrUnauthorized", err)
	}

	// Refresh token + SHA-256 deterministic hash
	raw, hashHex, err := mgr.NewRefreshToken()
	if err != nil || raw == "" || len(hashHex) != 64 {
		t.Fatalf("NewRefreshToken got raw=%q hashLen=%d err=%v", raw, len(hashHex), err)
	}
	if security.HashRefreshToken(raw) != hashHex {
		t.Fatalf("HashRefreshToken mismatch")
	}
}
