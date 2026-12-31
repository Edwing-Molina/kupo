import { lazy, Suspense } from 'react';
import { getMapsProviderKind } from '../lib/location/providerFactory';
import type { LocationMapPickerProps } from '../lib/location/types';

const LazyLeafletMapPicker = lazy(() => import('./LeafletMapPicker'));

function MapSkeleton() {
  return (
    <div
      role="status"
      className="flex h-64 w-full items-center justify-center rounded-2xl border border-slate-200 bg-slate-100 text-xs font-medium text-slate-500 sm:h-72"
    >
      Cargando mapa interactivo...
    </div>
  );
}

/**
 * Wrapper agnóstico al proveedor de mapas (ADR 0011).
 * Hoy despacha a Leaflet/OSM con React.lazy(); preparado para conectar GoogleMapPicker sin cambiar AdminPage.
 */
export function LocationMapPicker(props: LocationMapPickerProps) {
  const provider = getMapsProviderKind();

  // Futuro: si provider === 'google', cargar LazyGoogleMapPicker con el mismo contrato LocationMapPickerProps.
  void provider;

  return (
    <Suspense fallback={<MapSkeleton />}>
      <LazyLeafletMapPicker {...props} />
    </Suspense>
  );
}
