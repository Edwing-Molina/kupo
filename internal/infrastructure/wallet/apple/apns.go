package apple

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	appwallet "cupones-app/internal/application/wallet"
	"cupones-app/internal/domain/clock"
	domainwallet "cupones-app/internal/domain/wallet"

	"github.com/golang-jwt/jwt/v5"
)

const (
	apnsProdBaseURL    = "https://api.push.apple.com"
	apnsSandboxBaseURL = "https://api.sandbox.push.apple.com"
	apnsTokenCacheTTL  = 45 * time.Minute // < 60m Apple limit y > 20m para evitar 429 TooManyProviderTokenUpdates.
	apnsHTTPTimeout    = 5 * time.Second
)

// ErrInvalidAPNsKey indica que la llave privada .p8 no es un ECDSA P-256 válido.
var ErrInvalidAPNsKey = errors.New("APNs key must be a valid ECDSA P-256 private key")

// APNsConfig agrupa parámetros para el cliente APNs HTTP/2 token-based (ES256).
type APNsConfig struct {
	KeyID      string
	TeamID     string
	PassTypeID string
	KeyPEM     string
	Sandbox    bool
	// BaseURLOverride solo se utiliza en pruebas unitarias (httptest); en producción se usan hosts oficiales fijos.
	BaseURLOverride string
}

// APNsClient envía notificaciones push vacías a dispositivos Apple Wallet vía HTTP/2.
type APNsClient struct {
	keyID      string
	teamID     string
	passTypeID string
	privKey    *ecdsa.PrivateKey
	baseURL    string
	httpClient *http.Client
	clk        clock.Clock

	mu          sync.Mutex
	cachedToken string
	tokenIssued time.Time
}

// NewAPNsClient valida la llave .p8 ECDSA P-256 y construye el cliente APNs HTTP/2.
func NewAPNsClient(cfg APNsConfig, clk clock.Clock) (*APNsClient, error) {
	if strings.TrimSpace(cfg.KeyID) == "" || strings.TrimSpace(cfg.TeamID) == "" || strings.TrimSpace(cfg.PassTypeID) == "" {
		return nil, ErrInvalidAPNsKey
	}
	key, err := parseP256KeyPEM(cfg.KeyPEM)
	if err != nil {
		return nil, err
	}

	baseURL := apnsProdBaseURL
	if cfg.Sandbox {
		baseURL = apnsSandboxBaseURL
	}
	if strings.TrimSpace(cfg.BaseURLOverride) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURLOverride), "/")
	}

	tr := &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
	}

	return &APNsClient{
		keyID:      strings.TrimSpace(cfg.KeyID),
		teamID:     strings.TrimSpace(cfg.TeamID),
		passTypeID: strings.TrimSpace(cfg.PassTypeID),
		privKey:    key,
		baseURL:    baseURL,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   apnsHTTPTimeout,
		},
		clk: clk,
	}, nil
}

// SendPassUpdate envía un push vacío {} al pushToken registrado en Apple Wallet.
// Si APNs responde 410 Unregistered, retorna appwallet.ErrAPNsTokenUnregistered para depurar el dispositivo.
func (c *APNsClient) SendPassUpdate(ctx context.Context, rawPushToken string) error {
	pushToken, err := domainwallet.ValidatePushToken(rawPushToken)
	if err != nil {
		return err
	}
	providerJWT, err := c.getProviderToken()
	if err != nil {
		return fmt.Errorf("sign apns provider jwt: %w", err)
	}

	endpoint := fmt.Sprintf("%s/3/device/%s", c.baseURL, pushToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte("{}")))
	if err != nil {
		return fmt.Errorf("build apns request: %w", err)
	}
	req.Header.Set("Authorization", "bearer "+providerJWT)
	req.Header.Set("apns-topic", c.passTypeID)
	req.Header.Set("apns-push-type", "background")
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("apns http request: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusGone:
		return appwallet.ErrAPNsTokenUnregistered
	default:
		return fmt.Errorf("apns returned status %d", resp.StatusCode)
	}
}

func (c *APNsClient) getProviderToken() (string, error) {
	now := time.Now().UTC()
	if c.clk != nil {
		now = c.clk.Now().UTC()
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cachedToken != "" && now.Sub(c.tokenIssued) < apnsTokenCacheTTL {
		return c.cachedToken, nil
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": c.teamID,
		"iat": now.Unix(),
	})
	tok.Header["kid"] = c.keyID
	signed, err := tok.SignedString(c.privKey)
	if err != nil {
		return "", err
	}
	c.cachedToken = signed
	c.tokenIssued = now
	return signed, nil
}

func parseP256KeyPEM(pemStr string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, ErrInvalidAPNsKey
	}
	var key *ecdsa.PrivateKey
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ec, ok := parsed.(*ecdsa.PrivateKey)
		if !ok {
			return nil, ErrInvalidAPNsKey
		}
		key = ec
	} else if ec, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		key = ec
	} else {
		return nil, ErrInvalidAPNsKey
	}
	if key.Curve != elliptic.P256() {
		return nil, ErrInvalidAPNsKey
	}
	return key, nil
}
