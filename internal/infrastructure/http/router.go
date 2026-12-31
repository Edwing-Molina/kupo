// Package http implementa los adaptadores de transporte HTTP de Kupo sobre net/http (Go 1.23+).
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	appauth "cupones-app/internal/application/auth"
	appbusiness "cupones-app/internal/application/business"
	appcoupon "cupones-app/internal/application/coupon"
	appcustomer "cupones-app/internal/application/customer"
	apployalty "cupones-app/internal/application/loyalty"
	"cupones-app/internal/application/readmodels"
	appwallet "cupones-app/internal/application/wallet"
	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/clock"
	"cupones-app/internal/infrastructure/buildinfo"
)

const healthPingTimeout = 3 * time.Second

// DBPinger verifica conectividad básica con la base de datos para el endpoint de salud.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// RouterDeps agrupa todas las dependencias inyectadas al enrutador HTTP de Kupo.
type RouterDeps struct {
	Env                string
	Logger             *slog.Logger
	Clock              clock.Clock
	DBPinger           DBPinger
	TokenVerifier      AccessTokenVerifier
	StaffStatus        StaffStatusFinder
	AuthService        *appauth.Service
	SessionService     *appauth.SessionService
	PasswordResetSvc   *appauth.PasswordResetService
	BusinessProfileSvc *appbusiness.ProfileService
	CustomerSvc        *appcustomer.Service
	LoyaltySvc         *apployalty.Service
	CouponSvc          *appcoupon.Service
	WalletSvc          *appwallet.Service
	PortalReader       readmodels.CustomerPortalReader
	SummaryReader      readmodels.BusinessSummaryReader
	CookieSecure       bool
	EnableSwagger      bool
	AllowedOrigins     []string
	TrustProxy         bool
	TrustedProxyHops   int
	InternalJobSecret  string
	RateLimit          int
	RateWindow         time.Duration
}

type apiHandler struct {
	logger             *slog.Logger
	clk                clock.Clock
	staffStatus        StaffStatusFinder
	authSvc            *appauth.Service
	sessionSvc         *appauth.SessionService
	passwordResetSvc   *appauth.PasswordResetService
	businessProfileSvc *appbusiness.ProfileService
	customerSvc        *appcustomer.Service
	loyaltySvc         *apployalty.Service
	couponSvc          *appcoupon.Service
	walletSvc          *appwallet.Service
	portalReader       readmodels.CustomerPortalReader
	summaryReader      readmodels.BusinessSummaryReader
	cookieSecure       bool
	internalJobSecret  string
}

// NewHealthRouter construye el enrutador mínimo de salud (útil en arranque o tests ligeros).
func NewHealthRouter() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	mux.HandleFunc("GET /version", handleVersion)
	return mux
}

// NewRouter construye el árbol HTTP completo de Kupo con seguridad, CORS, RBAC, CSRF y rate limiting.
func NewRouter(d RouterDeps) http.Handler {
	mux := NewHealthRouter()
	mux.HandleFunc("GET /health", handleHealth(d.DBPinger, d.Logger))

	if d.EnableSwagger {
		registerSwaggerRoutes(mux)
	}

	if d.AuthService == nil {
		return securityHeaders(d.CookieSecure)(corsMiddleware(d.AllowedOrigins, d.Env)(mux))
	}

	h := &apiHandler{
		logger:             d.Logger,
		clk:                d.Clock,
		staffStatus:        d.StaffStatus,
		authSvc:            d.AuthService,
		sessionSvc:         d.SessionService,
		passwordResetSvc:   d.PasswordResetSvc,
		businessProfileSvc: d.BusinessProfileSvc,
		customerSvc:        d.CustomerSvc,
		loyaltySvc:         d.LoyaltySvc,
		couponSvc:          d.CouponSvc,
		walletSvc:          d.WalletSvc,
		portalReader:       d.PortalReader,
		summaryReader:      d.SummaryReader,
		cookieSecure:       d.CookieSecure,
		internalJobSecret:  d.InternalJobSecret,
	}

	rateLimit := d.RateLimit
	if rateLimit == 0 {
		rateLimit = 60
	}
	rateWindow := d.RateWindow
	if rateWindow == 0 {
		rateWindow = time.Minute
	}
	opRL := NewRateLimiterWithProxy(rateLimit, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	authLimit := rateLimit / 2
	if authLimit < 10 {
		authLimit = rateLimit
	}
	authRL := NewRateLimiterWithProxy(authLimit, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	passKitRL := NewRateLimiterWithProxy(rateLimit, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	logRL := NewRateLimiterWithProxy(10, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	jobRL := NewRateLimiterWithProxy(10, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	assetRL := NewRateLimiterWithProxy(10, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)
	mapsRL := NewRateLimiterWithProxy(15, rateWindow, d.Clock, d.TrustProxy, d.TrustedProxyHops)

	authMW := requireAuth(d.TokenVerifier, d.Clock, d.Logger)
	activeStaffMW := requireActiveStaff(d.StaffStatus, d.Logger)
	adminOnly := chain(authMW, activeStaffMW, requireRole(d.Logger, domainauth.RoleAdmin))
	receptionOrAdmin := chain(authMW, activeStaffMW, requireRole(d.Logger, domainauth.RoleReception, domainauth.RoleAdmin))
	customerOnly := chain(authMW, requireRole(d.Logger, domainauth.RoleCustomer))

	// Auth & Registro público (con rate limiting estricto para Argon2id)
	mux.Handle("POST /api/v1/auth/register/business", authRL.Middleware(http.HandlerFunc(h.handleRegisterBusiness)))
	mux.Handle("POST /api/v1/auth/register/customer", authRL.Middleware(http.HandlerFunc(h.handleRegisterCustomerSelf)))
	mux.Handle("POST /api/v1/auth/login/staff", authRL.Middleware(http.HandlerFunc(h.handleLoginStaff)))
	mux.Handle("POST /api/v1/auth/forgot-password", authRL.Middleware(http.HandlerFunc(h.handleForgotPassword)))
	mux.Handle("POST /api/v1/auth/reset-password", authRL.Middleware(http.HandlerFunc(h.handleResetPassword)))
	mux.Handle("POST /api/v1/auth/login/customer", authRL.Middleware(http.HandlerFunc(h.handleLoginCustomer)))
	mux.Handle("POST /api/v1/auth/refresh", authRL.Middleware(http.HandlerFunc(h.handleRefresh)))
	mux.Handle("POST /api/v1/auth/logout", authRL.Middleware(http.HandlerFunc(h.handleLogout)))
	mux.Handle("GET /api/v1/auth/me", authMW(http.HandlerFunc(h.handleMe)))

	// Panel Administrador (RF03, RF05, RF07, RF10, RF12, RF14, RF20, RF23)
	mux.Handle("GET /api/v1/admin/business/profile", adminOnly(http.HandlerFunc(h.handleGetBusinessProfile)))
	mux.Handle("PUT /api/v1/admin/business/profile", opRL.Middleware(adminOnly(http.HandlerFunc(h.handleUpdateBusinessProfile))))
	mux.Handle("POST /api/v1/admin/business/location/resolve-maps-url", mapsRL.Middleware(adminOnly(http.HandlerFunc(h.handleResolveBusinessMapsURL))))
	mux.Handle("POST /api/v1/admin/business/assets/{kind}", assetRL.Middleware(adminOnly(http.HandlerFunc(h.handleUploadBusinessAsset))))
	mux.Handle("DELETE /api/v1/admin/business/assets/{kind}", assetRL.Middleware(adminOnly(http.HandlerFunc(h.handleDeleteBusinessAsset))))
	mux.Handle("POST /api/v1/admin/staff", authRL.Middleware(adminOnly(http.HandlerFunc(h.handleCreateReception))))
	mux.Handle("GET /api/v1/admin/staff", adminOnly(http.HandlerFunc(h.handleListStaff)))
	mux.Handle("PATCH /api/v1/admin/staff/{id}/status", adminOnly(http.HandlerFunc(h.handleSetReceptionStatus)))
	mux.Handle("PUT /api/v1/admin/loyalty-program", opRL.Middleware(adminOnly(http.HandlerFunc(h.handleConfigureLoyalty))))
	mux.Handle("GET /api/v1/admin/coupons", adminOnly(http.HandlerFunc(h.handleListCoupons)))
	mux.Handle("POST /api/v1/admin/coupons", opRL.Middleware(adminOnly(http.HandlerFunc(h.handleCreateCoupon))))
	mux.Handle("POST /api/v1/admin/coupons/{code}/revoke", opRL.Middleware(adminOnly(http.HandlerFunc(h.handleRevokeCoupon))))
	mux.Handle("GET /api/v1/admin/summary", adminOnly(http.HandlerFunc(h.handleBusinessSummary)))

	// Panel Recepción (RF04, RF06, RF08, RF09)
	mux.Handle("POST /api/v1/reception/customers", authRL.Middleware(receptionOrAdmin(http.HandlerFunc(h.handleRegisterCustomerReception))))
	mux.Handle("POST /api/v1/reception/customers/lookup", opRL.Middleware(receptionOrAdmin(http.HandlerFunc(h.handleLookupCustomer))))
	mux.Handle("POST /api/v1/reception/stamps", opRL.Middleware(receptionOrAdmin(http.HandlerFunc(h.handleGrantStamp))))
	mux.Handle("POST /api/v1/reception/coupons/validate", opRL.Middleware(receptionOrAdmin(http.HandlerFunc(h.handleValidateCoupon))))
	mux.Handle("POST /api/v1/reception/coupons/redeem", opRL.Middleware(receptionOrAdmin(http.HandlerFunc(h.handleRedeemCoupon))))

	// Portal Cliente (RF11, RF15, RF16)
	mux.Handle("GET /api/v1/customer/portal", customerOnly(http.HandlerFunc(h.handleCustomerPortal)))
	mux.Handle("POST /api/v1/customer/wallet/apple/{business_id}", opRL.Middleware(customerOnly(http.HandlerFunc(h.handleIssueApplePass))))
	mux.Handle("POST /api/v1/customer/wallet/google/{business_id}", opRL.Middleware(customerOnly(http.HandlerFunc(h.handleIssueGooglePass))))

	// Apple PassKit Web Service v1 (RF17 — exento CSRF, sin cookies, passKitRL/logRL dedicados)
	mux.Handle("POST /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}/{serial}", passKitRL.Middleware(http.HandlerFunc(h.handlePassKitRegister)))
	mux.Handle("GET /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}", passKitRL.Middleware(http.HandlerFunc(h.handlePassKitListUpdated)))
	mux.Handle("GET /api/v1/wallet/apple/v1/passes/{passTypeID}/{serial}", passKitRL.Middleware(http.HandlerFunc(h.handlePassKitGetPass)))
	mux.Handle("DELETE /api/v1/wallet/apple/v1/devices/{deviceID}/registrations/{passTypeID}/{serial}", passKitRL.Middleware(http.HandlerFunc(h.handlePassKitUnregister)))
	mux.Handle("POST /api/v1/wallet/apple/v1/log", logRL.Middleware(http.HandlerFunc(h.handlePassKitLog)))

	// Jobs Internos (RF19 — exento CSRF, rechaza Origin/Sec-Fetch-Site, X-Internal-Job-Secret)
	mux.Handle("POST /api/v1/internal/jobs/expiring-coupons", jobRL.Middleware(http.HandlerFunc(h.handleInternalExpiringCouponsJob)))

	return securityHeaders(d.CookieSecure)(
		corsMiddleware(d.AllowedOrigins, d.Env)(
			csrfMiddleware(d.AllowedOrigins, d.Env, d.Logger)(mux),
		),
	)
}

func chain(mws ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(final http.Handler) http.Handler {
		for i := len(mws) - 1; i >= 0; i-- {
			final = mws[i](final)
		}
		return final
	}
}

func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func handleVersion(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(buildinfo.Current())
}

func handleHealth(pinger DBPinger, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if pinger == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unhealthy","db":"unconfigured"}`))
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()

		if err := pinger.Ping(ctx); err != nil {
			if logger != nil {
				logger.Warn("health check db ping failed", "err", err)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unhealthy","db":"down"}`))
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","db":"up"}`))
	}
}
