package business

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"cupones-app/internal/domain/vo"
)

const (
	// MaxAddressRunes es la longitud máxima en runes Unicode para la dirección del negocio.
	MaxAddressRunes = 200
	// MaxRelevantTextRunes es la longitud máxima en runes Unicode para el texto de proximidad Wallet.
	MaxRelevantTextRunes = 120
)

var (
	// ErrBusinessNotFound indica que el negocio solicitado no existe.
	ErrBusinessNotFound = errors.New("business not found")
	// ErrInvalidAddress indica una dirección demasiado larga o con caracteres de control/BiDi prohibidos.
	ErrInvalidAddress = errors.New("invalid business address")
	// ErrInvalidRelevantText indica un texto de proximidad demasiado largo o con caracteres de control/BiDi prohibidos.
	ErrInvalidRelevantText = errors.New("invalid business relevant text")
)

// Location modela la ubicación física principal de un negocio para geofencing nativo en Wallet y dirección visible.
type Location struct {
	Coordinates  *vo.Coordinates
	Address      string
	RelevantText string
	MapsURL      vo.MapsURL
}

// NewLocation valida pareja opcional de coordenadas WGS 84, dirección y texto de proximidad.
func NewLocation(lat, lng *float64, rawAddress, rawRelevantText string) (*Location, error) {
	return NewLocationWithMapsURL(lat, lng, rawAddress, rawRelevantText, "")
}

// NewLocationWithMapsURL valida ubicación completa incluyendo enlace oficial opcional de Google Maps (RF14/RF23).
func NewLocationWithMapsURL(lat, lng *float64, rawAddress, rawRelevantText, rawMapsURL string) (*Location, error) {
	if (lat == nil) != (lng == nil) {
		return nil, vo.ErrInvalidCoordinates
	}

	var coords *vo.Coordinates
	if lat != nil && lng != nil {
		c, err := vo.NewCoordinates(*lat, *lng)
		if err != nil {
			return nil, err
		}
		coords = &c
	}

	address := strings.TrimSpace(rawAddress)
	if utf8.RuneCountInString(address) > MaxAddressRunes || hasForbiddenTextRunes(address) {
		return nil, ErrInvalidAddress
	}

	relevantText := strings.TrimSpace(rawRelevantText)
	if utf8.RuneCountInString(relevantText) > MaxRelevantTextRunes || hasForbiddenTextRunes(relevantText) {
		return nil, ErrInvalidRelevantText
	}

	mapsURL, err := vo.NewMapsURL(rawMapsURL)
	if err != nil {
		return nil, err
	}

	if coords == nil && address == "" && relevantText == "" && mapsURL == "" {
		return nil, nil
	}

	return &Location{
		Coordinates:  coords,
		Address:      address,
		RelevantText: relevantText,
		MapsURL:      mapsURL,
	}, nil
}

// EffectiveMapsURL devuelve el enlace oficial de Google Maps si está configurado,
// o genera uno estándar por coordenadas WGS 84; devuelve "" si no hay ninguno.
func (l *Location) EffectiveMapsURL() string {
	if l == nil {
		return ""
	}
	if l.MapsURL != "" {
		return l.MapsURL.String()
	}
	if l.Coordinates != nil {
		return fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", l.Coordinates.Latitude, l.Coordinates.Longitude)
	}
	return ""
}

// EffectiveRelevantText devuelve el texto de proximidad configurado o el default institucional truncado a 120 runes.
func (l *Location) EffectiveRelevantText(businessName string) string {
	if l != nil && strings.TrimSpace(l.RelevantText) != "" {
		return l.RelevantText
	}
	name := strings.TrimSpace(businessName)
	if name == "" {
		name = "este local"
	}
	msg := fmt.Sprintf("¡Estás cerca de %s! Muestra tu tarjeta Kupo", name)
	return truncateRunes(msg, MaxRelevantTextRunes)
}

// hasForbiddenTextRunes rechaza caracteres de control Unicode y BiDi overrides (U+202A-U+202E, U+2066-U+2069).
func hasForbiddenTextRunes(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return true
		}
	}
	return false
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}
