package wallet_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appwallet "cupones-app/internal/application/wallet"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
)

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeIDGen struct {
	mu sync.Mutex
	n  int
}

func (g *fakeIDGen) NewID() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("uuid-%04d", g.n), nil
}

type fakeWalletStore struct {
	mu           sync.Mutex
	passes       map[string]*domainwallet.Pass // key: biz|cust|platform
	bySerial     map[string]*domainwallet.Pass
	byID         map[string]*domainwallet.Pass
	appleRegs    map[string]map[string]string // passID -> deviceID -> pushToken
	googleQuota  map[string][]time.Time       // passID -> timestamps
	notifs       map[string]domainwallet.NotificationStatus
	notifByID    map[string]domainwallet.NotificationStatus
	candidates   []appwallet.ExpiringCandidate
	nextNotifNum int
}

func newFakeWalletStore() *fakeWalletStore {
	return &fakeWalletStore{
		passes:      map[string]*domainwallet.Pass{},
		bySerial:    map[string]*domainwallet.Pass{},
		byID:        map[string]*domainwallet.Pass{},
		appleRegs:   map[string]map[string]string{},
		googleQuota: map[string][]time.Time{},
		notifs:      map[string]domainwallet.NotificationStatus{},
		notifByID:   map[string]domainwallet.NotificationStatus{},
	}
}

func passKey(biz, cust string, plat domainwallet.Platform) string {
	return biz + "|" + cust + "|" + string(plat)
}

func (s *fakeWalletStore) UpsertPass(_ context.Context, p *domainwallet.Pass) (*domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := passKey(p.BusinessID, p.CustomerID, p.Platform)
	if existing, ok := s.passes[k]; ok {
		cp := *existing
		return &cp, nil
	}
	cp := *p
	s.passes[k] = &cp
	s.bySerial[cp.SerialNumber] = &cp
	s.byID[cp.ID] = &cp
	ret := cp
	return &ret, nil
}

func (s *fakeWalletStore) GetBySerial(_ context.Context, serial string) (*domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.bySerial[serial]
	if !ok {
		return nil, domainwallet.ErrWalletPassNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *fakeWalletStore) TouchPass(_ context.Context, passID, eventMsg string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byID[passID]
	if !ok {
		return domainwallet.ErrWalletPassNotFound
	}
	p.UpdatedAt = now.UTC()
	if eventMsg != "" {
		p.LastEventMessage = eventMsg
	}
	return nil
}

func (s *fakeWalletStore) ListActivePassesByCustomer(_ context.Context, businessID, customerID string) ([]domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domainwallet.Pass
	for _, p := range s.byID {
		if p.BusinessID != businessID || p.CustomerID != customerID {
			continue
		}
		if p.Platform == domainwallet.PlatformApple && len(s.appleRegs[p.ID]) == 0 {
			continue
		}
		out = append(out, *p)
	}
	return out, nil
}

func (s *fakeWalletStore) ListActivePassesByBusiness(_ context.Context, businessID string, limit int) ([]domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domainwallet.Pass
	for _, p := range s.byID {
		if p.BusinessID != businessID {
			continue
		}
		if p.Platform == domainwallet.PlatformApple && len(s.appleRegs[p.ID]) == 0 {
			continue
		}
		out = append(out, *p)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *fakeWalletStore) RegisterAppleDevice(_ context.Context, passID, deviceID, pushToken string, maxDevices int, _ time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	regs := s.appleRegs[passID]
	if regs == nil {
		regs = map[string]string{}
		s.appleRegs[passID] = regs
	}
	if _, exists := regs[deviceID]; exists {
		regs[deviceID] = pushToken
		return false, nil
	}
	if len(regs) >= maxDevices {
		return false, domainwallet.ErrWalletDeviceLimitReached
	}
	regs[deviceID] = pushToken
	return true, nil
}

func (s *fakeWalletStore) UnregisterAppleDevice(_ context.Context, passID, deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if regs := s.appleRegs[passID]; regs != nil {
		delete(regs, deviceID)
	}
	return nil
}

func (s *fakeWalletStore) DeleteAppleDeviceByPushToken(_ context.Context, passID, pushToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if regs := s.appleRegs[passID]; regs != nil {
		for devID, tok := range regs {
			if tok == pushToken {
				delete(regs, devID)
			}
		}
	}
	return nil
}

func (s *fakeWalletStore) ListApplePushTokens(_ context.Context, passID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, tok := range s.appleRegs[passID] {
		out = append(out, tok)
	}
	return out, nil
}

func (s *fakeWalletStore) ListUpdatedSerialsForDevice(_ context.Context, deviceID string, since *time.Time) ([]string, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var serials []string
	var maxUpdated time.Time
	for passID, regs := range s.appleRegs {
		if _, ok := regs[deviceID]; !ok {
			continue
		}
		p := s.byID[passID]
		if since != nil && !p.UpdatedAt.After(*since) {
			continue
		}
		serials = append(serials, p.SerialNumber)
		if p.UpdatedAt.After(maxUpdated) {
			maxUpdated = p.UpdatedAt
		}
	}
	return serials, maxUpdated, nil
}

func (s *fakeWalletStore) countQuotaLocked(passID string, now time.Time) int {
	cutoff := now.Add(-24 * time.Hour)
	count := 0
	for _, ts := range s.googleQuota[passID] {
		if ts.After(cutoff) {
			count++
		}
	}
	return count
}

func (s *fakeWalletStore) ReserveGooglePushQuota(_ context.Context, passID, _ string, maxPer24h int, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.countQuotaLocked(passID, now) >= maxPer24h {
		return false, nil
	}
	s.googleQuota[passID] = append(s.googleQuota[passID], now)
	return true, nil
}

func (s *fakeWalletStore) ListExpiringCandidates(_ context.Context, _ time.Time, _ time.Duration, batchSize int) ([]appwallet.ExpiringCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.candidates) <= batchSize {
		return append([]appwallet.ExpiringCandidate(nil), s.candidates...), nil
	}
	return append([]appwallet.ExpiringCandidate(nil), s.candidates[:batchSize]...), nil
}

func (s *fakeWalletStore) ClaimExpiryNotification(_ context.Context, passID, couponID string, reserveGoogleQuota bool, maxPer24h int, now time.Time) (appwallet.ClaimResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := passID + "|" + couponID
	if _, exists := s.notifs[k]; exists {
		return appwallet.ClaimResult{Outcome: appwallet.ClaimDuplicate}, nil
	}
	if reserveGoogleQuota {
		if s.countQuotaLocked(passID, now) >= maxPer24h {
			return appwallet.ClaimResult{Outcome: appwallet.ClaimQuotaExceeded}, nil
		}
		s.googleQuota[passID] = append(s.googleQuota[passID], now)
	}
	s.nextNotifNum++
	nid := fmt.Sprintf("notif-%d", s.nextNotifNum)
	s.notifs[k] = domainwallet.NotificationPending
	s.notifByID[nid] = domainwallet.NotificationPending
	return appwallet.ClaimResult{Outcome: appwallet.ClaimClaimed, NotificationID: nid}, nil
}

func (s *fakeWalletStore) MarkExpiryNotificationStatus(_ context.Context, notifID string, status domainwallet.NotificationStatus, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifByID[notifID] = status
	return nil
}

type fakeSnapshots struct {
	snap domainwallet.PassSnapshot
	err  error
}

func (f *fakeSnapshots) GetPassSnapshot(_ context.Context, _, _ string, _ time.Time) (domainwallet.PassSnapshot, error) {
	if f.err != nil {
		return domainwallet.PassSnapshot{}, f.err
	}
	return f.snap, nil
}

func (f *fakeSnapshots) GetBusinessClassSnapshot(_ context.Context, _ string, _ time.Time) (domainwallet.PassSnapshot, error) {
	if f.err != nil {
		return domainwallet.PassSnapshot{}, f.err
	}
	return f.snap, nil
}

type fakeApplePackager struct{}

func (fakeApplePackager) PassTypeID() string { return "pass.com.kupo.loyalty" }
func (fakeApplePackager) BuildPKPass(_ domainwallet.PassSnapshot, serial, token string) ([]byte, error) {
	return []byte("PKPASS:" + serial + ":" + token), nil
}

type fakeAppleDeriver struct{}

func (fakeAppleDeriver) DeriveToken(serial string, _ []byte) string { return "tok-" + serial }
func (fakeAppleDeriver) VerifyToken(provided, serial string, _ []byte) bool {
	return provided == "tok-"+serial
}

type fakeAPNs struct {
	mu      sync.Mutex
	sent    []string
	errByTk map[string]error
}

func (a *fakeAPNs) SendPassUpdate(_ context.Context, pushToken string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent = append(a.sent, pushToken)
	if err, ok := a.errByTk[pushToken]; ok {
		return err
	}
	return nil
}

type fakeGoogle struct {
	mu         sync.Mutex
	classSyncs int
	objSyncs   int
	messages   int32
	msgErr     error
}

func (g *fakeGoogle) IssuerID() string { return "3388001" }
func (g *fakeGoogle) SyncLoyaltyClass(_ context.Context, _ string, _ domainwallet.PassSnapshot) error {
	g.mu.Lock()
	g.classSyncs++
	g.mu.Unlock()
	return nil
}
func (g *fakeGoogle) SyncLoyaltyObject(_ context.Context, _, _ string, _ domainwallet.PassSnapshot) error {
	g.mu.Lock()
	g.objSyncs++
	g.mu.Unlock()
	return nil
}
func (g *fakeGoogle) AddMessage(_ context.Context, _, _, _ string) error {
	if g.msgErr != nil {
		return g.msgErr
	}
	atomic.AddInt32(&g.messages, 1)
	return nil
}
func (g *fakeGoogle) SignSaveURL(objectID string) (string, error) {
	return "https://pay.google.com/gp/v/save/jwt-" + objectID, nil
}

type syncDispatcher struct{}

func (syncDispatcher) Enqueue(_ string, fn func(ctx context.Context)) bool {
	fn(context.Background())
	return true
}

func newTestWalletService(store *fakeWalletStore, snaps *fakeSnapshots, apns *fakeAPNs, gw *fakeGoogle) *appwallet.Service {
	return appwallet.NewService(appwallet.ServiceDeps{
		Passes:        store,
		AppleRegs:     store,
		GoogleQuota:   store,
		ExpiryNotifs:  store,
		Snapshots:     snaps,
		ApplePackager: fakeApplePackager{},
		AppleDeriver:  fakeAppleDeriver{},
		APNs:          apns,
		GoogleClient:  gw,
		Dispatcher:    syncDispatcher{},
		Clock:         fakeClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)},
		IDs:           &fakeIDGen{},
		Config:        appwallet.Config{Env: "test", ExpiryAlertWindow: 24 * time.Hour},
	})
}

func TestIssueAppleAndGooglePasses_AndPassKitLifecycle(t *testing.T) {
	t.Parallel()

	store := newFakeWalletStore()
	loc, _ := business.NewLocation(nil, nil, "Calle 60", "¡Hola!")
	snaps := &fakeSnapshots{snap: domainwallet.PassSnapshot{
		BusinessID:      "biz-1",
		BusinessName:    "Café Kupo",
		BrandColor:      vo.DefaultBrandColor(),
		Location:        loc,
		CustomerID:      "cust-1",
		CustomerName:    "Ana",
		CustomerQRToken: "qr-1",
		ActiveStamps:    3,
		StampsGoal:      5,
	}}
	apns := &fakeAPNs{errByTk: map[string]error{}}
	gw := &fakeGoogle{}
	svc := newTestWalletService(store, snaps, apns, gw)

	if st := svc.ProviderStatus(); !st.AppleEnabled || !st.GoogleEnabled {
		t.Fatalf("expected both providers enabled, got %+v", st)
	}

	// Issue Apple pass twice -> idempotent same serial and token.
	b1, s1, err := svc.IssueApplePass(context.Background(), "cust-1", "biz-1")
	if err != nil || len(b1) == 0 || s1 == "" {
		t.Fatalf("IssueApplePass 1 failed: %v", err)
	}
	b2, s2, err := svc.IssueApplePass(context.Background(), "cust-1", "biz-1")
	if err != nil || s1 != s2 || string(b1) != string(b2) {
		t.Fatalf("expected idempotent apple pass: (%q vs %q)", s1, s2)
	}

	authTok := "tok-" + s1
	pushTok := "0123456789abcdef0123456789abcdef"

	// Register device: first 201 (created=true), second 200 (created=false).
	created, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", s1, "dev-1", pushTok, authTok)
	if err != nil || !created {
		t.Fatalf("expected created=true, got (%v, %v)", created, err)
	}
	created, err = svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", s1, "dev-1", pushTok, authTok)
	if err != nil || created {
		t.Fatalf("expected created=false on repeat, got (%v, %v)", created, err)
	}

	// Wrong token or passTypeID -> ErrWalletUnauthorized.
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.wrong", s1, "dev-1", pushTok, authTok); !errors.Is(err, domainwallet.ErrWalletUnauthorized) {
		t.Fatalf("expected ErrWalletUnauthorized, got %v", err)
	}
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", s1, "dev-1", pushTok, "bad-tok"); !errors.Is(err, domainwallet.ErrWalletUnauthorized) {
		t.Fatalf("expected ErrWalletUnauthorized, got %v", err)
	}

	// List updated passes for device.
	serials, _, err := svc.ListUpdatedApplePasses(context.Background(), "dev-1", "pass.com.kupo.loyalty", nil)
	if err != nil || len(serials) != 1 || serials[0] != s1 {
		t.Fatalf("unexpected updated serials: %v, %v", serials, err)
	}
	// Wrong passTypeID yields empty (204).
	serials, _, err = svc.ListUpdatedApplePasses(context.Background(), "dev-1", "pass.other", nil)
	if err != nil || len(serials) != 0 {
		t.Fatalf("expected empty serials for wrong passTypeID, got %v, %v", serials, err)
	}

	// GetLatestApplePass -> 200 then 304.
	data, lastMod, notMod, err := svc.GetLatestApplePass(context.Background(), "pass.com.kupo.loyalty", s1, authTok, nil)
	if err != nil || notMod || len(data) == 0 {
		t.Fatalf("expected 200 pkpass, got notMod=%v err=%v", notMod, err)
	}
	_, _, notMod, err = svc.GetLatestApplePass(context.Background(), "pass.com.kupo.loyalty", s1, authTok, &lastMod)
	if err != nil || !notMod {
		t.Fatalf("expected 304 notModified, got notMod=%v err=%v", notMod, err)
	}

	// Unregister device.
	if err := svc.UnregisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", s1, "dev-1", authTok); err != nil {
		t.Fatalf("unregister err: %v", err)
	}

	// Issue Google pass.
	url, err := svc.IssueGooglePass(context.Background(), "cust-1", "biz-1")
	if err != nil || url == "" {
		t.Fatalf("IssueGooglePass failed: %v", err)
	}
	if gw.classSyncs != 1 || gw.objSyncs != 1 {
		t.Fatalf("expected 1 class + 1 obj sync, got %d/%d", gw.classSyncs, gw.objSyncs)
	}
}

func TestNotifyEvents_APNs410Cleanup_AndGoogleQuota(t *testing.T) {
	t.Parallel()

	store := newFakeWalletStore()
	snaps := &fakeSnapshots{snap: domainwallet.PassSnapshot{BusinessID: "biz-1", BusinessName: "Café", CustomerID: "cust-1"}}
	staleTok := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	apns := &fakeAPNs{errByTk: map[string]error{staleTok: appwallet.ErrAPNsTokenUnregistered}}
	gw := &fakeGoogle{}
	svc := newTestWalletService(store, snaps, apns, gw)

	_, serial, err := svc.IssueApplePass(context.Background(), "cust-1", "biz-1")
	if err != nil {
		t.Fatalf("issue apple: %v", err)
	}
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "dev-stale", staleTok, "tok-"+serial); err != nil {
		t.Fatalf("reg apple: %v", err)
	}
	if _, err := svc.IssueGooglePass(context.Background(), "cust-1", "biz-1"); err != nil {
		t.Fatalf("issue google: %v", err)
	}

	// Trigger 4 high-value customer events: Apple stale token is pruned on 1st; Google sends max 3 messages in 24h.
	for i := range 4 {
		svc.NotifyCustomerPassChanged("biz-1", "cust-1", fmt.Sprintf("Sello %d/5", i+1), true)
	}
	if got := atomic.LoadInt32(&gw.messages); got != domainwallet.GoogleMaxPushPer24h {
		t.Fatalf("expected %d google push messages (quota), got %d", domainwallet.GoogleMaxPushPer24h, got)
	}
	pass, _ := store.GetBySerial(context.Background(), serial)
	remaining, _ := store.ListApplePushTokens(context.Background(), pass.ID)
	if len(remaining) != 0 {
		t.Fatalf("expected stale APNs token pruned on 410, got %v", remaining)
	}

	// Business update with updateClassOnly=true syncs LoyaltyClass without re-patching Google objects.
	beforeObj := gw.objSyncs
	svc.NotifyBusinessPassesChanged("biz-1", true)
	if gw.objSyncs != beforeObj {
		t.Fatalf("expected no google object patch on updateClassOnly=true")
	}
}

func TestProcessExpiringCoupons_ConcurrentIdempotencyAndQuota(t *testing.T) {
	t.Parallel()

	store := newFakeWalletStore()
	snaps := &fakeSnapshots{snap: domainwallet.PassSnapshot{BusinessID: "biz-1", BusinessName: "Café", CustomerID: "cust-1"}}
	apns := &fakeAPNs{errByTk: map[string]error{}}
	gw := &fakeGoogle{}
	svc := newTestWalletService(store, snaps, apns, gw)

	if _, err := svc.IssueGooglePass(context.Background(), "cust-1", "biz-1"); err != nil {
		t.Fatalf("issue google: %v", err)
	}
	gPasses, _ := store.ListActivePassesByCustomer(context.Background(), "biz-1", "cust-1")
	gPass := gPasses[0]

	store.candidates = []appwallet.ExpiringCandidate{
		{Pass: gPass, CouponID: "c-1", CouponCode: "PROMO1", BenefitLabel: "20% OFF", BusinessName: "Café"},
	}

	// Run 5 concurrent invocations of ProcessExpiringCoupons for the same candidate.
	var (
		wg       sync.WaitGroup
		notified int32
		dups     int32
	)
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep, err := svc.ProcessExpiringCoupons(context.Background(), 100)
			if err != nil {
				t.Errorf("ProcessExpiringCoupons err: %v", err)
				return
			}
			atomic.AddInt32(&notified, int32(rep.Notified))
			atomic.AddInt32(&dups, int32(rep.SkippedDuplicate))
		}()
	}
	wg.Wait()

	if notified != 1 || dups != 4 {
		t.Fatalf("expected notified=1, dups=4; got notified=%d, dups=%d", notified, dups)
	}
	// Verify zero phantom quota burn: only 1 slot consumed out of 3.
	if len(store.googleQuota[gPass.ID]) != 1 {
		t.Fatalf("expected exactly 1 quota log entry, got %d", len(store.googleQuota[gPass.ID]))
	}

	// Consume remaining 2 quota slots and verify next distinct coupon hits skipped_quota without locking notification.
	store.candidates = []appwallet.ExpiringCandidate{
		{Pass: gPass, CouponID: "c-2", CouponCode: "PROMO2", BenefitLabel: "10% OFF", BusinessName: "Café"},
		{Pass: gPass, CouponID: "c-3", CouponCode: "PROMO3", BenefitLabel: "15% OFF", BusinessName: "Café"},
		{Pass: gPass, CouponID: "c-4", CouponCode: "PROMO4", BenefitLabel: "25% OFF", BusinessName: "Café"},
	}
	rep, err := svc.ProcessExpiringCoupons(context.Background(), 100)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if rep.Notified != 2 || rep.SkippedQuota != 1 {
		t.Fatalf("expected notified=2 skipped_quota=1, got %+v", rep)
	}
}

func TestProvidersUnavailable(t *testing.T) {
	t.Parallel()

	svc := appwallet.NewService(appwallet.ServiceDeps{
		Clock: fakeClock{now: time.Now().UTC()},
	})
	if st := svc.ProviderStatus(); st.AppleEnabled || st.GoogleEnabled {
		t.Fatalf("expected disabled providers, got %+v", st)
	}
	if _, _, err := svc.IssueApplePass(context.Background(), "c", "b"); !errors.Is(err, appwallet.ErrWalletProviderUnavailable) {
		t.Fatalf("expected ErrWalletProviderUnavailable, got %v", err)
	}
	if _, err := svc.IssueGooglePass(context.Background(), "c", "b"); !errors.Is(err, appwallet.ErrWalletProviderUnavailable) {
		t.Fatalf("expected ErrWalletProviderUnavailable, got %v", err)
	}
	if _, _, err := svc.ListUpdatedApplePasses(context.Background(), "dev", "pass.x", nil); !errors.Is(err, appwallet.ErrWalletProviderUnavailable) {
		t.Fatalf("expected ErrWalletProviderUnavailable, got %v", err)
	}
}

func TestAppleExpiringNotification_AndBusinessFanOut(t *testing.T) {
	t.Parallel()

	store := newFakeWalletStore()
	snaps := &fakeSnapshots{snap: domainwallet.PassSnapshot{BusinessID: "biz-1", BusinessName: "Café", CustomerID: "cust-1"}}
	apns := &fakeAPNs{errByTk: map[string]error{}}
	gw := &fakeGoogle{}
	svc := newTestWalletService(store, snaps, apns, gw)

	_, serial, err := svc.IssueApplePass(context.Background(), "cust-1", "biz-1")
	if err != nil {
		t.Fatalf("issue apple: %v", err)
	}
	pushTok := "0123456789abcdef0123456789abcdef"
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "dev-1", pushTok, "tok-"+serial); err != nil {
		t.Fatalf("register apple: %v", err)
	}
	if _, err := svc.IssueGooglePass(context.Background(), "cust-1", "biz-1"); err != nil {
		t.Fatalf("issue google: %v", err)
	}

	// Fan-out with updateClassOnly=false updates both Apple pass and Google object.
	beforeObj := gw.objSyncs
	svc.NotifyBusinessPassesChanged("biz-1", false)
	if gw.objSyncs != beforeObj+1 {
		t.Fatalf("expected google object sync on updateClassOnly=false")
	}

	// Apple expiring candidate triggers APNs push and marks SENT; failing Google addMessage marks FAILED.
	applePass, _ := store.GetBySerial(context.Background(), serial)
	gPasses, _ := store.ListActivePassesByCustomer(context.Background(), "biz-1", "cust-1")
	var googlePass domainwallet.Pass
	for _, p := range gPasses {
		if p.Platform == domainwallet.PlatformGoogle {
			googlePass = p
		}
	}
	gw.msgErr = errors.New("google 500")
	store.candidates = []appwallet.ExpiringCandidate{
		{Pass: *applePass, CouponID: "c-apple", CouponCode: "APL1", BenefitLabel: "10%", BusinessName: "Café"},
		{Pass: googlePass, CouponID: "c-google-fail", CouponCode: "GGL1", BenefitLabel: "20%", BusinessName: "Café"},
	}

	rep, err := svc.ProcessExpiringCoupons(context.Background(), 9999) // clamped to MaxExpiringBatchSize
	if err != nil {
		t.Fatalf("ProcessExpiringCoupons err: %v", err)
	}
	if rep.Evaluated != 2 || rep.Notified != 1 || rep.Failed != 1 {
		t.Fatalf("expected evaluated=2 notified=1 failed=1, got %+v", rep)
	}

	// Empty candidates path + default batch size clamping (<= 0).
	store.candidates = nil
	repEmpty, err := svc.ProcessExpiringCoupons(context.Background(), 0)
	if err != nil || repEmpty.Evaluated != 0 {
		t.Fatalf("expected empty report, got %+v err=%v", repEmpty, err)
	}

	// Device limit (10 devices per pass -> 11th rejected with ErrWalletDeviceLimitReached).
	for i := 2; i <= domainwallet.MaxDevicesPerPass; i++ {
		if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, fmt.Sprintf("dev-%d", i), pushTok, "tok-"+serial); err != nil {
			t.Fatalf("register device %d err: %v", i, err)
		}
	}
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "dev-11", pushTok, "tok-"+serial); !errors.Is(err, domainwallet.ErrWalletDeviceLimitReached) {
		t.Fatalf("expected ErrWalletDeviceLimitReached, got %v", err)
	}

	// Invalid device ID & push token rejected.
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "../bad", pushTok, "tok-"+serial); !errors.Is(err, domainwallet.ErrInvalidDeviceID) {
		t.Fatalf("expected ErrInvalidDeviceID, got %v", err)
	}
	if _, err := svc.RegisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "dev-x", "not-hex", "tok-"+serial); !errors.Is(err, domainwallet.ErrInvalidPushToken) {
		t.Fatalf("expected ErrInvalidPushToken, got %v", err)
	}
	if _, _, err := svc.ListUpdatedApplePasses(context.Background(), "../bad", "pass.com.kupo.loyalty", nil); !errors.Is(err, domainwallet.ErrInvalidDeviceID) {
		t.Fatalf("expected ErrInvalidDeviceID, got %v", err)
	}
	if err := svc.UnregisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "../bad", "tok-"+serial); !errors.Is(err, domainwallet.ErrInvalidDeviceID) {
		t.Fatalf("expected ErrInvalidDeviceID, got %v", err)
	}
	if err := svc.UnregisterAppleDevice(context.Background(), "pass.com.kupo.loyalty", serial, "dev-1", "wrong-tok"); !errors.Is(err, domainwallet.ErrWalletUnauthorized) {
		t.Fatalf("expected ErrWalletUnauthorized, got %v", err)
	}
	if _, _, _, err := svc.GetLatestApplePass(context.Background(), "pass.com.kupo.loyalty", serial, "wrong-tok", nil); !errors.Is(err, domainwallet.ErrWalletUnauthorized) {
		t.Fatalf("expected ErrWalletUnauthorized, got %v", err)
	}

	// Snapshot error propagation (not enrolled).
	snaps.err = appwallet.ErrCustomerNotEnrolledInBusiness
	if _, _, err := svc.IssueApplePass(context.Background(), "cust-2", "biz-1"); !errors.Is(err, appwallet.ErrCustomerNotEnrolledInBusiness) {
		t.Fatalf("expected ErrCustomerNotEnrolledInBusiness, got %v", err)
	}
	if _, err := svc.IssueGooglePass(context.Background(), "cust-2", "biz-1"); !errors.Is(err, appwallet.ErrCustomerNotEnrolledInBusiness) {
		t.Fatalf("expected ErrCustomerNotEnrolledInBusiness, got %v", err)
	}
}
