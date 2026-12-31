package google_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
	domainwallet "cupones-app/internal/domain/wallet"
	"cupones-app/internal/infrastructure/wallet/google"

	"github.com/golang-jwt/jwt/v5"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func makeTestServiceAccount(t *testing.T) (string, *rsa.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen rsa key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	privPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	saJSON, err := json.Marshal(map[string]string{
		"client_email": "kupo-wallet@test-project.iam.gserviceaccount.com",
		"private_key":  privPEM,
	})
	if err != nil {
		t.Fatalf("marshal sa json: %v", err)
	}
	return string(saJSON), &key.PublicKey
}

func TestGoogleWalletClient_Upsert_AddMessage_AndSkinnyJWT(t *testing.T) {
	t.Parallel()

	saJSON, pubKey := makeTestServiceAccount(t)

	var (
		oauthCalls, patchCalls, postCalls, msgCalls int32
		mu                                          sync.Mutex
		classPayloads                               []map[string]any
		objectPayloads                              []map[string]any
	)
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&oauthCalls, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ya29.test-token",
			"expires_in":   3600,
		})
	}))
	defer oauthSrv.Close()

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ya29.test-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/addMessage") {
			n := atomic.AddInt32(&msgCalls, 1)
			if n == 2 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		var bodyMap map[string]any
		_ = json.NewDecoder(r.Body).Decode(&bodyMap)
		if r.Method == http.MethodPatch || r.Method == http.MethodPut {
			atomic.AddInt32(&patchCalls, 1)
			// Return 404 to test fallback POST upsert.
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodPost {
			atomic.AddInt32(&postCalls, 1)
			mu.Lock()
			if strings.HasSuffix(r.URL.Path, "/loyaltyClass") {
				classPayloads = append(classPayloads, bodyMap)
			} else if strings.HasSuffix(r.URL.Path, "/loyaltyObject") {
				objectPayloads = append(objectPayloads, bodyMap)
			}
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer apiSrv.Close()

	client, err := google.NewClient(google.ClientConfig{
		IssuerID:           "3388001",
		ServiceAccountJSON: saJSON,
		Origins:            []string{"https://kupo.pages.dev"},
		AppBaseURL:         "https://kupo.pages.dev",
		APIBaseURLOverride: apiSrv.URL,
		TokenURLOverride:   oauthSrv.URL,
	}, fixedClock{now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	lat, lng := 20.96737, -89.592586
	loc, _ := business.NewLocation(&lat, &lng, "Calle 60", "¡Cerca!")
	snap := domainwallet.PassSnapshot{
		BusinessID:      "biz-1",
		BusinessName:    "Café Kupo",
		BrandColor:      vo.DefaultBrandColor(),
		LogoURL:         "https://pub.r2.dev/businesses/biz-1/logo-abc.jpg",
		HeroImageURL:    "https://pub.r2.dev/businesses/biz-1/hero-def.jpg",
		Location:        loc,
		CustomerID:      "cust-1",
		CustomerName:    "Ana",
		CustomerQRToken: "secret-qr-token-uuid",
		ActiveStamps:    3,
		StampsGoal:      5,
		RewardSummary:   "Café gratis",
		ActiveCoupons: []domainwallet.CouponSummary{
			{ID: "c1", Code: "RWD-1", BenefitLabel: "Café gratis", IsPersonal: true, ExpiresAt: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)},
		},
	}

	classID := "3388001.kupo_prod_biz_biz-1"
	objectID := "3388001.kupo_prod_pass_serial-1"

	if err := client.SyncLoyaltyClass(context.Background(), classID, snap); err != nil {
		t.Fatalf("SyncLoyaltyClass: %v", err)
	}
	if err := client.SyncLoyaltyObject(context.Background(), classID, objectID, snap); err != nil {
		t.Fatalf("SyncLoyaltyObject: %v", err)
	}
	if atomic.LoadInt32(&oauthCalls) != 1 {
		t.Fatalf("expected OAuth token cached (1 call), got %d", oauthCalls)
	}
	if atomic.LoadInt32(&patchCalls) != 2 || atomic.LoadInt32(&postCalls) != 2 {
		t.Fatalf("expected 2 PATCH/PUT -> 404 -> 2 POST upserts, got %d/%d", patchCalls, postCalls)
	}

	// Verify LoyaltyClass JSON payload contains custom programLogo and heroImage (RF16 / C7).
	mu.Lock()
	if len(classPayloads) != 1 || len(objectPayloads) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 class payload and 1 object payload, got %d/%d", len(classPayloads), len(objectPayloads))
	}
	cls := classPayloads[0]
	obj := objectPayloads[0]
	mu.Unlock()

	logoURI := cls["programLogo"].(map[string]any)["sourceUri"].(map[string]any)["uri"].(string)
	if logoURI != snap.LogoURL {
		t.Fatalf("programLogo URI = %q, want %q", logoURI, snap.LogoURL)
	}
	heroURI := cls["heroImage"].(map[string]any)["sourceUri"].(map[string]any)["uri"].(string)
	if heroURI != snap.HeroImageURL {
		t.Fatalf("heroImage URI = %q, want %q", heroURI, snap.HeroImageURL)
	}

	// Verify LoyaltyObject JSON payload contains secondaryLoyaltyPoints and linksModuleData (portal + maps).
	secBal := obj["secondaryLoyaltyPoints"].(map[string]any)["balance"].(map[string]any)["string"].(string)
	if secBal != "1 disponible" {
		t.Fatalf("secondaryLoyaltyPoints balance = %q, want %q", secBal, "1 disponible")
	}
	uris := obj["linksModuleData"].(map[string]any)["uris"].([]any)
	if len(uris) != 2 {
		t.Fatalf("expected 2 linksModuleData URIs (portal + maps), got %d: %+v", len(uris), uris)
	}
	gotPortal := uris[0].(map[string]any)["uri"].(string)
	gotMaps := uris[1].(map[string]any)["uri"].(string)
	if gotPortal != "https://kupo.pages.dev/app" {
		t.Fatalf("portal link = %q, want https://kupo.pages.dev/app", gotPortal)
	}
	if gotMaps != "https://www.google.com/maps/search/?api=1&query=20.967370,-89.592586" {
		t.Fatalf("maps link = %q, unexpected", gotMaps)
	}

	// Verify explicit business MapsURL takes precedence over coordinate fallback in linksModuleData (RF16 / RF23 / C10).
	locWithURL, _ := business.NewLocationWithMapsURL(&lat, &lng, "Calle 60", "¡Cerca!", "https://maps.app.goo.gl/CafeKupo")
	snapCustomMaps := snap
	snapCustomMaps.Location = locWithURL
	if err := client.SyncLoyaltyObject(context.Background(), classID, objectID, snapCustomMaps); err != nil {
		t.Fatalf("SyncLoyaltyObject with custom maps_url: %v", err)
	}
	mu.Lock()
	objCustom := objectPayloads[len(objectPayloads)-1]
	mu.Unlock()
	customURIs := objCustom["linksModuleData"].(map[string]any)["uris"].([]any)
	if customURIs[1].(map[string]any)["uri"].(string) != "https://maps.app.goo.gl/CafeKupo" {
		t.Fatalf("expected custom maps_url in linksModuleData, got %+v", customURIs)
	}

	// Verify SyncLoyaltyClass fallback when LogoURL & HeroImageURL are cleared.
	snapNoAssets := snap
	snapNoAssets.LogoURL = ""
	snapNoAssets.HeroImageURL = ""
	if err := client.SyncLoyaltyClass(context.Background(), classID, snapNoAssets); err != nil {
		t.Fatalf("SyncLoyaltyClass without assets: %v", err)
	}
	mu.Lock()
	clsFallback := classPayloads[1]
	mu.Unlock()
	fallbackLogo := clsFallback["programLogo"].(map[string]any)["sourceUri"].(map[string]any)["uri"].(string)
	if !strings.HasPrefix(fallbackLogo, "https://www.gstatic.com/") {
		t.Fatalf("expected gstatic fallback logo when business logo empty, got %q", fallbackLogo)
	}
	if _, hasHero := clsFallback["heroImage"]; hasHero {
		t.Fatalf("expected heroImage omitted when business hero empty, got %+v", clsFallback["heroImage"])
	}

	// AddMessage 200 OK then 429 rate limited.
	if err := client.AddMessage(context.Background(), objectID, "Kupo", "Nuevo sello"); err != nil {
		t.Fatalf("AddMessage 1: %v", err)
	}
	if err := client.AddMessage(context.Background(), objectID, "Kupo", "Rate limited"); !errors.Is(err, google.ErrGoogleQuotaRateLimited) {
		t.Fatalf("expected ErrGoogleQuotaRateLimited on 429, got %v", err)
	}

	// Verify skinny Save JWT RS256 signature, claims, origins, and ZERO PII/qr_token.
	saveURL, err := client.SignSaveURL(objectID)
	if err != nil {
		t.Fatalf("SignSaveURL: %v", err)
	}
	const prefix = "https://pay.google.com/gp/v/save/"
	if !strings.HasPrefix(saveURL, prefix) {
		t.Fatalf("unexpected saveURL: %q", saveURL)
	}
	rawJWT := strings.TrimPrefix(saveURL, prefix)
	if strings.Contains(rawJWT, "secret-qr-token-uuid") {
		t.Fatal("skinny JWT must never contain customer qr_token")
	}

	parsed, err := jwt.Parse(rawJWT, func(tok *jwt.Token) (any, error) {
		if tok.Method != jwt.SigningMethodRS256 {
			return nil, errors.New("unexpected signing method")
		}
		return pubKey, nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("invalid skinny JWT: %v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if claims["typ"] != "savetowallet" || claims["aud"] != "google" {
		t.Fatalf("unexpected skinny JWT claims: %+v", claims)
	}
	payloadMap := claims["payload"].(map[string]any)
	objs := payloadMap["loyaltyObjects"].([]any)
	if len(objs) != 1 || objs[0].(map[string]any)["id"] != objectID {
		t.Fatalf("expected skinny loyaltyObjects with only id, got %+v", objs)
	}
}
