package postgres

import (
	"context"
	"testing"

	"cupones-app/internal/application"
	appauth "cupones-app/internal/application/auth"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"

	"github.com/jackc/pgx/v5/pgconn"
)

// Verificación en tiempo de compilación de todos los puertos de aplicación.
var (
	_ application.TxManager             = (*TxManager)(nil)
	_ appauth.BusinessCreator           = (*BusinessRepo)(nil)
	_ appauth.StaffRepository           = (*StaffRepo)(nil)
	_ appauth.RefreshTokenRevoker       = (*RefreshTokenRepo)(nil)
	_ appcustomer.Repository            = (*CustomerRepo)(nil)
	_ appcustomer.BusinessLinker        = (*CustomerRepo)(nil)
	_ apployalty.BusinessFinder         = (*BusinessRepo)(nil)
	_ apployalty.ProgramRepository      = (*LoyaltyRepo)(nil)
	_ apployalty.StampRepository        = (*LoyaltyRepo)(nil)
	_ apployalty.RewardCouponRepository = (*CouponRepo)(nil)
	_ apployalty.BusinessLinker         = (*CustomerRepo)(nil)
	_ appcoupon.Repository              = (*CouponRepo)(nil)
	_ appcoupon.RedemptionRepository    = (*RedemptionRepo)(nil)
	_ appcoupon.BusinessLinker          = (*CustomerRepo)(nil)
)

func TestIsUniqueViolationAndNewPoolError(t *testing.T) {
	t.Parallel()

	pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "uq_coupons_business_code"}
	if !isUniqueViolation(pgErr, "") {
		t.Fatalf("expected true for any constraint")
	}
	if !isUniqueViolation(pgErr, "uq_coupons_business_code") {
		t.Fatalf("expected true for matching constraint")
	}
	if isUniqueViolation(pgErr, "other") {
		t.Fatalf("expected false for non-matching constraint")
	}
	if isUniqueViolation(&pgconn.PgError{Code: "23503"}, "") {
		t.Fatalf("expected false for foreign key violation")
	}

	if _, err := NewPool(context.Background(), "://invalid-url"); err == nil {
		t.Fatalf("expected error for invalid database URL")
	}
}
