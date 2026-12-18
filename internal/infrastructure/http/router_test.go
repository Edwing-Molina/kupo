package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	appauth "cupones-app/internal/application/auth"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	"cupones-app/internal/application/readmodels"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/coupon"
	"cupones-app/internal/domain/customer"
	"cupones-app/internal/domain/loyalty"
	"cupones-app/internal/domain/vo"
	infrahttp "cupones-app/internal/infrastructure/http"
	"cupones-app/internal/infrastructure/security"

	"github.com/google/uuid"
)

func TestHealthz(t *testing.T) {
	t.Parallel()

	router := infrahttp.NewHealthRouter()

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantBody   string
	}{
		{
			name:       "GET healthz returns ok",
			method:     http.MethodGet,
			target:     "/healthz",
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ok"}`,
		},
		{
			name:       "POST healthz returns method not allowed",
			method:     http.MethodPost,
			target:     "/healthz",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(tc.method, tc.target, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantBody != "" && rec.Body.String() != tc.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()

	router := infrahttp.NewHealthRouter()
	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var got struct {
		Version   string `json:"version"`
		Commit    string `json:"commit"`
		BuildDate string `json:"build_date"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Version == "" || got.Commit == "" || got.BuildDate == "" {
		t.Fatalf("unexpected empty build info fields: %+v", got)
	}
}

// --- In-memory test harness for full HTTP API end-to-end tests ---

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

type testIDs struct{ n atomic.Int64 }

func (g *testIDs) NewID() (string, error) { return uuid.NewString(), nil }

func (g *testIDs) NewToken(_ int) (string, error) {
	return fmt.Sprintf("RWD%05d", g.n.Add(1)), nil
}

type fastHasher struct{}

func (fastHasher) Hash(pw string) (string, error)    { return "h:" + pw, nil }
func (fastHasher) Verify(pw, h string) (bool, error) { return h == "h:"+pw, nil }

type inMemAll struct {
	mu          sync.Mutex
	businesses  map[string]*business.Business
	staff       map[string]*domainauth.StaffUser
	tokens      map[string]*appauth.StoredRefreshToken
	customers   map[string]*customer.Customer
	programs    map[string]*loyalty.Program
	stamps      []*loyalty.Stamp
	coupons     map[string]*coupon.Coupon
	redemptions map[string]*coupon.Redemption
	usedByCust  map[string]bool
	links       map[string]bool
}

func newInMemAll() *inMemAll {
	return &inMemAll{
		businesses:  map[string]*business.Business{},
		staff:       map[string]*domainauth.StaffUser{},
		tokens:      map[string]*appauth.StoredRefreshToken{},
		customers:   map[string]*customer.Customer{},
		programs:    map[string]*loyalty.Program{},
		coupons:     map[string]*coupon.Coupon{},
		redemptions: map[string]*coupon.Redemption{},
		usedByCust:  map[string]bool{},
		links:       map[string]bool{},
	}
}

func (m *inMemAll) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(ctx)
}

func (m *inMemAll) Create(_ context.Context, b *business.Business) error {
	m.businesses[b.ID] = b
	return nil
}

func (m *inMemAll) GetByID(_ context.Context, id string) (*business.Business, error) {
	b, ok := m.businesses[id]
	if !ok {
		return nil, business.ErrInvalidBusinessID
	}
	return b, nil
}

type staffStore struct{ *inMemAll }

func (s staffStore) Create(_ context.Context, u *domainauth.StaffUser) error {
	for _, ex := range s.staff {
		if ex.Email == u.Email {
			return appauth.ErrEmailAlreadyExists
		}
	}
	cp := *u
	s.staff[u.ID] = &cp
	return nil
}

func (s staffStore) GetByID(_ context.Context, bizID, staffID string) (*domainauth.StaffUser, error) {
	u, ok := s.staff[staffID]
	if !ok || u.BusinessID != bizID {
		return nil, appauth.ErrStaffNotFound
	}
	cp := *u
	return &cp, nil
}

func (s staffStore) GetByIDGlobal(_ context.Context, staffID string) (*domainauth.StaffUser, error) {
	u, ok := s.staff[staffID]
	if !ok {
		return nil, appauth.ErrStaffNotFound
	}
	cp := *u
	return &cp, nil
}

func (s staffStore) GetByEmail(_ context.Context, email string) (*domainauth.StaffUser, error) {
	for _, u := range s.staff {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, appauth.ErrStaffNotFound
}

func (s staffStore) GetStatusByID(_ context.Context, staffID string) (domainauth.StaffStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.staff[staffID]
	if !ok {
		return "", appauth.ErrStaffNotFound
	}
	return u.Status, nil
}

func (s staffStore) ListByBusiness(_ context.Context, bizID string) ([]*domainauth.StaffUser, error) {
	var out []*domainauth.StaffUser
	for _, u := range s.staff {
		if u.BusinessID == bizID {
			cp := *u
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (s staffStore) UpdateStatus(_ context.Context, bizID, staffID string, status domainauth.StaffStatus) error {
	u, ok := s.staff[staffID]
	if !ok || u.BusinessID != bizID {
		return appauth.ErrStaffNotFound
	}
	u.Status = status
	return nil
}

type tokenStore struct{ *inMemAll }

func (t tokenStore) CreateToken(_ context.Context, tok appauth.StoredRefreshToken) error {
	cp := tok
	t.tokens[tok.TokenHash] = &cp
	return nil
}

func (t tokenStore) GetTokenByHash(_ context.Context, h string) (*appauth.StoredRefreshToken, error) {
	tok, ok := t.tokens[h]
	if !ok {
		return nil, domainauth.ErrUnauthorized
	}
	cp := *tok
	return &cp, nil
}

func (t tokenStore) GetTokenByHashForUpdate(ctx context.Context, h string) (*appauth.StoredRefreshToken, error) {
	return t.GetTokenByHash(ctx, h)
}

func (t tokenStore) RevokeByID(_ context.Context, id string, at time.Time) error {
	for _, tok := range t.tokens {
		if tok.ID == id {
			ts := at
			tok.RevokedAt = &ts
		}
	}
	return nil
}

func (t tokenStore) RevokeAllForUser(_ context.Context, uid, utype string) error {
	now := time.Now().UTC()
	for _, tok := range t.tokens {
		if tok.UserID == uid && tok.UserType == utype && tok.RevokedAt == nil {
			ts := now
			tok.RevokedAt = &ts
		}
	}
	return nil
}

type custStore struct{ *inMemAll }

func (cs custStore) Create(_ context.Context, c *customer.Customer) error {
	for _, ex := range cs.customers {
		if ex.Phone == c.Phone {
			return customer.ErrPhoneAlreadyExists
		}
	}
	cp := *c
	cs.customers[c.ID] = &cp
	return nil
}

func (cs custStore) GetByID(_ context.Context, id string) (*customer.Customer, error) {
	c, ok := cs.customers[id]
	if !ok {
		return nil, customer.ErrCustomerNotFound
	}
	return c, nil
}

func (cs custStore) GetByQRToken(_ context.Context, qr string) (*customer.Customer, error) {
	for _, c := range cs.customers {
		if c.QRToken == qr {
			return c, nil
		}
	}
	return nil, customer.ErrCustomerNotFound
}

func (cs custStore) GetByPhone(_ context.Context, phone vo.Phone) (*customer.Customer, error) {
	for _, c := range cs.customers {
		if c.Phone == phone {
			return c, nil
		}
	}
	return nil, customer.ErrCustomerNotFound
}

func (cs custStore) GetByEmail(_ context.Context, email string) (*customer.Customer, error) {
	for _, c := range cs.customers {
		if c.Email == email {
			return c, nil
		}
	}
	return nil, customer.ErrCustomerNotFound
}

func (cs custStore) LinkCustomer(_ context.Context, bizID, custID string) error {
	cs.links[bizID+":"+custID] = true
	return nil
}

type loyaltyStore struct{ *inMemAll }

func (l loyaltyStore) Upsert(_ context.Context, p *loyalty.Program) error {
	l.programs[p.BusinessID] = p
	return nil
}

func (l loyaltyStore) GetByBusinessID(_ context.Context, bizID string) (*loyalty.Program, error) {
	p, ok := l.programs[bizID]
	if !ok {
		return nil, loyalty.ErrLoyaltyProgramNotConfigured
	}
	return p, nil
}

func (l loyaltyStore) LockCustomer(_ context.Context, _, _ string) error { return nil }

func (l loyaltyStore) GetByIdempotencyKey(_ context.Context, bizID, key string) (*loyalty.Stamp, error) {
	for _, s := range l.stamps {
		if s.BusinessID == bizID && s.IdempotencyKey == key {
			cp := *s
			return &cp, nil
		}
	}
	return nil, nil
}

func (l loyaltyStore) CountInRange(_ context.Context, bizID, custID string, start, end time.Time) (int, error) {
	n := 0
	for _, s := range l.stamps {
		if s.BusinessID == bizID && s.CustomerID == custID && !s.CreatedAt.Before(start) && s.CreatedAt.Before(end) {
			n++
		}
	}
	return n, nil
}

func (l loyaltyStore) Insert(_ context.Context, s *loyalty.Stamp) error {
	cp := *s
	l.stamps = append(l.stamps, &cp)
	return nil
}

func (l loyaltyStore) ListActive(_ context.Context, bizID, custID string, now time.Time) ([]loyalty.Stamp, error) {
	var out []loyalty.Stamp
	for _, s := range l.stamps {
		if s.BusinessID == bizID && s.CustomerID == custID && s.IsActive(now) {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (l loyaltyStore) MarkConsumed(_ context.Context, _ string, ids []string, at time.Time, rcid string) error {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, s := range l.stamps {
		if set[s.ID] {
			ts := at
			rc := rcid
			s.ConsumedAt = &ts
			s.RewardCouponID = &rc
		}
	}
	return nil
}

func (l loyaltyStore) SetTriggeredReward(_ context.Context, sid, rcid string) error {
	for _, s := range l.stamps {
		if s.ID == sid {
			rc := rcid
			s.TriggeredRewardCouponID = &rc
		}
	}
	return nil
}

type cpnStore struct{ *inMemAll }

func (c cpnStore) Create(_ context.Context, cp *coupon.Coupon) error {
	for _, ex := range c.coupons {
		if ex.BusinessID == cp.BusinessID && ex.Code == cp.Code {
			return coupon.ErrCouponCodeAlreadyExists
		}
	}
	copyVal := *cp
	c.coupons[cp.ID] = &copyVal
	return nil
}

func (c cpnStore) ListByBusiness(_ context.Context, bizID string) ([]*coupon.Coupon, error) {
	var out []*coupon.Coupon
	for _, cp := range c.coupons {
		if cp.BusinessID == bizID {
			copyVal := *cp
			out = append(out, &copyVal)
		}
	}
	return out, nil
}

func (c cpnStore) GetByID(_ context.Context, bizID, id string) (*coupon.Coupon, error) {
	return c.GetByCodeOrID(context.Background(), bizID, id, "")
}

func (c cpnStore) GetByCodeOrID(_ context.Context, bizID, id, code string) (*coupon.Coupon, error) {
	for _, cp := range c.coupons {
		if cp.BusinessID == bizID && ((id != "" && cp.ID == id) || (code != "" && string(cp.Code) == code)) {
			copyVal := *cp
			return &copyVal, nil
		}
	}
	return nil, coupon.ErrCouponNotFound
}

func (c cpnStore) GetForUpdate(ctx context.Context, bizID, id, code string) (*coupon.Coupon, error) {
	return c.GetByCodeOrID(ctx, bizID, id, code)
}

func (c cpnStore) IncrementUsedCount(_ context.Context, id string) error {
	c.coupons[id].UsedCount++
	return nil
}

func (c cpnStore) UpdateStatus(_ context.Context, bizID, id string, st coupon.Status) error {
	cp, ok := c.coupons[id]
	if !ok || cp.BusinessID != bizID {
		return coupon.ErrCouponNotFound
	}
	cp.Status = st
	return nil
}

type redStore struct{ *inMemAll }

func (r redStore) GetByIdempotencyKey(_ context.Context, bizID, key string) (*coupon.Redemption, error) {
	rec, ok := r.redemptions[bizID+":"+key]
	if !ok {
		return nil, nil
	}
	cp := *rec
	return &cp, nil
}

func (r redStore) HasCustomerRedeemed(_ context.Context, cpnID, custID string) (bool, error) {
	return r.usedByCust[cpnID+":"+custID], nil
}

func (r redStore) Create(_ context.Context, rec *coupon.Redemption) error {
	cp := *rec
	r.redemptions[rec.BusinessID+":"+rec.IdempotencyKey] = &cp
	r.usedByCust[rec.CouponID+":"+rec.CustomerID] = true
	return nil
}

type fakeReads struct{ *inMemAll }

func (f fakeReads) GetCustomerPortal(_ context.Context, customerID string, _ time.Time) (readmodels.CustomerPortal, error) {
	c, ok := f.customers[customerID]
	if !ok {
		return readmodels.CustomerPortal{}, customer.ErrCustomerNotFound
	}
	return readmodels.CustomerPortal{
		CustomerID: c.ID, Name: c.Name, Phone: string(c.Phone), QRToken: c.QRToken,
		StampCards: []readmodels.StampCardView{}, Coupons: []readmodels.CustomerCouponView{}, Redemptions: []readmodels.CustomerRedemptionView{},
	}, nil
}

func (f fakeReads) GetBusinessSummary(_ context.Context, _ string, limit, offset int, _ string) (readmodels.BusinessSummary, error) {
	if limit <= 0 {
		limit = 20
	}
	return readmodels.BusinessSummary{
		TotalStampsGranted: len(f.stamps),
		TotalCoupons:       len(f.coupons),
		TotalRedemptions:   len(f.redemptions),
		Redemptions:        []readmodels.BusinessRedemptionItem{},
		Limit:              limit, Offset: offset, Total: len(f.redemptions),
	}, nil
}

func doJSON(t *testing.T, router http.Handler, method, path string, body any, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "127.0.0.1:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if len(cookies) > 0 && (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete) {
		if headers == nil || headers["Origin"] == "" {
			req.Header.Set("Origin", "http://localhost:5173")
		}
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestFullHTTPEndToEndFlowsSecurityAndRBAC(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	clk := testClock{now: now}
	ids := &testIDs{}
	store := newInMemAll()
	jwtMgr, err := security.NewJWTManager("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("NewJWTManager err: %v", err)
	}

	stf := staffStore{store}
	toks := tokenStore{store}
	cust := custStore{store}
	loy := loyaltyStore{store}
	cpns := cpnStore{store}
	reds := redStore{store}
	reads := fakeReads{store}

	router := infrahttp.NewRouter(infrahttp.RouterDeps{
		Clock:          clk,
		TokenVerifier:  jwtMgr,
		StaffStatus:    stf,
		AuthService:    appauth.NewService(store, store, stf, toks, fastHasher{}, clk, ids),
		SessionService: appauth.NewSessionService(store, stf, cust, toks, fastHasher{}, jwtMgr, clk, ids, security.RefreshTokenTTL),
		CustomerSvc:    appcustomer.NewService(store, cust, cust, fastHasher{}, clk, ids),
		LoyaltySvc:     apployalty.NewService(store, store, loy, loy, cpns, cust, clk, ids, ids),
		CouponSvc:      appcoupon.NewService(store, cpns, reds, cust, clk, ids),
		PortalReader:   reads,
		SummaryReader:  reads,
		AllowedOrigins: []string{"http://localhost:5173"},
		RateLimit:      100,
	})

	// CSRF: blocked foreign Origin
	csrfRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login/staff", map[string]string{"email": "a@b.c", "password": "x"}, nil, map[string]string{
		"Origin": "https://evil.example",
	})
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("CSRF foreign origin status = %d, want 403", csrfRec.Code)
	}

	// RF01: Register business + admin
	regRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/register/business", map[string]any{
		"business_name": "Café Montejo", "currency": "MXN", "timezone": "America/Merida",
		"admin_name": "Edwing", "admin_email": "edwing@kupo.mx", "password": "password123",
	}, nil, map[string]string{"Origin": "http://localhost:5173"})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("RegisterBusiness status = %d body = %s", regRec.Code, regRec.Body.String())
	}

	// RF02: Admin login -> sets HttpOnly cookies
	loginRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login/staff", map[string]string{
		"email": "edwing@kupo.mx", "password": "password123",
	}, nil, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("LoginStaff status = %d body = %s", loginRec.Code, loginRec.Body.String())
	}
	adminCookies := loginRec.Result().Cookies()
	if len(adminCookies) < 2 {
		t.Fatalf("expected 2 HttpOnly cookies, got %d", len(adminCookies))
	}

	// RF03: Create reception account & list staff
	crRec := doJSON(t, router, http.MethodPost, "/api/v1/admin/staff", map[string]string{
		"name": "Ana Caja", "email": "ana@kupo.mx", "password": "reception123",
	}, adminCookies, nil)
	if crRec.Code != http.StatusCreated {
		t.Fatalf("CreateReception status = %d body = %s", crRec.Code, crRec.Body.String())
	}
	var createdStaff struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(crRec.Body.Bytes(), &createdStaff)

	if listRec := doJSON(t, router, http.MethodGet, "/api/v1/admin/staff", nil, adminCookies, nil); listRec.Code != http.StatusOK {
		t.Fatalf("ListStaff status = %d", listRec.Code)
	}

	// RF05: Configure loyalty program (goal=1, expires in 30 days)
	expDays := 30
	loyRec := doJSON(t, router, http.MethodPut, "/api/v1/admin/loyalty-program", map[string]any{
		"stamps_goal": 1, "reward_type": "FREE_REWARD", "reward_title": "Café gratis",
		"reward_valid_days": 15, "stamp_exp_value": expDays, "stamp_exp_unit": "DAYS",
	}, adminCookies, nil)
	if loyRec.Code != http.StatusOK {
		t.Fatalf("ConfigureLoyalty status = %d body = %s", loyRec.Code, loyRec.Body.String())
	}

	// Login reception
	recLogin := doJSON(t, router, http.MethodPost, "/api/v1/auth/login/staff", map[string]string{
		"email": "ana@kupo.mx", "password": "reception123",
	}, nil, nil)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("Reception login status = %d", recLogin.Code)
	}
	recCookies := recLogin.Result().Cookies()

	// RF04: Register customer at reception & lookup by QR
	custRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/customers", map[string]string{
		"name": "Carlos", "phone": "+529991112233", "email": "carlos@kupo.mx", "password": "customer123",
	}, recCookies, nil)
	if custRec.Code != http.StatusCreated {
		t.Fatalf("RegisterCustomer status = %d body = %s", custRec.Code, custRec.Body.String())
	}
	var createdCust struct {
		ID      string `json:"id"`
		QRToken string `json:"qr_token"`
	}
	_ = json.Unmarshal(custRec.Body.Bytes(), &createdCust)

	lkpRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/customers/lookup", map[string]string{
		"qr": createdCust.QRToken,
	}, recCookies, nil)
	if lkpRec.Code != http.StatusOK {
		t.Fatalf("LookupCustomer status = %d body = %s", lkpRec.Code, lkpRec.Body.String())
	}
	if strings.Contains(lkpRec.Body.String(), "qr_token") || strings.Contains(lkpRec.Body.String(), "email") {
		t.Fatalf("LookupCustomer must not leak qr_token or email, got %s", lkpRec.Body.String())
	}

	// Malformed UUID in GrantStamp rejected with 400 BAD_REQUEST
	if badUUID := doJSON(t, router, http.MethodPost, "/api/v1/reception/stamps", map[string]string{
		"customer_id": "not-a-uuid",
	}, recCookies, map[string]string{"Idempotency-Key": "bad-uuid-key"}); badUUID.Code != http.StatusBadRequest {
		t.Fatalf("malformed UUID status = %d, want 400", badUUID.Code)
	}

	// RF06: Grant stamp triggers reward coupon
	stampRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/stamps", map[string]string{
		"customer_id": createdCust.ID,
	}, recCookies, map[string]string{"Idempotency-Key": "stamp-key-1"})
	if stampRec.Code != http.StatusOK {
		t.Fatalf("GrantStamp status = %d body = %s", stampRec.Code, stampRec.Body.String())
	}

	// RF07, RF08, RF09, RF10: Create, Validate, Redeem, Revoke coupon
	cpnRec := doJSON(t, router, http.MethodPost, "/api/v1/admin/coupons", map[string]any{
		"code": "VERANO20", "is_public": true, "discount_type": "PERCENTAGE",
		"discount_value": 20, "currency": "MXN", "max_uses": 5,
		"starts_at":  now.Add(-time.Hour).Format(time.RFC3339),
		"expires_at": now.Add(24 * time.Hour).Format(time.RFC3339),
	}, adminCookies, nil)
	if cpnRec.Code != http.StatusCreated {
		t.Fatalf("CreateCoupon status = %d body = %s", cpnRec.Code, cpnRec.Body.String())
	}

	if listCpnRec := doJSON(t, router, http.MethodGet, "/api/v1/admin/coupons", nil, adminCookies, nil); listCpnRec.Code != http.StatusOK || !strings.Contains(listCpnRec.Body.String(), "VERANO20") {
		t.Fatalf("ListCoupons status = %d body = %s", listCpnRec.Code, listCpnRec.Body.String())
	}

	if valRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/coupons/validate", map[string]any{
		"code": "VERANO20", "customer_id": createdCust.ID, "order_amount": 10000, "currency": "MXN",
	}, recCookies, nil); valRec.Code != http.StatusOK {
		t.Fatalf("ValidateCoupon status = %d body = %s", valRec.Code, valRec.Body.String())
	}

	if redRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/coupons/redeem", map[string]any{
		"code": "VERANO20", "customer_id": createdCust.ID, "order_amount": 10000, "currency": "MXN",
	}, recCookies, map[string]string{"Idempotency-Key": "red-key-1"}); redRec.Code != http.StatusOK {
		t.Fatalf("RedeemCoupon status = %d body = %s", redRec.Code, redRec.Body.String())
	}

	if revRec := doJSON(t, router, http.MethodPost, "/api/v1/admin/coupons/VERANO20/revoke", nil, adminCookies, nil); revRec.Code != http.StatusOK {
		t.Fatalf("RevokeCoupon status = %d body = %s", revRec.Code, revRec.Body.String())
	}

	// RF12: Admin summary
	if sumRec := doJSON(t, router, http.MethodGet, "/api/v1/admin/summary?limit=10&offset=0", nil, adminCookies, nil); sumRec.Code != http.StatusOK {
		t.Fatalf("BusinessSummary status = %d body = %s", sumRec.Code, sumRec.Body.String())
	}

	// RF03: Deactivate reception blocks lookup AND /auth/me immediately via RequireActiveStaff
	if deactRec := doJSON(t, router, http.MethodPatch, "/api/v1/admin/staff/"+createdStaff.ID+"/status", map[string]bool{
		"active": false,
	}, adminCookies, nil); deactRec.Code != http.StatusOK {
		t.Fatalf("Deactivate staff status = %d body = %s", deactRec.Code, deactRec.Body.String())
	}
	if blockedRec := doJSON(t, router, http.MethodPost, "/api/v1/reception/customers/lookup", map[string]string{
		"qr": createdCust.QRToken,
	}, recCookies, nil); blockedRec.Code != http.StatusForbidden {
		t.Fatalf("deactivated reception lookup status = %d, want 403", blockedRec.Code)
	}
	if blockedMe := doJSON(t, router, http.MethodGet, "/api/v1/auth/me", nil, recCookies, nil); blockedMe.Code != http.StatusForbidden {
		t.Fatalf("deactivated reception /auth/me status = %d, want 403", blockedMe.Code)
	}

	// RF11: Customer login, portal access, and RBAC rejection on admin route
	custLogin := doJSON(t, router, http.MethodPost, "/api/v1/auth/login/customer", map[string]string{
		"identifier": "+529991112233", "password": "customer123",
	}, nil, nil)
	if custLogin.Code != http.StatusOK {
		t.Fatalf("Customer login status = %d body = %s", custLogin.Code, custLogin.Body.String())
	}
	custCookies := custLogin.Result().Cookies()

	if portalRec := doJSON(t, router, http.MethodGet, "/api/v1/customer/portal", nil, custCookies, nil); portalRec.Code != http.StatusOK {
		t.Fatalf("CustomerPortal status = %d body = %s", portalRec.Code, portalRec.Body.String())
	}
	if rbacRec := doJSON(t, router, http.MethodGet, "/api/v1/admin/summary", nil, custCookies, nil); rbacRec.Code != http.StatusForbidden {
		t.Fatalf("customer accessing admin summary status = %d, want 403", rbacRec.Code)
	}

	// Refresh & Logout
	if refRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/refresh", nil, custCookies, nil); refRec.Code != http.StatusOK {
		t.Fatalf("Refresh status = %d body = %s", refRec.Code, refRec.Body.String())
	}
	if logOutRec := doJSON(t, router, http.MethodPost, "/api/v1/auth/logout", nil, adminCookies, nil); logOutRec.Code != http.StatusOK {
		t.Fatalf("Logout status = %d", logOutRec.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	t.Parallel()

	clk := testClock{now: time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)}
	rl := infrahttp.NewRateLimiter(2, time.Minute, clk)
	handler := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := range 3 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "10.0.0.1:4444"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusOK {
			t.Fatalf("call %d status = %d, want 200", i, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("call 3 status = %d, want 429", rec.Code)
		}
	}
}

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error { return s.err }

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		pinger     infrahttp.DBPinger
		wantStatus int
		wantBody   string
	}{
		{
			name:       "healthy db returns 200",
			pinger:     stubPinger{},
			wantStatus: http.StatusOK,
			wantBody:   `{"status":"ok","db":"up"}`,
		},
		{
			name:       "db failure returns 503",
			pinger:     stubPinger{err: errors.New("connection refused")},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"unhealthy","db":"down"}`,
		},
		{
			name:       "nil pinger returns 503",
			pinger:     nil,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"status":"unhealthy","db":"unconfigured"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router := infrahttp.NewRouter(infrahttp.RouterDeps{
				DBPinger: tc.pinger,
			})
			req := httptest.NewRequest(http.MethodGet, "/health", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if rec.Body.String() != tc.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestCORSMiddleware(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		env             string
		allowedOrigins  []string
		method          string
		origin          string
		wantStatus      int
		wantAllowOrigin string
	}{
		{
			name:            "production allows configured Cloudflare Pages origin on preflight",
			env:             "production",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodOptions,
			origin:          "https://kupo.pages.dev",
			wantStatus:      http.StatusNoContent,
			wantAllowOrigin: "https://kupo.pages.dev",
		},
		{
			name:            "production blocks localhost origin on preflight",
			env:             "production",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodOptions,
			origin:          "http://localhost:5173",
			wantStatus:      http.StatusForbidden,
			wantAllowOrigin: "",
		},
		{
			name:            "development allows any localhost port on preflight",
			env:             "development",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodOptions,
			origin:          "http://localhost:3000",
			wantStatus:      http.StatusNoContent,
			wantAllowOrigin: "http://localhost:3000",
		},
		{
			name:            "development blocks spoofed localhost subdomain",
			env:             "development",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodOptions,
			origin:          "http://localhost.evil.com",
			wantStatus:      http.StatusForbidden,
			wantAllowOrigin: "",
		},
		{
			name:            "GET with allowed origin returns CORS headers",
			env:             "production",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodGet,
			origin:          "https://kupo.pages.dev",
			wantStatus:      http.StatusOK,
			wantAllowOrigin: "https://kupo.pages.dev",
		},
		{
			name:            "GET with disallowed origin omits Allow-Origin header",
			env:             "production",
			allowedOrigins:  []string{"https://kupo.pages.dev"},
			method:          http.MethodGet,
			origin:          "https://evil.example",
			wantStatus:      http.StatusOK,
			wantAllowOrigin: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router := infrahttp.NewRouter(infrahttp.RouterDeps{
				Env:            tc.env,
				AllowedOrigins: tc.allowedOrigins,
				DBPinger:       stubPinger{},
			})
			req := httptest.NewRequest(tc.method, "/health", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.wantAllowOrigin {
				t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, tc.wantAllowOrigin)
			}
			if tc.wantAllowOrigin != "" {
				if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "PATCH") || !strings.Contains(got, "DELETE") {
					t.Fatalf("unexpected Access-Control-Allow-Methods = %q", got)
				}
				if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") || !strings.Contains(got, "Content-Type") {
					t.Fatalf("unexpected Access-Control-Allow-Headers = %q", got)
				}
			}
		})
	}
}
