package coupon_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/vo"
)

func TestNewCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    coupon.Code
		wantErr error
	}{
		{name: "normalizes trim and upper", raw: " verano_20-mx ", want: coupon.Code("VERANO_20-MX")},
		{name: "too short", raw: "AB", wantErr: coupon.ErrInvalidCouponCode},
		{name: "too long", raw: "ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567", wantErr: coupon.ErrInvalidCouponCode},
		{name: "invalid chars", raw: "VERANO 20!", wantErr: coupon.ErrInvalidCouponCode},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := coupon.NewCode(tc.raw)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCouponCreationAndEvaluation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	starts := now.Add(-24 * time.Hour)
	expires := now.Add(24 * time.Hour)
	maxCap := int64(1500)

	pctCoupon, err := coupon.New(coupon.CreateParams{
		ID:                "cpn-1",
		BusinessID:        "biz-1",
		Code:              "verano20",
		IsPublic:          true,
		DiscountType:      coupon.DiscountPercentage,
		DiscountValue:     20,
		Currency:          vo.Currency("MXN"),
		MinOrderAmount:    5000,
		MaxDiscountAmount: &maxCap,
		MaxUses:           10,
		StartsAt:          starts,
		ExpiresAt:         expires,
	}, now)
	if err != nil {
		t.Fatalf("unexpected err creating pct coupon: %v", err)
	}

	fixedCoupon, err := coupon.New(coupon.CreateParams{
		ID:            "cpn-2",
		BusinessID:    "biz-1",
		Code:          "FIJO500",
		DiscountType:  coupon.DiscountFixedAmount,
		DiscountValue: 500,
		Currency:      vo.Currency("MXN"),
		MaxUses:       5,
		StartsAt:      starts,
		ExpiresAt:     expires,
	}, now)
	if err != nil {
		t.Fatalf("unexpected err creating fixed coupon: %v", err)
	}

	personalFree, err := coupon.New(coupon.CreateParams{
		ID:           "cpn-3",
		BusinessID:   "biz-1",
		CustomerID:   "cus-1",
		Code:         "RWD-ABCD1234",
		IsPublic:     true, // debe forzarse a false al ser personal
		DiscountType: coupon.DiscountFreeReward,
		RewardTitle:  "Café americano gratis",
		MaxUses:      1,
		StartsAt:     starts,
		ExpiresAt:    expires,
	}, now)
	if err != nil {
		t.Fatalf("unexpected err creating personal coupon: %v", err)
	}
	if personalFree.IsPublic {
		t.Fatalf("personal coupon must never be public")
	}

	tests := []struct {
		name         string
		cpn          *coupon.Coupon
		customerID   string
		orderAmount  int64
		currency     vo.Currency
		at           time.Time
		wantDiscount int64
		wantFinal    int64
		wantErr      error
	}{
		{
			name:         "percentage within cap",
			cpn:          pctCoupon,
			customerID:   "cus-1",
			orderAmount:  6000,
			currency:     vo.Currency("MXN"),
			at:           now,
			wantDiscount: 1200,
			wantFinal:    4800,
		},
		{
			name:         "percentage capped at max_discount_amount",
			cpn:          pctCoupon,
			customerID:   "cus-1",
			orderAmount:  10000,
			currency:     vo.Currency("MXN"),
			at:           now,
			wantDiscount: 1500,
			wantFinal:    8500,
		},
		{
			name:        "min order not met",
			cpn:         pctCoupon,
			customerID:  "cus-1",
			orderAmount: 4999,
			currency:    vo.Currency("MXN"),
			at:          now,
			wantErr:     coupon.ErrMinOrderNotMet,
		},
		{
			name:        "currency mismatch",
			cpn:         pctCoupon,
			customerID:  "cus-1",
			orderAmount: 6000,
			currency:    vo.Currency("USD"),
			at:          now,
			wantErr:     coupon.ErrCurrencyMismatch,
		},
		{
			name:         "fixed amount floored at zero",
			cpn:          fixedCoupon,
			customerID:   "cus-1",
			orderAmount:  300,
			currency:     vo.Currency("MXN"),
			at:           now,
			wantDiscount: 300,
			wantFinal:    0,
		},
		{
			name:        "expired at exact expires_at boundary",
			cpn:         fixedCoupon,
			customerID:  "cus-1",
			orderAmount: 1000,
			currency:    vo.Currency("MXN"),
			at:          expires,
			wantErr:     coupon.ErrCouponExpired,
		},
		{
			name:        "not started before starts_at",
			cpn:         fixedCoupon,
			customerID:  "cus-1",
			orderAmount: 1000,
			currency:    vo.Currency("MXN"),
			at:          starts.Add(-1 * time.Second),
			wantErr:     coupon.ErrCouponNotStarted,
		},
		{
			name:         "personal free reward valid for owner",
			cpn:          personalFree,
			customerID:   "cus-1",
			orderAmount:  0,
			at:           now,
			wantDiscount: 0,
			wantFinal:    0,
		},
		{
			name:        "personal free reward rejected for another customer",
			cpn:         personalFree,
			customerID:  "cus-2",
			orderAmount: 0,
			at:          now,
			wantErr:     coupon.ErrCouponNotOwnedByCustomer,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res, err := tc.cpn.Evaluate(tc.customerID, tc.orderAmount, tc.currency, tc.at)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil {
				if res.DiscountAmount != tc.wantDiscount || res.FinalAmount != tc.wantFinal {
					t.Fatalf("got (discount=%d, final=%d), want (%d, %d)", res.DiscountAmount, res.FinalAmount, tc.wantDiscount, tc.wantFinal)
				}
			}
		})
	}
}

func TestCouponRevokeAndExhausted(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	c, err := coupon.New(coupon.CreateParams{
		ID:           "cpn-4",
		BusinessID:   "biz-1",
		Code:         "UNICO",
		DiscountType: coupon.DiscountFreeReward,
		RewardTitle:  "Postre gratis",
		MaxUses:      1,
		StartsAt:     now.Add(-time.Hour),
		ExpiresAt:    now.Add(time.Hour),
	}, now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	c.UsedCount = 1
	if _, err := c.Evaluate("cus-1", 0, "", now); !errors.Is(err, coupon.ErrCouponExhausted) {
		t.Fatalf("err = %v, want ErrCouponExhausted", err)
	}

	c.UsedCount = 0
	c.Revoke()
	c.Revoke() // idempotente
	if c.Status != coupon.StatusRevoked {
		t.Fatalf("expected REVOKED status")
	}
	if _, err := c.Evaluate("cus-1", 0, "", now); !errors.Is(err, coupon.ErrCouponRevoked) {
		t.Fatalf("err = %v, want ErrCouponRevoked", err)
	}
}

func TestCouponNewValidationErrors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	starts := now
	expires := now.Add(time.Hour)
	zeroCap := int64(0)

	tests := []struct {
		name    string
		params  coupon.CreateParams
		wantErr error
	}{
		{
			name: "invalid max uses",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountFreeReward,
				RewardTitle: "Gratis", MaxUses: 0, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidMaxUses,
		},
		{
			name: "expires before starts",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountFreeReward,
				RewardTitle: "Gratis", MaxUses: 1, StartsAt: expires, ExpiresAt: starts,
			},
			wantErr: coupon.ErrInvalidDateRange,
		},
		{
			name: "negative min order",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountPercentage,
				DiscountValue: 10, MinOrderAmount: -1, MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "zero max discount cap",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountPercentage,
				DiscountValue: 10, MaxDiscountAmount: &zeroCap, MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "percentage out of range",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountPercentage,
				DiscountValue: 101, MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "percentage with invalid currency",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountPercentage,
				DiscountValue: 10, Currency: vo.Currency("12"), MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "fixed amount zero",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountFixedAmount,
				DiscountValue: 0, Currency: vo.Currency("MXN"), MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "fixed amount invalid currency",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountFixedAmount,
				DiscountValue: 100, Currency: vo.Currency("XX"), MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "free reward empty title",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountFreeReward,
				RewardTitle: "   ", MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
		{
			name: "unknown discount type",
			params: coupon.CreateParams{
				ID: "1", BusinessID: "b1", Code: "ABC", DiscountType: coupon.DiscountType("BOGO"),
				MaxUses: 1, StartsAt: starts, ExpiresAt: expires,
			},
			wantErr: coupon.ErrInvalidDiscount,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := coupon.New(tc.params, now); !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestPercentageNoIntegerOverflow(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	c, err := coupon.New(coupon.CreateParams{
		ID: "1", BusinessID: "b1", Code: "MAX100", DiscountType: coupon.DiscountPercentage,
		DiscountValue: 100, Currency: vo.Currency("MXN"), MaxUses: 1,
		StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour),
	}, now)
	if err != nil {
		t.Fatalf("New err: %v", err)
	}

	res, err := c.Evaluate("cus-1", math.MaxInt64, vo.Currency("MXN"), now)
	if err != nil {
		t.Fatalf("Evaluate MaxInt64 err: %v", err)
	}
	if res.DiscountAmount != math.MaxInt64 || res.FinalAmount != 0 {
		t.Fatalf("got discount=%d final=%d, want %d and 0", res.DiscountAmount, res.FinalAmount, int64(math.MaxInt64))
	}
}
