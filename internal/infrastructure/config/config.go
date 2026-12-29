// Package config carga y valida la configuración del servidor desde variables de entorno.
package config

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var s3BucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

var (
	// ErrMissingDatabaseURL indica que DATABASE_URL no está configurada.
	ErrMissingDatabaseURL = errors.New("DATABASE_URL is required")
	// ErrInvalidJWTSecret indica que JWT_SECRET tiene menos de 32 bytes.
	ErrInvalidJWTSecret = errors.New("JWT_SECRET must be at least 32 bytes")
	// ErrInvalidWalletTokenSecret indica que WALLET_TOKEN_SECRET tiene menos de 32 bytes o coincide con JWT_SECRET.
	ErrInvalidWalletTokenSecret = errors.New("WALLET_TOKEN_SECRET must be at least 32 bytes and distinct from JWT_SECRET")
	// ErrInvalidInternalJobSecret indica que INTERNAL_JOB_SECRET tiene menos de 32 bytes en producción.
	ErrInvalidInternalJobSecret = errors.New("INTERNAL_JOB_SECRET must be at least 32 bytes in production")
	// ErrInvalidWalletExpiryWindow indica una ventana fuera del rango permitido [1h, 168h].
	ErrInvalidWalletExpiryWindow = errors.New("WALLET_EXPIRY_ALERT_WINDOW must be between 1h and 168h")
	// ErrInvalidTrustedProxyHops indica que TRUSTED_PROXY_HOPS debe ser un entero >= 1.
	ErrInvalidTrustedProxyHops = errors.New("TRUSTED_PROXY_HOPS must be an integer >= 1")
	// ErrInvalidPublicAPIURL indica que PUBLIC_API_URL debe usar https:// en producción cuando Apple Wallet está activo.
	ErrInvalidPublicAPIURL = errors.New("PUBLIC_API_URL must be a valid https URL in production when Apple Wallet is enabled")
	// ErrInvalidGoogleWalletOrigins indica que ALLOWED_ORIGINS/APP_BASE_URL es inválido para Google Wallet en producción.
	ErrInvalidGoogleWalletOrigins = errors.New("Google Wallet requires explicit https ALLOWED_ORIGINS without wildcards in production")
	// ErrInvalidS3Config indica parámetros S3/R2 inválidos o inseguros en producción (RNF13).
	ErrInvalidS3Config = errors.New("invalid S3 object storage configuration")
)

const (
	minExpiryWindow = 1 * time.Hour
	maxExpiryWindow = 168 * time.Hour
	defExpiryWindow = 24 * time.Hour
)

// Config agrupa los parámetros de ejecución de la API de Kupo.
type Config struct {
	Env              string
	Port             string
	HTTPAddr         string
	DatabaseURL      string
	JWTSecret        string
	CookieSecure     bool
	EnableSwagger    bool
	AllowedOrigins   []string
	AppBaseURL       string
	TrustProxy       bool
	TrustedProxyHops int

	// SMTP (RF13)
	SMTPHost string
	SMTPPort string
	SMTPUser string
	SMTPPass string
	SMTPFrom string

	// Apple Wallet & APNs (RF15, RF17, RF18)
	PublicAPIURL      string
	WalletTokenSecret string
	ApplePassTypeID   string
	AppleTeamID       string
	ApplePassCertPEM  string
	ApplePassKeyPEM   string
	AppleWWDRCertPEM  string
	AppleAPNsKeyID    string
	AppleAPNsKeyPEM   string
	AppleAPNsSandbox  bool

	// Google Wallet (RF16, RF18)
	GoogleWalletIssuerID string
	GoogleWalletSAJSON   string
	GoogleWalletLogoURL  string

	// Internal expiry alerts job (RF19)
	WalletExpiryAlertWindow time.Duration
	InternalJobSecret       string

	// Object Storage S3 / Cloudflare R2 (RF20)
	S3Endpoint        string
	S3Region          string
	S3Bucket          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3PublicBaseURL   string
}

// S3Configured indica si todas las credenciales requeridas para Object Storage S3/R2 están presentes.
func (c Config) S3Configured() bool {
	return c.S3Endpoint != "" &&
		c.S3Bucket != "" &&
		c.S3AccessKeyID != "" &&
		c.S3SecretAccessKey != "" &&
		c.S3PublicBaseURL != ""
}

// AppleWalletConfigured indica si todas las credenciales requeridas para emitir .pkpass están presentes.
func (c Config) AppleWalletConfigured() bool {
	return c.PublicAPIURL != "" &&
		c.WalletTokenSecret != "" &&
		c.ApplePassTypeID != "" &&
		c.AppleTeamID != "" &&
		c.ApplePassCertPEM != "" &&
		c.ApplePassKeyPEM != "" &&
		c.AppleWWDRCertPEM != ""
}

// GoogleWalletConfigured indica si las credenciales de Google Wallet están presentes.
func (c Config) GoogleWalletConfigured() bool {
	return c.GoogleWalletIssuerID != "" && c.GoogleWalletSAJSON != ""
}

// LoadFromEnv lee y valida la configuración usando el lookup de entorno proporcionado (o os.LookupEnv).
func LoadFromEnv(lookup func(string) (string, bool)) (Config, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}

	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	env := strings.ToLower(get("ENV", "development"))
	port := get("PORT", "8080")
	httpAddr := get("HTTP_ADDR", ":"+port)

	dbURL := get("DATABASE_URL", "")
	if dbURL == "" {
		return Config{}, ErrMissingDatabaseURL
	}

	jwtSecret := get("JWT_SECRET", "")
	if len(jwtSecret) < 32 {
		return Config{}, ErrInvalidJWTSecret
	}

	cookieSecure := strings.EqualFold(get("COOKIE_SECURE", "true"), "true")
	enableSwagger := strings.EqualFold(get("ENABLE_SWAGGER", "false"), "true")
	trustProxy := strings.EqualFold(get("TRUST_PROXY", "false"), "true")

	hops := 1
	if rawHops := get("TRUSTED_PROXY_HOPS", "1"); rawHops != "" {
		parsedHops, err := strconv.Atoi(rawHops)
		if err != nil || parsedHops < 1 {
			return Config{}, ErrInvalidTrustedProxyHops
		}
		hops = parsedHops
	}

	defaultOrigins := "http://localhost:5173,http://localhost:8080"
	if env == "production" {
		defaultOrigins = ""
	}
	rawOrigins := get("ALLOWED_ORIGINS", defaultOrigins)
	parts := strings.Split(rawOrigins, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	defaultAppBaseURL := "http://localhost:5173"
	if env == "production" {
		defaultAppBaseURL = "https://kupo.pages.dev"
	}

	walletTokenSecret := get("WALLET_TOKEN_SECRET", "")
	if walletTokenSecret != "" {
		if len(walletTokenSecret) < 32 || equalSecretHash(walletTokenSecret, jwtSecret) {
			return Config{}, ErrInvalidWalletTokenSecret
		}
	}

	internalJobSecret := get("INTERNAL_JOB_SECRET", "")
	if env == "production" && internalJobSecret != "" && len(internalJobSecret) < 32 {
		return Config{}, ErrInvalidInternalJobSecret
	}

	expiryWindow := defExpiryWindow
	if rawWin := get("WALLET_EXPIRY_ALERT_WINDOW", ""); rawWin != "" {
		parsedWin, err := time.ParseDuration(rawWin)
		if err != nil || parsedWin < minExpiryWindow || parsedWin > maxExpiryWindow {
			return Config{}, ErrInvalidWalletExpiryWindow
		}
		expiryWindow = parsedWin
	}

	cfg := Config{
		Env:                     env,
		Port:                    port,
		HTTPAddr:                httpAddr,
		DatabaseURL:             dbURL,
		JWTSecret:               jwtSecret,
		CookieSecure:            cookieSecure,
		EnableSwagger:           enableSwagger,
		AllowedOrigins:          origins,
		AppBaseURL:              get("APP_BASE_URL", defaultAppBaseURL),
		TrustProxy:              trustProxy,
		TrustedProxyHops:        hops,
		SMTPHost:                get("SMTP_HOST", ""),
		SMTPPort:                get("SMTP_PORT", "587"),
		SMTPUser:                get("SMTP_USER", ""),
		SMTPPass:                get("SMTP_PASS", ""),
		SMTPFrom:                get("SMTP_FROM", ""),
		PublicAPIURL:            strings.TrimRight(get("PUBLIC_API_URL", ""), "/"),
		WalletTokenSecret:       walletTokenSecret,
		ApplePassTypeID:         get("APPLE_PASS_TYPE_ID", ""),
		AppleTeamID:             get("APPLE_TEAM_ID", ""),
		ApplePassCertPEM:        normalizePEM(get("APPLE_PASS_CERT_PEM", "")),
		ApplePassKeyPEM:         normalizePEM(get("APPLE_PASS_KEY_PEM", "")),
		AppleWWDRCertPEM:        normalizePEM(get("APPLE_WWDR_CERT_PEM", "")),
		AppleAPNsKeyID:          get("APPLE_APNS_KEY_ID", ""),
		AppleAPNsKeyPEM:         normalizePEM(get("APPLE_APNS_KEY_PEM", "")),
		AppleAPNsSandbox:        strings.EqualFold(get("APPLE_APNS_SANDBOX", "false"), "true"),
		GoogleWalletIssuerID:    get("GOOGLE_WALLET_ISSUER_ID", ""),
		GoogleWalletSAJSON:      get("GOOGLE_WALLET_SA_JSON", ""),
		GoogleWalletLogoURL:     get("GOOGLE_WALLET_LOGO_URL", ""),
		WalletExpiryAlertWindow: expiryWindow,
		InternalJobSecret:       internalJobSecret,
		S3Endpoint:              strings.TrimRight(get("S3_ENDPOINT", ""), "/"),
		S3Region:                get("S3_REGION", "auto"),
		S3Bucket:                get("S3_BUCKET", ""),
		S3AccessKeyID:           get("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey:       get("S3_SECRET_ACCESS_KEY", ""),
		S3PublicBaseURL:         strings.TrimRight(get("S3_PUBLIC_BASE_URL", ""), "/"),
	}

	if cfg.S3Bucket != "" && !s3BucketPattern.MatchString(cfg.S3Bucket) {
		return Config{}, ErrInvalidS3Config
	}

	if env == "production" {
		if cfg.AppleWalletConfigured() && !isHTTPSURL(cfg.PublicAPIURL) {
			return Config{}, ErrInvalidPublicAPIURL
		}
		if cfg.GoogleWalletConfigured() && !validProdOrigins(cfg.AllowedOrigins) {
			return Config{}, ErrInvalidGoogleWalletOrigins
		}
		if cfg.GoogleWalletLogoURL != "" && !isSafeProdHTTPSURL(cfg.GoogleWalletLogoURL, false) {
			return Config{}, ErrInvalidS3Config
		}
		if cfg.S3Configured() {
			if !isSafeProdHTTPSURL(cfg.S3Endpoint, true) || !isSafeProdHTTPSURL(cfg.S3PublicBaseURL, false) {
				return Config{}, ErrInvalidS3Config
			}
		}
	}

	return cfg, nil
}

func isSafeProdHTTPSURL(raw string, rejectInternalHost bool) bool {
	if strings.Contains(raw, "*") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return false
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if rejectInternalHost {
		host := strings.ToLower(u.Hostname())
		if host == "localhost" || host == "metadata.google.internal" || strings.HasSuffix(host, ".internal") {
			return false
		}
		if addr, err := netip.ParseAddr(host); err == nil {
			a := addr.Unmap()
			if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsUnspecified() {
				return false
			}
		}
	}
	return true
}

func equalSecretHash(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func normalizePEM(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.ReplaceAll(raw, `\n`, "\n")
}

func isHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "https") && u.Host != ""
}

func validProdOrigins(origins []string) bool {
	if len(origins) == 0 {
		return false
	}
	for _, o := range origins {
		if strings.Contains(o, "*") || !isHTTPSURL(o) {
			return false
		}
	}
	return true
}
