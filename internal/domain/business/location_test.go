package business_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

func floatPtr(v float64) *float64 { return &v }

func TestNewLocation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		lat          *float64
		lng          *float64
		address      string
		relevantText string
		wantNil      bool
		wantErr      error
	}{
		{
			name:         "valid full location with unicode",
			lat:          floatPtr(20.967370),
			lng:          floatPtr(-89.592586),
			address:      "  Calle 60 #123, Mérida, Yucatán  ",
			relevantText: "  ¡Pasa por tu café y suma tu sello!  ",
		},
		{
			name:    "all empty yields nil location",
			wantNil: true,
		},
		{
			name:    "address only without coordinates allowed",
			address: "Av. Reforma 100",
		},
		{
			name:    "only latitude rejected",
			lat:     floatPtr(20.9),
			wantErr: vo.ErrInvalidCoordinates,
		},
		{
			name:    "only longitude rejected",
			lng:     floatPtr(-89.5),
			wantErr: vo.ErrInvalidCoordinates,
		},
		{
			name:    "coordinates out of range rejected",
			lat:     floatPtr(95.0),
			lng:     floatPtr(-89.5),
			wantErr: vo.ErrInvalidCoordinates,
		},
		{
			name:    "address exceeding 200 runes rejected",
			address: strings.Repeat("á", business.MaxAddressRunes+1),
			wantErr: business.ErrInvalidAddress,
		},
		{
			name:    "address exactly 200 unicode runes accepted",
			address: strings.Repeat("á", business.MaxAddressRunes),
		},
		{
			name:    "address with newline control char rejected",
			address: "Calle 60\nCol. Centro",
			wantErr: business.ErrInvalidAddress,
		},
		{
			name:    "address with BiDi override rejected",
			address: "Calle \u202E60",
			wantErr: business.ErrInvalidAddress,
		},
		{
			name:         "relevant text exceeding 120 runes rejected",
			relevantText: strings.Repeat("ñ", business.MaxRelevantTextRunes+1),
			wantErr:      business.ErrInvalidRelevantText,
		},
		{
			name:         "relevant text with control char rejected",
			relevantText: "Hola\tKupo",
			wantErr:      business.ErrInvalidRelevantText,
		},
		{
			name:         "relevant text with BiDi isolate rejected",
			relevantText: "Hola\u2066Kupo",
			wantErr:      business.ErrInvalidRelevantText,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loc, err := business.NewLocation(tc.lat, tc.lng, tc.address, tc.relevantText)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if tc.wantNil {
				if loc != nil {
					t.Fatalf("expected nil location, got %+v", loc)
				}
				return
			}
			if loc == nil {
				t.Fatal("expected non-nil location")
			}
			if loc.Address != strings.TrimSpace(tc.address) {
				t.Fatalf("got address %q, want %q", loc.Address, strings.TrimSpace(tc.address))
			}
		})
	}
}

func TestLocationEffectiveRelevantText(t *testing.T) {
	t.Parallel()

	loc, err := business.NewLocation(floatPtr(20.9), floatPtr(-89.5), "", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	got := loc.EffectiveRelevantText("Café Kupo")
	if !strings.Contains(got, "Café Kupo") {
		t.Fatalf("expected business name in default relevant text, got %q", got)
	}

	longName := strings.Repeat("Á", 120)
	truncated := loc.EffectiveRelevantText(longName)
	if utf8.RuneCountInString(truncated) > business.MaxRelevantTextRunes {
		t.Fatalf("expected <= %d runes, got %d", business.MaxRelevantTextRunes, utf8.RuneCountInString(truncated))
	}

	customLoc, err := business.NewLocation(floatPtr(20.9), floatPtr(-89.5), "", "¡Ven por tu café!")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if customLoc.EffectiveRelevantText("Café Kupo") != "¡Ven por tu café!" {
		t.Fatalf("expected custom relevant text")
	}

	var nilLoc *business.Location
	if !strings.Contains(nilLoc.EffectiveRelevantText(""), "este local") {
		t.Fatalf("expected fallback for empty business name")
	}
}

func TestBusinessUpdateProfile(t *testing.T) {
	t.Parallel()

	b, err := business.New("biz-1", "Café Kupo", "MXN", "UTC", time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if b.BrandColor != vo.DefaultBrandColor() {
		t.Fatalf("expected default brand color, got %q", b.BrandColor)
	}

	loc, err := business.NewLocation(floatPtr(20.967), floatPtr(-89.592), "Calle 60", "¡Hola!")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	b.UpdateProfile(loc, vo.BrandColor("#1E293B"))
	if b.Location == nil || b.BrandColor != "#1E293B" {
		t.Fatalf("profile not updated: %+v", b)
	}

	b.UpdateProfile(nil, "")
	if b.Location != nil || b.BrandColor != vo.DefaultBrandColor() {
		t.Fatalf("expected reset profile, got %+v", b)
	}

	if k, err := business.ParseAssetKind(" LOGO "); err != nil || k != business.AssetLogo {
		t.Fatalf("expected logo kind, got (%q, %v)", k, err)
	}
	if k, err := business.ParseAssetKind("hero"); err != nil || k != business.AssetHero {
		t.Fatalf("expected hero kind, got (%q, %v)", k, err)
	}
	if _, err := business.ParseAssetKind("banner"); !errors.Is(err, business.ErrInvalidAssetKind) {
		t.Fatalf("expected ErrInvalidAssetKind, got %v", err)
	}

	b.SetAsset(business.AssetLogo, "https://cdn.kupo.mx/logo.jpg", "businesses/biz-1/logo-abc.jpg")
	b.SetAsset(business.AssetHero, "https://cdn.kupo.mx/hero.jpg", "businesses/biz-1/hero-def.jpg")
	if b.AssetObjectKey(business.AssetLogo) != "businesses/biz-1/logo-abc.jpg" || b.AssetObjectKey(business.AssetHero) != "businesses/biz-1/hero-def.jpg" {
		t.Fatalf("unexpected asset keys: %+v", b)
	}
	if b.AssetObjectKey(business.AssetKind("other")) != "" {
		t.Fatal("expected empty key for unknown kind")
	}
	b.ClearAsset(business.AssetLogo)
	if b.LogoURL != "" || b.LogoObjectKey != "" {
		t.Fatalf("expected cleared logo, got %+v", b)
	}
}

func TestLocationMapsURLAndEffectiveMapsURL(t *testing.T) {
	t.Parallel()

	// Solo maps_url sin coordenadas ni dirección no debe perderse como nil (ADR 0011 B4).
	onlyURL, err := business.NewLocationWithMapsURL(nil, nil, "", "", "https://maps.app.goo.gl/CafeKupo123")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if onlyURL == nil || onlyURL.MapsURL != "https://maps.app.goo.gl/CafeKupo123" {
		t.Fatalf("expected non-nil location with maps_url, got %+v", onlyURL)
	}
	if onlyURL.EffectiveMapsURL() != "https://maps.app.goo.gl/CafeKupo123" {
		t.Fatalf("EffectiveMapsURL = %q", onlyURL.EffectiveMapsURL())
	}

	// Prioriza maps_url sobre coordenadas cuando ambos existen.
	both, err := business.NewLocationWithMapsURL(floatPtr(20.96737), floatPtr(-89.592586), "Calle 60", "", "https://maps.app.goo.gl/CafeKupo123")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if both.EffectiveMapsURL() != "https://maps.app.goo.gl/CafeKupo123" {
		t.Fatalf("expected explicit maps_url priority, got %q", both.EffectiveMapsURL())
	}

	// Fallback automático a URL por coordenadas si no hay maps_url.
	coordsOnly, err := business.NewLocationWithMapsURL(floatPtr(20.96737), floatPtr(-89.592586), "Calle 60", "", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	wantFallback := "https://www.google.com/maps/search/?api=1&query=20.967370,-89.592586"
	if coordsOnly.EffectiveMapsURL() != wantFallback {
		t.Fatalf("EffectiveMapsURL fallback = %q, want %q", coordsOnly.EffectiveMapsURL(), wantFallback)
	}

	// Solo dirección sin coordenadas ni maps_url -> EffectiveMapsURL vacío.
	addrOnly, err := business.NewLocationWithMapsURL(nil, nil, "Calle 60", "", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if addrOnly.EffectiveMapsURL() != "" {
		t.Fatalf("expected empty EffectiveMapsURL, got %q", addrOnly.EffectiveMapsURL())
	}

	// nil-safe.
	var nilLoc *business.Location
	if nilLoc.EffectiveMapsURL() != "" {
		t.Fatalf("expected empty EffectiveMapsURL for nil")
	}

	// URL inválida rechazada.
	if _, err := business.NewLocationWithMapsURL(nil, nil, "", "", "https://evil.example/maps"); !errors.Is(err, vo.ErrInvalidMapsURL) {
		t.Fatalf("expected ErrInvalidMapsURL, got %v", err)
	}
}
