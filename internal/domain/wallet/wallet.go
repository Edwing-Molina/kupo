// Package wallet modela las entidades puras, reglas y validaciones de pases Apple/Google Wallet.
package wallet

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

const (
	// MaxDevicesPerPass es el límite máximo de dispositivos Apple registrados por pase (RF17).
	MaxDevicesPerPass = 10
	// MaxBackFieldCoupons es el límite máximo de cupones vigentes mostrados en el reverso del pase (RF15/RF16).
	MaxBackFieldCoupons = 10
	// GoogleMaxPushPer24h es la cuota compartida de notificaciones TEXT_AND_NOTIFY cada 24h en Google Wallet (RF18/RF19).
	GoogleMaxPushPer24h = 3
	// MinAuthTokenSaltBytes es la entropía mínima del salt por pase Apple Wallet.
	MinAuthTokenSaltBytes = 16
)

var (
	// ErrInvalidWalletPlatform indica una plataforma distinta de APPLE o GOOGLE.
	ErrInvalidWalletPlatform = errors.New("invalid wallet platform")
	// ErrInvalidDeviceID indica un deviceLibraryIdentifier fuera del patrón permitido.
	ErrInvalidDeviceID = errors.New("invalid apple device library id")
	// ErrInvalidPushToken indica un pushToken APNs fuera del formato hexadecimal permitido.
	ErrInvalidPushToken = errors.New("invalid apple push token")
	// ErrWalletDeviceLimitReached indica que el pase alcanzó el máximo de dispositivos registrados.
	ErrWalletDeviceLimitReached = errors.New("maximum registered devices per pass reached")
	// ErrWalletPassNotFound indica que no existe el pase Wallet solicitado.
	ErrWalletPassNotFound = errors.New("wallet pass not found")
	// ErrWalletUnauthorized indica fallo en la verificación criptográfica del pase.
	ErrWalletUnauthorized = errors.New("wallet pass unauthorized")
)

var (
	deviceIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	pushTokenPattern = regexp.MustCompile(`^[0-9A-Fa-f]{32,256}$`)
	envSanitizer     = regexp.MustCompile(`[^a-z0-9_]`)
)

// Platform identifica el ecosistema nativo del pase digital.
type Platform string

// Plataformas soportadas en Kupo v2.0.
const (
	PlatformApple  Platform = "APPLE"
	PlatformGoogle Platform = "GOOGLE"
)

// ParsePlatform valida y normaliza la plataforma del pase.
func ParsePlatform(raw string) (Platform, error) {
	switch Platform(strings.ToUpper(strings.TrimSpace(raw))) {
	case PlatformApple:
		return PlatformApple, nil
	case PlatformGoogle:
		return PlatformGoogle, nil
	default:
		return "", ErrInvalidWalletPlatform
	}
}

// NotificationType identifica los tipos de alerta programada persistidos para idempotencia.
type NotificationType string

// Tipos de alerta persistidos en wallet_notifications.
const (
	NotificationCouponExpiring NotificationType = "COUPON_EXPIRING"
)

// NotificationStatus identifica el estado de entrega de una alerta programada (at-most-once).
type NotificationStatus string

// Estados de entrega en wallet_notifications.
const (
	NotificationPending NotificationStatus = "PENDING"
	NotificationSent    NotificationStatus = "SENT"
	NotificationFailed  NotificationStatus = "FAILED"
)

// Pass representa un pase digital persistido para un cliente en un negocio y plataforma.
type Pass struct {
	ID               string
	BusinessID       string
	CustomerID       string
	Platform         Platform
	SerialNumber     string
	AuthTokenSalt    []byte
	GoogleObjectID   string
	LastEventMessage string
	UpdatedAt        time.Time
	CreatedAt        time.Time
}

// NewApplePass construye una entidad Pass válida para Apple Wallet.
func NewApplePass(id, businessID, customerID, serialNumber string, salt []byte, now time.Time) (*Pass, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(businessID) == "" ||
		strings.TrimSpace(customerID) == "" || strings.TrimSpace(serialNumber) == "" {
		return nil, ErrWalletPassNotFound
	}
	if len(salt) < MinAuthTokenSaltBytes {
		return nil, ErrWalletUnauthorized
	}
	saltCopy := append([]byte(nil), salt...)
	ts := now.UTC().Truncate(time.Second)
	return &Pass{
		ID:            strings.TrimSpace(id),
		BusinessID:    strings.TrimSpace(businessID),
		CustomerID:    strings.TrimSpace(customerID),
		Platform:      PlatformApple,
		SerialNumber:  strings.TrimSpace(serialNumber),
		AuthTokenSalt: saltCopy,
		UpdatedAt:     ts,
		CreatedAt:     ts,
	}, nil
}

// NewGooglePass construye una entidad Pass válida para Google Wallet.
func NewGooglePass(id, businessID, customerID, serialNumber, googleObjectID string, now time.Time) (*Pass, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(businessID) == "" ||
		strings.TrimSpace(customerID) == "" || strings.TrimSpace(serialNumber) == "" ||
		strings.TrimSpace(googleObjectID) == "" {
		return nil, ErrWalletPassNotFound
	}
	ts := now.UTC().Truncate(time.Second)
	return &Pass{
		ID:             strings.TrimSpace(id),
		BusinessID:     strings.TrimSpace(businessID),
		CustomerID:     strings.TrimSpace(customerID),
		Platform:       PlatformGoogle,
		SerialNumber:   strings.TrimSpace(serialNumber),
		GoogleObjectID: strings.TrimSpace(googleObjectID),
		UpdatedAt:      ts,
		CreatedAt:      ts,
	}, nil
}

// ValidateDeviceLibraryID valida el identificador de dispositivo del protocolo Apple PassKit.
func ValidateDeviceLibraryID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !deviceIDPattern.MatchString(trimmed) {
		return "", ErrInvalidDeviceID
	}
	return trimmed, nil
}

// ValidatePushToken valida el token hexadecimal APNs recibido en el registro PassKit.
func ValidatePushToken(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !pushTokenPattern.MatchString(trimmed) {
		return "", ErrInvalidPushToken
	}
	return strings.ToLower(trimmed), nil
}

// FormatGoogleClassID construye el ID de LoyaltyClass aislado por entorno y tenant.
func FormatGoogleClassID(issuerID, env, businessID string) string {
	return fmt.Sprintf("%s.kupo_%s_biz_%s", strings.TrimSpace(issuerID), sanitizeEnv(env), strings.TrimSpace(businessID))
}

// FormatGoogleObjectID construye el ID de LoyaltyObject aislado por entorno usando serial UUID v4 opaco.
func FormatGoogleObjectID(issuerID, env, serialNumber string) string {
	return fmt.Sprintf("%s.kupo_%s_pass_%s", strings.TrimSpace(issuerID), sanitizeEnv(env), strings.TrimSpace(serialNumber))
}

func sanitizeEnv(env string) string {
	cleaned := envSanitizer.ReplaceAllString(strings.ToLower(strings.TrimSpace(env)), "")
	if cleaned == "" {
		return "dev"
	}
	return cleaned
}

// CouponSummary representa un cupón elegible resumido para el reverso/detalles del pase.
type CouponSummary struct {
	ID           string
	Code         string
	BenefitLabel string
	IsPersonal   bool
	ExpiresAt    time.Time
}

// PassSnapshot agrupa el estado proyectado de la tarjeta de sellos para renderizar Apple/Google Wallet.
type PassSnapshot struct {
	BusinessID       string
	BusinessName     string
	BrandColor       vo.BrandColor
	LogoURL          string
	HeroImageURL     string
	Location         *business.Location
	CustomerID       string
	CustomerName     string
	CustomerQRToken  string
	ActiveStamps     int
	StampsGoal       int
	RewardSummary    string
	ActiveCoupons    []CouponSummary
	LastEventMessage string
	UpdatedAt        time.Time
}

// NormalizeSnapshot ordena los cupones por fecha de vencimiento ASC y aplica el tope MaxBackFieldCoupons.
func NormalizeSnapshot(s PassSnapshot) PassSnapshot {
	if s.BrandColor == "" {
		s.BrandColor = vo.DefaultBrandColor()
	}
	if len(s.ActiveCoupons) > 0 {
		sorted := make([]CouponSummary, len(s.ActiveCoupons))
		copy(sorted, s.ActiveCoupons)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].ExpiresAt.UTC().Before(sorted[j].ExpiresAt.UTC())
		})
		if len(sorted) > MaxBackFieldCoupons {
			sorted = sorted[:MaxBackFieldCoupons]
		}
		s.ActiveCoupons = sorted
	}
	s.UpdatedAt = s.UpdatedAt.UTC()
	return s
}
