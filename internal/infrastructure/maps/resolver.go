// Package maps implementa la resolución segura (anti-SSRF) de enlaces oficiales
// de Google Maps en Go stdlib puro (RF23, RNF15, ADR 0011).
package maps

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	appbusiness "cupones-app/internal/application/business"
	domainbusiness "cupones-app/internal/domain/business"
	"cupones-app/internal/domain/vo"
)

const (
	defaultResolveTimeout = 5 * time.Second
	maxResolveHops        = 3
	maxResolveBodyBytes   = 64 * 1024 // 64 KiB (RNF15)
)

var (
	errBlockedSSRF = errors.New("blocked non-public ip or disallowed port")

	reDataPinCoords    = regexp.MustCompile(`!3d(-?\d{1,2}\.\d+)!4d(-?\d{1,3}\.\d+)`)
	reAtCoords         = regexp.MustCompile(`@(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)`)
	reSearchPathCoords = regexp.MustCompile(`/maps/search/(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)`)
	rePlainCoords      = regexp.MustCompile(`^\s*(-?\d{1,2}\.\d+)\s*,\s*(-?\d{1,3}\.\d+)\s*$`)
	reCenterCoords     = regexp.MustCompile(`center=(-?\d{1,2}\.\d+)(?:,|%2C)(-?\d{1,3}\.\d+)`)
	rePlaceSegment     = regexp.MustCompile(`/maps/place/([^/?#]+)`)

	blockedExtraPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT RFC 6598
		netip.MustParsePrefix("192.0.0.0/24"),    // IETF Protocol Assignments
		netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
		netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking
		netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
		netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
		netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / Broadcast
		netip.MustParsePrefix("64:ff9b::/96"),    // NAT64
		netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local-use
		netip.MustParsePrefix("100::/64"),        // Discard-Only
		netip.MustParsePrefix("2001:db8::/32"),   // Documentation IPv6
		netip.MustParsePrefix("fc00::/7"),        // Unique Local Address
		netip.MustParsePrefix("fe80::/10"),       // Link-Local IPv6
		netip.MustParsePrefix("fec0::/10"),       // Site-Local IPv6 (deprecado)
		netip.MustParsePrefix("169.254.0.0/16"),  // Link-Local / Cloud Metadata
		netip.MustParsePrefix("192.88.99.0/24"),  // 6to4 Relay Anycast
		netip.MustParsePrefix("2001::/32"),       // Teredo
		netip.MustParsePrefix("2002::/16"),       // 6to4
		netip.MustParsePrefix("::ffff:0:0:0/96"), // SIIT IPv4-translated
	}
)

// Resolver extrae coordenadas WGS 84 y URL canónica desde enlaces oficiales de Google Maps.
type Resolver struct {
	client  *http.Client
	timeout time.Duration
}

// NewResolver construye un resolver HTTP con protección anti-SSRF en profundidad (RNF15).
func NewResolver() *Resolver {
	dialer := &net.Dialer{
		Timeout:   defaultResolveTimeout,
		KeepAlive: 15 * time.Second,
	}
	transport := &http.Transport{
		Proxy: nil, // Nunca permitir HTTPS_PROXY puentear DialContext (ADR 0011 B3).
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return safeDialContext(ctx, dialer, network, addr)
		},
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: defaultResolveTimeout,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Resolver{
		timeout: defaultResolveTimeout,
		client: &http.Client{
			Transport: transport,
			Timeout:   defaultResolveTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Resolve analiza localmente o sigue hasta 3 redirecciones seguras para extraer coordenadas WGS 84.
func (r *Resolver) Resolve(ctx context.Context, raw vo.ResolvableMapsURL) (appbusiness.ResolvedMapsLocation, error) {
	initial := raw.String()

	// 1. Parseo local sin red si las coordenadas ya vienen en la URL (0 sockets).
	if coords, ok := extractCoordsFromURL(initial); ok {
		canon, err := canonicalizeMapsURL(raw, initial, coords)
		if err != nil {
			return appbusiness.ResolvedMapsLocation{}, err
		}
		return appbusiness.ResolvedMapsLocation{
			Coordinates:      coords,
			MapsURL:          canon,
			SuggestedAddress: extractSuggestedPlace(initial),
		}, nil
	}

	// 2. Resolución HTTP controlada (enlaces cortos maps.app.goo.gl o URLs de lugar sin coords explícitas).
	resolveCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	currentURL := initial
	for hop := 0; hop <= maxResolveHops; hop++ {
		req, err := http.NewRequestWithContext(resolveCtx, http.MethodGet, currentURL, nil)
		if err != nil {
			return appbusiness.ResolvedMapsLocation{}, vo.ErrInvalidMapsURL
		}
		req.Header.Set("User-Agent", "KupoMapsResolver/1.0")
		req.Header.Set("Accept-Language", "es-MX,es;q=0.9")

		resp, err := r.client.Do(req)
		if err != nil {
			if errors.Is(err, errBlockedSSRF) {
				return appbusiness.ResolvedMapsLocation{}, vo.ErrInvalidMapsURL
			}
			return appbusiness.ResolvedMapsLocation{}, fmt.Errorf("%w: %w", appbusiness.ErrMapsResolverUpstream, err)
		}

		// Redirección 3xx: evaluar Location sin leer cuerpo.
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			locHeader := strings.TrimSpace(resp.Header.Get("Location"))
			_ = resp.Body.Close()
			if locHeader == "" {
				return appbusiness.ResolvedMapsLocation{}, appbusiness.ErrMapsURLUnresolvable
			}

			nextURL, err := resolveRedirectTarget(currentURL, locHeader)
			if err != nil {
				return appbusiness.ResolvedMapsLocation{}, vo.ErrInvalidMapsURL
			}

			// Desenvolver consent.google.com?continue=... sin realizar petición HTTP a consent (ADR 0011 B2).
			if unwrapped, wasConsent, ok := unwrapConsentContinue(nextURL); wasConsent {
				if !ok {
					return appbusiness.ResolvedMapsLocation{}, vo.ErrInvalidMapsURL
				}
				nextURL = unwrapped
			}

			validated, err := vo.NewResolvableMapsURL(nextURL)
			if err != nil {
				return appbusiness.ResolvedMapsLocation{}, vo.ErrInvalidMapsURL
			}
			nextURL = validated.String()

			// Cortocircuitar inmediatamente si el destino ya trae coordenadas (ADR 0011 B2).
			if coords, ok := extractCoordsFromURL(nextURL); ok {
				canon, err := canonicalizeMapsURL(raw, nextURL, coords)
				if err != nil {
					return appbusiness.ResolvedMapsLocation{}, err
				}
				return appbusiness.ResolvedMapsLocation{
					Coordinates:      coords,
					MapsURL:          canon,
					SuggestedAddress: extractSuggestedPlace(nextURL),
				}, nil
			}

			if hop == maxResolveHops {
				return appbusiness.ResolvedMapsLocation{}, appbusiness.ErrMapsURLUnresolvable
			}
			currentURL = nextURL
			continue
		}

		// Respuesta final 2xx: leer máximo 64 KiB para intentar extraer coordenadas embebidas.
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResolveBodyBytes))
			_ = resp.Body.Close()
			if readErr != nil {
				return appbusiness.ResolvedMapsLocation{}, fmt.Errorf("%w: %w", appbusiness.ErrMapsResolverUpstream, readErr)
			}
			body := string(bodyBytes)
			if coords, ok := extractCoordsFromBody(body); ok {
				canon, err := canonicalizeMapsURL(raw, currentURL, coords)
				if err != nil {
					return appbusiness.ResolvedMapsLocation{}, err
				}
				return appbusiness.ResolvedMapsLocation{
					Coordinates:      coords,
					MapsURL:          canon,
					SuggestedAddress: extractSuggestedPlace(currentURL),
				}, nil
			}
			return appbusiness.ResolvedMapsLocation{}, appbusiness.ErrMapsURLUnresolvable
		}

		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			return appbusiness.ResolvedMapsLocation{}, appbusiness.ErrMapsURLUnresolvable
		}
		return appbusiness.ResolvedMapsLocation{}, fmt.Errorf("%w: status %d", appbusiness.ErrMapsResolverUpstream, resp.StatusCode)
	}

	return appbusiness.ResolvedMapsLocation{}, appbusiness.ErrMapsURLUnresolvable
}

func safeDialContext(ctx context.Context, dialer *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port != "443" {
		return nil, errBlockedSSRF
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("dns lookup failed: %w", err)
	}

	var validIPs []net.IP
	for _, ipAddr := range ips {
		if ipAddr.Zone != "" || !isPublicGlobalIP(ipAddr.IP) {
			return nil, errBlockedSSRF
		}
		validIPs = append(validIPs, ipAddr.IP)
	}

	var lastErr error
	for _, ip := range validIPs {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

// isPublicGlobalIP valida estrictamente que la IP (desempaquetada vía Unmap) sea global pública (RNF15).
func isPublicGlobalIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsValid() ||
		!addr.IsGlobalUnicast() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return false
	}
	for _, prefix := range blockedExtraPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func resolveRedirectTarget(baseRaw, locHeader string) (string, error) {
	base, err := url.Parse(baseRaw)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(locHeader)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(ref).String(), nil
}

// unwrapConsentContinue desenvuelve https://consent.google.com/... ?continue=<target> sin contactar consent.google.com.
func unwrapConsentContinue(raw string) (target string, wasConsent bool, ok bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false, false
	}
	if !strings.EqualFold(u.Hostname(), "consent.google.com") {
		return "", false, false
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Port() != "" {
		return "", true, false
	}
	cont := strings.TrimSpace(u.Query().Get("continue"))
	if cont == "" {
		return "", true, false
	}
	return cont, true, true
}

func canonicalizeMapsURL(original vo.ResolvableMapsURL, resolvedURL string, coords vo.Coordinates) (vo.MapsURL, error) {
	// Si la entrada era un enlace corto oficial (maps.app.goo.gl / goo.gl/maps), preservarlo:
	// mide ~40 chars y abre la ficha comercial completa en Google Maps (ADR 0011).
	if original.IsShort() {
		if m, err := vo.NewMapsURL(original.String()); err == nil {
			return m, nil
		}
	}
	if m, err := vo.NewMapsURL(resolvedURL); err == nil {
		return m, nil
	}
	if m, err := vo.NewMapsURL(original.String()); err == nil {
		return m, nil
	}
	fallback := fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%.6f,%.6f", coords.Latitude, coords.Longitude)
	return vo.NewMapsURL(fallback)
}

func extractCoordsFromURL(raw string) (vo.Coordinates, bool) {
	// Prioridad 1: !3d<lat>!4d<lng> (pin exacto del negocio, más preciso que @lat,lng viewport).
	if c, ok := matchCoordsRegex(reDataPinCoords, raw); ok {
		return c, true
	}
	// Prioridad 2: query params q / query / ll / center.
	if u, err := url.Parse(raw); err == nil {
		q := u.Query()
		for _, key := range []string{"q", "query", "ll", "center"} {
			if val := strings.TrimSpace(q.Get(key)); val != "" {
				if c, ok := matchCoordsRegex(rePlainCoords, val); ok {
					return c, true
				}
			}
		}
	}
	// Prioridad 3: /maps/search/<lat>,<lng>.
	if c, ok := matchCoordsRegex(reSearchPathCoords, raw); ok {
		return c, true
	}
	// Prioridad 4: @<lat>,<lng> (centro de viewport).
	if c, ok := matchCoordsRegex(reAtCoords, raw); ok {
		return c, true
	}
	return vo.Coordinates{}, false
}

func extractCoordsFromBody(body string) (vo.Coordinates, bool) {
	if c, ok := matchCoordsRegex(reDataPinCoords, body); ok {
		return c, true
	}
	if c, ok := matchCoordsRegex(reCenterCoords, body); ok {
		return c, true
	}
	if c, ok := matchCoordsRegex(reAtCoords, body); ok {
		return c, true
	}
	return vo.Coordinates{}, false
}

func matchCoordsRegex(re *regexp.Regexp, s string) (vo.Coordinates, bool) {
	m := re.FindStringSubmatch(s)
	if len(m) != 3 {
		return vo.Coordinates{}, false
	}
	lat, err1 := strconv.ParseFloat(m[1], 64)
	lng, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil {
		return vo.Coordinates{}, false
	}
	coords, err := vo.NewCoordinates(lat, lng)
	if err != nil {
		return vo.Coordinates{}, false
	}
	return coords, true
}

func extractSuggestedPlace(raw string) string {
	m := rePlaceSegment.FindStringSubmatch(raw)
	if len(m) != 2 {
		return ""
	}
	decoded, err := url.QueryUnescape(m[1])
	if err != nil {
		return ""
	}
	cleaned := sanitizeDisplayText(decoded)
	if cleaned == "" || rePlainCoords.MatchString(cleaned) {
		return ""
	}
	// Ignorar etiquetas puras de grados DMS (ej. 20°58'02.5"N 89°35'33.3"W).
	if strings.ContainsRune(cleaned, '°') {
		return ""
	}
	return truncateRunes(cleaned, domainbusiness.MaxAddressRunes)
}

func sanitizeDisplayText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	return string([]rune(s)[:maxRunes])
}
