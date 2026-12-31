package vo_test

import (
	"errors"
	"strings"
	"testing"

	"cupones-app/internal/domain/vo"
)

func TestNewMapsURL(t *testing.T) {
	t.Parallel()

	longValid500 := "https://www.google.com/maps/place/" + strings.Repeat("a", 500-len("https://www.google.com/maps/place/"))
	tooLong501 := longValid500 + "b"

	tests := []struct {
		name      string
		raw       string
		want      string
		wantShort bool
		wantErr   error
	}{
		{
			name: "empty optional allowed",
			raw:  "   ",
			want: "",
		},
		{
			name:      "valid short maps.app.goo.gl",
			raw:       "  https://maps.app.goo.gl/XyZ123AbC  ",
			want:      "https://maps.app.goo.gl/XyZ123AbC",
			wantShort: true,
		},
		{
			name:      "valid short goo.gl/maps",
			raw:       "https://goo.gl/maps/abc123",
			want:      "https://goo.gl/maps/abc123",
			wantShort: true,
		},
		{
			name: "normalizes uppercase scheme and host to lowercase",
			raw:  "HTTPS://WWW.GOOGLE.COM.MX/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z",
			want: "https://www.google.com.mx/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z",
		},
		{
			name: "valid maps.google.com root",
			raw:  "https://maps.google.com/?q=20.967370,-89.592586",
			want: "https://maps.google.com/?q=20.967370,-89.592586",
		},
		{
			name: "valid exact /maps path",
			raw:  "https://google.com/maps",
			want: "https://google.com/maps",
		},
		{
			name: "valid google maps place URL with Knowledge Graph %2F in /data=!16s%2Fg%2F",
			raw:  "https://www.google.com/maps/place/Pavia+barber/@20.967306,-89.591957,20z/data=!4m6!3m5!1s0x8f56711c059eadb1:0x3d488b892aa64493!8m2!3d20.96741!4d-89.5917982!16s%2Fg%2F1ptxstln5!18m1!1e1",
			want: "https://www.google.com/maps/place/Pavia+barber/@20.967306,-89.591957,20z/data=!4m6!3m5!1s0x8f56711c059eadb1:0x3d488b892aa64493!8m2!3d20.96741!4d-89.5917982!16s%2Fg%2F1ptxstln5!18m1!1e1",
		},
		{
			name: "valid regional google.es/maps/",
			raw:  "https://www.google.es/maps/search/?api=1&query=20.967370,-89.592586",
			want: "https://www.google.es/maps/search/?api=1&query=20.967370,-89.592586",
		},
		{
			name: "valid exact 500 runes",
			raw:  longValid500,
			want: longValid500,
		},
		{
			name:    "rejects >500 runes",
			raw:     tooLong501,
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects http scheme",
			raw:     "http://www.google.com/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects javascript scheme",
			raw:     "javascript:alert(1)",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects non-google host",
			raw:     "https://evil.example/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects lookalike domain",
			raw:     "https://www.google.com.evil.com/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects attacker 2-3 char domain bypass google.atk.xyz",
			raw:     "https://google.atk.xyz/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects attacker www.google.pwn.io bypass",
			raw:     "https://www.google.pwn.io/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects attacker maps.google.abc.org bypass",
			raw:     "https://maps.google.abc.org/",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects non-official gTLD google.icu",
			raw:     "https://google.icu/maps",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects path traversal /maps/../url open-redirect bypass",
			raw:     "https://www.google.com/maps/../url?q=https://evil.example",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects percent-encoded path traversal /maps/%2e%2e/url",
			raw:     "https://www.google.com/maps/%2e%2e/url?q=https://evil.example",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects goo.gl/maps/.. traversal",
			raw:     "https://goo.gl/maps/../abc123",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects maps.app.goo.gl/.. traversal",
			raw:     "https://maps.app.goo.gl/..",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects metadata IP",
			raw:     "https://169.254.169.254/maps",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects /maps-phishing path prefix bypass",
			raw:     "https://www.google.com/maps-phishing",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects google.com search non-maps path",
			raw:     "https://www.google.com/search?q=cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects goo.gl without /maps/ prefix",
			raw:     "https://goo.gl/abc123",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects maps.app.goo.gl empty path",
			raw:     "https://maps.app.goo.gl/",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects embedded credentials",
			raw:     "https://user:pass@www.google.com/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects explicit port",
			raw:     "https://www.google.com:8443/maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects trailing dot in host",
			raw:     "https://www.google.com./maps/place/Cafe",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects backslash parser differential",
			raw:     "https://www.google.com/maps\\@evil.com",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects control char",
			raw:     "https://maps.app.goo.gl/abc\n123",
			wantErr: vo.ErrInvalidMapsURL,
		},
		{
			name:    "rejects BiDi override",
			raw:     "https://maps.app.goo.gl/abc\u202E123",
			wantErr: vo.ErrInvalidMapsURL,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewMapsURL(tc.raw)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewMapsURL(%q) err = %v, want %v", tc.raw, err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if got.String() != tc.want {
				t.Fatalf("got %q, want %q", got.String(), tc.want)
			}
			if got.IsShort() != tc.wantShort {
				t.Fatalf("IsShort() = %v, want %v", got.IsShort(), tc.wantShort)
			}
		})
	}
}

func TestNewResolvableMapsURL(t *testing.T) {
	t.Parallel()

	longDesktop := "https://www.google.com/maps/place/Cafe+Kupo/@20.967370,-89.592586,17z/data=" + strings.Repeat("1", 700)
	overLimit := "https://www.google.com/maps/place/" + strings.Repeat("a", 2050)

	if _, err := vo.NewResolvableMapsURL(""); !errors.Is(err, vo.ErrInvalidMapsURL) {
		t.Fatalf("empty resolvable URL should fail, got %v", err)
	}
	r, err := vo.NewResolvableMapsURL(longDesktop)
	if err != nil {
		t.Fatalf("expected long desktop URL <=2048 to pass, got %v", err)
	}
	if r.String() != longDesktop {
		t.Fatalf("unexpected string %q", r.String())
	}
	if _, err := vo.NewResolvableMapsURL(overLimit); !errors.Is(err, vo.ErrInvalidMapsURL) {
		t.Fatalf("over-2048 URL should fail, got %v", err)
	}
}
