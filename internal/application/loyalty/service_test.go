package loyalty_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"cupones-app/internal/application"
	apployalty "cupones-app/internal/application/loyalty"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/coupon"
	domainloyalty "cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

type seqID struct {
	mu sync.Mutex
	n  int
}

func (g *seqID) NewID() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("id-%d", g.n), nil
}

type fakeToken struct {
	mu sync.Mutex
	n  int
}

func (t *fakeToken) NewToken(_ int) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.n++
	return fmt.Sprintf("TOK%05d", t.n), nil
}

type memStore struct {
	mu       sync.Mutex
	biz      map[string]*business.Business
	programs map[string]*domainloyalty.Program
	stamps   []*domainloyalty.Stamp
	byKey    map[string]*domainloyalty.Stamp
	coupons  map[string]*coupon.Coupon
	links    map[string]bool
}

func newMemStore() *memStore {
	return &memStore{
		biz:      map[string]*business.Business{},
		programs: map[string]*domainloyalty.Program{},
		byKey:    map[string]*domainloyalty.Stamp{},
		coupons:  map[string]*coupon.Coupon{},
		links:    map[string]bool{},
	}
}

func (s *memStore) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(ctx)
}

func (s *memStore) GetByID(_ context.Context, id string) (*business.Business, error) {
	return s.biz[id], nil
}

func (s *memStore) Upsert(_ context.Context, p *domainloyalty.Program) error {
	s.programs[p.BusinessID] = p
	return nil
}

func (s *memStore) GetByBusinessID(_ context.Context, bizID string) (*domainloyalty.Program, error) {
	p, ok := s.programs[bizID]
	if !ok {
		return nil, domainloyalty.ErrLoyaltyProgramNotConfigured
	}
	return p, nil
}

func (s *memStore) LockCustomer(_ context.Context, _, _ string) error { return nil }

func (s *memStore) GetByIdempotencyKey(_ context.Context, bizID, key string) (*domainloyalty.Stamp, error) {
	st, ok := s.byKey[bizID+":"+key]
	if !ok {
		return nil, errors.New("not found")
	}
	cp := *st
	return &cp, nil
}

func (s *memStore) CountInRange(_ context.Context, bizID, custID string, startUTC, endUTC time.Time) (int, error) {
	count := 0
	for _, st := range s.stamps {
		if st.BusinessID == bizID && st.CustomerID == custID && !st.CreatedAt.Before(startUTC) && st.CreatedAt.Before(endUTC) {
			count++
		}
	}
	return count, nil
}

func (s *memStore) Insert(_ context.Context, st *domainloyalty.Stamp) error {
	cp := *st
	s.stamps = append(s.stamps, &cp)
	s.byKey[st.BusinessID+":"+st.IdempotencyKey] = &cp
	return nil
}

func (s *memStore) ListActive(_ context.Context, bizID, custID string, now time.Time) ([]domainloyalty.Stamp, error) {
	var out []domainloyalty.Stamp
	for _, st := range s.stamps {
		if st.BusinessID == bizID && st.CustomerID == custID && st.IsActive(now) {
			out = append(out, *st)
		}
	}
	return out, nil
}

func (s *memStore) MarkConsumed(_ context.Context, ids []string, consumedAt time.Time, rewardCouponID string) error {
	idSet := map[string]bool{}
	for _, id := range ids {
		idSet[id] = true
	}
	for _, st := range s.stamps {
		if idSet[st.ID] {
			t := consumedAt
			r := rewardCouponID
			st.ConsumedAt = &t
			st.RewardCouponID = &r
		}
	}
	return nil
}

func (s *memStore) SetTriggeredReward(_ context.Context, stampID, rewardCouponID string) error {
	for _, st := range s.stamps {
		if st.ID == stampID {
			r := rewardCouponID
			st.TriggeredRewardCouponID = &r
		}
	}
	return nil
}

func (s *memStore) Create(_ context.Context, c *coupon.Coupon) error {
	s.coupons[c.ID] = c
	return nil
}

func (s *memStore) GetCouponByID(_ context.Context, _, id string) (*coupon.Coupon, error) {
	c, ok := s.coupons[id]
	if !ok {
		return nil, coupon.ErrCouponNotFound
	}
	return c, nil
}

func (s *memStore) LinkCustomer(_ context.Context, bizID, custID string) error {
	s.links[bizID+":"+custID] = true
	return nil
}

type couponRepoAdapter struct{ *memStore }

func (a couponRepoAdapter) GetByID(ctx context.Context, bizID, id string) (*coupon.Coupon, error) {
	return a.GetCouponByID(ctx, bizID, id)
}

func TestGrantStampDailyLimitFEFOIdempotencyAndExcess(t *testing.T) {
	t.Parallel()

	store := newMemStore()
	day1 := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	biz, err := business.New("biz-1", "Café Montejo", "MXN", "America/Merida", day1)
	if err != nil {
		t.Fatalf("business.New err: %v", err)
	}
	store.biz[biz.ID] = biz

	clk := &fakeClock{now: day1}
	svc := apployalty.NewService(
		store, store, store, store, couponRepoAdapter{store}, store,
		clk, &seqID{}, &fakeToken{},
	)
	ctx := context.Background()

	// Missing idempotency key
	if _, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{BusinessID: "biz-1", CustomerID: "cus-1"}); !errors.Is(err, application.ErrMissingIdempotencyKey) {
		t.Fatalf("err = %v, want ErrMissingIdempotencyKey", err)
	}

	// Program not configured yet
	if _, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{BusinessID: "biz-1", CustomerID: "cus-1", IdempotencyKey: "k0"}); !errors.Is(err, domainloyalty.ErrLoyaltyProgramNotConfigured) {
		t.Fatalf("err = %v, want ErrLoyaltyProgramNotConfigured", err)
	}

	// Configure program: goal = 3, max 1/day, stamp expires in 30 days
	maxDay := 1
	exp, _ := domainloyalty.NewStampExpiration(30, domainloyalty.UnitDays)
	if _, err := svc.ConfigureProgram(ctx, domainloyalty.ProgramParams{
		BusinessID:      "biz-1",
		StampsGoal:      3,
		RewardType:      domainloyalty.RewardFree,
		RewardTitle:     "Café gratis",
		RewardValidDays: 15,
		StampExpiration: &exp,
		MaxStampsPerDay: &maxDay,
	}); err != nil {
		t.Fatalf("ConfigureProgram err: %v", err)
	}

	// Day 1: stamp #1 succeeds
	out1, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-1", StaffID: "stf-1", IdempotencyKey: "k-day1",
	})
	if err != nil || out1.ActiveStamps != 1 || out1.RewardCoupon != nil {
		t.Fatalf("day1 got=%+v err=%v", out1, err)
	}

	// Day 1: second stamp same local day rejected
	if _, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-1", StaffID: "stf-1", IdempotencyKey: "k-day1-second",
	}); !errors.Is(err, domainloyalty.ErrStampDailyLimitReached) {
		t.Fatalf("err = %v, want ErrStampDailyLimitReached", err)
	}

	// Reusing k-day1 for a different customer -> ErrIdempotencyConflict
	if _, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-2", StaffID: "stf-1", IdempotencyKey: "k-day1",
	}); !errors.Is(err, application.ErrIdempotencyConflict) {
		t.Fatalf("err = %v, want ErrIdempotencyConflict", err)
	}

	// Day 2: stamp #2
	clk.now = day1.AddDate(0, 0, 1)
	if _, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-1", StaffID: "stf-1", IdempotencyKey: "k-day2",
	}); err != nil {
		t.Fatalf("day2 err: %v", err)
	}

	// Admin lowers goal from 3 to 2 before day 3 -> day 3 stamp makes 3 active, consumes 2 (FEFO), leaves 1 excess!
	if _, err := svc.ConfigureProgram(ctx, domainloyalty.ProgramParams{
		BusinessID:      "biz-1",
		StampsGoal:      2,
		RewardType:      domainloyalty.RewardFree,
		RewardTitle:     "Café gratis",
		RewardValidDays: 15,
		StampExpiration: &exp,
		MaxStampsPerDay: &maxDay,
	}); err != nil {
		t.Fatalf("ConfigureProgram lower goal err: %v", err)
	}

	clk.now = day1.AddDate(0, 0, 2)
	out3, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-1", StaffID: "stf-1", IdempotencyKey: "k-day3",
	})
	if err != nil {
		t.Fatalf("day3 err: %v", err)
	}
	if out3.RewardCoupon == nil || out3.ActiveStamps != 1 {
		t.Fatalf("expected reward coupon and 1 excess stamp, got reward=%+v active=%d", out3.RewardCoupon, out3.ActiveStamps)
	}

	// Replay k-day3 must still return the exact same RewardCoupon via TriggeredRewardCouponID!
	replay3, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-1", StaffID: "stf-1", IdempotencyKey: "k-day3",
	})
	if err != nil || replay3.RewardCoupon == nil || replay3.RewardCoupon.ID != out3.RewardCoupon.ID || replay3.ActiveStamps != 1 {
		t.Fatalf("replay3 got=%+v err=%v", replay3, err)
	}

	// Invalid program config rejected
	if _, err := svc.ConfigureProgram(ctx, domainloyalty.ProgramParams{BusinessID: "biz-1", StampsGoal: 0}); !errors.Is(err, domainloyalty.ErrInvalidStampsGoal) {
		t.Fatalf("err = %v, want ErrInvalidStampsGoal", err)
	}

	// Percentage & FixedAmount reward coupon generation
	if _, err := svc.ConfigureProgram(ctx, domainloyalty.ProgramParams{
		BusinessID: "biz-1", StampsGoal: 1, RewardType: domainloyalty.RewardPercentage,
		RewardValue: 15, RewardValidDays: 10,
	}); err != nil {
		t.Fatalf("ConfigureProgram pct err: %v", err)
	}
	pctOut, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-pct", StaffID: "stf-1", IdempotencyKey: "k-pct",
	})
	if err != nil || pctOut.RewardCoupon == nil || pctOut.RewardCoupon.DiscountType != coupon.DiscountPercentage {
		t.Fatalf("pctOut got=%+v err=%v", pctOut, err)
	}

	if _, err := svc.ConfigureProgram(ctx, domainloyalty.ProgramParams{
		BusinessID: "biz-1", StampsGoal: 1, RewardType: domainloyalty.RewardFixedAmount,
		RewardValue: 5000, RewardCurrency: vo.Currency("MXN"), RewardValidDays: 10,
	}); err != nil {
		t.Fatalf("ConfigureProgram fixed err: %v", err)
	}
	fixOut, err := svc.GrantStamp(ctx, apployalty.GrantStampInput{
		BusinessID: "biz-1", CustomerID: "cus-fix", StaffID: "stf-1", IdempotencyKey: "k-fix",
	})
	if err != nil || fixOut.RewardCoupon == nil || fixOut.RewardCoupon.DiscountType != coupon.DiscountFixedAmount {
		t.Fatalf("fixOut got=%+v err=%v", fixOut, err)
	}
}
