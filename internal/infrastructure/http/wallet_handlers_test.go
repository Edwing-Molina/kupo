package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	appauth "cupones-app/internal/application/auth"
	appbusiness "cupones-app/internal/application/business"
	"cupones-app/internal/application/readmodels"
	appwallet "cupones-app/internal/application/wallet"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
	infrahttp "cupones-app/internal/infrastructure/http"
	"cupones-app/internal/infrastructure/media"
	"cupones-app/internal/infrastructure/security"
)

type memBizProfileRepo struct {
	mu    sync.Mutex
	items map[string]*business.Business
}

func (r *memBizProfileRepo) GetByID(_ context.Context, id string) (*business.Business, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.items[id]
	if !ok {
		return nil, business.ErrBusinessNotFound
	}
	cp := *b
	return &cp, nil
}

func (r *memBizProfileRepo) UpdateProfile(_ context.Context, b *business.Business) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *b
	r.items[b.ID] = &cp
	return nil
}

func (r *memBizProfileRepo) UpdateAssets(_ context.Context, b *business.Business) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *b
	r.items[b.ID] = &cp
	return nil
}

type memWalletStoreHTTP struct {
	mu        sync.Mutex
	passes    map[string]*domainwallet.Pass
	bySerial  map[string]*domainwallet.Pass
	byID      map[string]*domainwallet.Pass
	appleRegs map[string]map[string]string
	notifs    map[string]bool
	enrolled  map[string]bool
}

func newMemWalletStoreHTTP() *memWalletStoreHTTP {
	return &memWalletStoreHTTP{
		passes:    map[string]*domainwallet.Pass{},
		bySerial:  map[string]*domainwallet.Pass{},
		byID:      map[string]*domainwallet.Pass{},
		appleRegs: map[string]map[string]string{},
		notifs:    map[string]bool{},
		enrolled:  map[string]bool{},
	}
}

func (s *memWalletStoreHTTP) UpsertPass(_ context.Context, p *domainwallet.Pass) (*domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := p.BusinessID + "|" + p.CustomerID + "|" + string(p.Platform)
	if ex, ok := s.passes[k]; ok {
		cp := *ex
		return &cp, nil
	}
	cp := *p
	s.passes[k] = &cp
	s.bySerial[cp.SerialNumber] = &cp
	s.byID[cp.ID] = &cp
	ret := cp
	return &ret, nil
}

func (s *memWalletStoreHTTP) GetBySerial(_ context.Context, serial string) (*domainwallet.Pass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.bySerial[serial]
	if !ok {
		return nil, domainwallet.ErrWalletPassNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *memWalletStoreHTTP) TouchPass(_ context.Context, passID, eventMsg string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.byID[passID]; ok {
		p.UpdatedAt = now.UTC()
		if eventMsg != "" {
			p.LastEventMessage = eventMsg
		}
	}
	return nil
}

func (s *memWalletStoreHTTP) ListActivePassesByCustomer(_ context.Context, _, _ string) ([]domainwallet.Pass, error) {
	return nil, nil
}

func (s *memWalletStoreHTTP) ListActivePassesByBusiness(_ context.Context, _ string, _ int) ([]domainwallet.Pass, error) {
	return nil, nil
}

func (s *memWalletStoreHTTP) RegisterAppleDevice(_ context.Context, passID, deviceID, pushToken string, maxDevices int, _ time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	regs := s.appleRegs[passID]
	if regs == nil {
		regs = map[string]string{}
		s.appleRegs[passID] = regs
	}
	if _, ok := regs[deviceID]; ok {
		regs[deviceID] = pushToken
		return false, nil
	}
	if len(regs) >= maxDevices {
		return false, domainwallet.ErrWalletDeviceLimitReached
	}
	regs[deviceID] = pushToken
	return true, nil
}

func (s *memWalletStoreHTTP) UnregisterAppleDevice(_ context.Context, passID, deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.appleRegs[passID], deviceID)
	return nil
}

func (s *memWalletStoreHTTP) DeleteAppleDeviceByPushToken(_ context.Context, _, _ string) error {
	return nil
}

func (s *memWalletStoreHTTP) ListApplePushTokens(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (s *memWalletStoreHTTP) ListUpdatedSerialsForDevice(_ context.Context, deviceID string, since *time.Time) ([]string, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var serials []string
	var maxT time.Time
	for passID, regs := range s.appleRegs {
		if _, ok := regs[deviceID]; !ok {
			continue
		}
		p := s.byID[passID]
		if since != nil && !p.UpdatedAt.After(*since) {
			continue
		}
		serials = append(serials, p.SerialNumber)
		if p.UpdatedAt.After(maxT) {
			maxT = p.UpdatedAt
		}
	}
	return serials, maxT, nil
}

func (s *memWalletStoreHTTP) ReserveGooglePushQuota(_ context.Context, _, _ string, _ int, _ time.Time) (bool, error) {
	return true, nil
}

func (s *memWalletStoreHTTP) ListExpiringCandidates(_ context.Context, _ time.Time, _ time.Duration, _ int) ([]appwallet.ExpiringCandidate, error) {
	return nil, nil
}

func (s *memWalletStoreHTTP) ClaimExpiryNotification(_ context.Context, passID, couponID string, _ bool, _ int, _ time.Time) (appwallet.ClaimResult, error) {
	return appwallet.ClaimResult{Outcome: appwallet.ClaimClaimed, NotificationID: passID + couponID}, nil
}

func (s *memWalletStoreHTTP) MarkExpiryNotificationStatus(_ context.Context, _ string, _ domainwallet.NotificationStatus, _ time.Time) error {
	return nil
}

func (s *memWalletStoreHTTP) GetPassSnapshot(_ context.Context, bizID, custID string, now time.Time) (domainwallet.PassSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enrolled[bizID+"|"+custID] {
		return domainwallet.PassSnapshot{}, appwallet.ErrCustomerNotEnrolledInBusiness
	}
	return domainwallet.PassSnapshot{
		BusinessID:      bizID,
		BusinessName:    "Café Kupo",
		BrandColor:      vo.DefaultBrandColor(),
		CustomerID:      custID,
		CustomerName:    "Ana",
		CustomerQRToken: "qr-ana",
		ActiveStamps:    2,
		StampsGoal:      5,
		UpdatedAt:       now,
	}, nil
}

func (s *memWalletStoreHTTP) GetBusinessClassSnapshot(_ context.Context, bizID string, now time.Time) (domainwallet.PassSnapshot, error) {
	return domainwallet.PassSnapshot{BusinessID: bizID, BusinessName: "Café Kupo", UpdatedAt: now}, nil
}

type stubApplePackagerHTTP struct{}

func (stubApplePackagerHTTP) PassTypeID() string { return "pass.com.kupo.loyalty" }
func (stubApplePackagerHTTP) BuildPKPass(_ domainwallet.PassSnapshot, serial, _ string) ([]byte, error) {
	return []byte("PKPASS-" + serial), nil
}

type stubAppleDeriverHTTP struct{}

func (stubAppleDeriverHTTP) DeriveToken(serial string, _ []byte) string { return "auth-" + serial }
func (stubAppleDeriverHTTP) VerifyToken(got, serial string, _ []byte) bool {
	return got == "auth-"+serial
}

type stubGoogleHTTP struct{}

func (stubGoogleHTTP) IssuerID() string { return "3388001" }
func (stubGoogleHTTP) SyncLoyaltyClass(_ context.Context, _ string, _ domainwallet.PassSnapshot) error {
	return nil
}
func (stubGoogleHTTP) SyncLoyaltyObject(_ context.Context, _, _ string, _ domainwallet.PassSnapshot) error {
	return nil
}
func (stubGoogleHTTP) AddMessage(_ context.Context, _, _, _ string) error { return nil }
func (stubGoogleHTTP) SignSaveURL(objectID string) (string, error) {
	return "https://pay.google.com/gp/v/save/skinny-" + objectID, nil
}

type stubPortalReaderHTTP struct{}

func (stubPortalReaderHTTP) GetCustomerPortal(_ context.Context, custID string, _ time.Time) (readmodels.CustomerPortal, error) {
	return readmodels.CustomerPortal{CustomerID: custID, Name: "Ana", QRToken: "qr-ana"}, nil
}

type stubStaffStatusHTTP struct{}

func (stubStaffStatusHTTP) GetStatusByID(_ context.Context, _ string) (domainauth.StaffStatus, error) {
	return domainauth.StaffStatusActive, nil
}

func TestWalletAndBusinessProfileHTTP(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	clk := testClock{now: now}
	jwtMgr, err := security.NewJWTManager("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("jwt mgr: %v", err)
	}

	bizID := "11111111-1111-1111-1111-111111111111"
	custID := "22222222-2222-2222-2222-222222222222"
	adminID := "33333333-3333-3333-3333-333333333333"
	jobSecret := "super-secret-internal-job-key-32bytes"

	biz, _ := business.New(bizID, "Café Kupo", "MXN", "America/Merida", now)
	bizRepo := &memBizProfileRepo{items: map[string]*business.Business{bizID: biz}}
	wStore := newMemWalletStoreHTTP()
	wStore.enrolled[bizID+"|"+custID] = true

	walletSvc := appwallet.NewService(appwallet.ServiceDeps{
		Passes:        wStore,
		AppleRegs:     wStore,
		GoogleQuota:   wStore,
		ExpiryNotifs:  wStore,
		Snapshots:     wStore,
		ApplePackager: stubApplePackagerHTTP{},
		AppleDeriver:  stubAppleDeriverHTTP{},
		GoogleClient:  stubGoogleHTTP{},
		Clock:         clk,
		IDs:           &testIDs{},
		Config:        appwallet.Config{Env: "test", ExpiryAlertWindow: 24 * time.Hour},
	})
	bizProfileSvc := appbusiness.NewProfileService(bizRepo, walletSvc)

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:                "development",
		Clock:              clk,
		TokenVerifier:      jwtMgr,
		StaffStatus:        stubStaffStatusHTTP{},
		AuthService:        &appauth.Service{},
		BusinessProfileSvc: bizProfileSvc,
		WalletSvc:          walletSvc,
		PortalReader:       stubPortalReaderHTTP{},
		AllowedOrigins:     []string{"http://localhost:5173"},
		InternalJobSecret:  jobSecret,
		TrustProxy:         true,
		TrustedProxyHops:   1,
	})

	adminJWT, _ := jwtMgr.SignAccessToken(domainauth.Claims{UserID: adminID, BusinessID: bizID, Role: domainauth.RoleAdmin}, now)
	custJWT, _ := jwtMgr.SignAccessToken(domainauth.Claims{UserID: custID, Role: domainauth.RoleCustomer}, now)

	// 1. PUT /api/v1/admin/business/profile (RF14)
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/business/profile", strings.NewReader(`{
		"latitude": 20.96737,
		"longitude": -89.592586,
		"address": "Calle 60 #123",
		"relevant_text": "¡Hola Kupo!",
		"brand_color": "#1e293b"
	}`))
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("Origin", "http://localhost:5173")
	putReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	putRec := httptest.NewRecorder()
	router.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT profile status = %d, body = %s", putRec.Code, putRec.Body.String())
	}

	// 2. GET /api/v1/customer/portal includes apple_wallet_enabled & google_wallet_enabled (RF11)
	portalReq := httptest.NewRequest(http.MethodGet, "/api/v1/customer/portal", nil)
	portalReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: custJWT})
	portalRec := httptest.NewRecorder()
	router.ServeHTTP(portalRec, portalReq)
	if portalRec.Code != http.StatusOK {
		t.Fatalf("GET portal status = %d", portalRec.Code)
	}
	var portalResp map[string]any
	_ = json.Unmarshal(portalRec.Body.Bytes(), &portalResp)
	if portalResp["apple_wallet_enabled"] != true || portalResp["google_wallet_enabled"] != true {
		t.Fatalf("expected wallet capabilities true, got %+v", portalResp)
	}

	// 3. POST /api/v1/customer/wallet/apple/{business_id} (RF15)
	appleReq := httptest.NewRequest(http.MethodPost, "/api/v1/customer/wallet/apple/"+bizID, nil)
	appleReq.Header.Set("Origin", "http://localhost:5173")
	appleReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: custJWT})
	appleRec := httptest.NewRecorder()
	router.ServeHTTP(appleRec, appleReq)
	if appleRec.Code != http.StatusOK || appleRec.Header().Get("Content-Type") != "application/vnd.apple.pkpass" {
		t.Fatalf("POST apple pass status = %d ct = %q body = %s", appleRec.Code, appleRec.Header().Get("Content-Type"), appleRec.Body.String())
	}
	serial := strings.TrimPrefix(appleRec.Body.String(), "PKPASS-")

	// 4. POST /api/v1/customer/wallet/google/{business_id} (RF16)
	googleReq := httptest.NewRequest(http.MethodPost, "/api/v1/customer/wallet/google/"+bizID, nil)
	googleReq.Header.Set("Origin", "http://localhost:5173")
	googleReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: custJWT})
	googleRec := httptest.NewRecorder()
	router.ServeHTTP(googleRec, googleReq)
	if googleRec.Code != http.StatusOK || !strings.Contains(googleRec.Body.String(), "https://pay.google.com/gp/v/save/") {
		t.Fatalf("POST google pass status = %d body = %s", googleRec.Code, googleRec.Body.String())
	}

	// 5. Apple PassKit Web Service (RF17 — CSRF exempt, ApplePass auth)
	regURL := fmt.Sprintf("/api/v1/wallet/apple/v1/devices/dev-ios-1/registrations/pass.com.kupo.loyalty/%s", serial)
	regReq := httptest.NewRequest(http.MethodPost, regURL, strings.NewReader(`{"pushToken":"0123456789abcdef0123456789abcdef"}`))
	regReq.Header.Set("Authorization", "ApplePass auth-"+serial)
	regRec := httptest.NewRecorder()
	router.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("PassKit register status = %d, want 201", regRec.Code)
	}

	// GET latest pass -> 200 with Cache-Control: private, no-cache and no Pragma, then 304 on If-Modified-Since
	getPassURL := fmt.Sprintf("/api/v1/wallet/apple/v1/passes/pass.com.kupo.loyalty/%s", serial)
	getPassReq := httptest.NewRequest(http.MethodGet, getPassURL, nil)
	getPassReq.Header.Set("Authorization", "ApplePass auth-"+serial)
	getPassRec := httptest.NewRecorder()
	router.ServeHTTP(getPassRec, getPassReq)
	if getPassRec.Code != http.StatusOK {
		t.Fatalf("PassKit GET pass status = %d", getPassRec.Code)
	}
	if getPassRec.Header().Get("Cache-Control") != "private, no-cache" || getPassRec.Header().Get("Pragma") != "" {
		t.Fatalf("unexpected cache headers: CC=%q Pragma=%q", getPassRec.Header().Get("Cache-Control"), getPassRec.Header().Get("Pragma"))
	}
	lastMod := getPassRec.Header().Get("Last-Modified")

	imsReq := httptest.NewRequest(http.MethodGet, getPassURL, nil)
	imsReq.Header.Set("Authorization", "ApplePass auth-"+serial)
	imsReq.Header.Set("If-Modified-Since", lastMod)
	imsRec := httptest.NewRecorder()
	router.ServeHTTP(imsRec, imsReq)
	if imsRec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", imsRec.Code)
	}

	// POST /log respects 16 KiB limit
	bigLog := bytes.Repeat([]byte("a"), 17*1024)
	logReq := httptest.NewRequest(http.MethodPost, "/api/v1/wallet/apple/v1/log", bytes.NewReader(bigLog))
	logRec := httptest.NewRecorder()
	router.ServeHTTP(logRec, logReq)
	if logRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized PassKit log, got %d", logRec.Code)
	}

	// 6. Internal expiring coupons job (RF19)
	browserJobReq := httptest.NewRequest(http.MethodPost, "/api/v1/internal/jobs/expiring-coupons", nil)
	browserJobReq.Header.Set("Origin", "http://localhost:5173")
	browserJobReq.Header.Set("X-Internal-Job-Secret", jobSecret)
	browserJobRec := httptest.NewRecorder()
	router.ServeHTTP(browserJobRec, browserJobReq)
	if browserJobRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Origin present on internal job, got %d", browserJobRec.Code)
	}

	badSecretReq := httptest.NewRequest(http.MethodPost, "/api/v1/internal/jobs/expiring-coupons", nil)
	badSecretReq.Header.Set("X-Internal-Job-Secret", "wrong-secret")
	badSecretRec := httptest.NewRecorder()
	router.ServeHTTP(badSecretRec, badSecretReq)
	if badSecretRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong internal job secret, got %d", badSecretRec.Code)
	}

	okJobReq := httptest.NewRequest(http.MethodPost, "/api/v1/internal/jobs/expiring-coupons", strings.NewReader(`{"batch_size":50}`))
	okJobReq.Header.Set("X-Internal-Job-Secret", jobSecret)
	okJobRec := httptest.NewRecorder()
	router.ServeHTTP(okJobRec, okJobReq)
	if okJobRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid internal job, got %d body=%s", okJobRec.Code, okJobRec.Body.String())
	}

	// 7. Additional C1/C2/C3/C4/C6 edge cases (RF13 503, RF14 GET/422, RF15 404/503, RF17 GET/DELETE/401/409, RF19 503)
	// RF14 GET profile 200 + invalid coordinates 422
	getProfReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/business/profile", nil)
	getProfReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	getProfRec := httptest.NewRecorder()
	router.ServeHTTP(getProfRec, getProfReq)
	if getProfRec.Code != http.StatusOK {
		t.Fatalf("GET profile status = %d, want 200", getProfRec.Code)
	}

	badProfReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/business/profile", strings.NewReader(`{"latitude":95,"longitude":0}`))
	badProfReq.Header.Set("Content-Type", "application/json")
	badProfReq.Header.Set("Origin", "http://localhost:5173")
	badProfReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	badProfRec := httptest.NewRecorder()
	router.ServeHTTP(badProfRec, badProfReq)
	if badProfRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PUT invalid coords status = %d, want 422", badProfRec.Code)
	}

	// RF15 customer not enrolled -> 404 uniform
	otherBizReq := httptest.NewRequest(http.MethodPost, "/api/v1/customer/wallet/apple/99999999-9999-9999-9999-999999999999", nil)
	otherBizReq.Header.Set("Origin", "http://localhost:5173")
	otherBizReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: custJWT})
	otherBizRec := httptest.NewRecorder()
	router.ServeHTTP(otherBizRec, otherBizReq)
	if otherBizRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unenrolled business, got %d", otherBizRec.Code)
	}

	// RF17 GET /registrations -> 200 then 204 with passesUpdatedSince == lastUpdated; DELETE -> 200; missing auth -> 401
	listURL := "/api/v1/wallet/apple/v1/devices/dev-ios-1/registrations/pass.com.kupo.loyalty"
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, listURL, nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("PassKit list updated status = %d, want 200", listRec.Code)
	}
	var listBody struct {
		LastUpdated   string   `json:"lastUpdated"`
		SerialNumbers []string `json:"serialNumbers"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listBody)
	listAgainRec := httptest.NewRecorder()
	router.ServeHTTP(listAgainRec, httptest.NewRequest(http.MethodGet, listURL+"?passesUpdatedSince="+listBody.LastUpdated, nil))
	if listAgainRec.Code != http.StatusNoContent {
		t.Fatalf("PassKit list updated with same lastUpdated should return 204, got %d", listAgainRec.Code)
	}

	unauthDelRec := httptest.NewRecorder()
	router.ServeHTTP(unauthDelRec, httptest.NewRequest(http.MethodDelete, regURL, nil))
	if unauthDelRec.Code != http.StatusUnauthorized {
		t.Fatalf("PassKit unauth DELETE status = %d, want 401", unauthDelRec.Code)
	}

	delReq := httptest.NewRequest(http.MethodDelete, regURL, nil)
	delReq.Header.Set("Authorization", "ApplePass auth-"+serial)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("PassKit DELETE status = %d, want 200", delRec.Code)
	}

	// RF13 503 when PasswordResetSvc nil + RF15 503 when WalletSvc nil + RF19 503 when InternalJobSecret empty
	unconfiguredRouter := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:            "production",
		Clock:          clk,
		TokenVerifier:  jwtMgr,
		StaffStatus:    stubStaffStatusHTTP{},
		AuthService:    &appauth.Service{},
		AllowedOrigins: []string{"https://kupo.pages.dev"},
	})
	forgotRec := httptest.NewRecorder()
	forgotReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", strings.NewReader(`{"email":"a@b.com"}`))
	forgotReq.Header.Set("Content-Type", "application/json")
	unconfiguredRouter.ServeHTTP(forgotRec, forgotReq)
	if forgotRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unconfigured password reset in production, got %d", forgotRec.Code)
	}

	unconfAppleReq := httptest.NewRequest(http.MethodPost, "/api/v1/customer/wallet/apple/"+bizID, nil)
	unconfAppleReq.Header.Set("Origin", "https://kupo.pages.dev")
	unconfAppleReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: custJWT})
	unconfAppleRec := httptest.NewRecorder()
	unconfiguredRouter.ServeHTTP(unconfAppleRec, unconfAppleReq)
	if unconfAppleRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unconfigured Apple Wallet, got %d", unconfAppleRec.Code)
	}

	unconfJobRec := httptest.NewRecorder()
	unconfiguredRouter.ServeHTTP(unconfJobRec, httptest.NewRequest(http.MethodPost, "/api/v1/internal/jobs/expiring-coupons", nil))
	if unconfJobRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unconfigured internal job secret, got %d", unconfJobRec.Code)
	}
}

func TestRateLimiter_TrustedProxyHops_AntiSpoofing(t *testing.T) {
	t.Parallel()

	rl := infrahttp.NewRateLimiterWithProxy(1, time.Minute, testClock{now: time.Now().UTC()}, true, 1)
	next := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Attacker spoofs left-most XFF, but right-most trusted hop is the same IP 198.51.100.10.
	r1 := httptest.NewRequest(http.MethodGet, "/", nil)
	r1.RemoteAddr = "10.0.0.1:1234"
	r1.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.10")
	w1 := httptest.NewRecorder()
	next.ServeHTTP(w1, r1)
	if w1.Code != http.StatusOK {
		t.Fatalf("first req status = %d, want 200", w1.Code)
	}

	r2 := httptest.NewRequest(http.MethodGet, "/", nil)
	r2.RemoteAddr = "10.0.0.1:1235"
	r2.Header.Set("X-Forwarded-For", "2.2.2.2, ::ffff:198.51.100.10")
	w2 := httptest.NewRecorder()
	next.ServeHTTP(w2, r2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("second req with spoofed left XFF and IPv4-mapped IPv6 should hit 429, got %d", w2.Code)
	}
}

type fakeAssetStorageHTTP struct {
	mu      sync.Mutex
	objects map[string]struct {
		ct, cc string
		data   []byte
	}
	deleted []string
}

func (f *fakeAssetStorageHTTP) PutObject(_ context.Context, key, contentType, cacheControl string, body []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.objects == nil {
		f.objects = make(map[string]struct {
			ct, cc string
			data   []byte
		})
	}
	f.objects[key] = struct {
		ct, cc string
		data   []byte
	}{ct: contentType, cc: cacheControl, data: append([]byte(nil), body...)}
	return "https://media.kupo.mx/" + key, nil
}

func (f *fakeAssetStorageHTTP) DeleteObject(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, key)
	delete(f.objects, key)
	return nil
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 15, G: 118, B: 110, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newMultipartUpload(t *testing.T, field, filename string, payload []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &body, mw.FormDataContentType()
}

func TestBusinessAssetsHTTP(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	clk := testClock{now: now}
	jwtMgr, err := security.NewJWTManager("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("jwt mgr: %v", err)
	}

	bizID := "11111111-1111-1111-1111-111111111111"
	adminID := "33333333-3333-3333-3333-333333333333"
	biz, _ := business.New(bizID, "Café Kupo", "MXN", "America/Merida", now)
	bizRepo := &memBizProfileRepo{items: map[string]*business.Business{bizID: biz}}
	fakeS3 := &fakeAssetStorageHTTP{}
	bizSvc := appbusiness.NewProfileService(bizRepo, nil)
	bizSvc.SetAssetDependencies(fakeS3, media.NewProcessor(), nil)

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:                "development",
		Clock:              clk,
		TokenVerifier:      jwtMgr,
		StaffStatus:        stubStaffStatusHTTP{},
		AuthService:        &appauth.Service{},
		BusinessProfileSvc: bizSvc,
		AllowedOrigins:     []string{"http://localhost:5173"},
	})
	adminJWT, _ := jwtMgr.SignAccessToken(domainauth.Claims{UserID: adminID, BusinessID: bizID, Role: domainauth.RoleAdmin}, now)

	// 1. CSRF fail-closed on multipart upload without Origin or Sec-Fetch-Site
	pngData := makeTestPNG(t, 400, 400)
	b0, ct0 := newMultipartUpload(t, "file", "logo.png", pngData)
	csrfReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/logo", b0)
	csrfReq.Header.Set("Content-Type", ct0)
	csrfReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	csrfRec := httptest.NewRecorder()
	router.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("multipart upload without Origin should return 403, got %d body=%s", csrfRec.Code, csrfRec.Body.String())
	}

	// 2. Upload logo PNG -> 200 OK + immutable Cache-Control
	b1, ct1 := newMultipartUpload(t, "file", "logo.png", pngData)
	upLogoReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/logo", b1)
	upLogoReq.Header.Set("Content-Type", ct1)
	upLogoReq.Header.Set("Origin", "http://localhost:5173")
	upLogoReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	upLogoRec := httptest.NewRecorder()
	router.ServeHTTP(upLogoRec, upLogoReq)
	if upLogoRec.Code != http.StatusOK {
		t.Fatalf("POST /assets/logo status = %d, want 200, body=%s", upLogoRec.Code, upLogoRec.Body.String())
	}
	var profResp struct {
		LogoURL        *string `json:"logo_url"`
		HeroImageURL   *string `json:"hero_image_url"`
		StorageEnabled bool    `json:"storage_enabled"`
	}
	_ = json.Unmarshal(upLogoRec.Body.Bytes(), &profResp)
	if profResp.LogoURL == nil || !strings.HasPrefix(*profResp.LogoURL, "https://media.kupo.mx/businesses/"+bizID+"/logo-") || !profResp.StorageEnabled {
		t.Fatalf("unexpected profile response after logo upload: %+v", profResp)
	}

	// 3. Upload hero PNG -> 200 OK (flattened to JPEG)
	b2, ct2 := newMultipartUpload(t, "file", "hero.png", makeTestPNG(t, 600, 200))
	upHeroReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/hero", b2)
	upHeroReq.Header.Set("Content-Type", ct2)
	upHeroReq.Header.Set("Origin", "http://localhost:5173")
	upHeroReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	upHeroRec := httptest.NewRecorder()
	router.ServeHTTP(upHeroRec, upHeroReq)
	if upHeroRec.Code != http.StatusOK {
		t.Fatalf("POST /assets/hero status = %d, want 200, body=%s", upHeroRec.Code, upHeroRec.Body.String())
	}
	_ = json.Unmarshal(upHeroRec.Body.Bytes(), &profResp)
	if profResp.HeroImageURL == nil || !strings.HasSuffix(*profResp.HeroImageURL, ".jpg") {
		t.Fatalf("expected .jpg hero_image_url, got %+v", profResp.HeroImageURL)
	}

	// 4. Delete hero -> 200 OK and object deleted
	delHeroReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/business/assets/hero", nil)
	delHeroReq.Header.Set("Origin", "http://localhost:5173")
	delHeroReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	delHeroRec := httptest.NewRecorder()
	router.ServeHTTP(delHeroRec, delHeroReq)
	if delHeroRec.Code != http.StatusOK {
		t.Fatalf("DELETE /assets/hero status = %d, want 200, body=%s", delHeroRec.Code, delHeroRec.Body.String())
	}
	_ = json.Unmarshal(delHeroRec.Body.Bytes(), &profResp)
	if profResp.HeroImageURL != nil {
		t.Fatalf("expected hero_image_url nil after delete, got %v", *profResp.HeroImageURL)
	}
	if len(fakeS3.deleted) != 1 {
		t.Fatalf("expected 1 DeleteObject call, got %d", len(fakeS3.deleted))
	}

	// 5. Reject SVG with 422
	bSVG, ctSVG := newMultipartUpload(t, "file", "xss.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	svgReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/logo", bSVG)
	svgReq.Header.Set("Content-Type", ctSVG)
	svgReq.Header.Set("Origin", "http://localhost:5173")
	svgReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	svgRec := httptest.NewRecorder()
	router.ServeHTTP(svgRec, svgReq)
	if svgRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("SVG upload status = %d, want 422, body=%s", svgRec.Code, svgRec.Body.String())
	}

	// 6. Reject oversized > 2 MiB with 413
	bBig, ctBig := newMultipartUpload(t, "file", "huge.png", bytes.Repeat([]byte{0x89}, 2*1024*1024+100))
	bigReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/logo", bBig)
	bigReq.Header.Set("Content-Type", ctBig)
	bigReq.Header.Set("Origin", "http://localhost:5173")
	bigReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	bigRec := httptest.NewRecorder()
	router.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want 413, body=%s", bigRec.Code, bigRec.Body.String())
	}

	// 7. Invalid kind -> 422
	bBad, ctBad := newMultipartUpload(t, "file", "logo.png", pngData)
	badKindReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/avatar", bBad)
	badKindReq.Header.Set("Content-Type", ctBad)
	badKindReq.Header.Set("Origin", "http://localhost:5173")
	badKindReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	badKindRec := httptest.NewRecorder()
	router.ServeHTTP(badKindRec, badKindReq)
	if badKindRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid kind status = %d, want 422", badKindRec.Code)
	}

	// 8. Unconfigured storage -> 503 STORAGE_UNAVAILABLE
	noStorageRouter := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:                "development",
		Clock:              clk,
		TokenVerifier:      jwtMgr,
		StaffStatus:        stubStaffStatusHTTP{},
		AuthService:        &appauth.Service{},
		BusinessProfileSvc: appbusiness.NewProfileService(bizRepo, nil),
		AllowedOrigins:     []string{"http://localhost:5173"},
	})
	bNoS3, ctNoS3 := newMultipartUpload(t, "file", "logo.png", pngData)
	noS3Req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/assets/logo", bNoS3)
	noS3Req.Header.Set("Content-Type", ctNoS3)
	noS3Req.Header.Set("Origin", "http://localhost:5173")
	noS3Req.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	noS3Rec := httptest.NewRecorder()
	noStorageRouter.ServeHTTP(noS3Rec, noS3Req)
	if noS3Rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured storage status = %d, want 503, body=%s", noS3Rec.Code, noS3Rec.Body.String())
	}
}

type stubMapsResolverHTTP struct {
	out appbusiness.ResolvedMapsLocation
	err error
}

func (s stubMapsResolverHTTP) Resolve(_ context.Context, _ vo.ResolvableMapsURL) (appbusiness.ResolvedMapsLocation, error) {
	if s.err != nil {
		return appbusiness.ResolvedMapsLocation{}, s.err
	}
	return s.out, nil
}

func TestResolveBusinessMapsURLAndProfileMapsURL(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clk := testClock{now: now}
	jwtMgr, err := security.NewJWTManager("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	bizID := "11111111-1111-1111-1111-111111111111"
	adminID := "33333333-3333-3333-3333-333333333333"
	adminJWT, err := jwtMgr.SignAccessToken(domainauth.Claims{
		UserID:     adminID,
		Role:       domainauth.RoleAdmin,
		BusinessID: bizID,
	}, now)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	biz, _ := business.New(bizID, "Café Kupo", "MXN", "America/Merida", now)
	bizRepo := &memBizProfileRepo{items: map[string]*business.Business{bizID: biz}}
	profSvc := appbusiness.NewProfileService(bizRepo, nil)
	coords, _ := vo.NewCoordinates(20.96737, -89.592586)
	canon, _ := vo.NewMapsURL("https://maps.app.goo.gl/CafeKupo")
	profSvc.SetMapsURLResolver(stubMapsResolverHTTP{
		out: appbusiness.ResolvedMapsLocation{
			Coordinates:      coords,
			MapsURL:          canon,
			SuggestedAddress: "Café Kupo Centro",
		},
	})

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Env:                "development",
		Clock:              clk,
		TokenVerifier:      jwtMgr,
		StaffStatus:        stubStaffStatusHTTP{},
		AuthService:        &appauth.Service{},
		BusinessProfileSvc: profSvc,
		AllowedOrigins:     []string{"http://localhost:5173"},
	})

	// 1. Resolve valid short Google Maps URL -> 200 OK.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/location/resolve-maps-url", strings.NewReader(`{"url":"https://maps.app.goo.gl/CafeKupo"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	req.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolve status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}
	var resolvedResp struct {
		Latitude         float64 `json:"latitude"`
		Longitude        float64 `json:"longitude"`
		MapsURL          string  `json:"maps_url"`
		SuggestedAddress string  `json:"suggested_address"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resolvedResp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resolvedResp.Latitude != 20.96737 || resolvedResp.MapsURL != "https://maps.app.goo.gl/CafeKupo" || resolvedResp.SuggestedAddress != "Café Kupo Centro" {
		t.Fatalf("unexpected resolve response: %+v", resolvedResp)
	}

	// 2. Reject non-Google URL -> 422 INVALID_MAPS_URL.
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business/location/resolve-maps-url", strings.NewReader(`{"url":"http://169.254.169.254/latest/meta-data"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Origin", "http://localhost:5173")
	badReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity || !strings.Contains(badRec.Body.String(), "INVALID_MAPS_URL") {
		t.Fatalf("ssrf status = %d body=%s, want 422 INVALID_MAPS_URL", badRec.Code, badRec.Body.String())
	}

	// 3. PUT /api/v1/admin/business/profile persists maps_url and returns it.
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/business/profile", strings.NewReader(`{"latitude":20.96737,"longitude":-89.592586,"address":"Calle 60","maps_url":"https://maps.app.goo.gl/CafeKupo","brand_color":"#0F766E"}`))
	putReq.Header.Set("Content-Type", "application/json")
	putReq.Header.Set("Origin", "http://localhost:5173")
	putReq.AddCookie(&http.Cookie{Name: "kupo_access", Value: adminJWT})
	putRec := httptest.NewRecorder()
	router.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK || !strings.Contains(putRec.Body.String(), `"maps_url":"https://maps.app.goo.gl/CafeKupo"`) {
		t.Fatalf("PUT profile status = %d body=%s", putRec.Code, putRec.Body.String())
	}
}
