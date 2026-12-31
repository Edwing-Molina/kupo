import type { LocationCoordinates } from './types.ts';

const MAX_DISPLAY_MAPS_URL_LEN = 500;
const RE_FORBIDDEN_URL_CHARS = /[\u0000-\u001F\u007F\s\u202A-\u202E\u2066-\u2069]/;
const RE_DATA_PIN_COORDS = /!3d(-?\d{1,2}\.\d+)!4d(-?\d{1,3}\.\d+)/;
const RE_AT_COORDS = /@(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)/;
const RE_SEARCH_COORDS = /\/maps\/search\/(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)/;
const RE_PLAIN_COORDS = /^\s*(-?\d{1,2}\.\d+)\s*,\s*(-?\d{1,3}\.\d+)\s*$/;

// Lista cerrada de TLDs oficiales de Google Maps (paridad exacta con internal/domain/vo/maps_url.go, RNF15).
const ALLOWED_GOOGLE_TLDS = new Set([
  'com', 'es', 'mx', 'com.mx', 'co.uk',
  'com.ar', 'com.br', 'com.co', 'com.pe', 'cl',
  'com.ec', 'com.uy', 'com.py', 'com.bo', 'com.gt',
  'com.sv', 'com.hn', 'com.ni', 'com.pa', 'com.do',
  'com.pr', 'co.cr', 'co.ve', 'ca', 'fr', 'de',
  'it', 'pt', 'nl', 'be', 'ch', 'at', 'ie',
  'pl', 'se', 'no', 'dk', 'fi', 'com.au',
  'co.nz', 'co.jp', 'co.kr', 'co.in', 'com.sg',
  'com.hk', 'com.tw', 'com.ph', 'com.my', 'co.id',
  'co.th', 'com.vn', 'com.tr', 'co.za', 'co.il',
  'com.eg', 'com.sa', 'ae', 'com.ua', 'ro', 'cz',
  'hu', 'gr', 'bg', 'hr', 'sk', 'si', 'lt',
  'lv', 'ee', 'is', 'lu', 'com.jm', 'com.cu',
]);

function isValidGoogleTLD(tld: string): boolean {
  return ALLOWED_GOOGLE_TLDS.has(tld);
}

function isAllowedGoogleMapsHostAndPath(host: string, pathname: string): boolean {
  if (host === 'maps.app.goo.gl') {
    return pathname.startsWith('/') && pathname.replace(/^\/+|\/+$/g, '').length > 0;
  }
  if (host === 'goo.gl') {
    return pathname.startsWith('/maps/') && pathname.slice('/maps/'.length).replace(/^\/+|\/+$/g, '').length > 0;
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
  if (trimmed.includes('\\') || RE_FORBIDDEN_URL_CHARS.test(trimmed)) return false;
  const lower = trimmed.toLowerCase();
  if (lower.includes('%2f') || lower.includes('%5c') || lower.includes('%2e')) return false;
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
