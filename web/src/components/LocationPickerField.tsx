import { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, ExternalLink, Link2, Loader2, MapPin, Navigation, Search, Sparkles, X } from 'lucide-react';
import { resolveBusinessMapsURL } from '../lib/api';
import { friendlyErrorMessage } from '../lib/errors';
import { effectiveGoogleMapsURL, isSafeGoogleMapsURL, isValidCoordinates } from '../lib/location/mapsUrl';
import { getLocationSearchProvider } from '../lib/location/providerFactory';
import type { LocationCoordinates, LocationSuggestion } from '../lib/location/types';
import { LocationMapPicker } from './LocationMapPicker';

interface LocationPickerFieldProps {
  lat: string;
  lng: string;
  address: string;
  mapsURL: string;
  onChangeLat: (v: string) => void;
  onChangeLng: (v: string) => void;
  onChangeAddress: (v: string) => void;
  onChangeMapsURL: (v: string) => void;
  onUseMyLocation: () => void;
}

export function LocationPickerField({
  lat,
  lng,
  address,
  mapsURL,
  onChangeLat,
  onChangeLng,
  onChangeAddress,
  onChangeMapsURL,
  onUseMyLocation,
}: LocationPickerFieldProps) {
  const [mapsInput, setMapsInput] = useState(mapsURL);
  const [resolving, setResolving] = useState(false);
  const [resolveFeedback, setResolveFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const [searchQuery, setSearchQuery] = useState('');
  const [suggestions, setSuggestions] = useState<LocationSuggestion[]>([]);
  const [searching, setSearching] = useState(false);
  const [searchEmpty, setSearchEmpty] = useState(false);
  const [reversing, setReversing] = useState(false);
  const [reverseNote, setReverseNote] = useState<string | null>(null);
  const searchAbortRef = useRef<AbortController | null>(null);

  // Sincronizar el campo de enlace cuando el perfil se carga desde el servidor.
  useEffect(() => {
    setMapsInput(mapsURL);
  }, [mapsURL]);

  const parsedCoords = useMemo<LocationCoordinates | null>(() => {
    const la = Number.parseFloat(lat);
    const ln = Number.parseFloat(lng);
    return isValidCoordinates(la, ln) ? { lat: la, lng: ln } : null;
  }, [lat, lng]);

  const previewMapsURL = useMemo(
    () => effectiveGoogleMapsURL(mapsURL, parsedCoords),
    [mapsURL, parsedCoords],
  );

  // Búsqueda con debounce >= 600 ms y degradación limpia si Nominatim no responde.
  useEffect(() => {
    const trimmed = searchQuery.trim();
    if (trimmed.length < 3) {
      setSuggestions([]);
      setSearching(false);
      setSearchEmpty(false);
      return;
    }

    const timer = window.setTimeout(() => {
      searchAbortRef.current?.abort();
      const ctrl = new AbortController();
      searchAbortRef.current = ctrl;
      setSearching(true);
      setSearchEmpty(false);

      const provider = getLocationSearchProvider();
      void provider
        .search(trimmed, ctrl.signal)
        .then((items) => {
          if (ctrl.signal.aborted) return;
          setSuggestions(items);
          setSearchEmpty(items.length === 0);
        })
        .catch(() => {
          if (!ctrl.signal.aborted) {
            setSuggestions([]);
            setSearchEmpty(true);
          }
        })
        .finally(() => {
          if (!ctrl.signal.aborted) {
            setSearching(false);
          }
        });
    }, 600);

    return () => {
      window.clearTimeout(timer);
      searchAbortRef.current?.abort();
    };
  }, [searchQuery]);

  const handleResolveMapsLink = async () => {
    const raw = mapsInput.trim();
    if (!raw) {
      onChangeMapsURL('');
      setResolveFeedback(null);
      return;
    }
    setResolving(true);
    setResolveFeedback(null);
    try {
      const res = await resolveBusinessMapsURL(raw);
      onChangeLat(res.latitude.toFixed(6));
      onChangeLng(res.longitude.toFixed(6));
      onChangeMapsURL(res.maps_url);
      setMapsInput(res.maps_url);
      if (!address.trim() && res.suggested_address) {
        onChangeAddress(res.suggested_address);
      }
      setResolveFeedback({
        kind: 'ok',
        text: 'Ubicación extraída de Google Maps. Revisa el pin en el mapa y guarda tus cambios.',
      });
    } catch (err) {
      setResolveFeedback({
        kind: 'err',
        text: friendlyErrorMessage(
          err,
          'No pudimos leer ese enlace de Google Maps. Verifica que sea un link oficial o mueve el pin en el mapa.',
        ),
      });
    } finally {
      setResolving(false);
    }
  };

  const handleSelectSuggestion = (s: LocationSuggestion) => {
    onChangeLat(s.lat.toFixed(6));
    onChangeLng(s.lng.toFixed(6));
    if (!address.trim()) {
      onChangeAddress(s.shortAddress);
    }
    setSearchQuery('');
    setSuggestions([]);
    setSearchEmpty(false);
    setResolveFeedback(null);
  };

  const handlePinChange = (coords: LocationCoordinates) => {
    onChangeLat(coords.lat.toFixed(6));
    onChangeLng(coords.lng.toFixed(6));
    setResolveFeedback(null);
  };

  const handleReverseGeocode = async () => {
    if (!parsedCoords) return;
    setReversing(true);
    setReverseNote(null);
    try {
      const provider = getLocationSearchProvider();
      const suggested = await provider.reverseGeocode(parsedCoords.lat, parsedCoords.lng);
      if (suggested) {
        onChangeAddress(suggested);
      } else {
        setReverseNote('No pudimos sugerir una dirección automática para ese punto; escríbela manualmente abajo.');
      }
    } finally {
      setReversing(false);
    }
  };

  const handleClearLocation = () => {
    onChangeLat('');
    onChangeLng('');
    onChangeMapsURL('');
    setMapsInput('');
    setResolveFeedback(null);
  };

  return (
    <div className="space-y-4">
      {/* 1. Buscador de dirección + Mapa interactivo (sin necesidad de pegar enlace) */}
      <div className="space-y-2.5">
        <label htmlFor="adm-loc-search" className="block text-sm font-medium text-slate-700">
          Buscar dirección o mover el pin en el mapa
        </label>
        <div className="relative">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
          <input
            id="adm-loc-search"
            type="search"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Ej. Calle 60, Centro, Mérida..."
            className="min-h-[44px] w-full rounded-xl border border-slate-300 bg-white pl-10 pr-10 text-sm focus:border-indigo-500 focus:outline-none"
          />
          {searching && (
            <Loader2 className="absolute right-3.5 top-1/2 h-4 w-4 -translate-y-1/2 animate-spin text-indigo-600" />
          )}
        </div>

        {suggestions.length > 0 && (
          <ul
            aria-label="Sugerencias de ubicación"
            className="divide-y divide-slate-100 overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm"
          >
            {suggestions.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  onClick={() => handleSelectSuggestion(item)}
                  className="flex min-h-[44px] w-full items-start gap-2.5 px-3.5 py-2.5 text-left text-xs text-slate-700 transition-colors hover:bg-indigo-50/70 cursor-pointer"
                >
                  <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-indigo-600" />
                  <span className="leading-snug">{item.label}</span>
                </button>
              </li>
            ))}
          </ul>
        )}

        {searchEmpty && !searching && (
          <p className="text-xs text-slate-500">
            No encontramos coincidencias exactas. Haz clic o arrastra el pin directamente en el mapa.
          </p>
        )}

        <LocationMapPicker value={parsedCoords} onChange={handlePinChange} />
        <p className="text-xs text-slate-500">
          Haz clic en el mapa o arrastra el pin morado hasta la puerta de tu local. Con el pin se genera automáticamente el enlace de Google Maps para tus clientes.
        </p>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={onUseMyLocation}
            className="inline-flex min-h-[44px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 cursor-pointer"
          >
            <Navigation className="h-3.5 w-3.5 text-indigo-600" />
            Usar mi ubicación actual
          </button>

          {parsedCoords && (
            <button
              type="button"
              disabled={reversing}
              onClick={() => void handleReverseGeocode()}
              className="inline-flex min-h-[44px] items-center gap-1.5 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-60 cursor-pointer"
            >
              <Sparkles className="h-3.5 w-3.5 text-indigo-600" />
              {reversing ? 'Consultando dirección...' : 'Sugerir dirección del pin'}
            </button>
          )}

          {(lat || lng || mapsURL) && (
            <button
              type="button"
              onClick={handleClearLocation}
              className="inline-flex min-h-[44px] items-center gap-1 rounded-xl border border-red-200 bg-red-50 px-3.5 py-2 text-xs font-semibold text-red-700 hover:bg-red-100 cursor-pointer"
            >
              <X className="h-3.5 w-3.5" />
              Quitar ubicación
            </button>
          )}
        </div>
        {reverseNote && (
          <p role="status" className="text-xs text-slate-500">
            {reverseNote}
          </p>
        )}
      </div>

      {/* 2. Enlace oficial de Google Maps (opcional) */}
      <div className="rounded-xl border border-slate-200 bg-slate-50/70 p-4 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <label htmlFor="adm-biz-maps-url" className="flex items-center gap-1.5 text-sm font-semibold text-slate-800">
            <Link2 className="h-4 w-4 text-indigo-600" />
            Enlace de ficha en Google Maps <span className="font-normal text-slate-500">(opcional)</span>
          </label>
        </div>
        <p className="text-xs text-slate-600">
          Si tu negocio ya tiene ficha en Google Maps (con fotos y reseñas), pega el enlace aquí para extraer el pin y enlazar directo a tu perfil.
        </p>
        <div className="flex flex-col gap-2 sm:flex-row">
          <input
            id="adm-biz-maps-url"
            type="url"
            value={mapsInput}
            onChange={(e) => {
              const v = e.target.value;
              setMapsInput(v);
              const trimmed = v.trim();
              if (trimmed === '') {
                onChangeMapsURL('');
                setResolveFeedback(null);
              } else if (isSafeGoogleMapsURL(trimmed)) {
                onChangeMapsURL(trimmed);
              }
            }}
            placeholder="https://maps.app.goo.gl/..."
            className="min-h-[44px] flex-1 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-sm focus:border-indigo-500 focus:outline-none"
          />
          <button
            type="button"
            disabled={resolving || !mapsInput.trim()}
            onClick={() => void handleResolveMapsLink()}
            className="inline-flex min-h-[44px] shrink-0 items-center justify-center gap-2 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white transition-colors hover:bg-indigo-700 disabled:opacity-50 cursor-pointer"
          >
            {resolving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            <span>{resolving ? 'Extrayendo...' : 'Extraer ubicación'}</span>
          </button>
        </div>

        {mapsInput.trim() !== '' && mapsInput.trim() !== mapsURL.trim() && !resolving && (
          <p className="text-xs text-amber-700">
            Pulsa &ldquo;Extraer ubicación&rdquo; para leer las coordenadas del enlace antes de guardar.
          </p>
        )}

        {resolveFeedback && (
          <p
            role={resolveFeedback.kind === 'err' ? 'alert' : 'status'}
            className={`text-xs font-medium ${
              resolveFeedback.kind === 'ok' ? 'text-emerald-700' : 'text-red-700'
            }`}
          >
            {resolveFeedback.text}
          </p>
        )}

        {previewMapsURL && isSafeGoogleMapsURL(previewMapsURL) && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-indigo-100 bg-white px-3 py-2 text-xs">
            <span className="text-slate-600">
              {mapsURL ? 'Enlace oficial configurado para clientes:' : 'Enlace automático generado desde el pin:'}
            </span>
            <a
              href={previewMapsURL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 font-semibold text-indigo-700 hover:text-indigo-800 hover:underline"
            >
              <span>Probar en Google Maps</span>
              <ExternalLink className="h-3.5 w-3.5" />
            </a>
          </div>
        )}
      </div>

      {/* 3. Acordeón colapsable de coordenadas manuales avanzadas */}
      <details className="rounded-xl border border-slate-200 bg-white px-4 py-3">
        <summary className="flex cursor-pointer list-none items-center justify-between text-xs font-semibold text-slate-600">
          <span>
            Coordenadas avanzadas (WGS 84)
            {parsedCoords ? ` · ${parsedCoords.lat.toFixed(6)}, ${parsedCoords.lng.toFixed(6)}` : ' · Sin definir'}
          </span>
          <ChevronDown className="h-4 w-4 text-slate-400" />
        </summary>
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          <div>
            <label htmlFor="adm-biz-lat" className="mb-1 block text-xs font-medium text-slate-700">
              Latitud (-90 a 90)
            </label>
            <input
              id="adm-biz-lat"
              type="text"
              inputMode="decimal"
              placeholder="Ej. 20.967370"
              value={lat}
              onChange={(e) => onChangeLat(e.target.value)}
              className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
            />
          </div>
          <div>
            <label htmlFor="adm-biz-lng" className="mb-1 block text-xs font-medium text-slate-700">
              Longitud (-180 a 180)
            </label>
            <input
              id="adm-biz-lng"
              type="text"
              inputMode="decimal"
              placeholder="Ej. -89.592586"
              value={lng}
              onChange={(e) => onChangeLng(e.target.value)}
              className="min-h-[44px] w-full rounded-xl border border-slate-300 px-3.5 py-2 text-sm"
            />
          </div>
        </div>
      </details>
    </div>
  );
}
