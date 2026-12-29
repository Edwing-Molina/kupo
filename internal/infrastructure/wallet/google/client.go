// Package google implementa el cliente Google Wallet REST API (walletobjects/v1),
// autenticación OAuth2 Service Account en memoria y firma de skinny Save JWT RS256 (ADR 0007).
package google

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"cupones-app/internal/domain/clock"
	domainwallet "cupones-app/internal/domain/wallet"

	"github.com/golang-jwt/jwt/v5"
)

const (
	defaultWalletAPIBaseURL = "https://walletobjects.googleapis.com/walletobjects/v1"
	defaultOAuthTokenURL    = "https://oauth2.googleapis.com/token"
	defaultGoogleLogoURL    = "https://www.gstatic.com/images/branding/product/2x/wallet_96dp.png"
	walletIssuerScope       = "https://www.googleapis.com/auth/wallet_object.issuer"
	saveURLPrefix           = "https://pay.google.com/gp/v/save/"
	googleHTTPTimeout       = 5 * time.Second
	oauthRefreshMargin      = 2 * time.Minute
)

var (
	// ErrInvalidServiceAccount indica un JSON o clave RSA inválida de la Service Account de Google.
	ErrInvalidServiceAccount = errors.New("invalid google service account credentials")
	// ErrInvalidOrigins indica que no hay orígenes válidos para firmar Save to Google Wallet JWT.
	ErrInvalidOrigins = errors.New("google wallet save JWT requires at least one valid origin")
	// ErrGoogleQuotaRateLimited indica HTTP 429 desde Google Wallet API (sin reintentos en bucle).
	ErrGoogleQuotaRateLimited = errors.New("google wallet api rate limited (429)")
)

// ClientConfig agrupa la configuración del cliente de Google Wallet.
type ClientConfig struct {
	IssuerID           string
	ServiceAccountJSON string
	Origins            []string
	// LogoURL es la imagen pública HTTPS (PNG/JPG) de respaldo para LoyaltyClass.programLogo.
	LogoURL string
	// AppBaseURL se utiliza para incluir enlace al portal Kupo en linksModuleData si usa https://.
	AppBaseURL string
	// APIBaseURLOverride y TokenURLOverride solo se usan en pruebas unitarias (httptest).
	APIBaseURLOverride string
	TokenURLOverride   string
}

type serviceAccountKey struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// Client gestiona la sincronización REST de LoyaltyClass/LoyaltyObject y la firma de skinny Save JWT RS256.
type Client struct {
	issuerID    string
	clientEmail string
	privKey     *rsa.PrivateKey
	origins     []string
	logoURL     string
	appBaseURL  string
	apiBaseURL  string
	tokenURL    string
	httpClient  *http.Client
	clk         clock.Clock

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

// NewClient parsea la Service Account 100% en memoria (sin archivos temporales) y construye el cliente.
func NewClient(cfg ClientConfig, clk clock.Clock) (*Client, error) {
	if strings.TrimSpace(cfg.IssuerID) == "" || strings.TrimSpace(cfg.ServiceAccountJSON) == "" {
		return nil, ErrInvalidServiceAccount
	}
	if len(cfg.Origins) == 0 {
		return nil, ErrInvalidOrigins
	}

	var sa serviceAccountKey
	if err := json.Unmarshal([]byte(cfg.ServiceAccountJSON), &sa); err != nil {
		return nil, ErrInvalidServiceAccount
	}
	if strings.TrimSpace(sa.ClientEmail) == "" || strings.TrimSpace(sa.PrivateKey) == "" {
		return nil, ErrInvalidServiceAccount
	}
	privKey, err := parseRSAPrivateKeyPEM(sa.PrivateKey)
	if err != nil {
		return nil, ErrInvalidServiceAccount
	}

	apiBase := defaultWalletAPIBaseURL
	if strings.TrimSpace(cfg.APIBaseURLOverride) != "" {
		apiBase = strings.TrimRight(strings.TrimSpace(cfg.APIBaseURLOverride), "/")
	}
	tokenURL := defaultOAuthTokenURL
	if strings.TrimSpace(cfg.TokenURLOverride) != "" {
		tokenURL = strings.TrimSpace(cfg.TokenURLOverride)
	}

	logoURL := strings.TrimSpace(cfg.LogoURL)
	if logoURL == "" || !strings.HasPrefix(strings.ToLower(logoURL), "https://") {
		logoURL = defaultGoogleLogoURL
	}

	originsCopy := append([]string(nil), cfg.Origins...)
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}

	return &Client{
		issuerID:    strings.TrimSpace(cfg.IssuerID),
		clientEmail: strings.TrimSpace(sa.ClientEmail),
		privKey:     privKey,
		origins:     originsCopy,
		logoURL:     logoURL,
		appBaseURL:  strings.TrimRight(strings.TrimSpace(cfg.AppBaseURL), "/"),
		apiBaseURL:  apiBase,
		tokenURL:    tokenURL,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   googleHTTPTimeout,
		},
		clk: clk,
	}, nil
}

// IssuerID retorna el Issuer ID configurado en Google Pay & Wallet Console.
func (c *Client) IssuerID() string { return c.issuerID }

// SyncLoyaltyClass realiza upsert completo (PUT -> fallback POST en 404) de la LoyaltyClass del negocio (ADR 0009).
func (c *Client) SyncLoyaltyClass(ctx context.Context, classID string, snapshot domainwallet.PassSnapshot) error {
	snap := domainwallet.NormalizeSnapshot(snapshot)
	logoURI := c.logoURL
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(snap.LogoURL)), "https://") {
		logoURI = strings.TrimSpace(snap.LogoURL)
	}

	payload := map[string]any{
		"id":                 classID,
		"issuerName":         snap.BusinessName,
		"programName":        fmt.Sprintf("Sellos %s — Kupo", snap.BusinessName),
		"hexBackgroundColor": snap.BrandColor.String(),
		"reviewStatus":       "UNDER_REVIEW",
		"programLogo": map[string]any{
			"sourceUri": map[string]any{
				"uri": logoURI,
			},
			"contentDescription": map[string]any{
				"defaultValue": map[string]any{
					"language": "es",
					"value":    snap.BusinessName,
				},
			},
		},
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(snap.HeroImageURL)), "https://") {
		payload["heroImage"] = map[string]any{
			"sourceUri": map[string]any{
				"uri": strings.TrimSpace(snap.HeroImageURL),
			},
			"contentDescription": map[string]any{
				"defaultValue": map[string]any{
					"language": "es",
					"value":    snap.BusinessName,
				},
			},
		}
	}
	if snap.Location != nil && snap.Location.Coordinates != nil {
		payload["locations"] = []map[string]any{
			{
				"latitude":  snap.Location.Coordinates.Latitude,
				"longitude": snap.Location.Coordinates.Longitude,
			},
		}
	}
	return c.upsertResource(ctx, http.MethodPut, "/loyaltyClass", classID, payload)
}

// SyncLoyaltyObject realiza upsert (PATCH -> fallback POST en 404) del LoyaltyObject del cliente.
func (c *Client) SyncLoyaltyObject(ctx context.Context, classID, objectID string, snapshot domainwallet.PassSnapshot) error {
	snap := domainwallet.NormalizeSnapshot(snapshot)

	textModules := make([]map[string]any, 0, len(snap.ActiveCoupons)+2)
	textModules = append(textModules, map[string]any{
		"id":     "reward",
		"header": "Recompensa al completar",
		"body":   nonEmpty(snap.RewardSummary, "Premio especial"),
	})
	if snap.Location != nil && snap.Location.Address != "" {
		textModules = append(textModules, map[string]any{
			"id":     "address",
			"header": "Ubicación del local",
			"body":   snap.Location.Address,
		})
	}
	if len(snap.ActiveCoupons) == 0 {
		textModules = append(textModules, map[string]any{
			"id":     "coupons_empty",
			"header": "Cupones activos",
			"body":   "No tienes cupones activos en este momento.",
		})
	} else {
		for i, cp := range snap.ActiveCoupons {
			kind := "Campaña"
			if cp.IsPersonal {
				kind = "Premio personal"
			}
			textModules = append(textModules, map[string]any{
				"id":     "coupon_" + strconv.Itoa(i),
				"header": fmt.Sprintf("%s (%s)", cp.Code, kind),
				"body":   fmt.Sprintf("%s — Vence: %s UTC", cp.BenefitLabel, cp.ExpiresAt.UTC().Format("2006-01-02 15:04")),
			})
		}
	}

	couponsText := fmt.Sprintf("%d disponibles", len(snap.ActiveCoupons))
	if len(snap.ActiveCoupons) == 1 {
		couponsText = "1 disponible"
	}

	var uris []map[string]any
	if strings.HasPrefix(strings.ToLower(c.appBaseURL), "https://") {
		uris = append(uris, map[string]any{
			"uri":         c.appBaseURL + "/app",
			"description": "Ver mis cupones en Kupo",
			"id":          "kupo_portal",
		})
	}
	if snap.Location != nil && snap.Location.Coordinates != nil {
		uris = append(uris, map[string]any{
			"uri":         fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", snap.Location.Coordinates.Latitude, snap.Location.Coordinates.Longitude),
			"description": "Cómo llegar al local",
			"id":          "business_maps",
		})
	}

	payload := map[string]any{
		"id":          objectID,
		"classId":     classID,
		"state":       "ACTIVE",
		"accountId":   snap.CustomerID,
		"accountName": nonEmpty(snap.CustomerName, "Cliente Kupo"),
		"barcode": map[string]any{
			"type":          "QR_CODE",
			"value":         snap.CustomerQRToken,
			"alternateText": "Muestra este QR en mostrador",
		},
		"loyaltyPoints": map[string]any{
			"label": "Sellos",
			"balance": map[string]any{
				"string": fmt.Sprintf("%d / %d", snap.ActiveStamps, snap.StampsGoal),
			},
		},
		"secondaryLoyaltyPoints": map[string]any{
			"label": "Cupones",
			"balance": map[string]any{
				"string": couponsText,
			},
		},
		"textModulesData": textModules,
	}
	if len(uris) > 0 {
		payload["linksModuleData"] = map[string]any{"uris": uris}
	} else {
		payload["linksModuleData"] = map[string]any{"uris": []any{}}
	}
	return c.upsertResource(ctx, http.MethodPatch, "/loyaltyObject", objectID, payload)
}

// AddMessage envía una notificación push nativa TEXT_AND_NOTIFY al LoyaltyObject.
func (c *Client) AddMessage(ctx context.Context, objectID, header, body string) error {
	payload := map[string]any{
		"message": map[string]any{
			"header":      header,
			"body":        body,
			"messageType": "TEXT_AND_NOTIFY",
		},
	}
	endpoint := fmt.Sprintf("%s/loyaltyObject/%s/addMessage", c.apiBaseURL, url.PathEscape(objectID))
	status, respBody, err := c.doJSON(ctx, http.MethodPost, endpoint, payload)
	if err != nil {
		return err
	}
	if status == http.StatusTooManyRequests {
		return ErrGoogleQuotaRateLimited
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("google addMessage status %d: %s", status, respBody)
	}
	return nil
}

// SignSaveURL firma un skinny Save to Google Wallet JWT (RS256) por referencia (cero PII/qr_token en URL).
func (c *Client) SignSaveURL(objectID string) (string, error) {
	now := time.Now().UTC()
	if c.clk != nil {
		now = c.clk.Now().UTC()
	}

	claims := jwt.MapClaims{
		"iss":     c.clientEmail,
		"aud":     "google",
		"typ":     "savetowallet",
		"iat":     now.Unix(),
		"origins": c.origins,
		"payload": map[string]any{
			"loyaltyObjects": []map[string]string{
				{"id": objectID},
			},
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := tok.SignedString(c.privKey)
	if err != nil {
		return "", fmt.Errorf("sign skinny save jwt: %w", err)
	}
	return saveURLPrefix + signed, nil
}

func (c *Client) upsertResource(ctx context.Context, updateMethod, resourcePath, id string, payload map[string]any) error {
	updateURL := fmt.Sprintf("%s%s/%s", c.apiBaseURL, resourcePath, url.PathEscape(id))
	status, body, err := c.doJSON(ctx, updateMethod, updateURL, payload)
	if err != nil {
		return err
	}
	if status >= 200 && status < 300 {
		return nil
	}
	if status != http.StatusNotFound {
		return fmt.Errorf("google wallet %s %s returned status %d: %s", strings.ToLower(updateMethod), resourcePath, status, body)
	}

	postURL := fmt.Sprintf("%s%s", c.apiBaseURL, resourcePath)
	postStatus, postBody, err := c.doJSON(ctx, http.MethodPost, postURL, payload)
	if err != nil {
		return err
	}
	if postStatus >= 200 && postStatus < 300 {
		return nil
	}
	return fmt.Errorf("google wallet post %s returned status %d: %s", resourcePath, postStatus, postBody)
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, payload any) (int, string, error) {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return 0, "", fmt.Errorf("google oauth token: %w", err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	snippetBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, strings.TrimSpace(string(snippetBytes)), nil
}

func (c *Client) getAccessToken(ctx context.Context) (string, error) {
	now := time.Now().UTC()
	if c.clk != nil {
		now = c.clk.Now().UTC()
	}

	c.mu.Lock()
	if c.accessToken != "" && now.Add(oauthRefreshMargin).Before(c.tokenExpiry) {
		tok := c.accessToken
		c.mu.Unlock()
		return tok, nil
	}
	c.mu.Unlock()

	assertionClaims := jwt.MapClaims{
		"iss":   c.clientEmail,
		"scope": walletIssuerScope,
		"aud":   c.tokenURL,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, assertionClaims).SignedString(c.privKey)
	if err != nil {
		return "", err
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("oauth token endpoint returned status %d", resp.StatusCode)
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&tokenResp); err != nil {
		return "", err
	}
	if tokenResp.AccessToken == "" {
		return "", errors.New("empty access token from google oauth")
	}
	ttl := time.Duration(tokenResp.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 55 * time.Minute
	}

	c.mu.Lock()
	c.accessToken = tokenResp.AccessToken
	c.tokenExpiry = now.Add(ttl)
	c.mu.Unlock()

	return tokenResp.AccessToken, nil
}

func parseRSAPrivateKeyPEM(pemStr string) (*rsa.PrivateKey, error) {
	normalized := strings.ReplaceAll(pemStr, `\n`, "\n")
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, ErrInvalidServiceAccount
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, ErrInvalidServiceAccount
		}
		return rsaKey, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	return nil, ErrInvalidServiceAccount
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
