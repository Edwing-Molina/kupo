package vo_test

import (
	"errors"
	"math"
	"testing"

	"cupones-app/internal/domain/vo"
)

func TestNewCoordinates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		lat     float64
		lng     float64
		wantErr error
	}{
		{name: "valid merida", lat: 20.967370, lng: -89.592586},
		{name: "valid extremes min", lat: -90, lng: -180},
		{name: "valid extremes max", lat: 90, lng: 180},
		{name: "valid origin", lat: 0, lng: 0},
		{name: "lat too high", lat: 90.0001, lng: 0, wantErr: vo.ErrInvalidCoordinates},
		{name: "lat too low", lat: -90.0001, lng: 0, wantErr: vo.ErrInvalidCoordinates},
		{name: "lng too high", lat: 0, lng: 180.0001, wantErr: vo.ErrInvalidCoordinates},
		{name: "lng too low", lat: 0, lng: -180.0001, wantErr: vo.ErrInvalidCoordinates},
		{name: "lat NaN", lat: math.NaN(), lng: 0, wantErr: vo.ErrInvalidCoordinates},
		{name: "lng Inf", lat: 0, lng: math.Inf(1), wantErr: vo.ErrInvalidCoordinates},
		{name: "lat -Inf", lat: math.Inf(-1), lng: 0, wantErr: vo.ErrInvalidCoordinates},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewCoordinates(tc.lat, tc.lng)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got.Latitude != tc.lat || got.Longitude != tc.lng {
				t.Fatalf("got (%v,%v), want (%v,%v)", got.Latitude, got.Longitude, tc.lat, tc.lng)
			}
		})
	}
}

func TestNewBrandColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		want    vo.BrandColor
		wantErr error
	}{
		{name: "empty uses default", raw: "   ", want: vo.DefaultBrandColor()},
		{name: "lowercase normalized", raw: " #0f766e ", want: vo.BrandColor("#0F766E")},
		{name: "uppercase valid", raw: "#1E293B", want: vo.BrandColor("#1E293B")},
		{name: "missing hash", raw: "0F766E", wantErr: vo.ErrInvalidBrandColor},
		{name: "short hex", raw: "#FFF", wantErr: vo.ErrInvalidBrandColor},
		{name: "five chars", raw: "#12345", wantErr: vo.ErrInvalidBrandColor},
		{name: "named color", raw: "teal", wantErr: vo.ErrInvalidBrandColor},
		{name: "non hex char", raw: "#12345G", wantErr: vo.ErrInvalidBrandColor},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := vo.NewBrandColor(tc.raw)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got err %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if got.String() != string(tc.want) {
				t.Fatalf("String() got %q, want %q", got.String(), tc.want)
			}
		})
	}

	if vo.BrandColor("").String() != string(vo.DefaultBrandColor()) {
		t.Fatalf("empty BrandColor.String() should fallback to default")
	}
}
