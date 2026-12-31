package vo

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxMapsURLRunes es la longitud máxima en runes Unicode para un enlace canónico persistido (RF14/RF23).
	MaxMapsURLRunes = 500
	// MaxResolvableMapsURLRunes es la longitud máxima permitida para URLs largas de escritorio a resolver (ADR 0011).
	MaxResolvableMapsURLRunes = 2048
)

// ErrInvalidMapsURL indica una URL de Google Maps fuera de la allowlist oficial o con formato inseguro.
var ErrInvalidMapsURL = errors.New("invalid google maps url")

// MapsURL representa un enlace canónico oficial de Google Maps persistible (<= 500 runes).
type MapsURL string

// ResolvableMapsURL representa un enlace oficial de Google Maps apto para resolución (<= 2048 runes).
type ResolvableMapsURL string

// String devuelve la representación canónica del enlace de Google Maps.
func (m MapsURL) String() string { return string(m) }

// IsShort indica si el enlace usa un acortador oficial de Google Maps (maps.app.goo.gl o goo.gl/maps/).
func (m MapsURL) IsShort() bool { return isShortMapsURLString(string(m)) }

// String devuelve la representación normalizada de la URL resoluble.
func (r ResolvableMapsURL) String() string { return string(r) }

// IsShort indica si la URL resoluble usa un acortador oficial de Google Maps.
func (r ResolvableMapsURL) IsShort() bool { return isShortMapsURLString(string(r)) }

// NewMapsURL valida un enlace opcional de Google Maps para persistencia ("" permitido -> vacío).
func NewMapsURL(raw string) (MapsURL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	normalized, err := parseAndValidateGoogleMapsURL(trimmed, MaxMapsURLRunes)
	if err != nil {
		return "", err
	}
	return MapsURL(normalized), nil
}

// NewResolvableMapsURL valida un enlace obligatorio de Google Maps apto para resolución (<= 2048 runes).
func NewResolvableMapsURL(raw string) (ResolvableMapsURL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidMapsURL
	}
	normalized, err := parseAndValidateGoogleMapsURL(trimmed, MaxResolvableMapsURLRunes)
	if err != nil {
		return "", err
	}
	return ResolvableMapsURL(normalized), nil
}

func parseAndValidateGoogleMapsURL(trimmed string, maxRunes int) (string, error) {
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return "", ErrInvalidMapsURL
	}
	if strings.ContainsRune(trimmed, '\\') || hasForbiddenURLRunes(trimmed) {
		return "", ErrInvalidMapsURL
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", ErrInvalidMapsURL
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", ErrInvalidMapsURL
	}
	if u.Port() != "" {
		return "", ErrInvalidMapsURL
	}

	host := strings.ToLower(u.Hostname())
	if host == "" || strings.HasSuffix(host, ".") {
		return "", ErrInvalidMapsURL
	}
	if !isAllowedGoogleMapsHostAndPath(host, u.Path) {
		return "", ErrInvalidMapsURL
	}

	// Normaliza esquema y host a minúsculas para coincidir con el CHECK ^https:// en PostgreSQL (ADR 0011).
	u.Scheme = "https"
	u.Host = host
	normalized := u.String()
	if utf8.RuneCountInString(normalized) > maxRunes {
		return "", ErrInvalidMapsURL
	}
	return normalized, nil
}

func isAllowedGoogleMapsHostAndPath(host, path string) bool {
	if host == "maps.app.goo.gl" {
		return len(path) > 1 && strings.HasPrefix(path, "/")
	}
	if host == "goo.gl" {
		return strings.HasPrefix(path, "/maps/") && len(path) > len("/maps/")
	}
	if isGoogleMapsSubdomainHost(host) {
		return path == "" || path == "/" || path == "/maps" || strings.HasPrefix(path, "/maps/")
	}
	if isGoogleApexOrWWWHost(host) {
		return path == "/maps" || strings.HasPrefix(path, "/maps/")
	}
	return false
}

// isGoogleMapsSubdomainHost acepta maps.google.<tld> (ej. maps.google.com, maps.google.com.mx, maps.google.es).
func isGoogleMapsSubdomainHost(host string) bool {
	if !strings.HasPrefix(host, "maps.google.") {
		return false
	}
	return isValidGoogleTLD(strings.TrimPrefix(host, "maps.google."))
}

// isGoogleApexOrWWWHost acepta google.<tld> o www.google.<tld>.
func isGoogleApexOrWWWHost(host string) bool {
	rest := strings.TrimPrefix(host, "www.")
	if !strings.HasPrefix(rest, "google.") {
		return false
	}
	return isValidGoogleTLD(strings.TrimPrefix(rest, "google."))
}

// isValidGoogleTLD valida 1 o 2 etiquetas TLD ASCII [a-z]{2,3} (ej. "com", "es", "com.mx", "co.uk").
func isValidGoogleTLD(tld string) bool {
	parts := strings.Split(tld, ".")
	if len(parts) < 1 || len(parts) > 2 {
		return false
	}
	for _, p := range parts {
		if len(p) < 2 || len(p) > 3 {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < 'a' || p[i] > 'z' {
				return false
			}
		}
	}
	return true
}

func isShortMapsURLString(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "maps.app.goo.gl" || h == "goo.gl"
}

func hasForbiddenURLRunes(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return true
		}
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return true
		}
	}
	return false
}
