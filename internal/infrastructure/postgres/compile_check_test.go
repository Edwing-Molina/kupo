package postgres

import (
	"context"
	"testing"
	"time"

	"cupones-app/internal/application"
	appauth "cupones-app/internal/application/auth"
	appbusiness "cupones-app/internal/application/business"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	"cupones-app/internal/application/readmodels"
	appwallet "cupones-app/internal/application/wallet"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Verificación en tiempo de compilación de todos los puertos de aplicación.
var (
	_ application.TxManager             = (*TxManager)(nil)
	_ appauth.BusinessCreator           = (*BusinessRepo)(nil)
	_ appauth.StaffRepository           = (*StaffRepo)(nil)
	_ appauth.RefreshTokenRevoker       = (*RefreshTokenRepo)(nil)
	_ appauth.StaffLookupByEmail        = (*StaffRepo)(nil)
	_ appauth.CustomerAuthenticator     = (*CustomerRepo)(nil)
	_ appauth.RefreshTokenStore         = (*RefreshTokenRepo)(nil)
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
	_ readmodels.CustomerPortalReader   = (*ReadRepo)(nil)
	_ readmodels.BusinessSummaryReader  = (*ReadRepo)(nil)
	_ appbusiness.Repository            = (*BusinessRepo)(nil)
	_ appwallet.PassStore               = (*WalletRepo)(nil)
	_ appwallet.AppleRegistrationStore  = (*WalletRepo)(nil)
	_ appwallet.GoogleQuotaStore        = (*WalletRepo)(nil)
	_ appwallet.ExpiryNotificationStore = (*WalletRepo)(nil)
	_ appwallet.SnapshotReader          = (*WalletRepo)(nil)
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

	cfg, err := NewPoolConfig("postgres://user:pass@ep-demo-pooler.us-east-2.aws.neon.tech/kupo?sslmode=require")
	if err != nil {
		t.Fatalf("NewPoolConfig unexpected error: %v", err)
	}
	if cfg.MaxConns != 10 || cfg.MinConns != 0 || cfg.MaxConnIdleTime != 5*time.Minute {
		t.Fatalf("unexpected pool limits: max=%d min=%d idle=%v", cfg.MaxConns, cfg.MinConns, cfg.MaxConnIdleTime)
	}
	if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeExec {
		t.Fatalf("DefaultQueryExecMode = %v, want QueryExecModeExec", cfg.ConnConfig.DefaultQueryExecMode)
	}
}
