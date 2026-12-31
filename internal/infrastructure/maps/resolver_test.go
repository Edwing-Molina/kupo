package maps

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appbusiness "cupones-app/internal/application/business"
	"cupones-app/internal/domain/vo"
)

func TestIsPublicGlobalIP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ip   string
		want bool
	}{
		{"8.8.8.8", true},
		{"142.250.190.78", true},
		{"2607:f8b0:4005:80b::200e", true},
		{"127.0.0.1", false},
		{"::1", false},
		{"::ffff:127.0.0.1", false},
		{"::ffff:169.254.169.254", false},
		{"169.254.169.254", false},
		{"10.0.0.1", false},
		{"172.16.0.5", false},
		{"192.168.1.1", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"0.1.2.3", false},
		{"192.0.2.1", false},
		{"198.18.0.1", false},
		{"203.0.113.5", false},
		{"240.0.0.1", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"64:ff9b::127.0.0.1", false},
		{"2001:db8::1", false},
		{"224.0.0.1", false},
	}

	for _, tc := range tests {
		t.Run(tc.ip, func(t *testing.T) {
			t.Parallel()
			got := isPublicGlobalIP(net.ParseIP(tc.ip))
			if got != tc.want {
				t.Fatalf("isPublicGlobalIP(%s) = %v, want %v", tc.ip, got, tc.want)
			}
		})
	}
}

func TestResolver_LocalParseWithoutNetwork(t *testing.T) {
	t.Parallel()

	// Client sin transport real para probar que no se hace ninguna llamada de red.
	r := &Resolver{
		timeout: time.Second,
		client: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("unexpected network call for URL that already contains coordinates")
				return nil, nil
			}),
		},
	}

	tests := []struct {
		name      string
		url       string
		wantLat   float64
		wantLng   float64
		wantPlace string
		wantCanon string
	}{
		{
			name:      "prefers !3d!4d exact pin over @ viewport coords",
			url:       "https://www.google.com/maps/place/Cafe+Kupo+Centro/@20.970000,-89.600000,17z/data=!3m1!4b1!4m6!3m5!1s0x0:0x0!8m2!3d20.967370!4d-89.592586!16s",
			wantLat:   20.967370,
			wantLng:   -89.592586,
			wantPlace: "Cafe Kupo Centro",
		},
		{
			name:      "falls back to @ viewport coords",
			url:       "https://www.google.com/maps/place/Calle+60/@20.967370,-89.592586,17z",
			wantLat:   20.967370,
			wantLng:   -89.592586,
			wantPlace: "Calle 60",
		},
		{
			name:    "parses query param q",
			url:     "https://maps.google.com/?q=20.967370,-89.592586",
			wantLat: 20.967370,
			wantLng: -89.592586,
		},
		{
			name:    "parses /maps/search/lat,lng",
			url:     "https://www.google.com/maps/search/20.967370,-89.592586",
			wantLat: 20.967370,
			wantLng: -89.592586,
		},
		{
			name:      "long desktop URL >500 runes canonicalizes to search query <=500",
			url:       "https://www.google.com/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z/data=" + strings.Repeat("a", 600),
			wantLat:   20.967370,
			wantLng:   -89.592586,
			wantPlace: "Cafe Kupo",
			wantCanon: "https://www.google.com/maps/search/?api=1&query=20.967370,-89.592586",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			raw, err := vo.NewResolvableMapsURL(tc.url)
			if err != nil {
				t.Fatalf("NewResolvableMapsURL err: %v", err)
			}
			res, err := r.Resolve(context.Background(), raw)
			if err != nil {
				t.Fatalf("Resolve err: %v", err)
			}
			if res.Coordinates.Latitude != tc.wantLat || res.Coordinates.Longitude != tc.wantLng {
				t.Fatalf("coords = (%f, %f), want (%f, %f)", res.Coordinates.Latitude, res.Coordinates.Longitude, tc.wantLat, tc.wantLng)
			}
			if tc.wantPlace != "" && res.SuggestedAddress != tc.wantPlace {
				t.Fatalf("SuggestedAddress = %q, want %q", res.SuggestedAddress, tc.wantPlace)
			}
			if tc.wantCanon != "" && res.MapsURL.String() != tc.wantCanon {
				t.Fatalf("MapsURL = %q, want %q", res.MapsURL.String(), tc.wantCanon)
			}
		})
	}
}

func TestResolver_ShortURLRedirectAndConsentUnwrap(t *testing.T) {
	t.Parallel()

	t.Run("short-circuits immediately when redirect Location has coords and preserves short URL", func(t *testing.T) {
		t.Parallel()
		calls := 0
		r := &Resolver{
			timeout: time.Second,
			client: &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					calls++
					rec := httptest.NewRecorder()
					rec.Header().Set("Location", "https://www.google.com/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z/data=!3m1!4b1!8m2!3d20.968100!4d-89.593200")
					rec.WriteHeader(http.StatusFound)
					return rec.Result(), nil
				}),
			},
		}

		raw, _ := vo.NewResolvableMapsURL("https://maps.app.goo.gl/CafeKupo123")
		res, err := r.Resolve(context.Background(), raw)
		if err != nil {
			t.Fatalf("Resolve err: %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected 1 hop short-circuit, got %d", calls)
		}
		if res.Coordinates.Latitude != 20.968100 || res.Coordinates.Longitude != -89.593200 {
			t.Fatalf("unexpected coords: %+v", res.Coordinates)
		}
		if res.MapsURL.String() != "https://maps.app.goo.gl/CafeKupo123" {
			t.Fatalf("expected preserved short maps_url, got %q", res.MapsURL.String())
		}
		if res.SuggestedAddress != "Cafe Kupo" {
			t.Fatalf("expected SuggestedAddress 'Cafe Kupo', got %q", res.SuggestedAddress)
		}
	})

	t.Run("unwraps consent.google.com continue without contacting consent host", func(t *testing.T) {
		t.Parallel()
		r := &Resolver{
			timeout: time.Second,
			client: &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					if req.URL.Hostname() == "consent.google.com" {
						t.Fatal("must never issue HTTP request to consent.google.com")
					}
					rec := httptest.NewRecorder()
					rec.Header().Set("Location", "https://consent.google.com/m?continue=https%3A%2F%2Fwww.google.com%2Fmaps%2Fplace%2FCafe%2BKupo%2F%4020.967370%2C-89.592586%2C17z")
					rec.WriteHeader(http.StatusFound)
					return rec.Result(), nil
				}),
			},
		}

		raw, _ := vo.NewResolvableMapsURL("https://maps.app.goo.gl/ConsentTest")
		res, err := r.Resolve(context.Background(), raw)
		if err != nil {
			t.Fatalf("Resolve err: %v", err)
		}
		if res.Coordinates.Latitude != 20.967370 || res.Coordinates.Longitude != -89.592586 {
			t.Fatalf("unexpected coords: %+v", res.Coordinates)
		}
	})

	t.Run("blocks redirect to disallowed external host (anti-SSRF)", func(t *testing.T) {
		t.Parallel()
		r := &Resolver{
			timeout: time.Second,
			client: &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					rec := httptest.NewRecorder()
					rec.Header().Set("Location", "https://evil.example/steal")
					rec.WriteHeader(http.StatusFound)
					return rec.Result(), nil
				}),
			},
		}

		raw, _ := vo.NewResolvableMapsURL("https://maps.app.goo.gl/EvilRedirect")
		if _, err := r.Resolve(context.Background(), raw); !errors.Is(err, vo.ErrInvalidMapsURL) {
			t.Fatalf("expected ErrInvalidMapsURL on disallowed redirect, got %v", err)
		}
	})

	t.Run("extracts coords from bounded 200 HTML body when not in URL", func(t *testing.T) {
		t.Parallel()
		r := &Resolver{
			timeout: time.Second,
			client: &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					rec := httptest.NewRecorder()
					rec.WriteHeader(http.StatusOK)
					_, _ = rec.WriteString(`<meta property="og:image" content="https://maps.google.com/maps/api/staticmap?center=20.967370%2C-89.592586&zoom=16">`)
					return rec.Result(), nil
				}),
			},
		}

		raw, _ := vo.NewResolvableMapsURL("https://maps.app.goo.gl/HtmlFallback")
		res, err := r.Resolve(context.Background(), raw)
		if err != nil {
			t.Fatalf("Resolve err: %v", err)
		}
		if res.Coordinates.Latitude != 20.967370 || res.Coordinates.Longitude != -89.592586 {
			t.Fatalf("unexpected coords: %+v", res.Coordinates)
		}
	})

	t.Run("returns ErrMapsURLUnresolvable when 200 body has no coords", func(t *testing.T) {
		t.Parallel()
		r := &Resolver{
			timeout: time.Second,
			client: &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
				Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					rec := httptest.NewRecorder()
					rec.WriteHeader(http.StatusOK)
					_, _ = rec.WriteString(`<html><body>Google Maps Home</body></html>`)
					return rec.Result(), nil
				}),
			},
		}

		raw, _ := vo.NewResolvableMapsURL("https://www.google.com/maps")
		if _, err := r.Resolve(context.Background(), raw); !errors.Is(err, appbusiness.ErrMapsURLUnresolvable) {
			t.Fatalf("expected ErrMapsURLUnresolvable, got %v", err)
		}
	})

	t.Run("safeDialContext blocks non-443 port and loopback IP", func(t *testing.T) {
		t.Parallel()
		d := &net.Dialer{Timeout: time.Second}
		if _, err := safeDialContext(context.Background(), d, "tcp", "127.0.0.1:80"); !errors.Is(err, errBlockedSSRF) {
			t.Fatalf("expected errBlockedSSRF for port 80, got %v", err)
		}
		if _, err := safeDialContext(context.Background(), d, "tcp", "127.0.0.1:443"); !errors.Is(err, errBlockedSSRF) {
			t.Fatalf("expected errBlockedSSRF for loopback, got %v", err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
