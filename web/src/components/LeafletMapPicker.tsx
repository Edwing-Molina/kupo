import { useEffect, useRef } from 'react';
import L from 'leaflet';
import 'leaflet/dist/leaflet.css';
import type { LocationMapPickerProps } from '../lib/location/types';

const DEFAULT_CENTER: [number, number] = [20.96737, -89.592586];
const DEFAULT_ZOOM_EMPTY = 5;
const DEFAULT_ZOOM_PINNED = 16;

function createPinIcon(): L.DivIcon {
  return L.divIcon({
    className: 'kupo-leaflet-pin',
    html: `<div style="display:flex;align-items:center;justify-content:center;width:32px;height:32px;border-radius:9999px;background:#4F46E5;border:3px solid #FFFFFF;box-shadow:0 4px 10px rgba(15,23,42,0.35);">
      <div style="width:8px;height:8px;border-radius:9999px;background:#FFFFFF;"></div>
    </div>`,
    iconSize: [32, 32],
    iconAnchor: [16, 16],
  });
}

/**
 * Adaptador de mapa interactivo sobre Leaflet + OpenStreetMap ($0, ADR 0011).
 * Importa leaflet y su CSS exclusivamente aquí para mantener el code-splitting fuera de /app y /reception.
 */
export default function LeafletMapPicker({ value, onChange, disabled = false }: LocationMapPickerProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<L.Map | null>(null);
  const markerRef = useRef<L.Marker | null>(null);
  const onChangeRef = useRef(onChange);
  const disabledRef = useRef(disabled);

  onChangeRef.current = onChange;
  disabledRef.current = disabled;

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const initialCenter: [number, number] = value ? [value.lat, value.lng] : DEFAULT_CENTER;
    const initialZoom = value ? DEFAULT_ZOOM_PINNED : DEFAULT_ZOOM_EMPTY;

    const map = L.map(el, {
      center: initialCenter,
      zoom: initialZoom,
      scrollWheelZoom: false,
    });

    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a> contributors',
    }).addTo(map);

    map.on('click', (evt: L.LeafletMouseEvent) => {
      if (disabledRef.current) return;
      onChangeRef.current({
        lat: Number(evt.latlng.lat.toFixed(6)),
        lng: Number(evt.latlng.lng.toFixed(6)),
      });
    });

    mapRef.current = map;

    return () => {
      markerRef.current?.remove();
      markerRef.current = null;
      map.remove();
      mapRef.current = null;
    };
    // Inicializar una sola vez; las actualizaciones de coordenadas se sincronizan en el efecto siguiente.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;

    if (!value) {
      if (markerRef.current) {
        markerRef.current.remove();
        markerRef.current = null;
      }
      return;
    }

    const pos: [number, number] = [value.lat, value.lng];
    if (!markerRef.current) {
      const marker = L.marker(pos, {
        draggable: !disabled,
        icon: createPinIcon(),
      }).addTo(map);

      marker.on('dragend', () => {
        const ll = marker.getLatLng();
        onChangeRef.current({
          lat: Number(ll.lat.toFixed(6)),
          lng: Number(ll.lng.toFixed(6)),
        });
      });
      markerRef.current = marker;
    } else {
      markerRef.current.setLatLng(pos);
      if (disabled) {
        markerRef.current.dragging?.disable();
      } else {
        markerRef.current.dragging?.enable();
      }
    }

    const currentZoom = map.getZoom();
    map.setView(pos, currentZoom < 14 ? DEFAULT_ZOOM_PINNED : currentZoom, { animate: true });
  }, [value, disabled]);

  return (
    <div
      ref={containerRef}
      aria-label="Mapa interactivo para seleccionar la ubicación del negocio"
      className="z-0 h-64 w-full overflow-hidden rounded-2xl border border-slate-200 bg-slate-100 sm:h-72"
    />
  );
}
