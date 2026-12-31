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

var (
	// ErrInvalidMapsURL indica una URL de Google Maps fuera de la allowlist oficial o con formato inseguro.
	ErrInvalidMapsURL = errors.New("invalid google maps url")

	// allowedGoogleTLDs lista explícitamente los TLDs oficiales de Google Maps (basado en google.com/supported_domains, RNF15).
	allowedGoogleTLDs = map[string]struct{}{
		"com": {}, "es": {}, "mx": {}, "com.mx": {}, "co.uk": {},
		"com.ar": {}, "com.br": {}, "com.co": {}, "com.pe": {}, "cl": {},
		"com.ec": {}, "com.uy": {}, "com.py": {}, "com.bo": {}, "com.gt": {},
		"com.sv": {}, "com.hn": {}, "com.ni": {}, "com.pa": {}, "com.do": {},
		"com.pr": {}, "co.cr": {}, "co.ve": {}, "ca": {}, "fr": {}, "de": {},
		"it": {}, "pt": {}, "nl": {}, "be": {}, "ch": {}, "at": {}, "ie": {},
		"pl": {}, "se": {}, "no": {}, "dk": {}, "fi": {}, "com.au": {},
		"co.nz": {}, "co.jp": {}, "co.kr": {}, "co.in": {}, "com.sg": {},
		"com.hk": {}, "com.tw": {}, "com.ph": {}, "com.my": {}, "co.id": {},
		"co.th": {}, "com.vn": {}, "com.tr": {}, "co.za": {}, "co.il": {},
		"com.eg": {}, "com.sa": {}, "ae": {}, "com.ua": {}, "ro": {}, "cz": {},
		"hu": {}, "gr": {}, "bg": {}, "hr": {}, "sk": {}, "si": {}, "lt": {},
		"lv": {}, "ee": {}, "is": {}, "lu": {}, "com.jm": {}, "com.cu": {},
	}
)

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
	if hasUnsafePathSegments(u) {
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

func hasUnsafePathSegments(u *url.URL) bool {
	escapedLower := strings.ToLower(u.EscapedPath())
	// Bloquea backslash y puntos percent-encoded (%2e); permite %2f legítimo en IDs de Knowledge Graph de Google Maps (ej. /data=!16s%2Fg%2F...).
	if strings.Contains(escapedLower, "%5c") || strings.Contains(escapedLower, "%2e") {
		return true
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

func isAllowedGoogleMapsHostAndPath(host, path string) bool {
	if host == "maps.app.goo.gl" {
		return strings.HasPrefix(path, "/") && strings.Trim(path, "/") != ""
	}
	if host == "goo.gl" {
		return strings.HasPrefix(path, "/maps/") && strings.Trim(strings.TrimPrefix(path, "/maps/"), "/") != ""
	}
	if isGoogleMapsSubdomainHost(host) {
		return path == "" || path == "/" || path == "/maps" || strings.HasPrefix(path, "/maps/")
	}
	if isGoogleApexOrWWWHost(host) {
		return path == "/maps" || strings.HasPrefix(path, "/maps/")
	}
	return false
}

// isGoogleMapsSubdomainHost acepta maps.google.<tld> dentro de la allowlist oficial.
func isGoogleMapsSubdomainHost(host string) bool {
	if !strings.HasPrefix(host, "maps.google.") {
		return false
	}
	return isValidGoogleTLD(strings.TrimPrefix(host, "maps.google."))
}

// isGoogleApexOrWWWHost acepta google.<tld> o www.google.<tld> dentro de la allowlist oficial.
func isGoogleApexOrWWWHost(host string) bool {
	rest := strings.TrimPrefix(host, "www.")
	if !strings.HasPrefix(rest, "google.") {
		return false
	}
	return isValidGoogleTLD(strings.TrimPrefix(rest, "google."))
}

// isValidGoogleTLD verifica contra la lista cerrada de TLDs oficiales de Google Maps (RNF15).
func isValidGoogleTLD(tld string) bool {
	_, ok := allowedGoogleTLDs[tld]
	return ok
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
