package coupon_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cupones-app/internal/application"
	appcoupon "cupones-app/internal/application/coupon"
	domaincoupon "cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/vo"
)

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type atomicIDGen struct{ n atomic.Int64 }

func (g *atomicIDGen) NewID() (string, error) {
	return fmt.Sprintf("id-%d", g.n.Add(1)), nil
}

type memCouponStore struct {
	mu           sync.Mutex
	coupons      map[string]*domaincoupon.Coupon
	redemptions  map[string]*domaincoupon.Redemption // key: businessID:idempotencyKey
	usedByCust   map[string]bool                     // key: couponID:customerID
	linked       map[string]bool
	txSerialized bool
}

func newMemCouponStore() *memCouponStore {
	return &memCouponStore{
		coupons:      map[string]*domaincoupon.Coupon{},
		redemptions:  map[string]*domaincoupon.Redemption{},
		usedByCust:   map[string]bool{},
		linked:       map[string]bool{},
		txSerialized: true,
	}
}

func (s *memCouponStore) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(ctx)
}

func (s *memCouponStore) Create(_ context.Context, c *domaincoupon.Coupon) error {
	for _, existing := range s.coupons {
		if existing.BusinessID == c.BusinessID && existing.Code == c.Code {
			return domaincoupon.ErrCouponCodeAlreadyExists
		}
	}
	cp := *c
	s.coupons[c.ID] = &cp
	return nil
}

func (s *memCouponStore) ListByBusiness(_ context.Context, businessID string) ([]*domaincoupon.Coupon, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*domaincoupon.Coupon
	for _, c := range s.coupons {
		if c.BusinessID == businessID {
			cp := *c
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (s *memCouponStore) findLocked(businessID, couponID, code string) (*domaincoupon.Coupon, error) {
	for _, c := range s.coupons {
		if c.BusinessID != businessID {
			continue
		}
		if (couponID != "" && c.ID == couponID) || (code != "" && string(c.Code) == code) {
			cp := *c
			return &cp, nil
		}
	}
	return nil, domaincoupon.ErrCouponNotFound
}

func (s *memCouponStore) GetByCodeOrID(_ context.Context, businessID, couponID, code string) (*domaincoupon.Coupon, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findLocked(businessID, couponID, code)
}

func (s *memCouponStore) GetForUpdate(_ context.Context, businessID, couponID, code string) (*domaincoupon.Coupon, error) {
	return s.findLocked(businessID, couponID, code)
}

func (s *memCouponStore) IncrementUsedCount(_ context.Context, couponID string) error {
	c, ok := s.coupons[couponID]
	if !ok {
		return domaincoupon.ErrCouponNotFound
	}
	if c.UsedCount >= c.MaxUses {
		return domaincoupon.ErrCouponExhausted
	}
	c.UsedCount++
	return nil
}

func (s *memCouponStore) UpdateStatus(_ context.Context, businessID, couponID string, status domaincoupon.Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.coupons[couponID]
	if !ok || c.BusinessID != businessID {
		return domaincoupon.ErrCouponNotFound
	}
	c.Status = status
	return nil
}

func (s *memCouponStore) GetByIdempotencyKey(_ context.Context, businessID, key string) (*domaincoupon.Redemption, error) {
	r, ok := s.redemptions[businessID+":"+key]
	if !ok {
		return nil, nil
	}
	cp := *r
	return &cp, nil
}

func (s *memCouponStore) HasCustomerRedeemed(_ context.Context, couponID, customerID string) (bool, error) {
	return s.usedByCust[couponID+":"+customerID], nil
}

func (s *memCouponStore) CreateRedemption(_ context.Context, r *domaincoupon.Redemption) error {
	if s.usedByCust[r.CouponID+":"+r.CustomerID] {
		return domaincoupon.ErrCouponAlreadyRedeemedByUser
	}
	cp := *r
	s.redemptions[r.BusinessID+":"+r.IdempotencyKey] = &cp
	s.usedByCust[r.CouponID+":"+r.CustomerID] = true
	return nil
}

func (s *memCouponStore) LinkCustomer(_ context.Context, bizID, custID string) error {
	s.linked[bizID+":"+custID] = true
	return nil
}

type redemptionAdapter struct{ *memCouponStore }

func (a redemptionAdapter) Create(ctx context.Context, r *domaincoupon.Redemption) error {
	return a.CreateRedemption(ctx, r)
}

func TestCouponLifecycleValidateRedeemIdempotencyAndRevoke(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	store := newMemCouponStore()
	svc := appcoupon.NewService(store, store, redemptionAdapter{store}, store, fakeClock{now: now}, &atomicIDGen{})
	ctx := context.Background()

	// Create campaign coupon RF07
	cpn, err := svc.Create(ctx, appcoupon.CreateInput{
		BusinessID:    "biz-1",
		Code:          "verano20",
		IsPublic:      true,
		DiscountType:  domaincoupon.DiscountPercentage,
		DiscountValue: 20,
		Currency:      vo.Currency("MXN"),
		MaxUses:       2,
		StartsAt:      now.Add(-time.Hour),
		ExpiresAt:     now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("Create err: %v", err)
	}

	// Validate preview does NOT consume uses RF08
	eval, err := svc.Validate(ctx, appcoupon.ValidateInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-1", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	})
	if err != nil || eval.DiscountAmount != 2000 || eval.FinalAmount != 8000 {
		t.Fatalf("Validate got=%+v err=%v", eval, err)
	}
	if store.coupons[cpn.ID].UsedCount != 0 {
		t.Fatalf("Validate must not increment UsedCount")
	}

	// Redeem RF09
	red1, err := svc.Redeem(ctx, appcoupon.RedeemInput{
		BusinessID: "biz-1", Code: "verano20", CustomerID: "cus-1", StaffID: "stf-1",
		IdempotencyKey: "ord-1", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	})
	if err != nil || red1.DiscountAmount != 2000 || store.coupons[cpn.ID].UsedCount != 1 {
		t.Fatalf("Redeem got=%+v err=%v used=%d", red1, err, store.coupons[cpn.ID].UsedCount)
	}

	// Idempotent replay with same key and payload returns exact same redemption without incrementing
	replay, err := svc.Redeem(ctx, appcoupon.RedeemInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-1", StaffID: "stf-1",
		IdempotencyKey: "ord-1", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	})
	if err != nil || replay.ID != red1.ID || store.coupons[cpn.ID].UsedCount != 1 {
		t.Fatalf("Replay got=%+v err=%v used=%d", replay, err, store.coupons[cpn.ID].UsedCount)
	}

	// Reusing same key with different order amount -> ErrIdempotencyConflict
	if _, err := svc.Redeem(ctx, appcoupon.RedeemInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-1", StaffID: "stf-1",
		IdempotencyKey: "ord-1", OrderAmount: 5000, Currency: vo.Currency("MXN"),
	}); !errors.Is(err, application.ErrIdempotencyConflict) {
		t.Fatalf("err = %v, want ErrIdempotencyConflict", err)
	}

	// Same customer with new key -> ErrCouponAlreadyRedeemedByUser
	if _, err := svc.Redeem(ctx, appcoupon.RedeemInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-1", StaffID: "stf-1",
		IdempotencyKey: "ord-2", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	}); !errors.Is(err, domaincoupon.ErrCouponAlreadyRedeemedByUser) {
		t.Fatalf("err = %v, want ErrCouponAlreadyRedeemedByUser", err)
	}

	// Validate also reports ErrCouponAlreadyRedeemedByUser for cus-1
	if _, err := svc.Validate(ctx, appcoupon.ValidateInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-1", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	}); !errors.Is(err, domaincoupon.ErrCouponAlreadyRedeemedByUser) {
		t.Fatalf("Validate err = %v, want ErrCouponAlreadyRedeemedByUser", err)
	}

	// Revoke RF10 blocks subsequent redemption by cus-2
	revoked, err := svc.Revoke(ctx, "biz-1", "", "VERANO20")
	if err != nil || revoked.Status != domaincoupon.StatusRevoked {
		t.Fatalf("Revoke got=%+v err=%v", revoked, err)
	}
	if _, err := svc.Redeem(ctx, appcoupon.RedeemInput{
		BusinessID: "biz-1", Code: "VERANO20", CustomerID: "cus-2", StaffID: "stf-1",
		IdempotencyKey: "ord-3", OrderAmount: 10000, Currency: vo.Currency("MXN"),
	}); !errors.Is(err, domaincoupon.ErrCouponRevoked) {
		t.Fatalf("err = %v, want ErrCouponRevoked", err)
	}

	// Missing idempotency key and lookup by CouponID
	if _, err := svc.Redeem(ctx, appcoupon.RedeemInput{BusinessID: "biz-1", CouponID: cpn.ID}); !errors.Is(err, application.ErrMissingIdempotencyKey) {
		t.Fatalf("err = %v, want ErrMissingIdempotencyKey", err)
	}
	if _, err := svc.Validate(ctx, appcoupon.ValidateInput{BusinessID: "biz-1", CouponID: cpn.ID, CustomerID: "cus-2"}); !errors.Is(err, domaincoupon.ErrCouponRevoked) {
		t.Fatalf("Validate by ID err = %v, want ErrCouponRevoked", err)
	}
	if _, err := svc.Revoke(ctx, "biz-1", cpn.ID, ""); err != nil {
		t.Fatalf("Revoke by ID err = %v", err)
	}
}

func TestRedeemConcurrentLastCouponAndIdempotentRetries(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	store := newMemCouponStore()
	svc := appcoupon.NewService(store, store, redemptionAdapter{store}, store, fakeClock{now: now}, &atomicIDGen{})
	ctx := context.Background()

	cpn, err := svc.Create(ctx, appcoupon.CreateInput{
		BusinessID:   "biz-1",
		Code:         "ULTIMO1",
		DiscountType: domaincoupon.DiscountFreeReward,
		RewardTitle:  "Bebida gratis",
		MaxUses:      1,
		StartsAt:     now.Add(-time.Hour),
		ExpiresAt:    now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("Create err: %v", err)
	}

	// 10 distinct customers race for the last single use
	const workers = 10
	var wg sync.WaitGroup
	var successes, exhausted atomic.Int32

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := svc.Redeem(ctx, appcoupon.RedeemInput{
				BusinessID:     "biz-1",
				Code:           "ULTIMO1",
				CustomerID:     fmt.Sprintf("cus-%d", idx),
				StaffID:        "stf-1",
				IdempotencyKey: fmt.Sprintf("key-%d", idx),
			})
			switch {
			case err == nil:
				successes.Add(1)
			case errors.Is(err, domaincoupon.ErrCouponExhausted):
				exhausted.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if successes.Load() != 1 || exhausted.Load() != workers-1 {
		t.Fatalf("got successes=%d exhausted=%d, want 1 and %d", successes.Load(), exhausted.Load(), workers-1)
	}
	if store.coupons[cpn.ID].UsedCount != 1 {
		t.Fatalf("final UsedCount = %d, want 1", store.coupons[cpn.ID].UsedCount)
	}
}
