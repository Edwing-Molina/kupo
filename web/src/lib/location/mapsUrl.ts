import type { LocationCoordinates } from './types.ts';

const MAX_DISPLAY_MAPS_URL_LEN = 500;
const RE_DATA_PIN_COORDS = /!3d(-?\d{1,2}\.\d+)!4d(-?\d{1,3}\.\d+)/;
const RE_AT_COORDS = /@(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)/;
const RE_SEARCH_COORDS = /\/maps\/search\/(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)/;
const RE_PLAIN_COORDS = /^\s*(-?\d{1,2}\.\d+)\s*,\s*(-?\d{1,3}\.\d+)\s*$/;

function isValidGoogleTLD(tld: string): boolean {
  const parts = tld.split('.');
  if (parts.length < 1 || parts.length > 2) return false;
  return parts.every((p) => /^[a-z]{2,3}$/.test(p));
}

function isAllowedGoogleMapsHostAndPath(host: string, pathname: string): boolean {
  if (host === 'maps.app.goo.gl') {
    return pathname.length > 1 && pathname.startsWith('/');
  }
  if (host === 'goo.gl') {
    return pathname.startsWith('/maps/') && pathname.length > '/maps/'.length;
  }
  if (host.startsWith('maps.google.') && isValidGoogleTLD(host.slice('maps.google.'.length))) {
    return pathname === '' || pathname === '/' || pathname === '/maps' || pathname.startsWith('/maps/');
  }
  const apex = host.startsWith('www.') ? host.slice(4) : host;
  if (apex.startsWith('google.') && isValidGoogleTLD(apex.slice('google.'.length))) {
    return pathname === '/maps' || pathname.startsWith('/maps/');
  }
  return false;
}

/**
 * RNF15: Re-valida en frontend que un enlace Maps pertenezca estrictamente a
 * https:// en hosts oficiales de Google Maps antes de renderizarlo como enlace externo.
 */
export function isSafeGoogleMapsURL(raw?: string | null): raw is string {
  if (!raw) return false;
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > MAX_DISPLAY_MAPS_URL_LEN) return false;
  if (trimmed.includes('\\')) return false;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:') return false;
    if (parsed.username || parsed.password || parsed.port) return false;
    const host = parsed.hostname.toLowerCase();
    if (!host || host.endsWith('.')) return false;
    return isAllowedGoogleMapsHostAndPath(host, parsed.pathname);
  } catch {
    return false;
  }
}

/** Construye un enlace estándar oficial de Google Maps a partir de coordenadas WGS 84. */
export function buildGoogleMapsCoordsURL(coords: LocationCoordinates): string {
  return `https://www.google.com/maps/search/?api=1&query=${coords.lat.toFixed(6)},${coords.lng.toFixed(6)}`;
}

/** Devuelve el enlace efectivo de Google Maps: maps_url válida si existe, o fallback por coordenadas. */
export function effectiveGoogleMapsURL(
  mapsURL: string | null | undefined,
  coords: LocationCoordinates | null,
): string | null {
  if (isSafeGoogleMapsURL(mapsURL)) {
    return mapsURL.trim();
  }
  if (coords && isValidCoordinates(coords.lat, coords.lng)) {
    return buildGoogleMapsCoordsURL(coords);
  }
  return null;
}

export function isValidCoordinates(lat: number, lng: number): boolean {
  return Number.isFinite(lat) && Number.isFinite(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180;
}

function matchCoords(re: RegExp, input: string): LocationCoordinates | null {
  const m = re.exec(input);
  if (!m) return null;
  const lat = Number.parseFloat(m[1]);
  const lng = Number.parseFloat(m[2]);
  return isValidCoordinates(lat, lng) ? { lat, lng } : null;
}

/**
 * Extrae coordenadas localmente de URLs largas de Google Maps (priorizando !3d!4d sobre @lat,lng).
 * Retorna null si la URL es corta (maps.app.goo.gl) o requiere resolución en backend.
 */
export function parseGoogleMapsCoordinates(raw: string): LocationCoordinates | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;

  const pin = matchCoords(RE_DATA_PIN_COORDS, trimmed);
  if (pin) return pin;

  try {
    const u = new URL(trimmed);
    for (const key of ['q', 'query', 'll', 'center']) {
      const v = u.searchParams.get(key);
      if (v) {
        const parsed = matchCoords(RE_PLAIN_COORDS, v);
        if (parsed) return parsed;
      }
    }
  } catch {
    return null;
  }

  const search = matchCoords(RE_SEARCH_COORDS, trimmed);
  if (search) return search;

  return matchCoords(RE_AT_COORDS, trimmed);
}
