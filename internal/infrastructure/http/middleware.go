package http

import (
	"context"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/clock"
)

const (
	accessCookieName     = "kupo_access"
	refreshCookieName    = "kupo_refresh"
	maxRateBuckets       = 10000
	applePassKitPrefix   = "/api/v1/wallet/apple/v1/"
	internalJobsPrefix   = "/api/v1/internal/jobs/"
	businessAssetsPrefix = "/api/v1/admin/business/assets/"
)

type claimsCtxKey struct{}

// AccessTokenVerifier valida el JWT HS256 de acceso y devuelve los claims del dominio.
type AccessTokenVerifier interface {
	VerifyAccessToken(tokenString string, now time.Time) (domainauth.Claims, error)
}

// StaffStatusFinder consulta el estado vigente (ACTIVE/INACTIVE) de una cuenta de personal por PK.
type StaffStatusFinder interface {
	GetStatusByID(ctx context.Context, staffID string) (domainauth.StaffStatus, error)
}

func claimsFromContext(ctx context.Context) (domainauth.Claims, bool) {
	c, ok := ctx.Value(claimsCtxKey{}).(domainauth.Claims)
	return c, ok
}

func securityHeaders(cookieSecure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
			if !strings.HasPrefix(r.URL.Path, "/docs") {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			}
			if cookieSecure {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isAllowedOrigin valida si el Origin coincide con la allowlist o con http://localhost:* en desarrollo.
func isAllowedOrigin(origin string, allowedOrigins []string, env string) bool {
	if origin == "" {
		return false
	}
	if slices.Contains(allowedOrigins, origin) {
		return true
	}
	if strings.EqualFold(env, "production") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "http") &&
		strings.EqualFold(u.Hostname(), "localhost") &&
		u.User == nil &&
		u.Path == "" &&
		u.RawQuery == "" &&
		u.Fragment == ""
}

// corsMiddleware aplica CORS estricto basado en ALLOWED_ORIGINS (y http://localhost:* fuera de producción).
func corsMiddleware(allowedOrigins []string, env string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")

			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin != "" {
				allowed := isAllowedOrigin(origin, allowedOrigins, env)
				if allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
					w.Header().Set("Access-Control-Max-Age", "300")
				}

				if r.Method == http.MethodOptions {
					w.Header().Add("Vary", "Access-Control-Request-Method")
					w.Header().Add("Vary", "Access-Control-Request-Headers")
					if !allowed {
						w.WriteHeader(http.StatusForbidden)
						return
					}
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// csrfMiddleware protege mutaciones contra CSRF en modo fail-closed cuando existen cookies de sesión (ADR 0003).
// Exime exclusivamente los prefijos máquina-a-máquina que jamás leen cookies de sesión (ADR 0007 / ADR 0008).
func csrfMiddleware(allowedOrigins []string, env string, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isCSRFExemptMachinePath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if isMutatingMethod(r.Method) {
				origin := strings.TrimSpace(r.Header.Get("Origin"))
				sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))

				if origin != "" && !isAllowedOrigin(origin, allowedOrigins, env) {
					writeError(w, logger, domainauth.ErrForbidden)
					return
				}

				switch sfs {
				case "", "same-origin", "none":
					// permitido si cumple la regla de origen/cookies abajo
				case "same-site", "cross-site":
					// En same-site o cross-site (ej. Cloudflare Pages -> Cloud Run), exigir Origin explícitamente en allowlist.
					if origin == "" {
						writeError(w, logger, domainauth.ErrForbidden)
						return
					}
				default:
					writeError(w, logger, domainauth.ErrForbidden)
					return
				}

				// Fail-closed: si la petición lleva cookies de sesión, exigir al menos Origin o Sec-Fetch-Site válido.
				if hasSessionCookie(r) && origin == "" && sfs == "" {
					writeError(w, logger, domainauth.ErrForbidden)
					return
				}

				if r.ContentLength != 0 {
					ct := strings.TrimSpace(r.Header.Get("Content-Type"))
					mediaType, _, err := mime.ParseMediaType(ct)
					if err != nil {
						writeError(w, logger, errBadRequest)
						return
					}
					allowMultipart := r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, businessAssetsPrefix)
					if mediaType != "application/json" && !(allowMultipart && mediaType == "multipart/form-data") {
						writeError(w, logger, errBadRequest)
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isCSRFExemptMachinePath(path string) bool {
	return strings.HasPrefix(path, applePassKitPrefix) || strings.HasPrefix(path, internalJobsPrefix)
}

func hasSessionCookie(r *http.Request) bool {
	if _, err := r.Cookie(accessCookieName); err == nil {
		return true
	}
	if _, err := r.Cookie(refreshCookieName); err == nil {
		return true
	}
	return false
}

func isMutatingMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func requireAuth(verifier AccessTokenVerifier, clk clock.Clock, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(accessCookieName)
			if err != nil || strings.TrimSpace(cookie.Value) == "" {
				writeError(w, logger, domainauth.ErrUnauthorized)
				return
			}
			claims, err := verifier.VerifyAccessToken(cookie.Value, clk.Now().UTC())
			if err != nil {
				writeError(w, logger, domainauth.ErrUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), claimsCtxKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requireRole(logger *slog.Logger, roles ...domainauth.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := claimsFromContext(r.Context())
			if !ok {
				writeError(w, logger, domainauth.ErrUnauthorized)
				return
			}
			if !slices.Contains(roles, claims.Role) {
				writeError(w, logger, domainauth.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireActiveStaff garantiza bloqueo inmediato al desactivar una cuenta de Recepción o Admin (RF03, ADR 0003).
func requireActiveStaff(finder StaffStatusFinder, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := claimsFromContext(r.Context())
			if !ok {
				writeError(w, logger, domainauth.ErrUnauthorized)
				return
			}
			if claims.Role != domainauth.RoleAdmin && claims.Role != domainauth.RoleReception {
				writeError(w, logger, domainauth.ErrForbidden)
				return
			}
			status, err := finder.GetStatusByID(r.Context(), claims.UserID)
			if err != nil || status != domainauth.StaffStatusActive {
				writeError(w, logger, domainauth.ErrStaffInactive)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type rateBucket struct {
	count   int
	resetAt time.Time
}

// RateLimiter implementa un limitador acotado en memoria por IP y ventana fija con evicción de buckets expirados (RNF05).
type RateLimiter struct {
	mu               sync.Mutex
	buckets          map[string]rateBucket
	limit            int
	window           time.Duration
	clk              clock.Clock
	trustProxy       bool
	trustedProxyHops int
}

// NewRateLimiter crea un limitador de peticiones por IP directa (sin confiar en X-Forwarded-For).
func NewRateLimiter(limit int, window time.Duration, clk clock.Clock) *RateLimiter {
	return NewRateLimiterWithProxy(limit, window, clk, false, 1)
}

// NewRateLimiterWithProxy crea un limitador soportando extracción segura de IP detrás de reverse proxy (ADR 0008).
func NewRateLimiterWithProxy(limit int, window time.Duration, clk clock.Clock, trustProxy bool, hops int) *RateLimiter {
	if hops < 1 {
		hops = 1
	}
	return &RateLimiter{
		buckets:          make(map[string]rateBucket),
		limit:            limit,
		window:           window,
		clk:              clk,
		trustProxy:       trustProxy,
		trustedProxyHops: hops,
	}
}

// Middleware aplica el límite de tasa por IP cliente devolviendo 429 Too Many Requests al excederlo.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rl == nil || rl.limit <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		ip := extractClientIP(r, rl.trustProxy, rl.trustedProxyHops)
		now := rl.clk.Now().UTC()

		rl.mu.Lock()
		if len(rl.buckets) >= maxRateBuckets {
			for k, v := range rl.buckets {
				if !now.Before(v.resetAt) {
					delete(rl.buckets, k)
				}
			}
			// Si aún supera el tope bajo ataque distribuido, reiniciar mapa para evitar OOM.
			if len(rl.buckets) >= maxRateBuckets {
				clear(rl.buckets)
			}
		}

		b, ok := rl.buckets[ip]
		if !ok || !now.Before(b.resetAt) {
			b = rateBucket{count: 0, resetAt: now.Add(rl.window)}
		}
		b.count++
		rl.buckets[ip] = b
		exceeded := b.count > rl.limit
		rl.mu.Unlock()

		if exceeded {
			writeJSON(w, http.StatusTooManyRequests, errorEnvelope{
				Error: errorBody{Code: "RATE_LIMITED", Message: "too many requests"},
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractClientIP(r *http.Request, trustProxy bool, hops int) string {
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			valid := make([]string, 0, len(parts))
			for _, raw := range parts {
				addr, err := netip.ParseAddr(strings.TrimSpace(raw))
				if err != nil {
					continue
				}
				valid = append(valid, addr.Unmap().String())
			}
			if len(valid) >= hops {
				return valid[len(valid)-hops]
			}
		}
	}
	return normalizeRemoteAddr(r.RemoteAddr)
}

func normalizeRemoteAddr(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}
