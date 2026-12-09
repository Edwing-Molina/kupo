package http

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	domainauth "cupones-app/internal/domain/auth"
	"cupones-app/internal/domain/clock"
)

const (
	accessCookieName  = "kupo_access"
	refreshCookieName = "kupo_refresh"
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

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// csrfMiddleware exige Content-Type JSON en mutaciones con cuerpo y valida Origin / Sec-Fetch-Site (ADR 0003).
func csrfMiddleware(allowedOrigins []string, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isMutatingMethod(r.Method) {
				if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
					if !slices.Contains(allowedOrigins, origin) {
						writeError(w, logger, domainauth.ErrForbidden)
						return
					}
				}
				if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && sfs != "same-origin" && sfs != "same-site" && sfs != "none" {
					writeError(w, logger, domainauth.ErrForbidden)
					return
				}
				if r.ContentLength != 0 {
					ct := r.Header.Get("Content-Type")
					if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "application/json") {
						writeError(w, logger, errBadRequest)
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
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

// RateLimiter implementa un limitador simple por IP y ventana fija seguro para concurrencia (RNF05).
type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]rateBucket
	limit   int
	window  time.Duration
	clk     clock.Clock
}

// NewRateLimiter crea un limitador de peticiones por IP.
func NewRateLimiter(limit int, window time.Duration, clk clock.Clock) *RateLimiter {
	return &RateLimiter{
		buckets: make(map[string]rateBucket),
		limit:   limit,
		window:  window,
		clk:     clk,
	}
}

// Middleware aplica el límite de tasa por IP remota devolviendo 429 Too Many Requests al excederlo.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rl == nil || rl.limit <= 0 {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r.RemoteAddr)
		now := rl.clk.Now().UTC()

		rl.mu.Lock()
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

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
