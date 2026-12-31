import { OsmNominatimProvider } from './osmProvider';
import type { LocationSearchProvider, MapsProviderKind } from './types';

let cachedProvider: LocationSearchProvider | null = null;

/**
 * Resuelve el proveedor de mapas configurado por variable de entorno.
 * En v2.3 retorna 'osm' por defecto; queda listo para activar 'google' cuando se agregue
 * el adaptador Google Maps Platform + VITE_GOOGLE_MAPS_API_KEY sin modificar AdminPage.
 */
export function getMapsProviderKind(): MapsProviderKind {
  const configured = (import.meta.env.VITE_MAPS_PROVIDER as string | undefined)?.trim().toLowerCase();
  const hasGoogleKey = Boolean((import.meta.env.VITE_GOOGLE_MAPS_API_KEY as string | undefined)?.trim());
  if (configured === 'google' && hasGoogleKey) {
    return 'google';
  }
  return 'osm';
}

/** Devuelve la instancia del proveedor de búsqueda/geocodificación activo. */
export function getLocationSearchProvider(): LocationSearchProvider {
  if (!cachedProvider) {
    // Futuro: cuando se implemente GooglePlacesProvider, despachar aquí según getMapsProviderKind().
    cachedProvider = new OsmNominatimProvider();
  }
  return cachedProvider;
}
