package vo

import (
	"errors"
	"math"
	"regexp"
	"strings"
)

var (
	// ErrInvalidCoordinates indica coordenadas geográficas WGS 84 fuera de rango o no finitas.
	ErrInvalidCoordinates = errors.New("invalid WGS 84 coordinates")
	// ErrInvalidBrandColor indica un color de marca fuera del formato hexadecimal #RRGGBB.
	ErrInvalidBrandColor = errors.New("invalid hex brand color")
)

const defaultBrandColorHex = "#0F766E"

var brandColorPattern = regexp.MustCompile(`^#[0-9A-F]{6}$`)

// Coordinates representa un par geográfico WGS 84 válido (exclusivo para geolocalización, nunca dinero).
type Coordinates struct {
	Latitude  float64
	Longitude float64
}

// NewCoordinates valida latitud en [-90, 90] y longitud en [-180, 180] rechazando NaN e Inf.
func NewCoordinates(lat, lng float64) (Coordinates, error) {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
		return Coordinates{}, ErrInvalidCoordinates
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return Coordinates{}, ErrInvalidCoordinates
	}
	return Coordinates{Latitude: lat, Longitude: lng}, nil
}

// BrandColor representa un color hexadecimal normalizado #RRGGBB para pases digitales.
type BrandColor string

// DefaultBrandColor retorna el color institucional por defecto de Kupo.
func DefaultBrandColor() BrandColor {
	return BrandColor(defaultBrandColorHex)
}

// NewBrandColor normaliza y valida un color hexadecimal #RRGGBB.
// Si raw es vacío tras TrimSpace, retorna el color institucional por defecto.
func NewBrandColor(raw string) (BrandColor, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "" {
		return DefaultBrandColor(), nil
	}
	if !brandColorPattern.MatchString(normalized) {
		return "", ErrInvalidBrandColor
	}
	return BrandColor(normalized), nil
}

// String retorna la representación hexadecimal #RRGGBB del color.
func (c BrandColor) String() string {
	if c == "" {
		return defaultBrandColorHex
	}
	return string(c)
}
