import { isValidCoordinates } from './mapsUrl';
import type { LocationSearchProvider, LocationSuggestion } from './types';

interface NominatimItem {
  place_id: number;
  display_name: string;
  lat: string;
  lon: string;
}

interface NominatimReverseResponse {
  display_name?: string;
}

const MIN_REQUEST_INTERVAL_MS = 1100;
const REQUEST_TIMEOUT_MS = 5000;

function truncateAddress(raw: string, maxLen = 200): string {
  const cleaned = raw.replace(/[\u0000-\u001F\u007F\u202A-\u202E\u2066-\u2069]/g, '').trim();
  if (cleaned.length <= maxLen) return cleaned;
  return cleaned.slice(0, maxLen).trim();
}

/**
 * Adaptador por defecto ($0) sobre OpenStreetMap Nominatim (ADR 0011).
 * Respeta espaciado >= 1100 ms, timeout estricto y degradación silenciosa si Nominatim falla.
 */
export class OsmNominatimProvider implements LocationSearchProvider {
  readonly kind = 'osm' as const;
  private lastRequestAt = 0;

  private async waitRateSpacing(signal?: AbortSignal): Promise<void> {
    const elapsed = Date.now() - this.lastRequestAt;
    const waitMs = MIN_REQUEST_INTERVAL_MS - elapsed;
    if (waitMs <= 0) {
      this.lastRequestAt = Date.now();
      return;
    }
    await new Promise<void>((resolve, reject) => {
      const timer = window.setTimeout(() => {
        signal?.removeEventListener('abort', onAbort);
        this.lastRequestAt = Date.now();
        resolve();
      }, waitMs);
      const onAbort = () => {
        window.clearTimeout(timer);
        reject(new DOMException('Aborted', 'AbortError'));
      };
      signal?.addEventListener('abort', onAbort, { once: true });
    });
  }

  async search(query: string, signal?: AbortSignal): Promise<LocationSuggestion[]> {
    const trimmed = query.trim();
    if (trimmed.length < 3) return [];

    await this.waitRateSpacing(signal);

    const controller = new AbortController();
    const timeoutId = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    const onParentAbort = () => controller.abort();
    signal?.addEventListener('abort', onParentAbort, { once: true });

    try {
      const params = new URLSearchParams({
        q: trimmed,
        format: 'jsonv2',
        limit: '5',
        addressdetails: '0',
      });
      const res = await fetch(`https://nominatim.openstreetmap.org/search?${params.toString()}`, {
        method: 'GET',
        headers: {
          Accept: 'application/json',
          'Accept-Language': 'es-MX,es;q=0.9',
        },
        signal: controller.signal,
      });
      if (!res.ok) {
        return [];
      }
      const items = (await res.json()) as NominatimItem[];
      const out: LocationSuggestion[] = [];
      for (const item of items) {
        const lat = Number.parseFloat(item.lat);
        const lng = Number.parseFloat(item.lon);
        if (!isValidCoordinates(lat, lng)) continue;
        const cleanLabel = truncateAddress(item.display_name, 300);
        const shortAddress = truncateAddress(item.display_name, 200);
        if (!shortAddress) continue;
        out.push({
          id: String(item.place_id),
          label: cleanLabel || shortAddress,
          shortAddress,
          lat,
          lng,
        });
      }
      return out;
    } catch {
      return [];
    } finally {
      window.clearTimeout(timeoutId);
      signal?.removeEventListener('abort', onParentAbort);
    }
  }

  async reverseGeocode(lat: number, lng: number, signal?: AbortSignal): Promise<string | null> {
    await this.waitRateSpacing(signal);

    const controller = new AbortController();
    const timeoutId = window.setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    const onParentAbort = () => controller.abort();
    signal?.addEventListener('abort', onParentAbort, { once: true });

    try {
      const params = new URLSearchParams({
        lat: lat.toFixed(6),
        lon: lng.toFixed(6),
        format: 'jsonv2',
        zoom: '18',
      });
      const res = await fetch(`https://nominatim.openstreetmap.org/reverse?${params.toString()}`, {
        method: 'GET',
        headers: {
          Accept: 'application/json',
          'Accept-Language': 'es-MX,es;q=0.9',
        },
        signal: controller.signal,
      });
      if (!res.ok) return null;
      const data = (await res.json()) as NominatimReverseResponse;
      if (!data.display_name) return null;
      const addr = truncateAddress(data.display_name, 200);
      return addr || null;
    } catch {
      return null;
    } finally {
      window.clearTimeout(timeoutId);
      signal?.removeEventListener('abort', onParentAbort);
    }
  }
}
