/** Proveedor de mapas/búsqueda activo; extensible a 'google' con Google Maps Platform sin tocar AdminPage. */
export type MapsProviderKind = 'osm' | 'google';

export interface LocationCoordinates {
  lat: number;
  lng: number;
}

export interface LocationSuggestion {
  id: string;
  label: string;
  shortAddress: string;
  lat: number;
  lng: number;
}

/** Puerto agnóstico de búsqueda y geocodificación inversa (ADR 0011). */
export interface LocationSearchProvider {
  readonly kind: MapsProviderKind;
  search(query: string, signal?: AbortSignal): Promise<LocationSuggestion[]>;
  reverseGeocode(lat: number, lng: number, signal?: AbortSignal): Promise<string | null>;
}

/** Contrato agnóstico del mapa interactivo (cero tipos de Leaflet o Google expuestos). */
export interface LocationMapPickerProps {
  value: LocationCoordinates | null;
  onChange: (coords: LocationCoordinates) => void;
  disabled?: boolean;
}
