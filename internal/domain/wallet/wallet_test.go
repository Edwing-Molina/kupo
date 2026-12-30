package wallet_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"cupones-app/internal/domain/vo"
	"cupones-app/internal/domain/wallet"
)

func TestParsePlatform(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw     string
		want    wallet.Platform
		wantErr error
	}{
		{raw: "apple", want: wallet.PlatformApple},
		{raw: " GOOGLE ", want: wallet.PlatformGoogle},
		{raw: "samsung", wantErr: wallet.ErrInvalidWalletPlatform},
		{raw: "", wantErr: wallet.ErrInvalidWalletPlatform},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			t.Parallel()
			got, err := wallet.ParsePlatform(tc.raw)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got (%q, %v), want (%q, nil)", got, err, tc.want)
			}
		})
	}
}

func TestNewPasses(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	salt := make([]byte, 16)

	ap, err := wallet.NewApplePass("id-1", "biz-1", "cust-1", "serial-1", salt, now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ap.Platform != wallet.PlatformApple || len(ap.AuthTokenSalt) != 16 {
		t.Fatalf("unexpected apple pass: %+v", ap)
	}
	// Verify defensive copy of salt.
	salt[0] = 0xFF
	if ap.AuthTokenSalt[0] == 0xFF {
		t.Fatal("expected defensive copy of salt")
	}

	if _, err := wallet.NewApplePass("id-1", "biz-1", "cust-1", "serial-1", []byte("short"), now); !errors.Is(err, wallet.ErrWalletUnauthorized) {
		t.Fatalf("expected ErrWalletUnauthorized for short salt, got %v", err)
	}
	if _, err := wallet.NewApplePass("", "biz-1", "cust-1", "serial-1", salt, now); !errors.Is(err, wallet.ErrWalletPassNotFound) {
		t.Fatalf("expected ErrWalletPassNotFound, got %v", err)
	}

	gp, err := wallet.NewGooglePass("id-2", "biz-1", "cust-1", "serial-2", "12345.kupo_prod_pass_serial-2", now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if gp.Platform != wallet.PlatformGoogle || gp.GoogleObjectID == "" {
		t.Fatalf("unexpected google pass: %+v", gp)
	}
	if _, err := wallet.NewGooglePass("id-2", "biz-1", "cust-1", "serial-2", "", now); !errors.Is(err, wallet.ErrWalletPassNotFound) {
		t.Fatalf("expected ErrWalletPassNotFound for empty google object id, got %v", err)
	}
}

func TestValidateDeviceAndPushToken(t *testing.T) {
	t.Parallel()

	if got, err := wallet.ValidateDeviceLibraryID(" device_123-ABC "); err != nil || got != "device_123-ABC" {
		t.Fatalf("got (%q, %v)", got, err)
	}
	if _, err := wallet.ValidateDeviceLibraryID("../etc/passwd"); !errors.Is(err, wallet.ErrInvalidDeviceID) {
		t.Fatalf("expected ErrInvalidDeviceID, got %v", err)
	}
	if _, err := wallet.ValidateDeviceLibraryID(strings.Repeat("a", 129)); !errors.Is(err, wallet.ErrInvalidDeviceID) {
		t.Fatalf("expected ErrInvalidDeviceID for >128, got %v", err)
	}

	validToken := strings.Repeat("aB", 32) // 64 hex chars
	if got, err := wallet.ValidatePushToken(" " + validToken + " "); err != nil || got != strings.ToLower(validToken) {
		t.Fatalf("got (%q, %v)", got, err)
	}
	if _, err := wallet.ValidatePushToken("not-hex-token-01234567890123456789"); !errors.Is(err, wallet.ErrInvalidPushToken) {
		t.Fatalf("expected ErrInvalidPushToken, got %v", err)
	}
	if _, err := wallet.ValidatePushToken("abcd"); !errors.Is(err, wallet.ErrInvalidPushToken) {
		t.Fatalf("expected ErrInvalidPushToken for short token, got %v", err)
	}
}

func TestGoogleIDsAndNormalizeSnapshot(t *testing.T) {
	t.Parallel()

	classID := wallet.FormatGoogleClassID("338800000001", "Production", "biz-uuid")
	if classID != "338800000001.kupo_production_biz_biz-uuid" {
		t.Fatalf("unexpected classID: %q", classID)
	}
	objID := wallet.FormatGoogleObjectID("338800000001", "", "serial-uuid")
	if objID != "338800000001.kupo_dev_pass_serial-uuid" {
		t.Fatalf("unexpected objID: %q", objID)
	}

	base := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	coupons := make([]wallet.CouponSummary, 15)
	for i := range coupons {
		coupons[i] = wallet.CouponSummary{
			ID:        fmt.Sprintf("c-%d", i),
			Code:      fmt.Sprintf("CODE%02d", i),
			ExpiresAt: base.Add(time.Duration(15-i) * time.Hour),
		}
	}

	snap := wallet.NormalizeSnapshot(wallet.PassSnapshot{
		ActiveCoupons: coupons,
		UpdatedAt:     base,
	})
	if snap.BrandColor != vo.DefaultBrandColor() {
		t.Fatalf("expected default brand color, got %q", snap.BrandColor)
	}
	if len(snap.ActiveCoupons) != wallet.MaxBackFieldCoupons {
		t.Fatalf("expected %d coupons, got %d", wallet.MaxBackFieldCoupons, len(snap.ActiveCoupons))
	}
	if !snap.ActiveCoupons[0].ExpiresAt.Before(snap.ActiveCoupons[1].ExpiresAt) {
		t.Fatal("expected ascending expiration order")
	}
}
